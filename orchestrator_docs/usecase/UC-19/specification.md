---
id: UC-19-SPEC
artifact: use-case-specification
status: current
last_reviewed: 2026-12-08
related: [ADR-044, ADR-030, UC-03, UC-04, UC-06]
---

# UC-19 — Chuẩn bị cụm cho Argo CD: cụm quản trị, cụm đích và thành phần cụm

## Mục tiêu

Platform Engineer chuẩn bị hạ tầng giao hàng ngay trên Console, trong mạng nội
bộ không ra Internet: chọn **cụm quản trị (hub)** để nền tảng cài Argo CD, kết
nối **cụm đích (spoke)** vào Argo CD và cài/nâng cấp/nhận quản lý/gỡ **thành phần
cụm (add-on)**. Quyết định thiết kế ở
[ADR-044](../../architecture/decisions/ADR-044-argocd-hub-and-spoke.md).

## Actors

- **Primary:** Platform Engineer, Admin của Organization.
- **Supporting:** Kubernetes cluster (hub, spoke), Argo CD, Harbor, Git host.

## Tiền điều kiện

- **PRE-01:** Người dùng đăng nhập với role ADMIN hoặc PLATFORM_ENGINEER.
- **PRE-02:** Cụm đã được đăng ký là tài khoản Kubernetes Internal `READY`
  ([UC-04](../UC-04/specification.md)), credential có quyền cluster-admin.
- **PRE-03:** Cài đặt **Registry nội bộ** (Harbor) đã được lưu; các artifact
  của catalog đã được mirror vào Harbor (xem [runbook mirror](../../operations/harbor-mirror.md)).
- **PRE-04:** Node của các cụm kéo được image từ Harbor (cấu hình runtime của
  node do người vận hành chuẩn bị, ngoài phạm vi).

## Trigger

- **TRG-01:** Chọn **Đặt làm cụm quản trị** trên một tài khoản Kubernetes.
- **TRG-02:** Chọn **Kết nối làm cụm đích** trên một tài khoản Kubernetes.
- **TRG-03:** Chọn một thao tác trong trang **Thành phần cụm** của một cụm.

## Main success scenario — cụm quản trị

1. **HUB-01:** Hệ thống tạo Preview chỉ đọc: phát hiện Argo CD có sẵn (phiên bản,
   người sở hữu), liệt kê mọi object sẽ tạo, kiểm tra từng artifact của catalog
   đã có trong Harbor. Preview trả token pin tài khoản, version tài khoản, phiên
   bản catalog và trạng thái phát hiện.
2. **HUB-02:** Người dùng xác nhận. Hệ thống kiểm tra lại token, khóa thao tác
   cụm (owner/fence) và áp manifest Argo CD đã ghim bằng server-side apply.
3. **HUB-03:** Hệ thống chờ mọi Deployment/StatefulSet của Argo CD sẵn sàng,
   lưu receipt (UID object, phiên bản) và đặt hub `READY`.

## Main success scenario — cụm đích

4. **SPK-01:** Người dùng nhập **địa chỉ Argo CD dùng để gọi cụm** (DNS hoặc IP
   tĩnh). Nếu cụm cũng là hub, dùng đích in-cluster và không cần địa chỉ.
5. **SPK-02:** Preview kiểm tra: địa chỉ có trong SAN chứng chỉ API server; danh
   tính cụm (UID namespace `kube-system`) khớp tài khoản; liệt kê object sẽ tạo
   trên cụm đích và trên hub.
6. **SPK-03:** Sau xác nhận, hệ thống tạo `kube-system/argocd-manager`,
   ClusterRoleBinding `cluster-admin`, token Secret trên cụm đích, rồi ghi
   cluster Secret vào Argo CD trên hub.
7. **SPK-04:** Một Job thăm dò ngắn trên hub (image ghim từ Harbor) gọi
   `GET /version` qua địa chỉ đã khai báo với token vừa cấp. Thành công thì spoke
   `READY`; Job được xóa.

## Main success scenario — thành phần cụm

8. **ADD-01:** Trang Thành phần cụm hiện mỗi add-on của catalog với trạng thái:
   chưa cài, nền tảng quản lý, cài ngoài, lệch phiên bản, lỗi, hoặc do Console
   khác quản lý.
9. **ADD-02:** Cài/nâng cấp/nhận quản lý/gỡ đều qua Preview → xác nhận. Cài và
   nâng cấp tạo hoặc cập nhật một Argo CD Application trong AppProject
   `orchestrator-addons`, nguồn Harbor, phiên bản ghim. Nhận quản lý ghi nhận
   object hiện có và nhãn sở hữu, không đổi workload. Gỡ xóa Application rồi chờ
   tài nguyên của add-on biến mất.
10. **ADD-03:** Hệ thống chờ Application `Synced`/`Healthy` và mọi workload của
    add-on sẵn sàng rồi mới báo thành công.

## Luồng lỗi

- **ERR-01:** Artifact thiếu trong Harbor → Preview `BLOCKED`, nêu đúng tên
  artifact; không thay đổi gì.
- **ERR-02:** Argo CD/add-on có sẵn do Console khác sở hữu → chỉ xem, không có
  thao tác thay đổi.
- **ERR-03:** Địa chỉ cụm đích không có trong SAN, hub không gọi tới được, hoặc
  trỏ tới cụm khác → `REJECTED` với lý do cụ thể; dọn object vừa tạo theo receipt.
- **ERR-04:** Token Preview cũ (tài khoản, catalog hoặc trạng thái đổi) → 409,
  không có tác dụng phụ.
- **ERR-05:** Kết quả thay đổi không xác định (mất kết nối giữa chừng) → thao tác
  `OUTCOME_UNKNOWN`, giữ khóa; chỉ quan sát lại rồi mới cho thử tiếp.
- **ERR-06:** Gỡ add-on khi probe "đang dùng" tìm thấy object phụ thuộc → bị chặn,
  nêu object đang dùng.
- **ERR-07:** Đổi hub hoặc ngắt kết nối cụm đích khi còn Application của nền
  tảng nhắm tới cụm đó → bị chặn, nêu số Application còn lại.

## Hậu điều kiện

- **POST-01:** Mỗi Organization có tối đa một hub `READY`; Argo CD chạy đúng
  phiên bản catalog, mọi image lấy từ Harbor.
- **POST-02:** Mỗi spoke `READY` có cluster Secret trên hub và kết nối đã được
  kiểm từ phía hub.
- **POST-03:** Add-on do nền tảng quản lý được giao qua Argo CD, có receipt.
- **POST-04:** Credential (token, robot account) không xuất hiện trong API,
  review, log hoặc Git.

## Quy tắc nghiệp vụ

- **BR-01:** Một cụm có thể vừa là hub vừa là spoke; mỗi Organization một hub.
- **BR-02:** Argo CD chỉ được cài trực tiếp một lần trên hub; mọi add-on và
  workload sau đó đi qua Argo CD.
- **BR-03:** Mọi object nền tảng tạo mang nhãn `orchestrator.io/managed-by` và
  Organization; gỡ chỉ đúng object trong receipt với điều kiện UID/resourceVersion.
- **BR-04:** Cụm đích dùng ServiceAccount cluster-admin riêng cho Argo CD
  (quyết định người dùng 2026-12-08).
- **BR-05:** Không cài/thay thế chồng lên Argo CD hoặc add-on có sẵn; chỉ nhận
  quản lý sau Preview và xác nhận.
- **BR-06:** Không tự động nâng cấp; nâng cấp là thao tác riêng tới phiên bản
  catalog mới hơn.
- **BR-07:** Resource Definition loại existing-cluster khai báo `requiredAddons`;
  Preview deploy (UC-05) bị chặn (`ADDONS_REQUIRED`) khi cụm đích thiếu add-on
  `READY`. Với cấu hình CD Argo CD, Preview cũng bị chặn khi hub hoặc spoke
  chưa `READY` (`ARGOCD_TARGET_UNAVAILABLE`).

## Giao diện

[Screens](ui/screens.md), [states](ui/states.md), [HTTP mapping](ui/api-mapping.md).

## Ngoài phạm vi

EKS/AWS; HA Argo CD; công khai UI/SSO của Argo CD; chart/YAML ngoài catalog;
cấu hình runtime của node; chuyển app từ Fleet sang Argo CD.
