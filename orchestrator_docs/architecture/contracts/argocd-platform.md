---
id: CONTRACT-ARGOCD-PLATFORM
artifact: architecture-contract
status: current
last_reviewed: 2026-12-08
related: [ADR-044, UC-19-SPEC, DELIVERY-RECONCILIATION-CONTRACT]
---

# Argo CD platform contract

Implements [UC-19](../../usecase/UC-19/specification.md) and the Argo CD
provider of [ADR-044](../decisions/ADR-044-argocd-hub-and-spoke.md).

## Common rules

All routes require Platform Engineer or Admin and derive the Organization from
the session; unknown or foreign identities return 404, Developer requests 403.
Requests accept no kubeconfig, token, URL other than the declared spoke address,
namespace, manifest or chart. Responses never contain credentials, token
values, private artifact references or raw provider configuration.

Every change is Preview → Apply. Preview is read-only and returns either
`status=READY` with an opaque single-use `token` (15-minute expiry) or
`status=BLOCKED` with `blockers[]` (`code`, safe `subject`). Apply accepts only
`{token}` and returns `202 {operationId}`; a stale token returns 409 with no side
effects. Concurrent operations on the same cluster return 409 `CLUSTER_BUSY`.

## Routes

| Operation | Route | Request | Response |
|---|---|---|---|
| Summary | `GET /api/v1/argocd` | — | `{hub: {accountKey, status, version, catalogVersion, owner}\|null, spokes: [{accountKey, status, address, inCluster, checkedAt, reasonCode}]}` |
| Hub preview | `POST /api/v1/driver-accounts/{key}/argocd-hub/preview` | `{action: INSTALL\|ADOPT\|UPGRADE\|REMOVE}` | `{status, token?, detected: {version, owner}, objects[], missingArtifacts[], blockers[]}` |
| Hub apply | `POST /api/v1/driver-accounts/{key}/argocd-hub/apply` | `{token}` | `202 {operationId}` |
| Spoke preview | `POST /api/v1/driver-accounts/{key}/argocd-spoke/preview` | `{action: CONNECT\|DISCONNECT, address?}` | `{status, token?, checks[], objects[], blockers[]}` |
| Spoke apply | `POST /api/v1/driver-accounts/{key}/argocd-spoke/apply` | `{token}` | `202 {operationId}` |
| Add-ons | `GET /api/v1/driver-accounts/{key}/addons` | — | `{catalogVersion, addons: [{key, name, catalogVersion, installedVersion, status, owner, reasonCode}]}` |
| Add-on preview | `POST /api/v1/driver-accounts/{key}/addons/{addon}/preview` | `{action: INSTALL\|UPGRADE\|ADOPT\|REMOVE}` | `{status, token?, changes[], blockers[]}` |
| Add-on apply | `POST /api/v1/driver-accounts/{key}/addons/{addon}/apply` | `{token}` | `202 {operationId}` |
| Operation | `GET /api/v1/cluster-operations/{id}` | — | `{id, kind, status, steps[{key, status, startedAt, finishedAt, reasonCode}], reasonCode}`; step status `PENDING`, `RUNNING`, `SUCCEEDED`, `FAILED` or `SKIPPED` |
| Registry settings | `GET` / `PUT /api/v1/platform/registry` | `{host, project, caBundle?, robotUsername?, robotPassword?, version}` | `{host, project, caConfigured, robotConfigured, version}` |
| Mirror list | `GET /api/v1/platform/registry/mirror-list` | — | `{catalogVersion, artifacts: [{kind: IMAGE\|CHART\|OCI, upstream, digest, internal}]}` |

`address` is `host:port` or `https://host:port`; IP literals are accepted only
if present in the API server certificate SANs. `inCluster=true` when the spoke
is the hub.

## Statuses and reason codes

Statuses are defined in [UC-19 states](../../usecase/UC-19/ui/states.md).
Operation status: `RUNNING`, `SUCCEEDED`, `FAILED`, `OUTCOME_UNKNOWN`.

| Reason code | Meaning |
|---|---|
| `ARTIFACT_MISSING` | Catalog artifact absent from Harbor |
| `REGISTRY_NOT_CONFIGURED` | Registry settings missing |
| `FOREIGN_OWNER` | Argo CD or add-on owned by another Console |
| `HUB_EXISTS` | Organization already has a hub |
| `HUB_NOT_READY` | Spoke/add-on/provider action without a READY hub |
| `ADDRESS_NOT_IN_CERTIFICATE` | Spoke address missing from API certificate SANs |
| `ADDRESS_UNREACHABLE` | Hub probe could not reach the spoke |
| `CLUSTER_IDENTITY_MISMATCH` | Address leads to a different cluster |
| `TARGETS_REMAIN` | Platform Applications still target the cluster |
| `ADDON_IN_USE` | Dependent objects found by the in-use probe |
| `CLUSTER_BUSY` | Another cluster operation is active |
| `ROLLOUT_NOT_READY` | Argo CD or add-on not available before the deadline |

## Argo CD objects

All carry `orchestrator.io/managed-by=<installation id>` and
`orchestrator.io/organization=<organization key>`.

| Object | Location | Name |
|---|---|---|
| Argo CD installation | hub `argocd` | catalog manifest objects |
| Image pull Secret | hub `argocd`, add-on namespaces | `orchestrator-harbor-pull` |
| Harbor OCI repository Secret | hub `argocd` | `orchestrator-harbor` |
| Git repository Secret | hub `argocd` | `orch-repo-<application hash>` |
| Spoke manager | spoke `kube-system` | `orchestrator-argocd-manager` SA and ClusterRoleBinding, token Secret `orchestrator-argocd-manager-token` |
| Spoke probe | hub `argocd` | Job and credential Secret `orch-probe-<operation hash>`, deleted after the check |
| Cluster Secret | hub `argocd` | `orch-cluster-<account key hash>` |
| Add-on AppProject | hub `argocd` | `orchestrator-addons` |
| Add-on Application | hub `argocd` | `orch-addon-<addon>-<account key hash>` |
| Workload AppProject | hub `argocd` | `orch-<application hash>-<environment>` |
| Workload Application | hub `argocd` | `orch-<delivery unit hash>` |

## Delivery provider `argocd`

Provider kind `argocd` implements [delivery reconciliation](delivery-reconciliation.md)
with capabilities `exactRevision`, `driftDetection`, `selfHeal`, `phasedDelivery`,
`retainOnWithdraw`, `guardedPrune`; `ownershipTransfer=false`. Binding
configuration holds only the Git Connection; the hub comes from the
Organization and the destination from the existing-cluster Definition's
Connection, which must be a READY spoke (otherwise Preview `BLOCKED`,
`HUB_NOT_READY` or `SPOKE_NOT_READY`).
