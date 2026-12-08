import { api } from '../../../shared/api/client';
import { t } from '../../../shared/i18n';

// UC-19 Argo CD hub/spoke and internal registry. Public DTOs only: the server
// never returns registry passwords, spoke tokens or kubeconfigs.
export type HubView = { accountKey: string; status: string; ownership: string; version: string; catalogVersion: string; upgradeAvailable: boolean; reasonCode?: string };
export type SpokeView = { accountKey: string; status: string; address?: string; inCluster: boolean; checkedAt?: string; reasonCode?: string };
export type ArgoSummary = { catalogVersion: string; argocdVersion: string; hub: HubView | null; spokes: SpokeView[] };
export type Check = { key: string; status: 'PASS' | 'FAIL' | 'UNKNOWN'; reasonCode?: string };
export type Blocker = { code: string; subject?: string };
export type PlannedObject = { cluster: string; action: string; kind: string; namespace?: string; name: string };
export type Detected = { owner: string; version?: string };
export type Preview = {
  status: 'READY' | 'BLOCKED'; action: string; token?: string; expiresAt?: string; detected?: Detected;
  checks: Check[]; objects: PlannedObject[]; missingArtifacts: string[]; blockers: Blocker[];
};
export type OperationStep = { key: string; status: string; startedAt?: string; finishedAt?: string; reasonCode?: string };
export type ClusterOperation = { id: string; kind: string; accountKey: string; status: string; steps: OperationStep[]; reasonCode?: string; createdAt: string; finishedAt?: string };
export type RegistryView = { host: string; project: string; caConfigured: boolean; robotUsername: string; robotConfigured: boolean; version: number; configured: boolean };
export type RegistryInput = { host: string; project: string; caBundle?: string; robotUsername: string; robotPassword?: string; version: number };
export type MirrorEntry = { kind: string; upstream: string; digest: string; internal: string; internalTag: string; source?: string; sourceSha256?: string };

export type HubAction = 'INSTALL' | 'ADOPT' | 'UPGRADE' | 'REMOVE';
export type AddonView = { key: string; name: string; version: string; installedVersion?: string; catalogVersion: string; status: string; owner: string; requires: string[]; reasonCode?: string };
export type AddonsView = { catalogVersion: string; spoke: boolean; addons: AddonView[] };
export type SpokeAction = 'CONNECT' | 'DISCONNECT';

const account = (key: string) => `/driver-accounts/${encodeURIComponent(key)}`;

export const getArgoSummary = () => api<ArgoSummary>('/argocd');
export const previewHub = (key: string, action: HubAction) => api<Preview>(`${account(key)}/argocd-hub/preview`, { method: 'POST', body: JSON.stringify({ action }) });
export const applyHub = (key: string, token: string) => api<{ operationId: string }>(`${account(key)}/argocd-hub/apply`, { method: 'POST', body: JSON.stringify({ token }) });
export const previewSpoke = (key: string, action: SpokeAction, address = '') => api<Preview>(`${account(key)}/argocd-spoke/preview`, { method: 'POST', body: JSON.stringify({ action, address }) });
export const applySpoke = (key: string, token: string) => api<{ operationId: string }>(`${account(key)}/argocd-spoke/apply`, { method: 'POST', body: JSON.stringify({ token }) });
export const getAddons = (key: string) => api<AddonsView>(`${account(key)}/addons`);
export const previewAddon = (key: string, addon: string, action: HubAction) => api<Preview>(`${account(key)}/addons/${encodeURIComponent(addon)}/preview`, { method: 'POST', body: JSON.stringify({ action }) });
export const applyAddon = (key: string, addon: string, token: string) => api<{ operationId: string }>(`${account(key)}/addons/${encodeURIComponent(addon)}/apply`, { method: 'POST', body: JSON.stringify({ token }) });
export const getOperation = (id: string) => api<ClusterOperation>(`/cluster-operations/${encodeURIComponent(id)}`);
export const getRegistry = () => api<RegistryView>('/platform/registry');
export const saveRegistry = (body: RegistryInput) => api<RegistryView>('/platform/registry', { method: 'PUT', body: JSON.stringify(body) });
export const getMirrorList = () => api<{ catalogVersion: string; artifacts: MirrorEntry[] }>('/platform/registry/mirror-list');

const known = (prefix: string, value: string | undefined, fallback: string) => {
  if (!value) return '';
  const key = `${prefix}.${value}`;
  const text = t(key);
  return text === key ? t(fallback, { value }) : text;
};
export const statusText = (status: string) => known('argocd.status', status, 'argocd.status.other');
export const reasonText = (code?: string) => known('argocd.reason', code, 'argocd.reason.other');
export const stepText = (key: string) => known('argocd.step', key, 'argocd.step.other');
export const checkText = (key: string) => known('argocd.check', key, 'argocd.check.other');
export const isBusyStatus = (status?: string) => ['INSTALLING', 'REMOVING', 'CONNECTING', 'DISCONNECTING'].includes(status ?? '');
export const isFinished = (status: string) => status !== 'RUNNING';

/** CD role label for the account list: hub, spoke, both or empty. */
export function roleLabel(summary: ArgoSummary | null, key: string): string {
  if (!summary) return '';
  const roles: string[] = [];
  if (summary.hub?.accountKey === key) roles.push(t('argocd.role.hub'));
  if (summary.spokes.some((spoke) => spoke.accountKey === key)) roles.push(t('argocd.role.spoke'));
  return roles.join(' · ');
}
