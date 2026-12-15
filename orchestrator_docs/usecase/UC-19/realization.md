---
id: UC-19-REALIZATION
artifact: use-case-realization
status: current
last_reviewed: 2026-12-15
related: [UC-19-SPEC, ADR-045]
---

# UC-19 realization — Giao ứng dụng qua Argo CD có sẵn

Diagrams: [sequence](sequence.puml) ([PNG](sequence.png)), [VOPC](vopc.puml) ([PNG](vopc.png)).

## Participants

| Participant | Kind | Responsibility |
|---|---|---|
| `DeliveryBindingController` | boundary | CD configuration endpoints (UC-04 platform pages); ApplicationSet sample |
| `DeliveryCoordinator` | control | Phases, receipts, leases, readiness and guarded cleanup ([ADR-030](../../architecture/decisions/ADR-030-delivery-reconciliation.md)) |
| `ArgoCDProvider` | adapter | Provider `argocd`: configuration, index entry, publication, observation, withdrawal |
| `GitPublisher` | adapter | Per-application repository writes under the publication lease; index repository writes retried on a concurrent push |
| `ArgoCDReader` | adapter | Read-only `get`/`list` of Applications through the Argo CD account |
| `TargetCluster` | adapter | Live object reads and UID-guarded deletes through the target account |
| `DeliveryRepository` | entity | Binding versions, executions, receipts |

## Collaboration

1. CFG-02: `DeliveryBindingController` saves the binding version;
   `ArgoCDProvider.Verify` lists Applications through `ArgoCDReader` and checks
   that the Git writer can write the index repository. The sample ApplicationSet is rendered from the binding's
   nonsecret repository owner, index repository and namespace.
2. DEL-01: Preview resolves the placement's target account and refuses an
   unmapped account. Deploy refuses a rendered `Job` before the first delivery
   write.
3. DEL-02: For each phase the coordinator calls `Prepare`/`Submit`. `Submit`
   publishes the Environment entry into the index repository when it differs,
   then the unit tree, under the repository lease and the Environment fence; the receipt stores commit,
   submit time, path, Application name and inventory.
4. DEL-04: `Observe` reads the Application through `ArgoCDReader` (identity,
   conditions, sync operation after the submit time, resources) and the unit
   objects through `TargetCluster` (revision annotation, rollout status). It
   never writes.
5. RM-01/02: `Withdraw` publishes the deletion of the unit tree, waits until
   the Application no longer manages the unit objects, and deletes the
   index entry when no unit remains. The coordinator then removes retained
   objects by UID through `TargetCluster`.
