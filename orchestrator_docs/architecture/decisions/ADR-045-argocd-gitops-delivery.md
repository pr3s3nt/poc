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

## 1. Responsibilities

| Who | Does |
|---|---|
| Platform team (once, outside the Console) | Installs Argo CD; registers every target cluster (`argocd cluster add` or a cluster Secret); creates the AppProject, repository credential template and the ApplicationSet shown by the Console; grants the Console a read-only account to the Argo CD namespace. |
| Console | Writes each Environment's manifests and its Environment file into the application's deploy repository; reads the Environment's Application status with the read-only account; reads rollout and removes retained objects on the target cluster with the existing infrastructure account (UC-04). |
| Argo CD | Generates one Application per Environment from the Environment files and syncs it to the declared cluster and namespace. |

Runbook: [Argo CD GitOps for the platform team](../../operations/argocd-gitops.md).

## 2. Deploy repository layout

The per-application repository and publication rules of
[ADR-033](ADR-033-platform-managed-delivery.md) are unchanged. On the
configured branch:

```text
argocd/<env>/application.json           Environment file (nonsecret)
environments/<env>/app/...              Environment bundle (ADR-042)
environments/<env>/routes/<name>/route/ route unit
environments/<env>/<workload>/<phase>/  per-workload units
```

The Environment file is
`{"application": "<Argo CD Application name>", "cluster": "<Argo CD cluster name>", "namespace": "<namespace>", "directory": "environments/<env>"}`.
It lives outside `environments/` so Argo CD never reads it as a manifest, in
its own directory because a publication replaces one directory. The
Application name is `<repository name>-<env>`; repository names are unique per
Git owner, so names do not collide in one Argo CD. The Console publishes the
file before the first unit of the Environment and whenever its content changes,
and deletes it after the last unit of the Environment is withdrawn.

## 3. ApplicationSet (platform-owned, sample shown by the Console)

One ApplicationSet with a matrix of the SCM provider generator (repositories of
the Git owner whose name starts with the configured prefix) and the Git files
generator on `argocd/*/application.json`. The template uses
`directory.recurse: true`, `destination.name` from the file, the Environment
namespace, `CreateNamespace=false`, automated sync with **`prune: false`** and
`selfHeal: true`, and the ApplicationSet uses
**`preserveResourcesOnDeletion: true`**. Namespaces stay Terraform-owned.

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
  namespace. The platform team grants it read-only RBAC; the Console never
  writes through it.
- **Argo CD namespace** — default `argocd`.
- **Cluster mapping** — for each infrastructure account used by
  existing-cluster Definitions, the cluster name registered in Argo CD. A target
  account without a mapping is refused in Preview (`ARGOCD_CLUSTER_UNMAPPED`).

Verification lists Applications in the namespace with the Argo CD account
(`ARGOCD_READ_FAILED` otherwise) and checks the Git writer as today.

**Submit** publishes the Environment file when needed, then the unit tree, and
records the commit and submit time. No object is created in Argo CD.

**Observe** (read-only):

1. Read Application `<repository>-<env>`. Missing → Pending with reason
   `ARGOCD_APPLICATION_MISSING` (ApplicationSet not installed or not yet
   generated). Its source repository, directory and destination namespace must
   match the Environment file, otherwise ownership error.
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
`environments/<env>/`, the Environment file is deleted too; the ApplicationSet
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

- Each application needs no manual Argo CD step: a new repository with an
  Environment file is picked up by the ApplicationSet.
- The Console keeps readiness, failure reporting and guarded cleanup, at the
  cost of a read-only account to Argo CD and the existing target-cluster
  accounts.
- Deploy latency includes Argo CD's Git polling unless a webhook is configured.
- The Console does not control Argo CD's version, projects or credentials.
- Fewer moving parts in the core: no Job phase, no completion tracking, no
  secret preparation step.
