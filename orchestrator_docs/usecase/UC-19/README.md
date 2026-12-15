---
id: UC-19-CONTEXT
artifact: use-case-context
status: current
last_reviewed: 2026-12-15
---

# UC-19 context — Giao ứng dụng qua Argo CD có sẵn

## Trạng thái thực hiện

Redesigned 2026-12-15 for [issue #118](https://github.com/pr3s3nt/poc/issues/118),
replacing the hub/spoke and add-on design of issue #74. Implemented scope is
tracked in [CURRENT_STATE](../../CURRENT_STATE.md).

## Read in this order

1. [ADR-045](../../architecture/decisions/ADR-045-argocd-gitops-delivery.md)
2. [Specification](specification.md)
3. [Realization](realization.md)
4. [Sequence](sequence.puml) ([PNG](sequence.png))
5. [VOPC](vopc.puml) ([PNG](vopc.png))
6. [UI screens](ui/screens.md), [states](ui/states.md), [API mapping](ui/api-mapping.md)
7. [Argo CD GitOps contract](../../architecture/contracts/argocd-platform.md)
8. [Platform team runbook](../../operations/argocd-gitops.md)

## Reused design

- Kubernetes Connections and credentials: [UC-04](../UC-04/specification.md)
- Delivery provider boundary: [ADR-030](../../architecture/decisions/ADR-030-delivery-reconciliation.md)
- Environment bundle: [ADR-042](../../architecture/decisions/ADR-042-environment-bundle-versioned-secrets.md)
- Definition-selected targets: [ADR-036](../../architecture/decisions/ADR-036-application-fleet-gitrepo.md#definition-selected-targets-issue-114)
- History: [ADR-044](../../architecture/decisions/ADR-044-argocd-hub-and-spoke.md)
