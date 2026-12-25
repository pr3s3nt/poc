---
id: RUNBOOK-SECRET-STORE-CHANGE
artifact: operations-runbook
status: current
last_reviewed: 2026-12-25
related: [ADR-042, UC-12]
---

# Đổi Secret Store của một Environment

Theo [ADR-042](../architecture/decisions/ADR-042-environment-bundle-versioned-secrets.md),
kho secret khóa theo Environment. Hệ thống tự chọn kho của cụm; chỉ PE/Admin đổi
được, và chỉ khi Environment không còn workload đang chạy.

## Chọn kho lần đầu

Không cần thao tác. Khi lưu Secret đầu tiên hoặc Preview, Console so CA của cụm
trong `auth/<mount>/config` của từng kho với CA trong kubeconfig của cluster
account mà Environment dùng (UC-12 BR-15). Báo không có kho cho cụm thì kiểm tra:
kho ở trạng thái Sẵn sàng, `kubernetes_ca_cert` của mount đúng CA của cụm, và
kubeconfig của cluster account có `certificate-authority-data`.

## Đổi kho

Điều kiện: Environment không còn workload đang chạy; nếu còn, Console trả lỗi
`SECRET_STORE_LOCKED` và không đổi gì.

1. Báo Developer dừng Deploy trên Environment, thống nhất thời gian gián đoạn.
2. Developer xóa mọi workload của Environment bằng Preview → Deploy, hoặc xóa
   Application nếu không giữ lại.
3. PE/Admin gọi `PUT /api/v1/applications/<app>/environments/<env>/secret-store`
   với `secretStoreKey`, `expectedVersion`, `expectedConfigVersion`. Lần Preview
   sau, kho không thuộc cụm của Environment bị thay bằng kho đúng cụm. Hệ thống chép giá trị Secret UC-12 mong
   muốn sang kho mới, kiểm tra rồi mới lưu lựa chọn; lỗi thì giữ kho cũ.
4. Developer thêm lại workload và Deploy. Path workload ở kho mới bắt đầu từ
   version 1.
5. Giá trị trong kho cũ không bị xóa tự động. Khi không còn cần cho lịch sử, PE
   xóa path `orchestrator/apps/<app>/envs/<env>/values/` ở kho cũ bằng Vault CLI
   với token có quyền quản trị kho đó.

Không sửa trực tiếp lựa chọn kho trong PostgreSQL. Không đổi kho khi Environment
còn workload: VSS và Secret đích của kho cũ vẫn đang được pod dùng.
