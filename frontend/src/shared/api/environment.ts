import type { EnvironmentOperation, EnvironmentTarget } from '../types/application';

/** Identity-only Environment projection returned by the Applications API. */
export type APIEnvironment = {
	 reconciliationEnabled?: boolean;
	 infrastructureDriftEnabled?: boolean;
  key: string;
  version: number;
  secretStoreKey?: string;
  secretStoreName?: string;
  targetGeneration?: number;
  draftVersion?: number;
  activeOperation?: EnvironmentOperation;
  deploymentStatus?: EnvironmentTarget['deploymentStatus'];
  priorRevisionServing?: boolean;
  failedRevisionServing?: boolean;
  endpoints?: { workloadId: string; url: string }[];
};

export function toTarget(item: APIEnvironment): EnvironmentTarget {
  return {
	 reconciliationEnabled: item.reconciliationEnabled,
	 infrastructureDriftEnabled: item.infrastructureDriftEnabled,
    version: item.version,
    secretStoreKey: item.secretStoreKey ?? '',
    secretStoreName: item.secretStoreName,
    targetGeneration: item.targetGeneration ?? 0,
    draftVersion: item.draftVersion ?? 0,
    endpoints: item.endpoints ?? [],
    activeOperation: item.activeOperation,
    deploymentStatus: item.deploymentStatus,
    priorRevisionServing: item.priorRevisionServing,
    failedRevisionServing: item.failedRevisionServing,
  };
}
