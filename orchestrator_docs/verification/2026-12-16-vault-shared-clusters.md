---
id: VER-2026-12-16-VAULT-SHARED-CLUSTERS
artifact: verification-record
status: current
last_reviewed: 2026-12-16
---

# Shared Vault for Argo CD workload clusters — issue #120

## Scope

The kind Console at `main` `65570f07` (issue #118), unchanged: this issue
needed no product code change. The two test clusters of issue #118 run Argo CD
GitOps delivery (Staging cluster with Argo CD, separate Production cluster).
Procedure: [One shared Vault for workload clusters](../operations/vault-shared-clusters.md).
Behavior: [ADR-008](../architecture/decisions/ADR-008-vso-native-secret-delivery.md),
[ADR-012](../architecture/decisions/ADR-012-environment-stores-and-transitions.md),
[ADR-045](../architecture/decisions/ADR-045-argocd-gitops-delivery.md).

## Setup

- VSO 1.5.1 installed on both test clusters.
- The Console Vault (one instance) reachable from both test clusters, and their
  API servers reachable from Vault (see the runbook's kind section).
- Vault: auth mounts `kubernetes-poc112-stg` and `kubernetes-poc112-prd`, each
  with its cluster CA and a token reviewer of that cluster; store policies
  copied from `orchestrator-applications` with the auth path replaced; one
  periodic token per store.
- Console: two secret stores, **Vault chung — cụm Staging** and **Vault chung —
  cụm Production**, same backend address and KV mount, different auth mount.
  Both verified READY on registration.
- Application `vault120` created on the `argocd` CD configuration; Staging uses
  the Staging store, Production the Production store; each Environment has its
  own generated `ACCEPTANCE_SECRET` and the matching SHA-256 variable.
- Workloads from `backend/examples/acceptance-app` at `65570f07`: `backend`
  (template `backend-migrate` 1.3.0, `migrateArgs: [migrate]`), `worker`,
  `frontend`; PostgreSQL from the default Terraform definition and Redis from
  an in-cluster Terraform definition, both in the Environment namespace.
  Images pinned by digest.

## Results

| Check | Result |
|---|---|
| Staging deploy | SUCCEEDED. Init container `migrate` prepared the `jobs` schema; VSO `VaultStaticSecret` objects SYNCED/HEALTHY/READY; `/api/checks` all true (environment, secret hash, database, cache); a job went frontend → backend → PostgreSQL → worker → backend and ended `DONE` |
| Production deploy | SUCCEEDED on the Production cluster with its own store and secret; same checks and job result |
| Promotion | A new backend image deployed to Staging and promoted: Production ran the same digest, checks still true with the Production secret, worker cache writes verified |
| Vault roles | Each workload role exists only in the auth mount of its Environment's store |
| Login isolation | Production ServiceAccount → Production role: allowed. A Staging-cluster namespace and ServiceAccount named like Production's → Production role: denied. Staging ServiceAccount → Production role: denied. Production ServiceAccount → Staging role: denied |
| Git | 16 secret values (both `ACCEPTANCE_SECRET` values, PostgreSQL and Redis passwords of both Environments) searched in every commit of the deploy repository and the index repository: none found; Git holds only `VaultStaticSecret` objects |

Known product rules observed, unchanged: promotion is blocked for a workload
whose variables differ from the target (`PROMOTION_BLOCKED`,
`WORKLOAD_CONFIGURATION`), and the first Production deploy is direct because
`backend` sets template inputs (`INPUTS`, as in issue #118).

## Checks

- Documentation checker and `git diff --check`.
- No code change: Go, frontend and E2E suites not rerun; the Console under test
  is the `main` build verified in issue #118.

## Limits

- Kind-only network workarounds (socket relay to Vault, selectorless Service for
  the API server certificate name, images loaded into nodes) stand in for
  routing, DNS and a registry; see the runbook.
- Vault was reached over HTTP inside the test environment; the runbook requires
  HTTPS elsewhere.
