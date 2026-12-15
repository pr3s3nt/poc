---
id: UC-19-UI-STATES
artifact: use-case-ui-states
status: current
last_reviewed: 2026-12-15
related: [UC-19-SPEC]
---

# UC-19 states

CD configuration states are the existing binding states
([delivery contract](../../../architecture/contracts/delivery-reconciliation.md)).

| Object | State | Meaning | Allowed actions |
|---|---|---|---|
| CD configuration (Argo CD) | `UNVERIFIED` | Saved, not verified | Xác minh, Sửa |
| CD configuration (Argo CD) | `READY` | Applications readable, index repository writable | Sửa, Sao chép ApplicationSet |
| CD configuration (Argo CD) | `REJECTED` | Reason `ARGOCD_READ_FAILED`, `ARGOCD_INDEX_UNAVAILABLE` or Git failure | Sửa, Xác minh |
| Delivery unit | Pending | Waiting for Application or sync (`ARGOCD_APPLICATION_MISSING` shown when absent) | — |
| Delivery unit | Ready | Objects carry the revision and finished rollout | — |
| Delivery unit | Failed | `ARGOCD_SYNC_FAILED` or rollout failure | Deploy lại, Rollback |
