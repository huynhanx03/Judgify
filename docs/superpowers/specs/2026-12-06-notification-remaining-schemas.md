# Judgify · Notification và các schema còn lại

Phạm vi là đợt review sau schema closeout ngày 05/12. Quyết định mới nhất thay thế thiết kế campaign giao riêng cho từng recipient. Mục tiêu là phát một lần cho cả audience, giữ badge chính xác và đo số người xem/click duy nhất.

## Bảy bảng đích

| Bảng | Dữ liệu và trách nhiệm |
|---|---|
| Notification | Một thông báo cá nhân: id, user_id, type, category, source_event_id, title_key, body_key, params, action_path, created_at, read_at. Giữ version nếu dùng cho mutation/realtime. Unique (user_id, source_event_id, type). Chỉ có nội dung cá nhân nên bỏ content_kind và campaign_revision_id. Bỏ expires_at, archived_at cùng hành vi archive. |
| NotificationInboxState | user_id, unread_count, version, updated_at. Một dòng khóa theo account. unread_count chỉ đếm notification cá nhân chưa đọc. |
| NotificationPreference | user_id, category, in_app và metadata phục vụ cập nhật đồng thời. Một setting theo account/category. |
| NotificationCampaign | id, current_version_id, version, status, scheduled_for, published_at, created_by, created_at, updated_at. Dùng status số cho draft/scheduled/published/cancelled. version tăng khi sửa để chặn ghi đè. Scope phát gắn với campaign theo quyền hiện có. |
| NotificationCampaignVersion | id, campaign_id, nội dung admin (title, body_markdown), action_path, category, quy tắc audience, tác giả, thời điểm tạo, tham chiếu render có kiểm tra toàn vẹn. Version nội dung bất biến; sửa nội dung tạo bản mới. Giữ số thứ tự nếu UI cần. FK phải chứng minh current_version thuộc đúng campaign. |
| NotificationCampaignInteraction | campaign_id, user_id, type SMALLINT, occurred_at. Khóa chính ghép (campaign_id, user_id, type); CHECK type IN (0,1). 0 = view, 1 = click, enum tương ứng trong Go. Thời điểm đầu do server ghi, retry không đổi. |
| NotificationCampaignStats | campaign_id làm PK/FK, viewer_count, clicker_count kiểu bigint không âm. Dòng thiếu được đọc thành 0 qua LEFT JOIN. Dữ liệu dẫn xuất từ interaction, có thể dựng lại. |

Quyền sở hữu là của account với hộp thư và preference. Khi thay mixin tenant ở bảng con, scope đọc/ghi phải được chứng minh từ user và campaign gốc. Việc gộp inbox không cấp thêm quyền xem campaign hoặc tài nguyên đích.

## Notification cá nhân và badge

Lời mời tông môn/nhóm dùng deep link đến trang lời mời. Bảng invitation quyết định còn hạn, đã chấp nhận hay hết hạn. Notification giữ lịch sử cho tới khi chính sách retention dọn dữ liệu.

Mọi mutation khóa cùng dòng inbox trước khi sửa notification. Trong một transaction: insert mới +1, đọc lần đầu −1, retry +0, đánh dấu đọc hết phần cá nhân về 0. Dọn dòng còn unread phải trừ đúng số dòng thực xóa. Ghi realtime/outbox sau quyết định thay đổi, cùng transaction khi cần bền vững. Giữ unique nghiệp vụ và inbox của consumer theo hợp đồng hiện tại. Đọc badge cá nhân bằng PK; COUNT chỉ cho backfill/đối soát.

Badge tổng = unread_count cá nhân + số campaign đang hiển thị, đủ điều kiện, chưa có interaction view của account. Giới hạn tập campaign được truy vấn bằng scope, status, thời gian publish và chính sách giữ lịch sử đã cấu hình; không mặc định tự hết hạn notification. Cùng predicate cho list, badge, mark-all và interaction. Đánh dấu đọc tất cả không sinh view giả. Để hỗ trợ nút này cho cả hai nguồn, đề xuất thêm mốc campaign đã đánh dấu đọc trong InboxState. Chỉ campaign đã publish và hiển thị tại snapshot thao tác được coi là đã đọc; chọn cursor theo thứ tự publish đã commit, kiểm tra race với publish và thay đổi eligibility trước khi dùng watermark. Nếu eligibility động không biểu diễn đúng bằng watermark thì ghi trạng thái đọc riêng theo nhu cầu, không dùng type view cho thao tác này.

## Phát campaign và lịch

- Audience ban đầu: tất cả account hợp lệ trong scope, hoặc cohort A/B xác định bằng hash ổn định của experiment_id và user_id. Ghim thuật toán, seed/cohort range vào version. Mặc định account phải tồn tại khi publish. Áp dụng quyền truy cập hiện tại và preference; không nhân bản danh sách thành viên.
- Preview là ước tính; popup FE gửi expected_version và idempotency key. BE kiểm quyền, khóa campaign, ghi scheduled_for (UTC), tăng version và append outbox trong cùng transaction. Xóa Confirmation, nonce và dry-run TTL; bỏ ExplicitUser, Recipient và API/report tương ứng. Audit giữ dấu vết admin.
- Một Temporal workflow có ID ổn định cho mỗi campaign. Relay outbox dùng cơ chế khởi chạy/báo thay đổi idempotent. Gửi ngay bỏ qua thời gian chờ. Sửa giờ, sửa nội dung và hủy báo workflow đọc trạng thái mới; version cũ không được phục hồi timer cũ. Khi timer thức, activity chuyển scheduled → published có điều kiện đúng version và tới giờ theo DB. Retry sau commit trả kết quả cũ. Workflow nhận thấy version đã đổi phải tiếp tục với lịch mới, không kết thúc sớm. Không chạy thêm Operation.NotBefore như scheduler thứ hai.
- Trước publish được sửa; sau publish khóa version. Campaign giữ một con trỏ nội dung. Loại bốn field scheduled_render_* / checksum đã lặp khi FK version → source/artifact chứng minh đúng nội dung đã duyệt. Giữ ContentRenderSource và ContentRenderArtifact.
- Sau publish, inbox ghép cá nhân và campaign theo thời gian, có tie-break ổn định theo loại và ID để phân trang. SSE/WS có thể báo làm mới theo topic được phép; reconnect đọc lại dữ liệu chuẩn. Không tạo N notification, N outbox event hay N inbox state lúc phát cho N account.

## View, click và báo cáo

FE gửi view khi item thực sự vào viewport, click khi bấm deep link. Server lấy user từ principal và kiểm tra campaign đủ điều kiện. Insert ON CONFLICT DO NOTHING. Click tới trước view thì tạo cả hai trong cùng transaction. Hai thiết bị, request giao lại hoặc click lần hai vẫn chỉ sinh một dòng mỗi loại. Xem chi tiết ai đã tương tác là quyền quản trị có phân trang. Dashboard đọc Stats. Tổng hợp theo lô cho campaign có thay đổi; ghi lại số tuyệt đối theo snapshot, serialize các lượt tổng hợp cùng campaign để retry hoặc batch cũ không làm lùi số. Index đọc chi tiết theo (campaign_id, type, occurred_at, user_id) nếu query plan cần. Không tăng đồng bộ một hàng thống kê nóng cho mỗi lượt xem.

## Các schema khác đã duyệt

| Cụm | Quyết định |
|---|---|
| ContentRenderSource / Artifact | Giữ registry nguồn, checksum, HTML đã xử lý và liên kết tới đúng version. |
| RealtimeEvent / RealtimeCursorState | Giữ replay SSE/WS và cursor. Outbox là luồng phát nội bộ, không gộp hai bảng này vào outbox. |
| CheckerProfile, RuntimeProfile, JudgeWorkerInstance, JudgeWorkerCapability, ActivatedJudgeCapability | Giữ checker/version/checksum, boot identity, heartbeat, capacity và bằng chứng activation. FK ghép giữ đúng boot đã kiểm tra. |
| I18nTranslation, FederatedIdentity | Giữ mixin dịch của go-common và ràng buộc account/provider hiện có. |
| CasbinRule, AuthorizationState | Giữ mixin Casbin. RevisionMixin đã ở go-common/pkg/security/authorization/ent và Judgify đang dùng. Transaction sửa policy, updated_by, audit/outbox và reconciler đa pod do app sở hữu. |
