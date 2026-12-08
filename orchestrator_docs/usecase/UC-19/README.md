---
id: UC-19-CONTEXT
artifact: use-case-context
status: current
last_reviewed: 2026-12-08
---

# UC-19 context — Chuẩn bị cụm cho Argo CD

## Trạng thái thực hiện

Designed 2026-12-08 for [issue #74](https://github.com/pr3s3nt/poc/issues/74);
implementation in progress on `features/argocd`. Implemented scope is tracked in
[CURRENT_STATE](../../CURRENT_STATE.md).

## Read in this order

1. [ADR-044](../../architecture/decisions/ADR-044-argocd-hub-and-spoke.md)
2. [Specification](specification.md)
3. [Realization](realization.md)
4. [Sequence](sequence.puml) ([PNG](sequence.png))
5. [VOPC](vopc.puml) ([PNG](vopc.png))
6. [UI screens](ui/screens.md), [states](ui/states.md), [API mapping](ui/api-mapping.md)
7. [Argo CD platform contract](../../architecture/contracts/argocd-platform.md)
8. [Harbor mirror runbook](../../operations/harbor-mirror.md)
9. [Browser scenario](../../../e2e/scenarios/argocd-platform/README.md)

## Reused design

- Kubernetes Connections and credentials: [UC-04](../UC-04/specification.md)
- Delivery provider boundary: [ADR-030](../../architecture/decisions/ADR-030-delivery-reconciliation.md)
- Definition-selected targets: [ADR-036](../../architecture/decisions/ADR-036-application-fleet-gitrepo.md#definition-selected-targets-issue-114)
