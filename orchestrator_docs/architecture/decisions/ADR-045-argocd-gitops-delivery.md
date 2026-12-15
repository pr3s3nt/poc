---
id: ADR-045
artifact: architecture-decision
status: current
last_reviewed: 2026-12-15
related: [ADR-027, ADR-030, ADR-033, ADR-034, ADR-036, ADR-040, ADR-042, ADR-044]
supersedes: [ADR-044]
---

# ADR-045 — Argo CD GitOps delivery and migrations as init containers

Approved scope: [issue #118](https://github.com/pr3s3nt/poc/issues/118), user
conversation 2026-12-14/15. This record replaces
[ADR-044](ADR-044-argocd-hub-and-spoke.md) and changes the Job rules of
[ADR-042](ADR-042-environment-bundle-versioned-secrets.md) §5 and
[ADR-030](ADR-030-delivery-reconciliation.md) decision 8.

## User decisions

| Date | Decision |
|---|---|
| 2026-12-14 | Pure GitOps, like the GitOps mode of Humanitec: the platform team installs Argo CD, registers clusters and creates one ApplicationSet. The Console writes Git and reads status; it never installs or writes anything on the cluster running Argo CD. |
| 2026-12-14 | Remove hub/spoke and cluster add-ons entirely (catalog, Harbor mirror, `requiredAddons`). Add-ons are platform-team work outside the Console. |
| 2026-12-14 | Database migrations run as an **init container** of the workload, not as a delivered Job, for every CD provider including Fleet. Only test applications exist, so no compatibility path for delivered Jobs is kept beyond removing them. |
| 2026-12-14 | Work directly on `main`; acceptance on the Console running on the kind cluster. |
| 2026-12-15 | Keep one deploy repository per application. Argo CD finds Environments through an **index repository** the Console writes, not by listing repositories (the SCM provider generator of Argo CD scans only GitHub organizations) and not through one shared GitOps repository. |

## 1. Responsibilities

| Who | Does |
|---|---|
| Platform team (once, outside the Console) | Installs Argo CD; registers every target cluster (`argocd cluster add` or a cluster Secret); creates the index repository, the AppProject, the repository credential template and the ApplicationSet shown by the Console. |
| Console | Writes each Environment's manifests into the application's deploy repository and its Environment entry into the index repository; reads the Environment's Application status with the Argo CD account (get/list only); reads rollout and removes retained objects on the target cluster with the existing infrastructure account (UC-04). |
| Argo CD | Generates one Application per Environment from the index entries and syncs it to the declared cluster and namespace. |

Runbook: [Argo CD GitOps for the platform team](../../operations/argocd-gitops.md).

## 2. Repository layout

The per-application repository and publication rules of
[ADR-033](ADR-033-platform-managed-delivery.md) are unchanged. On the
configured branch of the deploy repository:

```text
environments/<env>/app/...              Environment bundle (ADR-042)
environments/<env>/routes/<name>/route/ route unit
environments/<env>/<workload>/<phase>/  per-workload units
```

The **index repository** belongs to the platform team: one repository under the
same Git owner as the deploy repositories (default name `orch-argocd-index`,
branch `main`, created with an initial commit). The Git Connection must be able
to write it. It holds one directory per Environment, because a publication
replaces one directory:

```text
applications/<application>/application.json
```

with the nonsecret **Environment entry**
`{"application": "<name>", "cluster": "<Argo CD cluster name>", "directory": "environments/<env>", "namespace": "<namespace>", "repoURL": "<deploy repository>", "revision": "<branch>"}`.
The Application name is `<deploy repository name>-<env>`; repository names are
unique per Git owner, so names do not collide in one Argo CD.

The Console publishes the entry before the first unit of the Environment and
whenever its content changes, and deletes it after the last unit of the
Environment is withdrawn. Environments of different applications write the
index concurrently; each writes only its own directory, so a rejected
non-fast-forward push is retried on the new head (at most five times).
Anyone able to write the index can point an Application at another repository
or cluster; the AppProject (runbook §4) limits sources and destinations.

## 3. ApplicationSet (platform-owned, sample shown by the Console)

One ApplicationSet with the Git files generator on
`applications/*/application.json` of the index repository. The template takes
the repository, branch, directory, cluster and namespace from the entry, uses
`directory.recurse: true`, `CreateNamespace=false`, automated sync with
**`prune: false`** and `selfHeal: true`, and the ApplicationSet uses
**`preserveResourcesOnDeletion: true`**. Namespaces stay Terraform-owned.
Argo CD needs read access to the index and deploy repositories only; no token
to list repositories.

Consequences of `prune: false`: an object removed from Git stays on the cluster
(`requiresPruning`) until the Console removes it by UID (ADR-042 guarded
prune and release sweep). Deleting an Application never deletes workload
objects.

Self-heal is a platform-team setting of the ApplicationSet, not an
Environment selection: the provider reports capability `selfHeal=false`, so an
Environment selection asking for self-heal is refused.

## 4. Argo CD provider

Provider kind `argocd` implements the ADR-030 contract with capabilities exact
revision, drift detection, phased delivery, retain on withdraw and guarded
prune. CD configuration fields:

- **Git Connection** — writer of the per-application repositories (ADR-034).
- **Argo CD account** — an infrastructure account (UC-04) to the cluster running
  Argo CD, used only to get/list `applications.argoproj.io` in the Argo CD
  namespace; the Console never writes through it. UC-04 registers only
  accounts that can deploy workloads, so this is usually the account of that
  cluster already used as a target; a dedicated read-only account cannot be
  registered yet ([IMP-118](../../implementation/deviations.md#imp-118--argo-cd-read-account-2026-12-15)).
- **Argo CD namespace** — default `argocd`.
- **Index repository** — repository name under the Git owner, default
  `orch-argocd-index`.
- **Cluster mapping** — for each infrastructure account used by
  existing-cluster Definitions, the cluster name registered in Argo CD. A target
  account without a mapping is refused in Preview (`ARGOCD_CLUSTER_UNMAPPED`).

Verification lists Applications in the namespace with the Argo CD account
(`ARGOCD_READ_FAILED` otherwise) and checks that the Git Connection can clone
the `main` branch of the index repository (`ARGOCD_INDEX_UNAVAILABLE`
otherwise); write access is proven by the first deploy.

**Submit** publishes the Environment entry when it differs, then the unit tree, and
records the commit and submit time. No object is created in Argo CD.

**Observe** (read-only):

1. Read Application `<repository>-<env>`. Missing → Pending with reason
   `ARGOCD_APPLICATION_MISSING` (ApplicationSet not installed or not yet
   generated). Its source repository, revision, directory and destination
   namespace must match the Environment entry, otherwise ownership error.
2. Application conditions (`ComparisonError`, `InvalidSpecError`, …) or a
   failed/errored sync operation started after the submit time → Degraded with
   reason `ARGOCD_SYNC_FAILED` (or `ARGOCD_FORBIDDEN`); Argo CD's message is
   shown as the failure detail.
3. Every object of the unit must exist on the target cluster with this revision's
   `orchestrator.io/delivery-revision` annotation and a finished rollout
   (live readiness, same rules as ADR-044 §6). Argo CD resources marked
   `requiresPruning` are ignored; other `OutOfSync` resources of the unit report
   drift.

Exactness comes from the revision annotation on live objects, not from pinning
the Application to a commit: the Application follows the branch head, and a
newer commit to other paths does not change this unit's objects.

**Withdraw** publishes the deletion of the unit tree, then waits until Argo CD
no longer manages the unit's objects (absent from the Application resources or
marked `requiresPruning`, or the Application is gone). Only then is management
stopped and retained objects may be removed by UID. When no unit remains under
`environments/<env>/`, the index entry is deleted too; the ApplicationSet
then deletes the Application and preserves resources.

Argo CD polls Git every three minutes by default. The runbook recommends a Git
webhook; kind acceptance lowers `timeout.reconciliation`.

Fleet ↔ Argo CD ownership transfer is not supported.

## 5. Migrations as init containers

Templates no longer emit Jobs. The standard template "Backend API có migrate"
adds an init container `migrate` to the workload Deployment with the same
image, environment, secret references and `migrateArgs`. Kubernetes runs it
before the application container of every new Pod:

- a failed migration keeps the new Pod in `Init:Error`/`CrashLoopBackOff`; the
  rolling update stops and old Pods keep serving; the Console reports the
  rollout failure of that workload (ADR-042 results);
- several replicas run the migration concurrently, so it **must take a lock and
  be idempotent**;
- during a rolling update old Pods run against the new schema and after a
  rollback the old image migrates against a newer schema, so migrations **must
  be backward compatible** (expand/contract) and tolerate a newer schema.

The delivery core no longer has a Job phase: Deploy refuses rendered manifests
of kind `Job` before delivery writes anything (`JOB_UNSUPPORTED`; Preview does
not render templates, so it cannot detect them); `CronJob` is unchanged. The ADR-042
`migrate` unit, its secret preparation step and the rollback rule for it are
removed. An Environment that still has a delivered `migrate` unit has it
withdrawn and its Jobs removed by UID after the next successful release.

## 6. Removed from ADR-044

Hub and spoke roles, Argo CD installation/adoption/upgrade, spoke registration
and probe Job, cluster-admin spoke ServiceAccounts, the embedded catalog,
Harbor registry settings and mirror tool, cluster add-ons and `requiredAddons`,
cluster operations and their tables. A PostgreSQL migration drops those tables
([schema](../database/schema.md), ADR-027). Argo CD objects created by ADR-044
on a cluster are not removed by the Console; the platform team removes them
(runbook).

## Consequences

- Each application needs no manual Argo CD step: a new index entry is picked up
  by the ApplicationSet. Works with any Git owner (user or organization) and
  any Git host Argo CD can clone.
- The index repository is shared: the platform team protects it like any
  GitOps repository and keeps hand edits out of `applications/`.
- The Console keeps readiness, failure reporting and guarded cleanup, reading
  Argo CD through an existing infrastructure account and using the target-cluster
  accounts.
- Deploy latency includes Argo CD's Git polling unless a webhook is configured.
- The Console does not control Argo CD's version, projects or credentials.
- Fewer moving parts in the core: no Job phase, no completion tracking, no
  secret preparation step.
