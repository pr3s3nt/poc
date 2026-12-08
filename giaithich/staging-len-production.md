# Minh họa: đưa một app từ Staging lên Production

Ví dụ dựa trên dịch vụ `acceptance-fleet112` trên Console kind: Staging chạy ở
cụm `poc112-stg`, Production ở cụm `poc112-prd`, giao hàng qua Fleet. Tài liệu
này chỉ để giải thích, không thay thế đặc tả use case.

## 1. Bức tranh tổng thể

```
 ┌──────────────── STAGING ────────────────┐        ┌─────────────── PRODUCTION ──────────────┐
 │ Release 1e86b632  ✔ SUCCEEDED           │        │ Đang chạy: frontend @ bc8cd72e          │
 │ frontend @ sha256:a43d264d...           │        │                                         │
 │ (cấu hình + image đã chạy thật, ổn định)│        │ Cấu hình riêng của Production           │
 └───────────────────┬─────────────────────┘        │ (biến, DB, secret, CPU/RAM...)          │
                     │                              └────────────────────▲────────────────────┘
                     │  "Đưa lên Production"                             │
                     │  = lấy ĐÚNG image digest của release Staging      │
                     │    + ghép với cấu hình riêng của Production ──────┘
                     ▼
              Không build lại, không lấy tag "latest":
              Production chạy đúng bản đã được kiểm chứng ở Staging.
```

Ý chính: **image đi theo release, cấu hình đi theo môi trường.**

## 2. Các bước người dùng thao tác trên Console

```
 [Trang Staging]                 [Xem trước Production]                    [Trang Production]
 ┌──────────────────────┐       ┌───────────────────────────────────┐    ┌─────────────────────────┐
 │ Bản đang chạy        │       │ Nguồn Staging 1e86b632 → Production│   │ Tiến trình triển khai   │
 │ 1e86b632             │ click │ Cụm Fleet: prd                    │    │ ✔ Khóa Environment      │
 │                      ├──────►│                                   │    │ ✔ Lập kế hoạch          │
 │ [Đưa lên Production] │       │ Workload  Image hiện tại  Sau     │    │ ✔ Hạ tầng               │
 └──────────────────────┘       │ frontend  bc8cd72e     a43d264d   │    │ ✔ Render manifest       │
                                │                                   │    │ ✔ Xuất bản Git          │
   (hoặc chọn một release cũ    │ ▸ Chi tiết triển khai             │    │ ✔ Fleet apply           │
    trong "Lịch sử phát hành")  │                                   │    │ ✔ Chờ ổn định           │
                                │ [Quay lại] [Triển khai lên Prod.] ├───►│ SUCCEEDED·RELEASE_READY │
                                └───────────────────────────────────┘    └─────────────────────────┘
```

Nếu Production đã chạy đúng bản đó, màn xem trước báo *"Production đã chạy bản
Staging này. Không có thay đổi để triển khai."* và nút triển khai bị khóa
(issue #115).

## 3. Phía sau: Console ↔ Backend

```
 Browser (Console)                         Backend Orchestrator
 ─────────────────                         ────────────────────
 Bấm "Đưa lên Production"
   POST /environments/production/preview ─►  1. Tìm release Staging nguồn (1e86b632)
        { source: 1e86b632 }                  2. Lấy image digest đã chạy thật
                                              3. Ghép với cấu hình Production
                                              4. Kiểm tra cấu hình thiếu/sai → báo lỗi nếu có
                                              5. Lập kế hoạch: tạo / cập nhật / giữ nguyên
                                              6. Ghim đích: cụm Fleet "prd", tài khoản poc112-prd
           ◄─────────────────────────────────  Trả về: danh sách thay đổi + review + TOKEN

 Bấm "Triển khai lên Production"
   POST /environments/production/deploy ──►  Chỉ chấp nhận nếu TOKEN còn khớp
        { token, sourceOperationId }          (Staging/cấu hình đổi sau khi xem trước
                                               → bắt xem trước lại, tránh triển khai nhầm)
           ◄─────────────────────────────────  SUCCEEDED / FAILED + lịch sử trỏ về 1e86b632
```

Token là "biên nhận" của màn xem trước: thứ bạn thấy chính là thứ sẽ được triển khai.

## 4. Pipeline triển khai thật

```
 ┌───────────────┐   ┌──────────────┐   ┌────────────────────┐   ┌──────────────┐
 │ Khóa          │──►│ Lập kế hoạch │──►│ Hạ tầng (Terraform)│──►│ Chuẩn bị     │
 │ Environment   │   │              │   │ k8s-cluster        │   │ secret       │
 │ (chống chạy   │   │              │   │  └► namespace      │   │ (Vault)      │
 │  song song)   │   │              │   │      └► DB/Redis...│   │              │
 └───────────────┘   └──────────────┘   └────────────────────┘   └──────┬───────┘
                                                                        ▼
 ┌───────────────┐   ┌──────────────┐   ┌────────────────────┐   ┌──────────────┐
 │ Chốt kết quả  │◄──│ Chờ ổn định  │◄──│ Fleet apply        │◄──│ Render       │
 │ SUCCEEDED     │   │ Pod Ready?   │   │ (agent trên cụm    │   │ manifest     │
 │ + ghi lịch sử │   │ có hạn chờ   │   │  prd kéo về & áp)  │   │ → đẩy lên Git│
 └───────────────┘   └──────────────┘   └────────────────────┘   └──────────────┘
```

## 5. Đường đi của manifest qua Fleet

```
  Backend ──push──► Git repo  (…-acceptance-fleet112-deploy-…)
                       │
                       ▼
  ┌─────────── cụm poc112-stg ───────────┐          ┌─────────── cụm poc112-prd ───────────┐
  │ Fleet MANAGER                        │          │ Fleet AGENT                          │
  │  GitRepo "staging"  → cluster local  │          │  nhận bundle Production              │
  │  GitRepo "production" → cluster prd ─┼─────────►│  → helm upgrade                      │
  │                                      │  bundle  │  → Deployment frontend @ a43d264d    │
  │ Staging chạy ngay tại đây            │          │  → Pod Ready ✔                       │
  └──────────────────────────────────────┘          └──────────────────────────────────────┘
```

Agent ở cụm `prd` phải gọi được manager ở cụm `stg`. Nếu kết nối này hỏng
(ví dụ node đổi IP sau khi máy khởi động lại), bundle đứng ở `WaitApplied` và
lượt triển khai bị báo FAILED khi quá hạn chờ sẵn sàng.

## 6. Kết quả sau khi xong

```
             STAGING (không bị đụng tới)          PRODUCTION
             ───────────────────────────          ──────────
 Image       a43d264d                       ═══►  a43d264d   (cùng digest)
 Database    PostgreSQL riêng của Staging         PostgreSQL riêng của Production
 Secret      Vault path Staging                   Vault path Production
 Namespace   …-staging-…                          …-production-…
 Lịch sử     release 1e86b632  ◄──── liên kết ─── "Nguồn: 1e86b632"
```

**Tóm gọn:** chọn release Staging đã chạy tốt → xem trước Production (cùng
image, cấu hình riêng, khóa bằng token) → triển khai (hạ tầng → secret →
manifest → Git → Fleet → chờ Ready) → Production chạy đúng bản đó, Staging giữ
nguyên.
