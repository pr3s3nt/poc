import { api } from '../../shared/api/client';
import { toTarget, type APIEnvironment } from '../../shared/api/environment';
import type { EnvironmentKey, EnvironmentTarget, EnvironmentOperation } from '../../shared/types/application';

export type RecoveryResult = { operationId: string; kind: string; outcome: string; compensation?: string[]; compensationFailed?: string[] };
const env = (app: string, key: EnvironmentKey) => `/applications/${encodeURIComponent(app)}/environments/${key}`;
const post = (path: string, body: unknown) => api<never>(path, { method: 'POST', body: JSON.stringify(body) });
export const fetchEnvironment = async (app: string, key: EnvironmentKey): Promise<EnvironmentTarget | undefined> => {
  const response = await api<{ application: { environments?: APIEnvironment[] } }>(`/applications/${encodeURIComponent(app)}`);
  const item = response.application.environments?.find((e) => e.key === key);
  return item ? toTarget(item) : undefined;
};
// The operations query classifies stale heartbeats without releasing the claim.
// Refresh it before the banner projection so a restarted worker can be recovered
// directly from Settings, without first visiting deployment history.
export const fetchOperationEnvironment = async (app: string, key: EnvironmentKey): Promise<EnvironmentTarget | undefined> => {
  await api(`${env(app, key)}/operations`);
  return fetchEnvironment(app, key);
};
export const recoverOperation = (app: string, key: EnvironmentKey, operationId: string) => post(`${env(app, key)}/operations/${encodeURIComponent(operationId)}/recover`, { priorExecutionStopped: true }) as unknown as Promise<{ recovery: RecoveryResult }>;

export const listOperations = (app: string, key: EnvironmentKey) => api<{ operations: EnvironmentOperation[] }>(`${env(app,key)}/operations`);
