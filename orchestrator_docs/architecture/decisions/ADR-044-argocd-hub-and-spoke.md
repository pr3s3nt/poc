---
id: ADR-044
artifact: architecture-decision
status: superseded
superseded_by: ADR-045
last_reviewed: 2026-12-15
related: [ADR-027, ADR-030, ADR-033, ADR-034, ADR-036, ADR-042]
---

# Argo CD hub-and-spoke, cluster add-ons and Argo CD as default CD engine

> Superseded 2026-12-15 by [ADR-045](ADR-045-argocd-gitops-delivery.md)
> (issue #118): the platform team installs Argo CD and the ApplicationSet; the
> Console only writes Git and reads status. Hub/spoke, add-ons, the catalog
> and the Harbor mirror are removed. Kept as history.

Approved scope: [issue #74](https://github.com/pr3s3nt/poc/issues/74), user
conversation 2026-12-08. This record adds a second implementation of the
provider-neutral delivery boundary of [ADR-030](ADR-030-delivery-reconciliation.md)
and the platform features needed to operate it. It does not convert, transfer
or remove any Fleet binding, GitRepo or application, and it does not authorize
changes to clusters, registries or Git hosts outside an explicit user action.

## User decisions

| Date | Decision |
|---|---|
| 2026-11-11 | Existing add-ons are adopted only after Preview and confirmation. One Console owns an add-on on a cluster; other Consoles are read-only. Installation uses the Internal account's cluster-admin kubeconfig. |
| 2026-12-08 | Hub-and-spoke topology. The platform installs Argo CD from the Console (no manual install). One issue and one branch. Argo CD becomes the default for new CD configuration; Fleet stays for existing applications. Only the CD engine changes; no new approval workflow. |
| 2026-12-08 | Clusters have no Internet access: every chart and image comes from an internal **Harbor**; Git is **GitHub Enterprise Server**. Argo CD uses a dedicated **cluster-admin ServiceAccount** on each spoke (option 1; scoped RBAC rejected). |
| 2026-12-08 | Acceptance uses the two existing clusters: `poc112-stg` is hub and Staging spoke, `poc112-prd` is Production spoke. Real Harbor; Git acceptance on github.com, GHE-specific API root/CA covered by unit tests. |

## 1. Roles and topology

A Kubernetes Connection (UC-04, kind `KUBERNETES`, `INTERNAL`) may carry a
**CD role**:

- **Hub** — exactly one per Organization. Argo CD runs only here, in the
  platform-owned namespace `argocd`.
- **Spoke** — any number. A spoke is a registered destination of the hub's
  Argo CD. The hub may also be a spoke; it then uses Argo CD's in-cluster
  destination `https://kubernetes.default.svc` and needs no external address.

Roles are explicit Console actions with Preview and confirmation. A role never
changes the Connection credential, its UC-04 verification or Terraform
placement. Orchestrator itself does not need to run on the hub: it reaches the
hub and every spoke through their own Connections, exactly like today.

Changing the hub or disconnecting a spoke is refused while any Argo CD
Application created by this platform still targets it (workload unit or
add-on). When allowed, only objects recorded in the platform receipt are
removed, each with UID and resourceVersion preconditions.

## 2. Platform registry, Git and the air gap

Clusters cannot reach the Internet. A Platform Setting **Internal registry**
holds a Harbor host, project, optional CA bundle and an optional robot
credential (write-only, private credential store). Every catalog artifact has an
upstream identity and an immutable digest; its internal location is derived
deterministically as `<harbor>/<project>/<upstream path>@<digest>`. The same
mapping is used by the mirror tool, so digests prove integrity end to end. A
missing mirrored artifact is reported by name in Preview before any change.

When a robot credential is configured, the platform creates an image pull Secret
only in namespaces it owns (`argocd`, add-on namespaces) and an Argo CD Helm/OCI
repository credential for Harbor. Node container runtime configuration for
Harbor (mirrors, CA trust) remains an operator prerequisite and is out of scope.

Git keeps [ADR-033](ADR-033-platform-managed-delivery.md): one platform-managed
repository per Application, GitHub-compatible API (`https://<host>/api/v3` for
GitHub Enterprise Server, existing behavior) and optional custom CA. Argo CD
reads it with a platform-managed read-only token stored as an Argo CD repository
Secret, never in Application specs or review output.

The product ships an **embedded, versioned catalog** with the release instead of
another Git source: it must be readable before any cluster tooling exists, and
its content is reviewed with the product. A mirror command exports the list of
charts/images and copies them from a connected machine into Harbor.

## 3. Installing Argo CD on the hub

Argo CD cannot deliver itself before it exists, so installation is the only
direct apply. The catalog pins **Argo CD v3.6.4**, upstream non-HA manifest
`manifests/install.yaml` of that tag, with every image referenced by digest and
rewritten to Harbor. Orchestrator applies it with server-side apply under field
manager `orchestrator-argocd`, after a Preview listing every object. It waits
until all Argo CD Deployments/StatefulSets are available and records a receipt
(namespace UID, object identities/UIDs, catalog version, digest). An HA variant
and automatic upgrades are deferred; upgrades are explicit Preview → Apply to a
newer catalog version.

All platform objects carry `orchestrator.io/managed-by=<installation id>` and
`orchestrator.io/organization=<organization key>`. If Argo CD already exists in the cluster it is
**detected**, shown with its version and can be **adopted** after Preview and
confirmation: adoption records identities/UIDs and the ownership label without
changing workloads; a version different from the catalog is reported and only
changes on a separate explicit upgrade. An installation labelled by another
Console is read-only. Argo CD UI exposure and SSO are out of scope.

## 4. Registering spokes

For an external spoke the platform, using the spoke Connection, creates in
`kube-system` the ServiceAccount `orchestrator-argocd-manager`, a
ClusterRoleBinding to `cluster-admin` and a service-account token Secret (the
convention of `argocd cluster add`, with a platform-owned name so a manually
created `argocd-manager` is never touched). After the probe below succeeds it
writes, on the hub, an Argo CD cluster Secret
(`argocd.argoproj.io/secret-type: cluster`) with the spoke's **Argo CD server
address**, CA data and bearer token, so Argo CD never sees an unverified
cluster. The token is never returned to the browser. A spoke whose Connection is
the hub's own uses the built-in in-cluster destination and creates no objects.

The Argo CD server address is declared per spoke because the hub's network view
differs from Orchestrator's (the UC-04 endpoint may be a forwarded address). It
must be a stable DNS name or static IP. Registration fails with a specific reason
when:

- the address is absent from the API server certificate SANs;
- the hub cannot reach it — checked by a short-lived probe Job on the hub, using
  a catalog-pinned probe image from Harbor (curl, run as a numeric non-root
  user), that verifies TLS against the spoke CA and reads the `kube-system`
  namespace with the issued token; or
- it resolves to a different cluster than the spoke Connection (cluster
  identity compared by `kube-system` namespace UID).

Accepted risk (user decision 2026-12-08): the hub stores cluster-admin tokens
for every spoke; compromise of the hub namespace `argocd` compromises spokes.

## 5. Cluster add-ons through Argo CD

Catalog add-ons in this scope: Vault Secrets Operator, Gateway API CRDs with the
Traefik controller, CloudNativePG and metrics-server. Each entry declares
version, Harbor-mapped chart or OCI manifest artifact, images, values, scope
(spoke), detection rules (CRDs, namespaces, workloads) and an in-use probe.

Each managed add-on on a cluster is one Argo CD Application in the AppProject
`orchestrator-addons` (cluster-scoped permissions, destinations limited to
registered spokes), sourced from Harbor OCI (Helm chart or OCI manifest artifact)
at the pinned version. Status per cluster and add-on is one of: not installed,
platform-managed, installed externally, version drift, failed, or managed by
another Console. Install, upgrade, adopt and remove are Preview → Apply;
removal is refused while the in-use probe finds dependent objects (for example a
CloudNativePG `Cluster`). An existing-cluster Resource Definition may declare `requiredAddons`;
Preview reports BLOCKED with the missing add-on names when the target spoke
lacks a READY add-on.

Catalog `2026.12.0` pins Gateway API v1.7.0 (standard channel CRDs, an OCI
manifest artifact), Traefik chart 43.1.0 / v3.8.0 (requires Gateway API),
Vault Secrets Operator chart 1.6.2, CloudNativePG chart 0.29.2 / operator
1.30.2 and metrics-server chart 3.14.0 / v0.9.0. Charts and manifest files are
packaged deterministically from SHA-256-checked release files by
`mirror-catalog` (runbook removed by ADR-045), so the catalog
pins their OCI digests too.

Values the catalog fixes:

- Every image comes from Harbor by digest with the `orchestrator-harbor-pull`
  Secret, which the platform creates in the release namespace before Argo CD
  syncs (`CreateNamespace=false`); the namespace is created only when absent
  and removed with the add-on only if the platform created it.
- Traefik enables the Kubernetes Gateway provider and exposes a `NodePort`
  Service; a LoadBalancer is a later, per-cluster choice.
- CloudNativePG's default PostgreSQL and PgBouncer operand images are mirrored
  too and set in the operator configuration, so new `Cluster` objects pull
  from Harbor.
- The Vault Secrets Operator CRD-upgrade hook is disabled: Argo CD applies the
  chart CRDs with server-side apply.
- Accepted risk (2026-12-08): metrics-server runs with `--kubelet-insecure-tls`
  because kind and many on-premises kubelets serve self-signed certificates;
  a cluster with kubelet serving certificates can drop it in a later catalog.

Adoption of an add-on installed outside the platform only labels the detected
objects and records ownership; workloads change only on an explicit upgrade,
which hands the add-on to an Argo CD Application in the catalog namespace.
Remove of an adopted add-on only removes the labels.

## 6. Argo CD delivery provider

A new provider kind `argocd` implements the ADR-030 `DeliveryProvider` contract
with the same capabilities as Fleet: exact revision, drift detection, self-heal,
phased delivery, retain on withdraw and guarded prune. Ownership transfer between
Fleet and Argo CD is not supported.

Mapping from the Fleet design:

| Concept | Fleet (ADR-036/042) | Argo CD |
|---|---|---|
| Controller location | Fleet manager workspace | Hub `argocd` namespace |
| Target | Fleet `Cluster` registration | Spoke cluster Secret resolved from the existing-cluster Definition's Connection ([#114](https://github.com/pr3s3nt/poc/issues/114)) |
| Unit of delivery | GitRepo per Application/Environment, admitted paths | Application per Environment delivery unit, same repository path |
| Revision pin | `GitRepo.spec.revision = <sha>` | `Application.spec.source.targetRevision = <sha>` |
| Isolation | Workspace/path scope | AppProject per Application/Environment: only that repository and that destination cluster/namespace |
| Pruning | Orchestrator guarded prune/sweep | `syncPolicy.automated.prune=false`; Orchestrator keeps guarded prune/sweep with UID preconditions |
| Self-heal | Fleet correctDrift per selection | `syncPolicy.automated.selfHeal` per Environment selection |
| Namespace | Terraform-owned | Terraform-owned; `CreateNamespace=false` |
| Readiness | Bundle/BundleDeployment + live objects | `status.sync.revision == sha`, sync/health/operationState + live objects on the spoke |

Repository layout, YAML rendering, publication lease, tree-digest receipts,
secret handling and Terraform ownership are unchanged; `fleet.yaml` is not
generated for Argo CD units. Observation, recovery and withdrawal follow
ADR-036 with Application/AppProject identities in place of GitRepo identities:
a newer repository commit never authorizes different unit content, unknown
outcomes stay held, and withdrawal waits for the Application and its resources
to disappear before UID-guarded cleanup. Objects are tracked by Argo CD
annotation tracking; the release identity used by ADR-042 sweep is the
Application name.

Implementation decisions (2026-12-08):

- The repository Secret (`orch-repo-<hash>`, platform reader credential), the
  AppProject `orch-env-<hash>` and the Application `orch-<hash>` are applied
  on the hub with server-side apply. The Application carries no resources
  finalizer, so deleting it never deletes workload objects.
- Readiness uses the live objects on the spoke: each inventory object must
  carry the revision annotation and its own status must show a finished
  rollout (a Deployment with old Pods is still progressing). Argo CD 3 may not
  persist per-resource health, so a missing value never counts as healthy.
  Objects Argo CD lists as `requiresPruning` are ignored: the platform removes
  them after the new revision is ready.
- Withdrawal deletes the Application by UID, then the AppProject once no
  Application uses it and the repository Secret once no Application reads
  that repository, each only with the platform's labels and by UID.
- A private Git CA is not supported yet: it would have to be written into the
  hub's shared `argocd-tls-certs-cm`. Such a binding verifies as
  `GIT_CA_UNSUPPORTED`.
- `requiredAddons` is declared in `driverInputs.values` of an existing-cluster
  Definition. Preview reads the recorded add-on status of the placement's
  account and fails with `ADDONS_REQUIRED` naming the cluster and add-ons.

CD configuration with provider Argo CD needs only the Organization's READY hub
and a Git Connection; target clusters come from Definitions. When a hub is
READY the CD configuration form preselects Argo CD. Existing Fleet bindings,
Environments and applications are not changed.

## 7. Persistence and operations

New Organization-scoped tables (see [schema](../database/schema.md)) record
the hub, spokes, add-ons, platform registry settings and cluster operations.
Cluster operations use the same owner/fence/lease/unknown-outcome semantics as
`environment_operations`: a lease expiry never authorizes a second writer,
unknown outcomes are observed before retry. Schema changes follow
[ADR-027](ADR-027-postgres-upgrades.md).

## Consequences

- Platform Engineers prepare clusters and the CD engine from the Console in an
  air-gapped company network, with Harbor as the single artifact source.
- Production isolation relies on AppProject scope and platform checks; spoke
  credentials are cluster-admin by user decision.
- Two delivery providers are maintained; conformance tests run against both.
- kind acceptance uses the spoke control-plane container IP on the `kind`
  network as the spoke address: Pods on the hub cannot resolve Docker container
  names. The IP is in the API server certificate SANs only while Docker keeps
  it; after a reassignment the spoke must be reconnected.
