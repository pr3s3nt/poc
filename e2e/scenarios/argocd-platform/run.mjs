// Argo CD hub-and-spoke acceptance (issue #74, UC-19, ADR-044 §6).
// --phase inspect (default) only reads; --phase promote clicks the Console
// promotion of the current Staging release once and then verifies it.
import { execFileSync } from 'node:child_process';
import { mkdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { closeConsole, openConsole, readConsoleConfig } from '../../lib/console.mjs';

const env = (name) => {
  const value = (process.env[name] ?? '').trim();
  if (!value) throw new Error(`Thiếu ${name}`);
  return value;
};
const phase = process.argv.includes('--phase') ? process.argv[process.argv.indexOf('--phase') + 1] : 'inspect';
if (!['inspect', 'promote'].includes(phase)) throw new Error(`phase không hợp lệ: ${phase}`);

const appKey = env('ORCH_ARGOCD_APP');
const hubAccount = env('ORCH_ARGOCD_HUB_ACCOUNT');
const kubeconfig = { hub: env('ORCH_ARGOCD_HUB_KUBECONFIG'), staging: env('ORCH_ARGOCD_STAGING_KUBECONFIG'), production: env('ORCH_ARGOCD_PRODUCTION_KUBECONFIG') };
const evidence = env('ORCH_ARGOCD_EVIDENCE');
mkdirSync(evidence, { recursive: true, mode: 0o700 });

const result = { phase, application: appKey, checks: [] };
const pass = (name, detail = {}) => { result.checks.push({ name, ...detail }); console.log(`PASS ${name}`); };
const fail = (name, detail) => { throw new Error(`${name}: ${typeof detail === 'string' ? detail : JSON.stringify(detail)}`); };
const kubectl = (which, args) => JSON.parse(execFileSync('kubectl', ['--kubeconfig', kubeconfig[which], '--request-timeout=30s', ...args, '-o', 'json'], { encoding: 'utf8' }));

// Native reads: only the hub's argocd namespace and the app namespaces.
function nativeState(environment, namespace) {
  const apps = kubectl('hub', ['get', 'applications.argoproj.io', '-n', 'argocd']).items
    .filter(a => a.spec?.destination?.namespace === namespace && !a.metadata.labels?.['orchestrator.io/addon']);
  if (apps.length !== 1) fail(`${environment}: one Application`, `found ${apps.length}`);
  const [app] = apps;
  const s = app.status ?? {};
  if (app.spec.source.targetRevision !== s.sync?.revision || s.sync?.status !== 'Synced' || s.health?.status !== 'Healthy') fail(`${environment}: Application pinned and synced`, { target: app.spec.source.targetRevision, sync: s.sync, health: s.health });
  if (app.metadata.finalizers?.length || app.spec.syncPolicy?.automated?.prune !== false) fail(`${environment}: Application retains objects`, { finalizers: app.metadata.finalizers, policy: app.spec.syncPolicy });
  const project = kubectl('hub', ['get', 'appproject', '-n', 'argocd', app.spec.project]);
  const dest = project.spec.destinations ?? [];
  if (dest.length !== 1 || dest[0].namespace !== namespace || (project.spec.sourceRepos ?? []).length !== 1 || (project.spec.clusterResourceWhitelist ?? []).length) fail(`${environment}: AppProject scope`, project.spec);
  const deployments = kubectl(environment, ['get', 'deployments', '-n', namespace]).items;
  if (!deployments.length) fail(`${environment}: workloads`, 'no Deployment');
  const images = {};
  for (const d of deployments) {
    const st = d.status ?? {};
    if (st.readyReplicas !== d.spec.replicas || st.updatedReplicas !== d.spec.replicas || (st.replicas ?? 0) > st.updatedReplicas) fail(`${environment}: ${d.metadata.name} rolled out`, st);
    images[d.metadata.name] = d.spec.template.spec.containers.map(c => c.image);
    if (images[d.metadata.name].some(i => !i.includes('@sha256:'))) fail(`${environment}: image digest`, images[d.metadata.name]);
  }
  return { application: app.metadata.name, commit: app.spec.source.targetRevision, server: app.spec.destination.server, project: app.spec.project, images, uids: Object.fromEntries(deployments.map(d => [d.metadata.name, d.metadata.uid])) };
}

let session; let config;
try {
  config = readConsoleConfig();
  session = await openConsole(config);
  const { page } = session;
  if (!['ADMIN', 'PLATFORM_ENGINEER'].includes(session.user.role)) fail('platform role', session.user.role);
  const base = config.baseURL.replace(/\/+$/, '').replace(/\/ui$/, '') + '/ui';
  const shot = (name) => page.screenshot({ path: join(evidence, `${phase}-${name}.png`), fullPage: true });
  const api = async (path) => {
    const r = await page.request.get(`${base.replace(/\/ui$/, '')}/api/v1${path}`);
    if (!r.ok()) fail(`GET ${path}`, String(r.status()));
    return r.json();
  };

  // Hub, spokes and add-ons as the Platform Engineer sees them.
  await page.goto(`${base}/platform/driver-accounts?account=${encodeURIComponent(hubAccount)}`);
  await page.getByRole('heading', { name: 'Argo CD' }).waitFor();
  await shot('hub-account');
  const summary = await api('/argocd');
  if (summary.hub?.accountKey !== hubAccount || summary.hub?.status !== 'READY') fail('hub READY', summary.hub);
  const spokes = Object.fromEntries((summary.spokes ?? []).map(s => [s.accountKey, s.status]));
  pass('hub READY', { spokes });
  await page.goto(`${base}/platform/cd-providers`);
  await page.getByRole('table').waitFor();
  await shot('cd-configuration');
  const bindings = (await api('/delivery-bindings')).bindings.filter(b => b.provider === 'argocd' && b.status === 'READY');
  if (!bindings.length) fail('Argo CD CD configuration READY', 'none');
  pass('Argo CD CD configuration READY', { bindings: bindings.map(b => b.name) });

  const app = (await api(`/applications/${encodeURIComponent(appKey)}`)).application;
  const ns = Object.fromEntries(app.environments.map(e => [e.key, e.namespaceIdentity]));
  for (const e of ['staging', 'production']) {
    await page.goto(`${base}/applications/${encodeURIComponent(appKey)}?environment=${e}`);
    await page.getByRole('heading', { level: 1 }).first().waitFor();
    await shot(`application-${e}`);
  }
  const before = { staging: nativeState('staging', ns.staging), production: nativeState('production', ns.production) };
  if (before.staging.application === before.production.application || before.staging.project === before.production.project) fail('separate Applications/AppProjects per Environment', before);
  pass('both Environments delivered through Argo CD', before);
  result.before = before;

  if (phase === 'promote') {
    await page.goto(`${base}/applications/${encodeURIComponent(appKey)}?environment=staging`);
    await page.getByRole('button', { name: 'Đưa lên Production' }).click();
    await page.getByRole('heading', { name: 'Xem trước Production' }).waitFor({ timeout: 120000 });
    const confirm = page.getByRole('button', { name: 'Triển khai lên Production' });
    const alert = page.getByRole('alert');
    for (let i = 0; i < 120 && await confirm.isDisabled() && !await alert.count(); i++) await page.waitForTimeout(1000);
    await shot('promotion-preview');
    if (await alert.count()) fail('promotion actionable', await alert.first().innerText());
    if (await confirm.isDisabled()) fail('promotion actionable', 'confirm disabled (no change)');
    await confirm.click();
    const deadline = Date.now() + 600000;
    let after;
    while (Date.now() < deadline) {
      await page.waitForTimeout(10000);
      try {
        after = nativeState('production', ns.production);
        if (JSON.stringify(after.images) === JSON.stringify(before.staging.images) && after.commit !== before.production.commit) break;
      } catch { /* still rolling out */ }
      after = undefined;
    }
    if (!after) fail('Production runs the Staging images', 'timeout');
    await page.goto(`${base}/applications/${encodeURIComponent(appKey)}?environment=production`);
    await page.getByRole('heading', { level: 1 }).first().waitFor();
    await shot('production-after');
    const staging = nativeState('staging', ns.staging);
    if (JSON.stringify(staging.uids) !== JSON.stringify(before.staging.uids) || staging.commit !== before.staging.commit) fail('Staging unchanged by promotion', staging);
    if (after.application !== before.production.application) fail('Production Application identity kept', after);
    pass('promotion delivered the Staging release to Production', { after });
    result.after = { production: after, staging };
  }
  console.log('PASS argocd-platform');
} catch (error) {
  result.error = error.message;
  console.error(`FAIL: ${error.message}`);
  process.exitCode = 1;
} finally {
  writeFileSync(join(evidence, `${phase}-result.json`), JSON.stringify(result, null, 1), { mode: 0o600 });
  if (session) await closeConsole(session, config);
}
