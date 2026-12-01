---
id: UC-01-UI-SCREENS
artifact: use-case-ui-screens
status: current
last_reviewed: 2026-10-28
---

# UC-01 UI screens

Create Application contains Name only (ADR-037). Home and Settings have staging/
production tabs and separate target summaries. Settings includes independently
editable Deployment Connection and Secret Store Connection selectors, safe names
and explicit Save; no permanent lock. Ordinary variables work before store set.

For a deployed Environment, changing execution target opens an explicit transition
form: destination, deploy-new or migrate PostgreSQL, logical resource mapping,
impact and downtime acknowledgement. Preview identifies added/updated/removed
workloads, unchanged workloads to redeploy, and pending configuration changes.
Preview then execute with exact token.
Show persisted stages/source-destination status, recovery errors and retained
source cleanup action. Show the persisted authoritative destination and actual
writer/route compensation outcome, including source quiesce failures after
cutover. Never present a failed/partial transition as successful.

Anyone with access selects the first secret store of an Environment (ADR-042);
once selected, a Developer sees the store name and a note that only PE/Admin
change it, while PE/Admin keep the selector.
Changing a selected store is accepted only while the Environment has no workload;
otherwise the selector shows `SECRET_STORE_LOCKED` and nothing changes. Secret
values are never displayed. On a stale 409 show latest selection and require
review/resubmit; active-operation busy is temporary.

## T07 — Cài đặt môi trường (ENV-01, VI-02)

Trang và dialogs dùng nhãn tiếng Việt theo glossary; tab và giá trị kỹ thuật giữ
`staging`/`production`. Hai selector dùng tên an toàn và key kỹ thuật. Khi chưa
có binding và chỉ có một lựa chọn READY hợp lệ, UI gợi ý lựa chọn trong draft,
ghi rõ chưa lưu; đây không phải Organization default hoặc fallback. Chỉ nút
Lưu gửi thay đổi với expectedVersion. Có nhiều lựa chọn thì người dùng tự chọn;
không có lựa chọn thì hướng dẫn đăng ký đích và cho thử lại. Không đổi target
đã cấu hình. Phạm vi triển khai/region do backend suy ra, chỉ đọc.

Các nhãn tiến trình, chuyển đích, tác động, downtime và recovery dùng tiếng Việt.
Giữ Preview rồi xác nhận execution; migration vẫn cần xác nhận downtime và
recovery vẫn cần xác nhận operation cũ đã dừng. Không thay đổi API semantics.

## T09 — Tạo ứng dụng (APP-01, VI-02)

Form chỉ có Tên ứng dụng ([ADR-037](../../../architecture/decisions/ADR-037-retire-public-routes.md)); nhãn, nút, validation và aria-label
dùng tiếng Việt. Backend quyết định ID và kiểm tra trùng tên. Không hiển thị địa
chỉ dự kiến: địa chỉ public đến từ endpoint của workload. Submit chỉ gửi name;
tạo thành công mở Application home staging. Không thêm lựa chọn đích/provider.

### Bài Tạo ứng dụng (issue #93)

Mục **Tài liệu** mở bài đầu tiên ở `/ui/docs/create-application` cho mọi vai trò
đã đăng nhập. Menu **Bài viết** đánh dấu bài đang mở và cung cấp liên kết trực
tiếp cho mỗi bài đã xuất bản. Bài VI/EN hướng dẫn mở biểu mẫu, nhập tên, xử lý
tên trùng và xác định môi trường mặc định. Bài nhắc điều kiện
[CD mặc định đã xác minh](../../UC-04/ui/cd-providers.md#platform-managed-applications--adr-033)
trước khi tạo. Phần tiếp theo chỉ rõ nơi kiểm tra Cài đặt môi trường,
thêm Workload và xem trước trước khi triển khai. Bài có liên kết tới biểu mẫu
hiện hành. Đọc bài không ghi dữ liệu.

## T11 — Danh sách ứng dụng (VI-02/04/05)

Trang dùng tiêu đề “Ứng dụng của bạn”, nhãn “Không gian làm việc”, hướng dẫn
và nút “Tạo ứng dụng” bằng tiếng Việt. Cards giữ nguyên tên ứng dụng, endpoint,
thứ tự dữ liệu và điều hướng tới Application home; các nhãn môi trường giữ
`staging`/`production`, nhãn trạng thái hiện có dùng “Sẵn sàng cấu hình”. Đây là
Việt hóa cách trình bày hiện có, không thay cách suy ra trạng thái môi trường.
Nút tạo ứng dụng ở header và trạng thái rỗng mở cùng form tạo hiện có.
Không thêm search/filter hoặc thay API/payload.

## T12 — Trang ứng dụng và triển khai gần đây (VI-02/04/05)

Trang ứng dụng dùng tiếng Việt cho tiêu đề, điều hướng Cài đặt môi trường,
Workload, trạng thái draft, Xem trước thay đổi, Triển khai, Xóa và Hoàn tác;
giữ nguyên tên, IDs, endpoints, `staging`/`production` và payload. Tóm tắt
đích hiển thị Kết nối, Phạm vi triển khai và region an toàn cho đúng môi trường.
Thông báo ứng dụng mới nói rõ chưa triển khai và cần chọn kết nối từng môi trường.

Xem trước chỉ đọc; nút Triển khai vẫn cần thao tác tường minh và token hiện tại.
Kết quả hiển thị trạng thái và hành động tiếng Việt theo từng Workload, link
Deployment ID, thay đổi chưa hoàn tất và yêu cầu xem trước lại để thử lại.
Tài nguyên không còn được tham chiếu không bị diễn giải là đã xóa. Danh sách
triển khai gần đây giữ thứ tự, tối đa năm mục, thời gian và links hiện hành;
nhãn tải/rỗng/lỗi/thử lại và badges dùng tiếng Việt. Không thêm rollback.

## T27 — Current infrastructure scope

Settings no longer displays the migrated Application-scope binding label.
ENVIRONMENT is the only supported execution infrastructure scope; backend rejects
retired values without conversion. Connection/profile/generation summaries and
explicit Save/transition controls remain unchanged. Historical target details
belong to the immutable deployment view, not a legacy Settings mode.


## V03 UI/API replacement

[ADR-016](../../../architecture/decisions/ADR-016-definition-selected-workload-targets.md) defines current internal placement. Remove deployment Connection selection after replacement pass; keep Secret Store/configuration/version/error/operation state. Definition authoring supports existing-cluster account choice and workload namespace/cluster references, Type params and provision flags; consumers inherit account. Score import/edit/export preserves metadata.class. Preview shows each workload/resource Definition/account/cluster/namespace and provider-first graph/batches without secrets, and blocks missing/ambiguous/mismatched/unready inputs as appropriate. No Environment target is required. Retired deployment-Connection writes fail explicitly; safe matching and stale-token gates remain. UI multi-cluster V03 unsupported error occurs before execution. Progress/readiness/errors/update/remove use per-workload targets; failure never shown as success.


## V04–V06 final Settings replacement

The final V06 Settings view retains Secret Store selection, configuration,
version and safe operation/error state. Remove deployment Connection/account/
region/profile selectors, the transition/migrate-data form and its actions after
replacement PASS. Application home explains that Definitions/references determine
each workload/resource target; no Environment deployment prerequisite is shown.
Per-resource Preview/progress remains in UC-05/06, and account onboarding in UC-04.
The earlier target/transition screen descriptions are historical staged design.

## Optional CD / reconciliation — ADR-030

[Interaction design](delivery-reconciliation.md) defines the Environment opt-in, transition review
and independent sync/health/drift presentation. Required design, not implemented UI.

## Application endpoints — ADR-037

Home shows, per Environment tab, the actual endpoint URLs (`workload · URL`) of
ready endpoint resources, or nothing when none exist. No address is derived from
the Application name or key.

### Tài liệu cho dev — issue #109

Mục lục có 12 bài. Nhóm Triển khai Service dùng acceptance-app giải thích quan
hệ Service/Workload và hướng dẫn từ Staging đến Production. Nhóm Cấu hình
Service bao gồm Workload, image, biến/secret và database. Giữ hai ví dụ Passbolt
và Keycloak. Nhóm Xử lý sự cố bao gồm Preview, tiến trình triển khai, truy cập
web và Promote. Mỗi bài thao tác qua UI và giữ đường dẫn mở trực tiếp.
