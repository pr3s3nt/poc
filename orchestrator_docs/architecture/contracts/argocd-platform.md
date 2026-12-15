---
id: CONTRACT-ARGOCD-PLATFORM
artifact: architecture-contract
status: current
last_reviewed: 2026-12-15
related: [ADR-045, UC-19-SPEC, DELIVERY-RECONCILIATION-CONTRACT]
---

# Argo CD GitOps contract

Implements [UC-19](../../usecase/UC-19/specification.md) and provider `argocd`
of [ADR-045](../decisions/ADR-045-argocd-gitops-delivery.md). Binding storage,
versions, verification and authorization follow the
[delivery contract](delivery-reconciliation.md).

## Binding configuration

| Key | Form field | Rule |
|---|---|---|
| management account | **Tài khoản đọc Argo CD** (`account`) | READY Kubernetes infrastructure account to the cluster running Argo CD; used only for `get`/`list` of `applications.argoproj.io` |
| `gitConnectionKey` | **Kết nối Git** | Git Connection that creates and writes per-application repositories (ADR-033/034) |
| `argocdNamespace` | **Namespace Argo CD** | DNS label, default `argocd` |
| `argocdIndexRepository` | **Repo chỉ mục** | Repository name under the Git Connection's owner, default `orch-argocd-index`; branch `main`; created by the platform team |
| `cluster.<accountKey>` | **Tên cụm trong Argo CD** (`clusterMap`) | Argo CD cluster name for the target account `<accountKey>`; 1–253 characters, no whitespace or control characters |

Derived, not shown: `repositoryAPI`, `repositoryHost`, `repositoryOwner`,
`repositoryPrefix`, `root` (`environments`). Per-environment `repositoryURL`,
`branch`, `applicationID`, `environmentKey`, `applicationRepoName` are bound at
deploy time and refused in a saved binding. A `caBundle` is refused
(`GIT_CA_UNSUPPORTED`).

Capabilities: `exactRevision`, `driftDetection`, `phasedDelivery`,
`retainOnWithdraw`, `guardedPrune`; not `selfHeal`, not `ownershipTransfer`.

## Routes

| Operation | Route | Response |
|---|---|---|
| ApplicationSet sample | `GET /api/v1/delivery-bindings/{id}/argocd-applicationset?version=N` | `{"yaml": "..."}` for a binding of provider `argocd`; 404 otherwise. PE/Admin only. Contains no credential. |

## Environment entry

Path `applications/<application>/application.json` on branch `main` of the
index repository `<repositoryHost>/<repositoryOwner>/<argocdIndexRepository>.git`,
JSON with sorted keys and a trailing newline:

```json
{"application":"<repo>-<env>","cluster":"<Argo CD cluster>","directory":"environments/<env>","namespace":"<namespace>","repoURL":"<deploy repository clone URL>","revision":"<branch>"}
```

## ApplicationSet sample

```yaml
apiVersion: argoproj.io/v1alpha1
kind: ApplicationSet
metadata:
  name: orchestrator
  namespace: <argocdNamespace>
spec:
  goTemplate: true
  goTemplateOptions: ["missingkey=error"]
  syncPolicy:
    preserveResourcesOnDeletion: true
  generators:
    - git:
        repoURL: <index repository clone URL>
        revision: main
        files:
          - path: applications/*/application.json
  template:
    metadata:
      name: "{{ .application }}"
      labels:
        app.kubernetes.io/managed-by: orchestrator
    spec:
      project: orchestrator
      source:
        repoURL: "{{ .repoURL }}"
        targetRevision: "{{ .revision }}"
        path: "{{ .directory }}"
        directory: {recurse: true}
      destination:
        name: "{{ .cluster }}"
        namespace: "{{ .namespace }}"
      syncPolicy:
        automated: {prune: false, selfHeal: true}
        syncOptions: [CreateNamespace=false, ServerSideApply=true]
```

## Reason codes

| Code | Where | Meaning |
|---|---|---|
| `ARGOCD_READ_FAILED` | Verification | Applications in the namespace cannot be listed with the Argo CD account |
| `ARGOCD_INDEX_UNAVAILABLE` | Verification | The index repository does not exist, has no `main` branch or cannot be written with the Git Connection |
| `GIT_CA_UNSUPPORTED` | Verification | Private Git CA not supported |
| `ARGOCD_CLUSTER_UNMAPPED` | Preview | The placement's target account has no Argo CD cluster name |
| `JOB_UNSUPPORTED` | Deploy (`failureCode`) | A rendered manifest has kind `Job` (all providers); refused before delivery writes |
| `ARGOCD_APPLICATION_MISSING` | Delivery | No Application `<repo>-<env>` yet |
| `ARGOCD_SYNC_FAILED` | Delivery | Application condition error or failed sync after the submit |
| `ARGOCD_FORBIDDEN` | Delivery | Sync failed with a permission error (AppProject or cluster RBAC) |

## Removed routes

`/api/v1/argocd`, `/driver-accounts/{key}/argocd-hub/*`,
`/driver-accounts/{key}/argocd-spoke/*`, `/driver-accounts/{key}/addons*`,
`/cluster-operations/{id}` and `/platform/registry*` of ADR-044 are removed.
