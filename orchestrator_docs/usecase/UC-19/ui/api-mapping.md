---
id: UC-19-UI-API
artifact: use-case-ui-api-mapping
status: current
last_reviewed: 2026-12-08
related: [UC-19-SPEC]
---

# UC-19 HTTP mapping

Operations are defined in the [Argo CD platform contract](../../../architecture/contracts/argocd-platform.md).

| UI action | Request |
|---|---|
| Load account role | `GET /api/v1/argocd` |
| Đặt làm cụm quản trị / Nâng cấp / Bỏ vai trò | `POST /api/v1/driver-accounts/{key}/argocd-hub/preview` then `.../argocd-hub/apply` |
| Kết nối làm cụm đích / Ngắt kết nối | `POST /api/v1/driver-accounts/{key}/argocd-spoke/preview` then `.../argocd-spoke/apply` |
| Thành phần cụm table | `GET /api/v1/driver-accounts/{key}/addons` |
| Add-on action | `POST /api/v1/driver-accounts/{key}/addons/{addon}/preview` then `.../apply` |
| Progress | `GET /api/v1/cluster-operations/{id}` |
| Registry nội bộ | `GET` / `PUT /api/v1/platform/registry` |
| Mirror list | `GET /api/v1/platform/registry/mirror-list` |
