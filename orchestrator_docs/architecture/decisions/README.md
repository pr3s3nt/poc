---
id: ADR-INDEX
artifact: decision-index
status: current
last_reviewed: 2026-10-28
---

# Architecture Decision Records

- [ADR-022 — Account-scoped readiness diagnostics](ADR-022-account-diagnostics.md) — user-authorized implementation; real scoped probes, durable observations and explicit owned execution checks.

- [ADR-001 — Historical profile enrichment; retained descriptor/scopes](ADR-001-profile-resource-scopes.md) — enrichment/guard superseded by ADR-016/017.
- [ADR-002 — External calls outside database transactions](ADR-002-transaction-boundaries.md)
- [ADR-003 — Separate planner, resource provisioning and workload deployment](ADR-003-planner-execution-separation.md)
- [ADR-004 — React web console served from the Go backend origin](ADR-004-react-web-console.md)
- [ADR-005 — Root backend and frontend source boundaries](ADR-005-root-backend-frontend-layout.md)
- [ADR-006 — Per-Application configuration provider and Vault Agent delivery](ADR-006-application-configuration-provider.md)
- [ADR-007 — Fleet GitRepo workload delivery on internal kind](ADR-007-fleet-gitrepo-workload-delivery.md)
- [ADR-008 — VSO native Secret delivery for UC-12](ADR-008-vso-native-secret-delivery.md)

- [ADR-009 — AWS access-key credential storage](ADR-009-aws-access-key-storage.md)

## Workload rendering

- [ADR-010 — Definition-selected workload rendering with score-k8s](ADR-010-score-k8s-workload-rendering.md)
  — current required v2 rendering boundary; placement follows ADR-016/017 for Internal/EKS targets.

- [ADR-011 — Environment execution binding set once](ADR-011-environment-execution-binding.md) — superseded; current targets follow ADR-016/017, state/scope identities follow ADR-014/schema.

- [ADR-012 — Environment stores and transitions](ADR-012-environment-stores-and-transitions.md) — current Secret Store/operation/generation guards; deployment selector/target transition partially superseded by ADR-016/017 and retired in V06.08.

- [ADR-013 — Implicit existing-cluster node from Environment binding](ADR-013-implicit-existing-cluster.md) — superseded by ADR-016; historical builtin binding only, not current matching behavior.

- [ADR-014 — Terraform v2 lifecycle/modules/state](ADR-014-terraform-v2-lifecycle.md) — lifecycle/modules/state implemented and verified in M04; Definition-driven replacement evidence in V04–V06 handoff.

- [ADR-015 — Infrastructure accounts for Definition-selected drivers](ADR-015-infrastructure-driver-accounts.md) — V01 account catalog; downstream Definition consumers delivered through V06.


- [ADR-016 — Definition-selected workload lifecycle and targets](ADR-016-definition-selected-workload-targets.md) — accepted V03 option B; internal cluster matching replaces ADR-013; per-resource targets with one-cluster V03 delivery boundary.

- [ADR-017 — Definition dependencies and deferred cluster targets](ADR-017-definition-dependency-execution.md) — V04–V06 contract; same-execution EKS and gated profile removal.

- [ADR-018 — Explicit EC2 instance-role Driver Accounts](ADR-018-ec2-role-driver-accounts.md) — IAM User-free Terraform execution, issue #6.

- [ADR-019 — Visual deployment review and persisted progress](ADR-019-visual-deployment-review.md).

- [ADR-020 — Runtime message catalogs for the Web Console](ADR-020-console-message-catalogs.md) — Vietnamese default + English; new languages are catalog files, not code.

- [ADR-021 — Git-owned Kubernetes manifest rendering policy](ADR-021-git-render-bundles.md) — accepted design; normalization/defaults/provisioners/patches in Git, infrastructure unchanged; implementation pending.

- [ADR-024 — Open workload object set, inventory and Gateway API routes](ADR-024-open-workload-objects.md) — supersedes the ADR-021 object envelope for Git bundles.

- [ADR-023 — Native basic observability](ADR-023-native-observability.md): platform collection, Metrics Server and durable application history.

- [ADR-028 — Workload catalog, CronJob và persistent storage](ADR-028-workload-catalog.md).

- [ADR-025 — Application deletion as one confirmed cascade operation](ADR-025-application-deletion.md) — draft; UC-18 design, not implemented.

ZIP source upload: [ADR-026](ADR-026-zip-source-upload.md).

- [ADR-027 — PostgreSQL upgrades preserving data](ADR-027-postgres-upgrades.md) — supersedes PostgreSQL fresh-only/reset policy.

- [ADR-029 — Platform Git access](ADR-029-platform-git-access.md).

- [ADR-030 — Optional CD providers and infrastructure reconciliation](ADR-030-delivery-reconciliation.md) — required design, not yet implemented.

- [ADR-031 — Versioned Git catalog releases](ADR-031-versioned-catalog.md).

- [ADR-032 — CD owns application manifests](ADR-032-cd-only-manifests.md).

- [ADR-033 — Platform-managed delivery repositories](ADR-033-platform-managed-delivery.md).

- [ADR-034 — Simplified CD configuration with reusable connections](ADR-034-simplified-cd-configuration.md).

- [ADR-035 — Generic Workload and Template Driver](ADR-035-generic-workload-template-driver.md)

- [ADR-036 — One Fleet GitRepo per Application](ADR-036-application-fleet-gitrepo.md).
- [ADR-037 — Retire public routes and Application subdomains](ADR-037-retire-public-routes.md).

- [ADR-039 — Template-owned workload defaults](ADR-039-template-owned-workload-defaults.md).
- [ADR-040 — Bounded deployment retry and user-selected Environment rollback](ADR-040-environment-deployment-retry-and-rollback.md) — issue #49.
- [ADR-041 — Stable template renderer pin](ADR-041-stable-template-renderer-pin.md) — issue #57
- [ADR-038 — Readable names for IDP-managed resources](ADR-038-readable-idp-names.md).
- [ADR-042 — Một Fleet bundle mỗi Environment, secret theo version](ADR-042-environment-bundle-versioned-secrets.md) — issue #67.
- [ADR-043 — Namespace-owned placement and template-owned HTTPRoute](ADR-043-namespace-placement-template-routes.md) — issue #84.
- [ADR-044 — Argo CD hub-and-spoke, cluster add-ons and Argo CD as default CD engine](ADR-044-argocd-hub-and-spoke.md) — issue #74; superseded by ADR-045.
- [ADR-045 — Argo CD GitOps delivery and migrations as init containers](ADR-045-argocd-gitops-delivery.md) — issue #118; supersedes ADR-044, removes the Job phase of ADR-030/ADR-042.
