import { api } from '../../shared/api/client';
import type { DeliveryBinding } from './api';

export type ConfigField = { key: string; labelKey: string; kind: 'text' | 'url' | 'textarea' | 'account' | 'choice' | 'gitConnection' | 'clusterMap'; required: boolean; default?: string; advanced?: boolean; readOnly?: boolean; visibleWhenKey?: string; visibleWhenValue?: string; choices?: { value: string; labelKey: string }[] };
export type GitConnection = { key: string; name: string; url?: string; status: string };
export const getConnections = async () => (await api<{ connections: { key: string; name: string; kind: string; status: string; config?: Record<string, unknown> }[] }>('/connections')).connections;
export const createGitConnection = (input: { name: string; url: string; username: string; token: string }) => api<{ key: string }>('/connections/git', { method: 'POST', body: JSON.stringify(input) });
export type Provider = { kind: string; fields: ConfigField[] };
export type BindingDetails = { binding: DeliveryBinding & { revision: number }; config: Record<string, string>; managementAccountKey: string; managementAccountVersion: number; credentialConfigured: boolean; usePlatformGit?: boolean; usage: { applicationKey: string; environmentKey: string; desired: boolean; applied: boolean }[]; verifiedAt?: string; reasonCode?: string };
export type BindingInput = { name: string; provider: string; managementAccountKey: string; managementAccountVersion: number; config: Record<string, string>; usePlatformGit?: boolean; writerUsername: string; writerPassword: string; retainWriterCredential?: boolean; previousVersion?: number; expectedRevision?: number };
export type BindingSummary = DeliveryBinding & { revision: number; reasonCode?: string };
export const getProviders = async () => (await api<{ providers: Provider[] }>('/delivery-providers')).providers;
export const getBindings = async () => (await api<{ bindings: BindingSummary[] }>('/delivery-bindings')).bindings;
export const getBinding = (id: string, version: number) => api<BindingDetails>(`/delivery-bindings/${encodeURIComponent(id)}?version=${version}`);
export const createBinding = (input: BindingInput, id?: string) => api<BindingSummary>(id ? `/delivery-bindings/${encodeURIComponent(id)}/versions` : '/delivery-bindings', { method: 'POST', body: JSON.stringify(input) });
export const verifyBinding = (b: BindingSummary) => api<BindingSummary>(`/delivery-bindings/${encodeURIComponent(b.id)}/verify`, { method: 'POST', body: JSON.stringify({ version: b.version, expectedRevision: b.revision }) });
export type ConfigOption = { disabled?: boolean; reasonCode?: string; name: string; value: string; values: Record<string, string> };
export type Discovery = { options: Record<string, ConfigOption[]> };
export const inspectProvider = (provider: string, account: { key: string; version: number }, config: Record<string, string>) => api<Discovery>(`/delivery-providers/${encodeURIComponent(provider)}/inspect`, { method: 'POST', body: JSON.stringify({ managementAccountKey: account.key, managementAccountVersion: account.version, config }) });

export type PlatformDefault = { bindingId: string; bindingVersion: number; revision: number };
export const getPlatformDefault = () => api<PlatformDefault>('/delivery-default');
export const setPlatformDefault = (b: BindingSummary, current: PlatformDefault) => api<PlatformDefault>('/delivery-default', { method: 'PUT', body: JSON.stringify({ bindingId: b.id, bindingVersion: b.version, expectedRevision: current.revision }) });

// UC-19 CFG-03: the Argo CD ApplicationSet sample of a binding version; no credential.
export const getApplicationSetSample = async (id: string, version: number) => (await api<{ yaml: string }>(`/delivery-bindings/${encodeURIComponent(id)}/argocd-applicationset?version=${version}`)).yaml;
