---
id: UC-19-UI-API
artifact: use-case-ui-api-mapping
status: current
last_reviewed: 2026-12-15
related: [UC-19-SPEC]
---

# UC-19 HTTP mapping

Operations are defined in the [Argo CD GitOps contract](../../../architecture/contracts/argocd-platform.md)
and the existing CD configuration endpoints.

| UI action | Request |
|---|---|
| Provider form fields | `GET /api/v1/delivery-providers` |
| Lưu cấu hình CD | `POST /api/v1/delivery-bindings` / `PUT /api/v1/delivery-bindings/{id}` (existing) |
| Xác minh | existing binding verification |
| ApplicationSet mẫu | `GET /api/v1/delivery-bindings/{id}/argocd-applicationset` |
