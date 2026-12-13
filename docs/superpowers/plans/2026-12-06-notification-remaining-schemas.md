# Notification và các schema còn lại · Implementation Plan

> Thực hiện từng mục với superpowers:executing-plans. Checklist ghi nhận kết quả khi triển khai.

**Goal:** Chuyển notification sang bảy bảng theo [spec đã chốt](../specs/2026-12-06-notification-remaining-schemas.md). **Architecture:** PostgreSQL giữ inbox, phiên bản và interaction. Outbox chuyển ý định sang Temporal; workflow điều khiển thời gian, API ghép inbox khi đọc. **Tech stack:** Ent, PostgreSQL, go-common, Temporal, Go, FE hiện tại.

## Global Constraints

Model/DTO thuần dữ liệu, business logic ở usecase. Kiểm thử từ entry point sở hữu hành vi. Tôn trọng worktree đang sửa và migration đã phát hành. Không tạo dòng cho mỗi người tại lúc publish. Giữ biên quyền tenant/account; số type 0/1 ổn định giữa DB, API và FE.

## Review Focus

Đọc tất cả đồng thời với insert; hai tab gửi click trước view; timer cũ thức đúng lúc đổi lịch; người dùng ngoài scope đoán ID; batch thống kê cũ chạy lại sau batch mới. Mỗi tình huống có bước kiểm tra bên dưới.

## Trình tự triển khai

- [x] **1 · Chốt baseline và chuyển dữ liệu.** Kiểm kê Ent, raw DDL, migration, generated code, worker registrations và FE contract. Checkout được xác nhận dùng DB mới nên không cần backfill dữ liệu legacy; chỉ sửa closeout migration chưa phát hành, giữ các foundation migrations. Migration inventory/hash được kiểm tra.
- [x] **2 · Inbox cá nhân.** Đã chuyển inbox và trạng thái badge sang `NotificationInboxState`, giữ cập nhật delta theo dòng thực đổi trong transaction và dedup từ outbox; luồng invitation giữ deep link. Unit suite và behavior tests pass.
- [x] **3 · Campaign/version.** Campaign dùng version bất biến, scope tenant, idempotency/expected version và Temporal schedule; bỏ confirmation, explicit-user, recipient fanout. API/FE contracts được chuyển và unit suite pass.
- [x] **4 · Temporal.** Đã wire workflow/activity và outbox signal theo workflow ID ổn định; publish kiểm tra campaign/version/schedule hiện hành, stale timer không publish bản cũ. Workflow/route tests pass. Chạy integration Temporal/PostgreSQL chưa thực hiện vì Docker daemon không khả dụng trong môi trường này.
- [x] **5 · Inbox campaign và interaction.** Audience được tính khi đọc, interaction unique theo campaign/user/type, không nhận user ID từ client; inbox/badge/detail và authorization được chuyển. Unit suite pass.
- [x] **6 · Stats và admin.** Stats là projection rebuildable; interaction mới ghi outbox cùng transaction, Temporal gom tín hiệu theo campaign rồi refresh số tuyệt đối từ interaction. Duplicate interaction không phát event refresh. Usecase, route và workflow behavior tests pass. EXPLAIN ANALYZE cần PostgreSQL integration và chưa chạy do Docker daemon không khả dụng.
- [x] **7 · FE và dọn contract cũ.** Composer, inbox, badge, interactions, timezone/schedule và stats dùng contracts mới. `npm run typecheck` và `npm test -- --reporter=dot` pass (157 tests).
- [x] **8 · Closeout.** Gỡ schema/contract cũ, generate Ent, cập nhật closeout baseline, inventory và Atlas checksum; `scripts/verify/migrations.sh --check`, Go quality, Go unit suite và `git diff --check` pass. Docker integration là kiểm tra còn thiếu do môi trường.

Bằng chứng nghiệm thu: migrate được, badge khớp DB khi retry/cạnh tranh, lịch mới thắng timer cũ, stats khớp interaction, không phát sinh ghi theo số account lúc publish, các biên auth/render/worker/replay còn hoạt động.
