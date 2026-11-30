import { useCallback, useEffect, useRef, useState } from 'react';
import { SetupPage } from '../features/setup/SetupPage';
import { AppShell } from './AppShell';
import { parseRoute, navigate, type Route } from './routes';
import { SignInEntry } from '../features/auth/SignInEntry';
import { ChangePasswordPage } from '../features/auth/ChangePasswordPage';
import { UsersPage } from '../features/users/UsersPage';
import { ApplicationsPage, type ApplicationsLoadState } from '../features/applications/ApplicationsPage';
import { CreateApplicationPage } from '../features/applications/CreateApplicationPage';
import { DocumentationPage } from '../features/documentation/DocumentationPage';
import { HistoryPage } from '../features/observability/HistoryPage';
import { ApplicationHomePage } from '../features/applications/ApplicationHomePage';
import { CDProvidersPage } from '../features/delivery/CDProvidersPage';
import { SettingsPage } from '../features/configuration/SettingsPage';
import { WorkloadEditorPage } from '../features/workloads/WorkloadEditorPage';
import { DeploymentHistoryPage } from '../features/deployments/DeploymentHistoryPage';
import { DeploymentDetailsPage } from '../features/deployments/DeploymentDetailsPage';
import { ResourceDetailPage } from '../features/resources/ResourceDetailPage';
import { WorkloadPreviewPage } from '../features/preview/WorkloadPreviewPage';
import { ResourceTypesPage } from '../features/platform/ResourceTypesPage';
import { ResourceDefinitionsPage } from '../features/platform/ResourceDefinitionsPage';
import { DriverAccountsPage } from '../features/platform/accounts/DriverAccountsPage';
import { CatalogPage } from '../features/catalog/CatalogPage';
import { PlatformSettingsPage } from '../features/platform/PlatformSettingsPage';
import { SecretStoresPage } from '../features/platform/SecretStoresPage';
import { EffectivenessPage } from '../features/effectiveness/EffectivenessPage';
import { emptyEnvironment, type Application, type EnvironmentKey, type EnvironmentTarget } from '../shared/types/application';
import { api, ApiError, sessionExpiredEvent } from '../shared/api/client';
import { toTarget, type APIEnvironment } from '../shared/api/environment';
import { Button } from '../shared/ui/Button';
import { t } from '../shared/i18n';

type APIApplication = { key: string; name: string; environments?: APIEnvironment[]; status?: string; deletionOperationId?: string };
type ApplicationsResponse = { applications: APIApplication[]; databasePurgeEnabled?: boolean };
type SessionResponse = { user: { Username?: string; Role?: string; AuthProvider?: string; UserManagement?: boolean } };

type SessionState = 'restoring' | 'signed-in' | 'signed-out';

export function App() {
  const [route, setRoute] = useState<Route>(() => parseRoute());
  const [session, setSession] = useState<SessionState>('restoring');
  const [sessionEnded, setSessionEnded] = useState(false);
  const [passwordChanged, setPasswordChanged] = useState(false);
  const [identity, setIdentity] = useState({ username: 'developer', role: 'DEVELOPER', authProvider: 'local', userManagement: true });
  const [applications, setApplications] = useState<readonly Application[]>([]);
  const [databasePurgeEnabled, setDatabasePurgeEnabled] = useState(false);
  const [applicationsState, setApplicationsState] = useState<ApplicationsLoadState>('loading');
  const [createdApplicationId, setCreatedApplicationId] = useState<string>();
  useEffect(() => { const update = () => setRoute(parseRoute()); window.addEventListener('popstate', update); window.addEventListener('orchestrator:navigate', update); return () => { window.removeEventListener('popstate', update); window.removeEventListener('orchestrator:navigate', update); }; }, []);
  function mapApplication(application: APIApplication): Application {
    const target = (key: EnvironmentKey): EnvironmentTarget => {
      const item = application.environments?.find((env) => env.key === key);
      return item ? toTarget(item) : emptyEnvironment;
    };
    return { id: application.key, name: application.name, availableEnvironments: application.environments?.map(env => env.key), environments: { staging: target('staging'), production: target('production') }, workloads: { staging: [], production: [] }, status: application.status, deletionOperationId: application.deletionOperationId };
  }
  // The authoritative Environment target replaces the cached one after a set or a conflict.
  // UC-18: a started deletion freezes the Application; a finished one removes it from the list.
  const deletionStarted = useCallback((applicationId: string, operationId: string) => setApplications((current) => current.map((item) => item.id === applicationId ? { ...item, status: 'DELETING', deletionOperationId: operationId } : item)), []);
  const [deletedName, setDeletedName] = useState<string>();
  const applicationDeleted = useCallback((applicationId: string) => {
    setApplications((current) => { setDeletedName(current.find((item) => item.id === applicationId)?.name); return current.filter((item) => item.id !== applicationId); });
    navigate({ name: 'applications' });
  }, []);
  const replaceTarget = useCallback((applicationId: string, environment: EnvironmentKey, target: EnvironmentTarget) => setApplications((current) => current.map((item) => item.id === applicationId ? { ...item, environments: { ...item.environments, [environment]: target } } : item)), []);
  const loadApplications = useCallback(async () => {
    setApplicationsState('loading');
    try { const response = await api<ApplicationsResponse>('/applications'); setApplications(response.applications.map(mapApplication)); setDatabasePurgeEnabled(response.databasePurgeEnabled === true); setApplicationsState('ready'); }
    catch (err) { if (!(err instanceof ApiError && err.status === 401)) setApplicationsState('error'); }
  }, []);
  const previousRoute = useRef(route.name);
  useEffect(() => {
    const previous = previousRoute.current;
    previousRoute.current = route.name;
    if (session === 'signed-in' && previous === 'application' && route.name === 'applications') void loadApplications();
  }, [route.name, session, loadApplications]);
  const endSession = useCallback((expired: boolean) => { setSession('signed-out'); setSessionEnded(expired); setApplications([]); setApplicationsState('loading'); navigate({ name: 'sign-in' }); }, []);
  useEffect(() => { api<SessionResponse>('/auth/session').then((response) => { setIdentity({ username: response.user.Username ?? 'developer', role: response.user.Role ?? 'DEVELOPER', authProvider: response.user.AuthProvider ?? 'local', userManagement: response.user.UserManagement ?? (response.user.AuthProvider !== 'oidc') }); setSession('signed-in'); return loadApplications(); }).catch(() => setSession('signed-out')); }, [loadApplications]);
  useEffect(() => { const expire = () => endSession(true); window.addEventListener(sessionExpiredEvent, expire); return () => window.removeEventListener(sessionExpiredEvent, expire); }, [endSession]);
  useEffect(() => { if (session === 'signed-in' && route.name === 'sign-in') navigate({ name: 'applications' }); }, [session, route.name]);
  useEffect(() => { if (route.name !== 'application') setCreatedApplicationId(undefined); }, [route.name]);
  async function signOut() { try { await api('/auth/sign-out', { method: 'POST' }); } catch { /* local context is cleared regardless */ } endSession(false); }
  // UC-00 BR-08: the backend already revoked every session; only the local
  // context ends here and the sign-in page shows the password-changed notice.
  function passwordWasChanged() { setPasswordChanged(true); endSession(false); }
  async function signIn(username: string, password: string) { const response = await api<SessionResponse>('/auth/sign-in', { method: 'POST', body: JSON.stringify({ username, password }) }); setIdentity({ username: response.user.Username ?? username, role: response.user.Role ?? 'DEVELOPER', authProvider: response.user.AuthProvider ?? 'local', userManagement: response.user.UserManagement ?? (response.user.AuthProvider !== 'oidc') }); setSessionEnded(false); setPasswordChanged(false); setSession('signed-in'); navigate({ name: 'applications' }); void loadApplications(); }
  async function createApplication(name: string) { const response = await api<{ application: APIApplication }>('/applications', { method: 'POST', body: JSON.stringify({ name }) }); const application = mapApplication(response.application); setApplications((current) => [...current, application]); setCreatedApplicationId(application.id); return application.id; }
  if (session === 'restoring') return <div className="page" role="status" aria-busy="true">{t('app.app.loadingOrchestrator')}</div>;
  if (session !== 'signed-in' || route.name === 'sign-in') return <SignInEntry onSuccess={signIn} notice={passwordChanged ? t('auth.changePassword.passwordChangedSignIn') : sessionEnded ? t('app.app.yourSessionHasEndedSign') : undefined} />;
  const application = 'applicationId' in route ? applications.find((item) => item.id === route.applicationId) : undefined;
  const requestedEnvironment = 'environment' in route ? route.environment ?? 'staging' : 'staging';
  const unsupportedEnvironment = application?.availableEnvironments !== undefined && !application.availableEnvironments.includes(requestedEnvironment);
  const usableApplication = unsupportedEnvironment ? undefined : application;
  const isPlatformEngineer = identity.role === 'PLATFORM_ENGINEER' || identity.role === 'ADMIN';
  return <AppShell manageUsers={identity.userManagement} externalIdentity={identity.authProvider === 'oidc'} onSignOut={signOut} username={identity.username} role={identity.role} activeRoute={route.name}>{route.name === 'setup' ? isPlatformEngineer ? <SetupPage /> : <p className="page">{t('setup.forbidden')}</p> : null}{route.name === 'users' && identity.role === 'ADMIN' ? !identity.userManagement ? <p className="page">{t('auth.sso.managed')}</p> : <UsersPage /> : null}{route.name === 'account' ? identity.authProvider === 'oidc' ? <p className="page">{t('auth.sso.managed')}</p> : <ChangePasswordPage onChanged={passwordWasChanged} /> : null}{route.name === 'applications' ? <ApplicationsPage applications={applications} state={applicationsState} onRetry={() => void loadApplications()} notice={deletedName ? t('applications.deletion.deletedNotice', { name: deletedName }) : undefined} /> : null}{route.name === 'resource-types' && isPlatformEngineer ? <ResourceTypesPage /> : null}{route.name === 'resource-definitions' && isPlatformEngineer ? <ResourceDefinitionsPage initialResourceType={route.resourceType} /> : null}{route.name === 'driver-accounts' && isPlatformEngineer ? <DriverAccountsPage initialAccount={route.account} initialTab={route.tab} initialPurpose={route.purpose} initialReport={route.report} /> : null}{route.name === 'catalog' && isPlatformEngineer ? <CatalogPage /> : null}{route.name === 'platform-settings' && isPlatformEngineer ? <PlatformSettingsPage /> : null}{route.name === 'cd-providers' && isPlatformEngineer ? <CDProvidersPage /> : null}{route.name === 'secret-stores' && isPlatformEngineer ? <SecretStoresPage /> : null}{route.name === 'effectiveness' && isPlatformEngineer ? <EffectivenessPage applications={applications} application={route.application} workload={route.workload} days={route.days} /> : null}{route.name === 'documentation' ? <DocumentationPage article={route.article} /> : null}{route.name === 'create-application' ? <CreateApplicationPage onCreate={createApplication} /> : null}{route.name === 'application' && usableApplication ? <ApplicationHomePage canManageInfrastructure={isPlatformEngineer} key={`${usableApplication.id}:${route.environment ?? 'staging'}`} initialEnvironment={route.environment ?? 'staging'} promotionSource={route.promotionSource} application={usableApplication} created={createdApplicationId === usableApplication.id} onTargetChange={replaceTarget} /> : null}{route.name === 'observability' && usableApplication ? <HistoryPage key={`${usableApplication.id}:${route.environment}:${route.tab}`} application={usableApplication} environment={route.environment} tab={route.tab} query={route.query} /> : null}{route.name === 'settings' && usableApplication ? <SettingsPage key={`${usableApplication.id}:${route.environment ?? 'staging'}`} application={usableApplication} initialEnvironment={route.environment ?? 'staging'} canSelectStore={isPlatformEngineer} canPurgeDatabase={databasePurgeEnabled && isPlatformEngineer} onTargetChange={replaceTarget} onDeletionStarted={deletionStarted} onDeleted={applicationDeleted} /> : null}{route.name === 'workload' && usableApplication ? <WorkloadEditorPage application={usableApplication} environment={route.environment} workloadId={route.workloadId} selectedTemplate={route.template} onTargetChange={replaceTarget} /> : null}{route.name === 'workload-preview' && usableApplication ? <WorkloadPreviewPage application={usableApplication} environment={route.environment} /> : null}{route.name === 'deployments' && usableApplication ? <DeploymentHistoryPage application={usableApplication} environment={route.environment} /> : null}{route.name === 'deployment' && usableApplication ? <DeploymentDetailsPage application={usableApplication} environment={route.environment} deploymentId={route.deploymentId} /> : null}{route.name === 'resource' && usableApplication ? <ResourceDetailPage key={`${usableApplication.id}:${route.environment}:${route.resourceId}`} application={usableApplication} environment={route.environment} resourceId={route.resourceId} canDelete={isPlatformEngineer} /> : null}{'applicationId' in route && !application ? applicationsState === 'loading' ? <section className="page" role="status" aria-busy="true">{t('app.app.loadingApplications')}</section> : applicationsState === 'error' ? <section className="page"><div className="form-error" role="alert">{t('app.app.couldNotLoadTheApplication')}<Button onClick={() => void loadApplications()}>{t('app.app.retry')}</Button></div></section> : <section className="page"><h1>{t('app.app.applicationNotFound')}</h1></section> : null}{unsupportedEnvironment && application ? <section className="page"><button className="back-link" onClick={() => navigate({ name: 'applications' })}>{t('app.app.applications')}</button><header className="page-header"><div><p className="eyebrow">{application.name}</p><h1>{t('app.app.environmentNotYetSupportedBy')}</h1></div></header><div className="form-info" role="status"><p>{t('app.app.theApplicationHasTheseEnvironments', { value: application.availableEnvironments?.join(', ') || t('app.app.none') })}</p>{(['staging', 'production'] as const).filter(env => application.availableEnvironments?.includes(env)).map(env => <Button key={env} onClick={() => navigate({ name: 'application', applicationId: application.id, environment: env })}>{t('app.app.openEnv', { env })}</Button>)}</div></section> : null}</AppShell>;
}
