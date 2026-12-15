---
id: UC-19-SPEC
artifact: use-case-specification
status: current
last_reviewed: 2026-12-15
related: [ADR-045, ADR-030, ADR-033, UC-04, UC-05, UC-06]
---

# UC-19 — Giao ứng dụng qua Argo CD có sẵn

## Mục tiêu

Platform Engineer nối Console với một Argo CD do platform team tự cài. Sau đó
mọi ứng dụng dùng cấu hình CD này được giao theo GitOps: Console chỉ ghi Git và
đọc trạng thái, Argo CD sinh Application và đồng bộ lên cụm. Quyết định thiết kế
ở [ADR-045](../../architecture/decisions/ADR-045-argocd-gitops-delivery.md).

## Actors

- **Primary:** Platform Engineer, Admin của Organization.
- **Secondary:** Developer deploy ứng dụng ([UC-06](../UC-06/specification.md)).
- **Supporting:** Argo CD, Git host, cụm đích.

## Tiền điều kiện

- **PRE-01:** Người dùng đăng nhập với role ADMIN hoặc PLATFORM_ENGINEER.
- **PRE-02:** Platform team đã cài Argo CD, đăng ký các cụm đích, tạo AppProject
  và repo chỉ mục, cấp quyền chỉ đọc Application trong namespace của Argo CD
  ([runbook](../../operations/argocd-gitops.md)).
- **PRE-03:** Có một tài khoản hạ tầng `READY` tới cụm chạy Argo CD với quyền
  chỉ đọc đó, một Git Connection có quyền tạo repo, và tài khoản hạ tầng của các
  cụm đích ([UC-04](../UC-04/specification.md)).

## Trigger

- **TRG-01:** Tạo hoặc sửa cấu hình CD loại **Argo CD** trên trang Cấu hình CD.
- **TRG-02:** Deploy, Promote, Rollback, gỡ workload hoặc xóa ứng dụng của một
  Environment dùng cấu hình này (UC-06, UC-07, UC-12).

## Main success scenario — cấu hình

1. **CFG-01:** Người dùng chọn Git Connection, tài khoản đọc Argo CD, namespace
   của Argo CD (mặc định `argocd`), tên repo chỉ mục (mặc định
   `orch-argocd-index`) và nhập tên cụm trong Argo CD cho từng tài
   khoản hạ tầng của cụm đích.
2. **CFG-02:** Hệ thống lưu version mới và xác minh: liệt kê được Application
   trong namespace bằng tài khoản đọc; Git Connection ghi được repo chỉ mục. Đạt thì cấu
   hình `READY`.
3. **CFG-03:** Trang hiện **ApplicationSet mẫu** đã điền repo chỉ mục,
   namespace và nút **Sao chép**. Platform team áp nó một lần cho Argo CD.

## Main success scenario — giao ứng dụng

4. **DEL-01:** Preview deploy kiểm tra tài khoản cụm đích của placement có tên
   cụm Argo CD trong bảng ánh xạ. Khi deploy, manifest đã render không được có
   `Job`; kiểm tra này chạy trước khi ghi Git.
5. **DEL-02:** Lần đầu của Environment, hệ thống ghi mục Environment
   `applications/<repo>-<env>/application.json` (tên Application, repo deploy,
   branch, thư mục, tên cụm, namespace) vào repo chỉ mục; sau đó ghi từng phần
   vào repo deploy của ứng dụng theo thứ tự
   Prerequisite → Rollout → Route như mọi CD provider.
6. **DEL-03:** ApplicationSet sinh Application `<repo>-<env>` cho Environment và
   đồng bộ thư mục `environments/<env>` lên cụm đích. Không có bước làm tay riêng
   cho ứng dụng.
7. **DEL-04:** Sau mỗi phần, hệ thống đọc Application (điều kiện lỗi, kết quả
   sync) bằng tài khoản đọc và đọc object trên cụm đích bằng tài khoản hạ tầng.
   Mọi object của phần mang đúng revision và rollout xong thì phần đó Ready; hết
   các phần thì `RELEASE_READY`.
8. **DEL-05:** Migrate chạy bằng init container của workload; Pod mới chỉ chạy
   app sau khi migrate xong.

## Main success scenario — gỡ

9. **RM-01:** Gỡ workload hoặc xóa ứng dụng: hệ thống xóa thư mục của phần khỏi
   Git, chờ Argo CD thôi quản lý object (đánh dấu cần prune hoặc không còn), rồi
   xóa object theo UID trên cụm đích.
10. **RM-02:** Khi Environment không còn phần nào, hệ thống xóa mục Environment
    trong repo chỉ mục;
    ApplicationSet xóa Application và giữ nguyên tài nguyên. Namespace được dọn
    bằng Terraform như hiện nay.

## Luồng lỗi

- **ERR-01:** Tài khoản đọc không liệt kê được Application → cấu hình `FAILED`
  với lý do `ARGOCD_READ_FAILED`; không ghi được repo chỉ mục → lý do
  `ARGOCD_INDEX_UNAVAILABLE`.
- **ERR-02:** Tài khoản cụm đích chưa có tên cụm Argo CD → Preview `BLOCKED`
  (`ARGOCD_CLUSTER_UNMAPPED`), không ghi gì.
- **ERR-03:** Manifest đã render có `kind: Job` → Deploy lỗi `JOB_UNSUPPORTED`
  trước khi ghi Git; Console hướng dẫn chọn template migrate bằng init container.
- **ERR-04:** Chưa có Application cho Environment (ApplicationSet chưa áp hoặc
  chưa đọc lại repo chỉ mục) → phần đang chờ với lý do `ARGOCD_APPLICATION_MISSING`; hết
  hạn chờ thì Deploy lỗi và nêu lý do này.
- **ERR-05:** Argo CD báo lỗi sync hoặc điều kiện lỗi của Application → Deploy
  lỗi với `ARGOCD_SYNC_FAILED` và thông điệp của Argo CD.
- **ERR-06:** Migrate lỗi → Pod mới không sẵn sàng, rollout dừng, Pod cũ vẫn
  chạy; Deploy lỗi và đánh dấu workload theo [ADR-042](../../architecture/decisions/ADR-042-environment-bundle-versioned-secrets.md).
- **ERR-07:** Application tên trùng nhưng trỏ repo, thư mục hoặc namespace khác →
  lỗi sở hữu, không gỡ gì.

## Hậu điều kiện

- **POST-01:** Repo deploy của ứng dụng chứa manifest đã giao, repo chỉ mục
  chứa mục của mỗi Environment đang giao; không chứa secret.
- **POST-02:** Console không tạo, sửa hay xóa object nào trên cụm chạy Argo CD.
- **POST-03:** Object bị bỏ khỏi Git chỉ bị xóa theo UID sau khi bản mới Ready
  hoặc Argo CD đã thôi quản lý.

## Quy tắc nghiệp vụ

- **BR-01:** Một Application cho mỗi Environment; tên `<repo>-<env>`.
- **BR-02:** ApplicationSet dùng `prune: false` và `preserveResourcesOnDeletion: true`;
  Console giữ quyền dọn object theo UID.
- **BR-03:** Self-heal do platform team đặt trong ApplicationSet; cấu hình CD
  Argo CD không nhận lựa chọn self-heal của Environment.
- **BR-04:** Không chuyển quyền quản lý giữa Fleet và Argo CD.
- **BR-05:** Template không sinh Job cho mọi CD provider; migrate phải có khóa,
  chạy lại được và tương thích ngược ([hướng dẫn](../../operations/workload-authoring.md)).

## Giao diện

[Screens](ui/screens.md), [states](ui/states.md), [HTTP mapping](ui/api-mapping.md).

## Ngoài phạm vi

Cài, nâng cấp hay cấu hình Argo CD; đăng ký cụm; add-on của cụm; Git CA riêng
cho Argo CD; chuyển ứng dụng Fleet sang Argo CD.
