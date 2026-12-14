---
id: UC-19-UI-STATES
artifact: use-case-ui-states
status: current
last_reviewed: 2026-12-08
related: [UC-19-SPEC]
---

# UC-19 states

| Object | State | Meaning | Allowed actions |
|---|---|---|---|
| Hub | `NONE` | No role | Đặt làm cụm quản trị |
| Hub | `INSTALLING` | Operation running | — (progress) |
| Hub | `READY` | Argo CD available, receipt recorded | Nâng cấp, Bỏ vai trò |
| Hub | `FAILED` | Install/upgrade failed with reason | Thử lại, Bỏ vai trò |
| Hub | `OUTCOME_UNKNOWN` | Mutation result unknown; held | Kiểm tra lại |
| Hub | `FOREIGN` | Argo CD owned by another Console | — |
| Spoke | `CONNECTING` | Operation running | — |
| Spoke | `READY` | Hub probe succeeded | Ngắt kết nối |
| Spoke | `REJECTED` | SAN/reachability/identity failure with reason | Sửa địa chỉ, Thử lại |
| Spoke | `DISCONNECTING` | Removing receipt objects | — |
| Add-on | `NOT_INSTALLED` | Absent | Cài |
| Add-on | `EXTERNAL` | Detected, not managed | Nhận quản lý |
| Add-on | `FOREIGN` | Managed by another Console | — |
| Add-on | `INSTALLING` / `REMOVING` | Operation running | — |
| Add-on | `READY` | Application Synced/Healthy, workloads ready | Nâng cấp (newer catalog), Gỡ |
| Add-on | `DRIFT` | Version differs from catalog | Nâng cấp |
| Add-on | `FAILED` | Sync/health failure with reason | Thử lại, Gỡ |
| Add-on | `UNKNOWN` | Cluster could not be read | Tải lại |

An adopted add-on is `READY` without an Application; **Nâng cấp** hands it to Argo CD.

Preview results: `READY` (token issued) or `BLOCKED` (missing Harbor artifact,
in-use objects, remaining Applications, foreign owner, stale state).
