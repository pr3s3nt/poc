import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react';
import { ApiError } from '../../../shared/api/client';
import { Button } from '../../../shared/ui/Button';
import { PasswordInput } from '../../../shared/ui/PasswordInput';
import { t } from '../../../shared/i18n';
import { getMirrorList, getRegistry, saveRegistry, type RegistryView } from './argocdApi';

type Draft = { host: string; project: string; caBundle: string; replaceCA: boolean; robotUsername: string; robotPassword: string };
const toDraft = (view: RegistryView): Draft => ({ host: view.host, project: view.project, caBundle: '', replaceCA: !view.caConfigured, robotUsername: view.robotUsername, robotPassword: '' });

/**
 * UC-19 internal registry (Harbor). The robot password and CA bundle are
 * write-only: the page shows "Đã lưu" and sends them only when replaced.
 */
export function RegistrySettings() {
  const [view, setView] = useState<RegistryView | null>(null);
  const [draft, setDraft] = useState<Draft | null>(null);
  const [state, setState] = useState<'loading' | 'ready' | 'error'>('loading');
  const [saving, setSaving] = useState(false);
  const [downloading, setDownloading] = useState(false);
  const [error, setError] = useState('');
  const [message, setMessage] = useState('');
  const [stale, setStale] = useState(false);
  const alive = useRef(true);

  const load = useCallback(async () => {
    setState('loading'); setError(''); setMessage(''); setStale(false);
    try {
      const result = await getRegistry();
      if (!alive.current) return;
      setView(result); setDraft(toDraft(result)); setState('ready');
    } catch {
      if (alive.current) setState('error');
    }
  }, []);
  useEffect(() => { alive.current = true; void load(); return () => { alive.current = false; }; }, [load]);

  function edit<K extends keyof Draft>(key: K, value: Draft[K]) {
    setDraft((current) => current ? { ...current, [key]: value } : current); setMessage(''); setError('');
  }

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (!draft || !view || saving || stale) return;
    setSaving(true); setError(''); setMessage('');
    try {
      const result = await saveRegistry({
        host: draft.host.trim(), project: draft.project.trim(), robotUsername: draft.robotUsername.trim(), version: view.version,
        ...(draft.replaceCA ? { caBundle: draft.caBundle } : {}),
        ...(draft.robotPassword ? { robotPassword: draft.robotPassword } : {}),
      });
      if (!alive.current) return;
      setView(result); setDraft(toDraft(result)); setMessage(t('argocd.registry.saved'));
    } catch (reason) {
      if (!alive.current) return;
      if (reason instanceof ApiError && reason.code === 'STALE_VERSION') { setStale(true); setError(t('argocd.registry.stale')); }
      else if (reason instanceof ApiError && reason.code === 'INVALID_REQUEST') setError(t('argocd.registry.invalid'));
      else setError(reason instanceof ApiError ? reason.message : t('argocd.registry.unavailable'));
      setDraft((current) => current ? { ...current, robotPassword: '' } : current);
    } finally {
      if (alive.current) setSaving(false);
    }
  }

  async function download() {
    setDownloading(true); setError('');
    try {
      const list = await getMirrorList();
      const lines = list.artifacts.map((item) => [item.kind, item.upstream, item.digest, item.internal, item.internalTag].join('\t'));
      const blob = new Blob([`# catalog ${list.catalogVersion}\n# kind\tupstream\tdigest\tinternal\tinternalTag\n${lines.join('\n')}\n`], { type: 'text/tab-separated-values' });
      const url = URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url; link.download = `mirror-list-${list.catalogVersion}.tsv`; link.click();
      URL.revokeObjectURL(url);
    } catch (reason) {
      if (alive.current) setError(reason instanceof ApiError ? reason.message : t('argocd.registry.unavailable'));
    } finally {
      if (alive.current) setDownloading(false);
    }
  }

  if (state === 'loading') return <p role="status" aria-busy="true">{t('argocd.registry.loading')}</p>;
  if (state === 'error' || !draft || !view) return <div className="form-error" role="alert">{t('argocd.registry.loadFailed')} <Button onClick={() => void load()}>{t('argocd.registry.retry')}</Button></div>;
  return <form className="create-form registry-settings" onSubmit={submit} aria-labelledby="registry-title">
    <h2 id="registry-title">{t('argocd.registry.title')}</h2>
    <fieldset className="form-fieldset editor-grid git-settings-fields" disabled={saving || stale}>
      <div className="field"><label htmlFor="registry-host">{t('argocd.registry.host')}</label><input id="registry-host" required maxLength={253} placeholder="harbor.example.internal" value={draft.host} onChange={(event) => edit('host', event.target.value)} aria-describedby="registry-host-help" /><small id="registry-host-help">{t('argocd.registry.hostHelp')}</small></div>
      <div className="field"><label htmlFor="registry-project">{t('argocd.registry.project')}</label><input id="registry-project" required maxLength={255} placeholder="platform" value={draft.project} onChange={(event) => edit('project', event.target.value)} /></div>
      <div className="field"><label htmlFor="registry-user">{t('argocd.registry.username')}</label><input id="registry-user" maxLength={255} autoComplete="off" value={draft.robotUsername} onChange={(event) => edit('robotUsername', event.target.value)} /></div>
      <div className="field"><label htmlFor="registry-password">{t('argocd.registry.password')}</label><PasswordInput id="registry-password" maxLength={4096} autoComplete="new-password" value={draft.robotPassword} onChange={(event) => edit('robotPassword', event.target.value)} aria-describedby="registry-password-help" /><small id="registry-password-help">{t(view.robotConfigured ? 'argocd.registry.passwordSaved' : 'argocd.registry.passwordHelp')}</small></div>
      <div className="field">{view.caConfigured && !draft.replaceCA
        ? <><span>{t('argocd.registry.ca')}</span><span>{t('argocd.registry.caSaved')} <Button type="button" onClick={() => edit('replaceCA', true)}>{t('argocd.registry.replaceCA')}</Button></span></>
        : <><label htmlFor="registry-ca">{t('argocd.registry.ca')}</label><textarea id="registry-ca" rows={4} maxLength={65536} spellCheck={false} placeholder="-----BEGIN CERTIFICATE-----" value={draft.caBundle} onChange={(event) => edit('caBundle', event.target.value)} /><small>{t('argocd.registry.caHelp')}</small></>}</div>
    </fieldset>
    {error ? <p className="form-error" role="alert">{error}</p> : null}
    {message ? <p className="form-info" role="status">{message}</p> : null}
    <div className="form-actions">
      {stale ? <Button type="button" onClick={() => void load()}>{t('argocd.registry.reload')}</Button> : null}
      <Button type="button" disabled={downloading || !view.configured} onClick={() => void download()}>{t('argocd.registry.mirrorList')}</Button>
      <Button type="submit" tone="primary" disabled={saving || stale}>{t(saving ? 'argocd.registry.saving' : 'argocd.registry.save')}</Button>
    </div>
  </form>;
}
