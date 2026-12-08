export type TelemetryRouteQuery = { from?: string; to?: string; workload?: string; q?: string; level?: string; focus?: 'cpu' | 'memory' | 'signals' };

export const documentationGroups = [
  { key: 'deploy', articles: ['create-application', 'promote-production'] },
  { key: 'configure', articles: ['create-workload', 'update-image', 'write-env-file', 'connect-database'] },
  { key: 'examples', articles: ['deploy-passbolt', 'deploy-keycloak'] },
  { key: 'troubleshoot', articles: ['preview-error', 'deploy-pending', 'service-unreachable', 'promotion-blocked'] },
] as const;
export const documentationArticles = documentationGroups.flatMap(group => [...group.articles] as DocumentationArticle[]);
export type DocumentationArticle = typeof documentationGroups[number]['articles'][number];

export type Route =
  | { name: 'sign-in' }
  | { name: 'setup' }
  | { name: 'applications' }
  | { name: 'documentation'; article: DocumentationArticle }
  | { name: 'resource-types' }
  | { name: 'resource-definitions'; resourceType?: string }
  | { name: 'driver-accounts'; account?: string; tab?: 'diagnose' | 'addons'; purpose?: 'use-case'; report?: string }
  | { name: 'secret-stores' }
  | { name: 'platform-settings' }
  | { name: 'catalog' }
  | { name: 'users' }
  | { name: 'account' }
  | { name: 'cd-providers' }
  | { name: 'effectiveness'; application?: string; workload?: string; days?: EffectivenessDays }
  | { name: 'create-application' }
  | { name: 'application'; applicationId: string; environment?: 'staging' | 'production'; promotionSource?: string }
  | { name: 'observability'; applicationId: string; environment: 'staging' | 'production'; tab: 'logs' | 'metrics'; query?: TelemetryRouteQuery }
  | { name: 'settings'; applicationId: string; environment?: 'staging' | 'production' }
  | { name: 'workload'; applicationId: string; environment: 'staging' | 'production'; workloadId?: string; template?: string }
  | { name: 'workload-preview'; applicationId: string; environment: 'staging' | 'production' }
  | { name: 'deployments'; applicationId: string; environment: 'staging' | 'production' }
  | { name: 'deployment'; applicationId: string; environment: 'staging' | 'production'; deploymentId: string }
  | { name: 'resource'; applicationId: string; environment: 'staging' | 'production'; resourceId: string };

// Report periods offered by the UC-17 page.
export const effectivenessDays = [7, 30, 90] as const;
export type EffectivenessDays = typeof effectivenessDays[number];

const base = '/ui';

export function parseRoute(path = window.location.pathname): Route {
  const queryAt = path.indexOf('?');
  const pathname = queryAt === -1 ? path : path.slice(0, queryAt);
  const search = queryAt === -1 ? (path === window.location.pathname ? window.location.search : '') : path.slice(queryAt);
  const relative = pathname.startsWith(base) ? pathname.slice(base.length) || '/' : pathname;
  if (relative === '/' || relative === '/sign-in') return { name: 'sign-in' };
  if (relative === '/setup') return { name: 'setup' };
  if (relative === '/applications') return { name: 'applications' };
  const article = documentationArticles.find((slug) => relative === `/docs/${slug}`);
  if (article) return { name: 'documentation', article };
  if (relative === '/platform/resource-types') return { name: 'resource-types' };
  if (relative === '/platform/resource-definitions') {
    // Raw query value: the page validates it against the loaded catalog (T04).
    const resourceType = new URLSearchParams(search).get('resourceType');
    return { name: 'resource-definitions', ...(resourceType ? { resourceType } : {}) };
  }
  if (relative === '/platform/rendering-templates') return { name: 'resource-definitions', resourceType: 'workload' };
  if (relative === '/platform/connections') return { name: 'driver-accounts' };
  if (relative === '/platform/driver-accounts') {
    const query = new URLSearchParams(search);
    const account = query.get('account');
    const diagnose = !!account && query.get('tab') === 'diagnose';
    const report = diagnose ? query.get('report') : null;
    const addons = !!account && query.get('tab') === 'addons';
    return { name: 'driver-accounts', ...(account ? { account } : {}), ...(diagnose ? { tab: 'diagnose' as const } : {}), ...(addons ? { tab: 'addons' as const } : {}), ...(diagnose && query.get('purpose') === 'use-case' ? { purpose: 'use-case' as const } : {}), ...(report ? { report } : {}) };
  }
  if (relative === '/platform/catalog') return { name: 'catalog' };
  if (relative === '/platform/settings') return { name: 'platform-settings' };
  if (relative === '/platform/cd-providers') return { name: 'cd-providers' };
  if (relative === '/platform/secret-stores') return { name: 'secret-stores' };
  if (relative === '/platform/users') return { name: 'users' };
  if (relative === '/account') return { name: 'account' };
  if (relative === '/platform/effectiveness') {
    const query = new URLSearchParams(search);
    const application = query.get('application') ?? undefined;
    const workload = application ? query.get('workload') ?? undefined : undefined;
    const days = effectivenessDays.find((value) => String(value) === query.get('days'));
    return { name: 'effectiveness', ...(application ? { application } : {}), ...(workload ? { workload } : {}), ...(days ? { days } : {}) };
  }
  if (relative === '/applications/new') return { name: 'create-application' };
  const settings = relative.match(/^\/applications\/([^/]+)\/settings$/);
  if (settings?.[1]) {
    const environment = new URLSearchParams(search).get('environment');
    return { name: 'settings', applicationId: decodeURIComponent(settings[1]), ...(environment === 'staging' || environment === 'production' ? { environment } : {}) };
  }
  const telemetry = relative.match(/^\/applications\/([^/]+)\/environments\/(staging|production)\/observability$/);
  if (telemetry?.[1] && telemetry[2]) {
    const params = new URLSearchParams(search), query: TelemetryRouteQuery = {};
    for (const key of ['from', 'to', 'workload', 'q', 'level'] as const) { const value = params.get(key); if (value) query[key] = value; }
    const focus = params.get('focus');
    if (focus === 'cpu' || focus === 'memory' || focus === 'signals') query.focus = focus;
    return { name: 'observability', applicationId: decodeURIComponent(telemetry[1]), environment: telemetry[2] as 'staging' | 'production', tab: params.get('tab') === 'metrics' ? 'metrics' : 'logs', query };
  }
  const workload = relative.match(/^\/applications\/([^/]+)\/environments\/(staging|production)\/workloads\/(new|[^/]+)$/);
  if (workload?.[1] && workload[2] && workload[3]) return { name: 'workload', applicationId: decodeURIComponent(workload[1]), environment: workload[2] as 'staging' | 'production', workloadId: workload[3] === 'new' ? undefined : decodeURIComponent(workload[3]), ...(workload[3] === 'new' && new URLSearchParams(search).get('template') ? {template: new URLSearchParams(search).get('template')!} : {}) };
  const deployment = relative.match(/^\/applications\/([^/]+)\/environments\/(staging|production)\/deployments\/([^/]+)$/);
  if (deployment?.[1] && deployment[2] && deployment[3]) return { name: 'deployment', applicationId: decodeURIComponent(deployment[1]), environment: deployment[2] as 'staging' | 'production', deploymentId: decodeURIComponent(deployment[3]) };
  const resource = relative.match(/^\/applications\/([^/]+)\/environments\/(staging|production)\/resources\/([^/]+)$/);
  if (resource?.[1] && resource[2] && resource[3]) return { name: 'resource', applicationId: decodeURIComponent(resource[1]), environment: resource[2] as 'staging' | 'production', resourceId: decodeURIComponent(resource[3]) };
  const scorePreview = relative.match(/^\/applications\/([^/]+)\/environments\/(staging|production)\/preview$/);
  if (scorePreview?.[1] && scorePreview[2]) return { name: 'workload-preview', applicationId: decodeURIComponent(scorePreview[1]), environment: scorePreview[2] as 'staging' | 'production' };
  const deployments = relative.match(/^\/applications\/([^/]+)\/environments\/(staging|production)\/deployments$/);
  if (deployments?.[1] && deployments[2]) return { name: 'deployments', applicationId: decodeURIComponent(deployments[1]), environment: deployments[2] as 'staging' | 'production' };
  const match = relative.match(/^\/applications\/([^/]+)$/);
  const applicationId = match?.[1];
  const homeQuery = new URLSearchParams(search);
  const homeEnvironment = homeQuery.get('environment');
  const promotionSource = homeQuery.get('promotionSource');
  return applicationId ? { name: 'application', applicationId: decodeURIComponent(applicationId), ...(homeEnvironment === 'staging' || homeEnvironment === 'production' ? { environment: homeEnvironment } : {}), ...(homeEnvironment === 'production' && promotionSource ? { promotionSource } : {}) } : { name: 'applications' };
}

export function href(route: Route): string {
  switch (route.name) {
    case 'setup': return `${base}/setup`;
    case 'sign-in': return `${base}/sign-in`;
    case 'applications': return `${base}/applications`;
    case 'documentation': return `${base}/docs/${route.article}`;
    case 'resource-types': return `${base}/platform/resource-types`;
    case 'resource-definitions': return `${base}/platform/resource-definitions${route.resourceType ? `?resourceType=${encodeURIComponent(route.resourceType)}` : ''}`;
    case 'driver-accounts': {
      if (!route.account) return `${base}/platform/driver-accounts`;
      const query = new URLSearchParams({ account: route.account });
      if (route.tab) query.set('tab', route.tab);
      if (route.tab && route.purpose) query.set('purpose', route.purpose);
      if (route.tab && route.report) query.set('report', route.report);
      return `${base}/platform/driver-accounts?${query.toString()}`;
    }
    case 'catalog': return `${base}/platform/catalog`;
    case 'platform-settings': return `${base}/platform/settings`;
    case 'cd-providers': return `${base}/platform/cd-providers`;
    case 'secret-stores': return `${base}/platform/secret-stores`;
    case 'users': return `${base}/platform/users`;
    case 'account': return `${base}/account`;
    case 'effectiveness': {
      const query = new URLSearchParams();
      if (route.application) query.set('application', route.application);
      if (route.application && route.workload) query.set('workload', route.workload);
      if (route.days) query.set('days', String(route.days));
      const text = query.toString();
      return `${base}/platform/effectiveness${text ? `?${text}` : ''}`;
    }
    case 'create-application': return `${base}/applications/new`;
    case 'application': return `${base}/applications/${encodeURIComponent(route.applicationId)}${route.environment ? `?environment=${route.environment}` : ''}${route.environment === 'production' && route.promotionSource ? `&promotionSource=${encodeURIComponent(route.promotionSource)}` : ''}`;
    case 'observability': {
      const query = new URLSearchParams({ tab: route.tab });
      for (const [key, value] of Object.entries(route.query ?? {})) if (value) query.set(key, value);
      return `${base}/applications/${encodeURIComponent(route.applicationId)}/environments/${route.environment}/observability?${query}`;
    }
    case 'settings': return `${base}/applications/${encodeURIComponent(route.applicationId)}/settings${route.environment ? `?environment=${route.environment}` : ''}`;
    case 'workload': return `${base}/applications/${encodeURIComponent(route.applicationId)}/environments/${route.environment}/workloads/${route.workloadId ? encodeURIComponent(route.workloadId) : 'new'}${route.template && !route.workloadId ? `?template=${encodeURIComponent(route.template)}` : ''}`;
    case 'workload-preview': return `${base}/applications/${encodeURIComponent(route.applicationId)}/environments/${route.environment}/preview`;
    case 'deployments': return `${base}/applications/${encodeURIComponent(route.applicationId)}/environments/${route.environment}/deployments`;
    case 'resource': return `${base}/applications/${encodeURIComponent(route.applicationId)}/environments/${route.environment}/resources/${encodeURIComponent(route.resourceId)}`;
    case 'deployment': return `${base}/applications/${encodeURIComponent(route.applicationId)}/environments/${route.environment}/deployments/${encodeURIComponent(route.deploymentId)}`;
  }
}

// Updates the URL without adding a history entry, so a reload or a shared link
// keeps the scope the user is looking at (for example the Settings Environment tab).
export function replaceRoute(route: Route): void {
  window.history.replaceState({}, '', href(route));
  window.dispatchEvent(new Event('orchestrator:navigate'));
}

export function navigate(route: Route): void {
  window.history.pushState({}, '', href(route));
  window.dispatchEvent(new Event('orchestrator:navigate'));
}
