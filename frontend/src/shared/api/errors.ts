// Stable public error codes of the backend contract (operation-contracts.md,
// "Public HTTP error contract — T20"). The Console never reads or translates the
// backend `error` sentence: it chooses Vietnamese text from the code.
import { t } from '../i18n';

const messageTable = {
 SCORE_SCHEMA_INVALID:t('workloads.score.schemaError'),
 SCORE_UNSUPPORTED:t('workloads.score.unsupportedError'),
 SCORE_PROFILE_INVALID:t('workloads.score.profileError'),
 PLATFORM_CD_REQUIRED:t('cd.platformRequired'),
 DELIVERY_REPOSITORY_UNAVAILABLE:t('cd.repositoryUnavailable'),
 DELIVERY_REPOSITORY_IDENTITY:t('cd.repositoryIdentity'),
 CD_PROVIDER_REQUIRED: t('delivery.required'),
 CATALOG_REQUIRED:t('catalog.required'),
 CATALOG_CONFLICT:t('catalog.conflict'),
	DRIFT_BASELINE_UNAVAILABLE:t('infrastructureDrift.reason.BASELINE_UNAVAILABLE'),
	DRIFT_REPAIR_BLOCKED:t('infrastructureDrift.blocker.IN_PLACE_STABLE_OUTPUTS_REQUIRED'),
	DRIFT_REPAIR_STALE:t('infrastructureDrift.repairStale'),
	DELIVERY_BASELINE_REQUIRED: t('delivery.baselineRequired'),
	DELIVERY_UNSUPPORTED_CAPABILITY: t('delivery.unsupported'),
  INVALID_REQUEST: t('shared.errors.theSubmittedDataIsInvalid'),
  INVALID_ID: t('shared.errors.theIDDoesNotFollow'),
  INVALID_VARIABLE: t('shared.errors.invalidVariableNameValueOr'),
  INVALID_WORKLOAD: t('shared.errors.invalidScoreOrResourceParameters'),
  PLANNING_REJECTED: t('shared.errors.thisChangeCannotBePlanned'),
  DUPLICATE: t('shared.errors.thisIdentifierAlreadyExistsIn'),
  UNAUTHORIZED: t('shared.errors.yourSessionHasExpiredOr'),
  INVALID_CREDENTIALS: t('shared.errors.incorrectUsernameOrPassword'),
  FORBIDDEN: t('shared.errors.youAreNotAllowedTo'),
  NOT_FOUND: t('shared.errors.thisItemWasNotFound'),
  REQUEST_TOO_LARGE: t('shared.errors.theSubmittedContentIsToo'),
  STALE_VERSION: t('shared.errors.theDataChangedSinceIt'),
  FLEET_DEFINITION_TARGET_UNAVAILABLE: t('cd.definitionTargetUnavailable'),
  FLEET_TARGET_MISMATCH: t('promotion.reason.FLEET_TARGET_MISMATCH'),
  ADDONS_REQUIRED: t('promotion.reason.ADDONS_REQUIRED'),
  ARGOCD_TARGET_UNAVAILABLE: t('promotion.argoTarget.HUB_NOT_READY'),
  PROMOTION_BLOCKED: t('promotion.blocked'),
  STALE_PREVIEW: t('shared.errors.thePreviewIsStalePreview'),
  ENVIRONMENT_BUSY: t('shared.errors.theEnvironmentIsBusyWith'),
  CLUSTER_BUSY: t('shared.errors.clusterBusy'),
  CONNECTION_UNAVAILABLE: t('shared.errors.theConnectionIsInvalidOr'),
  COMMIT_UNCERTAIN: t('shared.errors.theServerCouldNotConfirm'),
  ACCOUNT_TARGET_MISMATCH: t('shared.errors.theNewCredentialDoesNot'),
  VERIFICATION_FAILED: t('shared.errors.verificationFailedCheckTheInformation'),
  VERIFICATION_CONTEXT_MISSING: t('shared.errors.verificationFailedTheContextIs'),
  VERIFICATION_UNREACHABLE: t('shared.errors.verificationFailedCouldNotReach'),
  VERIFICATION_PERMISSION_DENIED: t('shared.errors.verificationFailedMissingPermissionsRequired'),
  VERIFICATION_CREDENTIAL_REJECTED: t('shared.errors.verificationFailedTheCredentialsWere'),
  VERIFICATION_REGION_UNAVAILABLE: t('shared.errors.verificationFailedAnAllowedRegion'),
  VERIFICATION_CAPABILITY_UNVERIFIABLE: t('shared.errors.verificationFailedProvisioningPermissionsCould'),
  VERIFICATION_PRINCIPAL_UNSUPPORTED: t('shared.errors.verificationFailedThisCredentialType'),
  KUBECONFIG_INVALID: t('shared.errors.theKubeconfigFileIsInvalid'),
  KUBECONFIG_NO_VALID_CONTEXT: t('shared.errors.theKubeconfigHasNoUsable'),
  KUBECONFIG_CONTEXT_REQUIRED: t('shared.errors.chooseAContextInThe'),
  KUBECONFIG_CONTEXT_NOT_FOUND: t('shared.errors.theSelectedContextIsNot'),
  KUBECONFIG_UNSUPPORTED_AUTH: t('shared.errors.theContextUsesAnUnsupported'),
  KUBECONFIG_UNSUPPORTED_CLUSTER: t('shared.errors.theClusterUsesAnUnsupported'),
  KUBECONFIG_INVALID_SERVER: t('shared.errors.theClusterServerAddressMust'),
  KUBECONFIG_INVALID_TLS: t('shared.errors.theTLSDataEmbeddedIn'),
  SECRET_STORE_REQUIRED: t('shared.errors.chooseASecretStoreIn'),
  SECRET_STORE_UNAVAILABLE: t('shared.errors.theSelectedSecretStoreIs'),
  REFERENCE_REWRITE_UNSAFE: t('shared.errors.referencesCannotBeUpdatedAutomatically'),
  SECRET_COPY_FAILED: t('shared.errors.couldNotCopyTheSecrets'),
  SECRET_STORE_LOCKED: t('shared.errors.secretStoreLocked'),
  DATA_MIGRATION_REQUIRED: t('shared.errors.dataMigrationRequired'),
  RECOVERY_CONFIRMATION_REQUIRED: t('shared.errors.confirmThatTheInterruptedOperation'),
  CLEANUP_REFUSED: t('shared.errors.theResourceCannotBeDeleted'),
  RESOURCE_CONFIRMATION_MISMATCH: t('shared.errors.theReEnteredNameDoes'),
  NOT_RECOVERABLE: t('shared.errors.thisOperationCannotBeRecovered'),
  RECOVERY_INCOMPLETE: t('shared.errors.recoveryIsIncompleteTheEnvironment'),
  OPERATION_LOST: t('shared.errors.theOperationWasInterruptedCheck'),
  ROUTE_RECONCILE_FAILED: t('shared.errors.theWorkloadWasAppliedBut'),
  SERVICE_UNAVAILABLE: t('shared.errors.aRequiredServiceIsNot'),
  INTERNAL_ERROR: t('shared.errors.theServerHitAnUnknown'),
  APPLICATION_DELETING: t('shared.errors.applicationDeleting'),
  CATALOG_DELETION_BLOCKED: t('catalogDeletion.blocked'),
  APPLICATION_PURGE_RECOVERY_REQUIRED: t('applications.databasePurge.priorStopped'),
  APPLICATION_PURGE_FAILED: t('applications.databasePurge.failed'),
  APPLICATION_DELETION_BLOCKED: t('shared.errors.applicationDeletionBlocked'),
  APPLICATION_CONFIRMATION_MISMATCH: t('shared.errors.applicationConfirmationMismatch'),
  DIAGNOSTIC_SCOPE_INVALID: t('shared.errors.diagnosticScopeInvalid'),
  BUSY: t('shared.errors.diagnosticBusy'),
  RENDER_SOURCE_INVALID: t('shared.errors.renderSourceInvalid'),
  TEMPLATE_SOURCE_INVALID: t('shared.errors.templateSourceInvalid'),
  RENDER_INPUT_INVALID: t('shared.errors.renderInputInvalid'),
  RENDER_SOURCE_UNAVAILABLE: t('shared.errors.renderSourceUnavailable'),
  TEMPLATE_SOURCE_UNAVAILABLE: t('shared.errors.templateSourceUnavailable'),
  TEMPLATE_SOURCE_DRIFT: t('shared.errors.templateSourceDrift'),
  RENDER_CONTRACT_UNSUPPORTED: t('shared.errors.renderContractUnsupported'),
  RENDER_FAILED: t('shared.errors.renderFailed'),
} as const;
export const errorMessages: Readonly<Record<string, string>> & typeof messageTable = Object.freeze(messageTable);

const fallbackByStatus = (status: number): string => {
  if (status === 401) return messageTable.UNAUTHORIZED;
  if (status === 403) return messageTable.FORBIDDEN;
  if (status === 404) return messageTable.NOT_FOUND;
  if (status === 409) return t('shared.errors.theDataConflictsWithThe');
  if (status === 413) return messageTable.REQUEST_TOO_LARGE;
  if (status >= 500) return messageTable.INTERNAL_ERROR;
  if (status >= 400) return t('shared.errors.theServerDidNotAccept');
  return t('shared.errors.theRequestFailedPleaseTry');
};

export const plannerStages = ['score', 'before-state', 'candidate', 'public-routes', 'service-references', 'catalog', 'graph', 'reference', 'contract', 'schedule'] as const;
export const plannerReasons = ['workload-exists', 'workload-not-current', 'before-mismatch', 'legacy-infrastructure-reference', 'environment-unconfigured', 'renderer-no-match', 'renderer-ambiguous', 'renderer-unavailable', 'storage-immutable'] as const;
export type PlannerStage = (typeof plannerStages)[number];
export type PlannerReason = (typeof plannerReasons)[number];
// Allowlisted refusal reasons of a resource deletion (OC-19); the server sends them under `reason`.
export const cleanupReasons = ['RETAINED_DATA', 'NOT_UNREFERENCED', 'HAS_CONSUMERS', 'PLATFORM_RESOURCE', 'OWNERSHIP_UNVERIFIED', 'ORIGINAL_TARGET_UNAVAILABLE', 'ENVIRONMENT_BUSY', 'INFRASTRUCTURE_UNAVAILABLE', 'METADATA_SYNC_PENDING'] as const;
export type CleanupReason = (typeof cleanupReasons)[number];
export const cleanupReasonLabels: Readonly<Record<CleanupReason, string>> = Object.freeze({
 RETAINED_DATA: t('workloads.templates.retainedData'),
  NOT_UNREFERENCED: t('shared.errors.theResourceIsNotYet'),
  HAS_CONSUMERS: t('shared.errors.workloadsOrOtherResourcesOutside'),
  PLATFORM_RESOURCE: t('shared.errors.thisIsAPlatformResource'),
  OWNERSHIP_UNVERIFIED: t('shared.errors.thereIsNoDurableEvidence'),
  ORIGINAL_TARGET_UNAVAILABLE: t('shared.errors.theOriginalTargetModuleOr'),
  ENVIRONMENT_BUSY: t('shared.errors.theEnvironmentIsBusyWith2'),
  METADATA_SYNC_PENDING: t('shared.errors.synchronizationOfTheResourcesState'),
  INFRASTRUCTURE_UNAVAILABLE: t('shared.errors.theStateServiceModulesCredentials'),
});
const promotionReasons = ['INVALID_SOURCE', 'NO_CURRENT_RELEASE', 'IMAGE_DIGEST_REQUIRED', 'WORKLOAD_CONFIGURATION', 'PRODUCTION_CONFIGURATION', 'PRODUCTION_PENDING_CHANGES', 'PRODUCTION_TARGET_REQUIRED'] as const;

const workloadDetails = ['CLASS', 'RESOURCE_PARAMS', 'INPUTS', 'SERVICE_ACCOUNT', 'VOLUMES', 'CLAIMS', 'VARIABLE', 'REFERENCES', 'DEFAULTS'] as const;

export interface ErrorParams { plannerAccount?: string; fleetCluster?: string; cluster?: string; addons?: string; argoReason?: 'HUB_NOT_READY' | 'SPOKE_NOT_READY'; workload?: string; detail?: typeof workloadDetails[number]; promotionReason?: typeof promotionReasons[number]; configKey?: string; stage?: PlannerStage; reason?: PlannerReason; cleanupReason?: CleanupReason; resourceType?: string; file?: string }

// A bundle-relative file name of a TEMPLATE_SOURCE_INVALID error.
const bundleFile = /^[A-Za-z0-9_.-]+(\/[A-Za-z0-9_.-]+){0,7}$/;

// A registered resource Type key: lowercase letters, digits and hyphens, at most 63 characters.
const technicalID = /^[a-z0-9][a-z0-9-]{0,62}$/;

export const stageLabels: Readonly<Record<PlannerStage, string>> = Object.freeze({
  score: t('shared.errors.theScoreDoesNotMatch'),
  'before-state': t('shared.errors.theBeforeScoreDoesNot'),
  candidate: t('shared.errors.couldNotBuildACandidate'),
  'public-routes': t('shared.errors.invalidPublicRouteDuplicatePath'),
  'service-references': t('shared.errors.aWorkloadReferencesAService'),
  catalog: t('shared.errors.aRegisteredResourceDefinitionIs'),
  graph: t('shared.errors.couldNotBuildOrMatch'),
  reference: t('shared.errors.couldNotResolveAResource'),
  contract: t('shared.errors.aMatchedResourceDefinitionHas'),
  schedule: t('shared.errors.theResourceGraphHasA'),
});

export const reasonLabels: Readonly<Record<PlannerReason, string>> = Object.freeze({
  'workload-exists': t('shared.errors.theWorkloadIsAlreadyIn'),
  'workload-not-current': t('shared.errors.theWorkloadIsNotIn'),
  'before-mismatch': t('shared.errors.theBeforeScoreDoesNot2'),
  'legacy-infrastructure-reference': t('shared.errors.aResourceDefinitionStillReferences'),
  'environment-unconfigured': t('shared.errors.theEnvironmentHasNoDeployment'),
  'renderer-no-match': t('shared.errors.noRenderingTemplateTemplate'),
  'renderer-ambiguous': t('shared.errors.severalRenderingTemplatesMatchThis'),
  'storage-immutable': t('shared.errors.storageImmutable'),
  'renderer-unavailable': t('shared.errors.theRenderingTemplateNeedsA'),
});

const has = (table: object, key: unknown): key is string => typeof key === 'string' && Object.prototype.hasOwnProperty.call(table, key);

// Field names the Console recognises; everything else is dropped.
const knownFields: ReadonlySet<string> = new Set([
  'name', 'subdomain', 'connectionKey', 'expectedVersion', 'expectedConfigVersion', 'secretStoreKey', 'destinationKey',
  'acknowledgeDowntime', 'priorExecutionStopped', 'resources', 'status', 'workloadBefore', 'workloadAfter', 'version', 'token', 'kubeconfig',
  'type.key', 'type.schema', 'definition.schema', 'definition.driver', 'definition.references', 'definition.key',
  'definition.resourceType', 'definition.driverType', 'definition.criteria',
  'definition.connectionKey', 'definition.driverInputs.values', 'definition.driverInputs.values.source', 'definition.driverInputs.values.provider_bindings', 'driverInputs.values.variables', 'context.applicationId', 'context.environmentId', 'context.resourceId', 'context.class', 'service.publicPort', 'metadata.name',
  'accessKeyId', 'secretAccessKey', 'allowedRegions', 'verificationRegions', 'confirmationName', 'selectedResourceIds',
  'username', 'role', 'password', 'currentPassword', 'newPassword', 'confirmPassword',
  'from', 'to', 'workload', 'metric', 'valueSeconds', 'source', 'effectiveFrom', 'sampleSize', 'measuredFrom', 'measuredTo',
  'definition.driverInputs.values.variables.template_source', 'definition.driverInputs.values.variables.template_inputs',
  'purpose', 'mode', 'region', 'useCases', 'application', 'environment',
]);

export function knownCode(code: unknown): code is string { return has(errorMessages, code); }
export function knownField(field: unknown): field is string { return typeof field === 'string' && knownFields.has(field); }

export function safeParams(params: unknown): ErrorParams | undefined {
  if (typeof params !== 'object' || params === null || Array.isArray(params)) return undefined;
  const source = params as Record<string, unknown>;
  const out: ErrorParams = {};
  if (typeof source.stage === 'string' && (plannerStages as readonly string[]).includes(source.stage)) out.stage = source.stage as PlannerStage;
  if (typeof source.reason === 'string' && (plannerReasons as readonly string[]).includes(source.reason)) out.reason = source.reason as PlannerReason;
  else if (typeof source.reason === 'string' && (cleanupReasons as readonly string[]).includes(source.reason)) out.cleanupReason = source.reason as CleanupReason;
  if (typeof source.resourceType === 'string' && technicalID.test(source.resourceType)) out.resourceType = source.resourceType;
  if (typeof source.file === 'string' && source.file.length <= 256 && bundleFile.test(source.file)) out.file = source.file;
  out.promotionReason = promotionReasons.find((reason) => reason === source.reason);
  if (source.reason === 'FLEET_TARGET_MISMATCH' && typeof source.plannerAccount === 'string' && technicalID.test(source.plannerAccount) && typeof source.fleetCluster === 'string' && technicalID.test(source.fleetCluster)) {
    out.plannerAccount = source.plannerAccount;
    out.fleetCluster = source.fleetCluster;
  }
  if (source.reason === 'HUB_NOT_READY' || source.reason === 'SPOKE_NOT_READY') {
    out.argoReason = source.reason;
    if (typeof source.cluster === 'string' && technicalID.test(source.cluster)) out.cluster = source.cluster;
  }
  if (source.reason === 'ADDONS_REQUIRED' && typeof source.cluster === 'string' && technicalID.test(source.cluster) && typeof source.addons === 'string' && /^[a-z0-9-]{1,63}(,[a-z0-9-]{1,63}){0,15}$/.test(source.addons)) {
    out.cluster = source.cluster;
    out.addons = source.addons;
  }
  if (out.promotionReason === 'WORKLOAD_CONFIGURATION' && typeof source.workload === 'string' && technicalID.test(source.workload)) {
    out.detail = workloadDetails.find(detail => detail === source.detail);
    if (out.detail) out.workload = source.workload;
  }
  if (typeof source.configKey === 'string' && /^[A-Za-z_][A-Za-z0-9_]{0,127}$/.test(source.configKey)) out.configKey = source.configKey;
  return out.plannerAccount || out.addons || out.argoReason || out.promotionReason || out.configKey || out.stage || out.reason || out.cleanupReason || out.resourceType || out.file ? out : undefined;
}

/** Vietnamese text for a code/status; never uses backend sentences. */
export function messageFor(status: number, code?: string, params?: ErrorParams, field?: string): string {
  const base = (knownCode(code) ? errorMessages[code] : undefined) ?? fallbackByStatus(status);
  if (code === 'FLEET_TARGET_MISMATCH' && params?.plannerAccount && params.fleetCluster) {
    return t('promotion.fleetMismatch', { account: params.plannerAccount, cluster: params.fleetCluster });
  }
  if (code === 'ARGOCD_TARGET_UNAVAILABLE' && params?.argoReason === 'SPOKE_NOT_READY' && params.cluster) {
    return t('promotion.argoTarget.SPOKE_NOT_READY', { cluster: params.cluster });
  }
  if (code === 'ADDONS_REQUIRED' && params?.cluster && params.addons) {
    return t('promotion.addonsRequired', { cluster: params.cluster, addons: params.addons.split(',').join(', ') });
  }
  if (code === 'PROMOTION_BLOCKED' && params?.promotionReason) {
    if (params.promotionReason === 'WORKLOAD_CONFIGURATION' && params.detail && params.workload) {
      return t(`promotion.workload.${params.detail}`, { workload: params.workload });
    }
    return t(`promotion.reason.${params.promotionReason}`, { key: params.configKey });
  }
  if (code === 'INVALID_WORKLOAD' && params?.resourceType) {
    return t('shared.errors.baseParametersOfTheResourceType', { base, resourceType: params.resourceType });
  }
  if (code === 'INVALID_WORKLOAD' && field === 'service.publicPort') {
    return t('shared.errors.baseThePublicPortFieldIs', { base });
  }
  if (code === 'INVALID_WORKLOAD' && field === 'metadata.name') {
    return t('shared.errors.baseWorkloadNameInvalid', { base });
  }
  if (code === 'INVALID_WORKLOAD' && field === 'resources') {
    return t('shared.errors.baseAResourceInThe', { base });
  }
  if (code === 'TEMPLATE_SOURCE_INVALID' && params?.file) {
    return t('shared.errors.templateSourceInvalidFile', { base, file: params.file });
  }
  if (code === 'CLEANUP_REFUSED' && params?.cleanupReason) {
    return t('shared.errors.cannotDeleteValueNothingHas', { value: cleanupReasonLabels[params.cleanupReason] });
  }
  if (code === 'PLANNING_REJECTED' || code === 'INVALID_WORKLOAD') {
    const detail = (params?.reason && reasonLabels[params.reason]) || (params?.stage && stageLabels[params.stage]);
    if (detail) return `${base} ${detail}.`;
  }
  return base;
}

const fieldLabels: Readonly<Record<string, string>> = Object.freeze({
  name: t('shared.errors.name'), connectionKey: t('shared.errors.connection'), expectedVersion: t('shared.errors.version'), expectedConfigVersion: t('shared.errors.configurationVersion'),
  secretStoreKey: t('shared.errors.secretStore'), destinationKey: t('shared.errors.targetConnection'), acknowledgeDowntime: t('shared.errors.stopTimeConfirmation'), priorExecutionStopped: t('shared.errors.confirmTheOperationHasStopped'),
  status: t('shared.errors.status'), resources: t('shared.errors.resourcesInTheScore'), workloadBefore: t('shared.errors.beforeScore'), workloadAfter: 'Workload sau', version: t('shared.errors.version'), token: 'Token', kubeconfig: 'Kubeconfig',
  'type.key': t('shared.errors.resourceTypeID'), 'type.schema': t('shared.errors.inputOutputStructureOfThe'), 'definition.schema': t('shared.errors.resourceDefinition'),
  'definition.driver': t('shared.errors.driverAndParametersOfThe'), 'definition.references': t('shared.errors.referencesInParametersRelatedResource'),
  'definition.key': t('shared.errors.definitionID'), 'definition.resourceType': t('shared.errors.resourceType'),
  'definition.driverType': t('shared.errors.driverType'), 'definition.criteria': t('shared.errors.matchingCriteria'), 'definition.connectionKey': t('shared.errors.connectionOfTheDefinition'),
  'definition.driverInputs.values': t('shared.errors.moduleInputOutputMapping'), 'definition.driverInputs.values.source': t('shared.errors.verifiedModuleSourceSourceRevision'),
  'definition.driverInputs.values.provider_bindings': t('shared.errors.moduleProviderBinding'), 'driverInputs.values.variables': t('shared.errors.definitionParameters'),
  'context.applicationId': t('shared.errors.sampleApplication'), 'context.environmentId': t('shared.errors.sampleEnvironment'), 'context.resourceId': t('shared.errors.sampleResourceID'), 'context.class': t('shared.errors.sampleClass'),
  accessKeyId: 'Access key ID', secretAccessKey: 'Secret access key', allowedRegions: t('shared.errors.allowedRegions'), verificationRegions: t('shared.errors.checkRegions'),
  confirmationName: t('shared.errors.reEnteredName'), selectedResourceIds: t('shared.errors.selectedResources'),
  username: t('shared.errors.username'), role: t('shared.errors.role'), password: t('shared.errors.password'),
  currentPassword: t('shared.errors.currentPassword'), newPassword: t('shared.errors.newPassword'), confirmPassword: t('shared.errors.confirmPassword'),
  from: t('shared.errors.fromDate'), to: t('shared.errors.toDate'), workload: 'Workload', metric: t('shared.errors.metric'), valueSeconds: t('shared.errors.leadTime'), source: t('shared.errors.measurementSource'),
  'definition.driverInputs.values.variables.template_source': t('shared.errors.templateSourceField'), 'definition.driverInputs.values.variables.template_inputs': t('shared.errors.renderInputsField'),
  effectiveFrom: t('shared.errors.effectiveDate'), sampleSize: t('shared.errors.sampleSize'), measuredFrom: t('shared.errors.measurementPeriod'), measuredTo: t('shared.errors.measurementPeriod'),
});

/** " Trường liên quan: <nhãn>." for a trusted field, otherwise nothing. */
export function fieldNote(field?: string): string {
  return field && Object.prototype.hasOwnProperty.call(fieldLabels, field) ? t('shared.errors.relatedFieldValue', { value: fieldLabels[field] }) : '';
}

// Codes whose page-level text stays status-specific (session, permission, size, duplicate, server).
const statusOwned: ReadonlySet<string> = new Set(['UNAUTHORIZED', 'FORBIDDEN', 'REQUEST_TOO_LARGE', 'DUPLICATE', 'INTERNAL_ERROR', 'SERVICE_UNAVAILABLE', 'NOT_FOUND']);

/** Code-specific guidance for a known code, or undefined so the page falls back to its status text. */
export function specificGuidance(code: string | undefined, message: string, field?: string): string | undefined {
  return code && !statusOwned.has(code) ? `${message}${fieldNote(field)}` : undefined;
}
