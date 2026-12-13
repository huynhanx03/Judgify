# Judgify · Thành tích toàn cục, contest và bảy BXH hằng ngày

> **Implementation erratum:** for the remaining implementation, use [the 2026-12-05 schema/runtime closeout spec](2026-12-05-schema-runtime-closeout-design.md). It reconciles approved decisions with the current source tree. The contest-only problem visibility rule is derived from active contest lifecycle; do not add `public_at` or maintain a second release timestamp.

## Kết quả người dùng thấy

Một account có một bộ trait, một lịch sử giải bài, một tổng EXP và một rating. Rời hoặc gia nhập tông môn giữ nguyên toàn bộ thành tích. Hồ sơ có công tắc công khai. Bảng điểm contest thay đổi sau mỗi kết quả chính thức. Bảy BXH cá nhân hiển thị top 10 của lần cập nhật ban đêm gần nhất. User vẫn thấy điểm mới trên hồ sơ ngay sau khi reward được áp dụng.

Tài liệu này tiếp nối các thiết kế Problem, Material, JetStream và Submission đã có. Giữ lịch sử phiên bản nội dung để rollback và bộ test bất biến trên object storage. Phần dưới thay thế phạm vi tenant của thành tích, privacy của ranking và mô hình contest trước đây. Phần Notification, hạ tầng render dùng chung và credential độc lập giữ phạm vi riêng.

## Schema đích và quyền sở hữu

| Nhóm | Giữ hoặc đổi | Bỏ sau khi chuyển hết consumer |
|---|---|---|
| Identity | users giữ username, status_id, security_version, profile_public và mixin ID/time/soft-delete. Mặc định hồ sơ mới riêng tư. Admin ban qua status và ghi audit cùng transaction. Giữ auth_sessions, auth_refresh_tokens, challenge và kiểm tra version khi xác thực. | profile_visibility, profile_visibility_version, profile_visibility_updated_at, suspended_at, suspension_reason sau khi chuyển audit và contract |
| Attribute | attribute_definitions giữ id, kind, data_type, required, label, description, visibility, user_editable, display_order, status_id, validation. user_attribute_values giữ cặp user_id/attribute_id và value. Create cho chọn key i18n, update chỉ sửa bản dịch. | key nghiệp vụ sau khi form, cache, audit và field hệ thống chuyển sang ID ổn định; required_on_onboarding đổi tên required |
| Onboarding | Một offer đang mở cho mỗi user_id, root_trait_id và sáu talent_ids có thứ tự. user_traits toàn cục với unique (user_id, trait_id). | Bảng con talent của offer, schema pre-session của offer, user_reward_profile_revisions, user_reward_profile_traits |
| Judge | submissions lưu hành động, source, idempotency_key, request_hash. submission_runs giữ trạng thái, version đề, runtime, lease epoch, kết quả. submission_test_results theo run và số thứ tự test. | JudgeSpec, JudgeAttempt, Judgement, các FK và cột verdict/generation trùng trên submission |
| Tiến trình | user_problem_solves unique (user_id, problem_id), trạng thái hiện tại, active_run_id, solve version và thời điểm giải. progression_ledger_entries append-only. user_stats unique user_id; user_element_exps, user_difficulty_stats, user_tag_stats unique theo user và ID danh mục. | user_solved_problems, tenant_id trên các bảng thành tích. Xóa transition và processed-transition sau khi đáp ứng hợp đồng replay bên dưới |
| Tông môn | Giữ organization, membership, invitation và role. Problem, Material hoặc Contest có thể tham chiếu organization_id nullable để ghi đơn vị sở hữu. Nội dung hệ thống được phép thiếu hội. Bài hội tạo cần admin duyệt trước phát hành. | Cột tenant lặp trên bảng con sau khi thay FK, index, SQL, policy và kiểm tra quyền theo chủ sở hữu gốc |
| Contest | contests, contest_problems, contest_registrations, contest_problem_results, contest_standings, kết quả rating từng user từng kỳ. Một đường chấm cho practice và contest. | draft problems, phần freeze, JSON kết quả từng bài trùng, transition riêng sau khi thay audit và idempotency |
| BXH | ranking_entries toàn cục. user_stats và user_element_exps cung cấp điểm. | cultivation_ranking_projections, ranking_states, ranking_privacy_changes và các lệnh reconcile chuyên cho projection cũ sau khi chuyển UI/API |

Enum board và các discriminator mới thuộc sở hữu code dùng số nguyên tường minh ở wire/DB. Các status dùng catalog statuses(id, name, description) theo spec Submission; ID catalog đã sinh được resolve qua contract hiện có. UUID, key i18n, username và nội dung là dữ liệu văn bản. Kiểm tra tập trạng thái hợp lệ theo từng domain.

## Profile và onboarding

Chính chủ được xem dữ liệu cá nhân được phép. Người ngoài chỉ mở trang chi tiết và danh sách submission của user khi profile_public bật, và chỉ thấy attribute public. Field admin yêu cầu quyền quản trị. Bảng thi đấu vẫn hiển thị username và điểm của tài khoản đủ điều kiện. Đọc source của người khác qua link trực tiếp cũng phải qua policy gồm quyền xem đề, đã giải, hồ sơ công khai và đã hết giờ thi đối với bài nộp chính thức. Chuyển tài khoản hiện có sang bool phải bảo toàn lựa chọn riêng tư; khi đóng hồ sơ, loại bản public đã cache.

Password hoặc OAuth tạo account rồi mới tung. Khi hai tab tung đồng thời, unique user_id bảo đảm trả cùng một offer đã commit. Khóa offer khi chọn; validate một root, ba talent khác nhau nằm trong sáu ID đã cấp. Ghi bốn assignment và trạng thái hoàn tất trong cùng transaction rồi xóa offer. Retry sau commit trả bộ trait đã chọn. Trait được archive trong lúc user đang chọn cần giữ bản catalog có thể đọc để hoàn tất offer đã cấp. Phiên đầu chỉ hỗ trợ chọn một lần; thay một trait trong tương lai chỉ ảnh hưởng lần cấp thưởng mới.

## Submission, solve và hoàn điểm

Giữ hợp đồng chi tiết ở [spec Submission](2026-12-03-submission-status-i18n-design.md). Retry worker giữ nguyên run và version. Rejudge rõ ràng tạo run mới theo version Problem mới nhất đã publish. Chấm chính thức lần đầu dùng version đề chốt cho contest. Mỗi lần ghi kết quả phải kiểm tra epoch và run còn hiệu lực; kết quả cũ đến muộn không ghi đè run mới. Ghi kết quả từng test, trạng thái cuối và sự kiện cập nhật cùng transaction. SSE/WS đọc trạng thái sau commit.

Khi đổi trạng thái solve, khóa cặp user/problem; chỉ khi mất AC cuối cùng mới đảo reward. Ghi solve và outbox cùng transaction. Event mang solve_id, version, event_id, user/problem, loại thay đổi, run làm căn cứ và dữ kiện thưởng bất biến tại thời điểm giải. Giải lại sau khi đã đảo tạo một grant mới. Đổi run làm căn cứ nhưng vẫn còn AC không cấp thêm thưởng.

Consumer ghi inbox, cursor, ledger và các số dư/thống kê cùng transaction. Ledger lưu delta thật theo EXP/element/difficulty/tag, nguồn grant và reversed_entry_id unique. Bonus cũ +20 và catalog mới +30 phải đảo đúng -20, kể cả sau khi xóa reward profile. Dùng unique (solve_id, version) cho hiệu lực nghiệp vụ và event_id cho lần giao. Khi thiếu version, giữ cursor ở version trước, đọc lại event thiếu theo aggregate/version rồi áp tuần tự. Outbox phải giữ payload solve chưa được cursor xác nhận; job xóa payload kiểm tra watermark này. Sau khi đã xác nhận, ledger là nguồn đối soát tiền điểm. Nếu cần rebuild toàn bộ lịch sử solve sau khi purge thì cần kho lịch sử riêng; phiên này chỉ cam kết phục hồi phần chưa áp và đối soát giao dịch đã áp.

FindProblems lấy solve cho cả trang sau bước lọc quyền và cache danh sách chung. Không cache dấu tick của user A vào response chung của user B.

## Contest, phát hành đề và rating

| Bảng | Field nghiệp vụ tối thiểu |
|---|---|
| contests | id, organization_id nullable, author_id, title, description, starts_at, ends_at, status_id, rated |
| contest_problems | contest_id, problem_id, position, points, problem_version_id; unique theo vị trí và theo đề trong kỳ |
| contest_registrations | contest_id, user_id, created_at; unique theo cặp |
| contest_problem_results | contest_problem_id, user_id, score, wrong_attempts, accepted_at |
| contest_standings | contest_id, user_id, score, penalty_seconds, last_accepted_at, final_rank |
| lịch sử rating chính thức | contest_id, user_id, rating_before, rating_after; giữ liên kết run có hiệu lực nếu rerating. Hạng đọc từ kết quả đã chốt. |

Lưu ngữ cảnh thi chính thức trên submission bằng contest_problem_id nullable, xác thực problem tương ứng khi nhận bài. Điểm dùng thời gian server nhận submission. Trong contest đã mở, khóa tập đề/version/điểm. Thí sinh được đọc đề qua contest; practice, search, cache và link trực tiếp cùng tuân thủ thời gian phát hành. Đề mới chưa duyệt hoặc archive vẫn ẩn. Dùng public_at cho thời điểm mở practice; dời/hủy lịch phải cập nhật đề riêng cho kỳ đó cùng transaction. Đề từng public giữ nguyên quyền đọc cũ.

Worker ưu tiên job thi nhưng dành công suất cho practice. Cùng handler, lease, giới hạn và sandbox. Không freeze. Mặc định đề xuất AC lấy đủ điểm bài, mỗi WA trước AC thêm 20 phút; CE và lỗi hệ thống không phạt. Xếp tổng điểm giảm, penalty tăng, thời điểm AC cuối sớm hơn. Thí sinh bằng nhau ở cả ba tiêu chí cùng hạng, user_id ổn định thứ tự hiển thị. Lưu một kết quả mỗi người mỗi bài, tính lại theo thứ tự nhận submission khi rejudge hoặc worker trả kết quả lệch thứ tự.

Hết giờ thì dừng nhận bài thi, đợi các run chính thức đã nhận trả kết quả rồi mới chốt standings/rating. Áp rating theo thứ tự contest toàn hệ thống, mỗi kỳ chỉ có một kết quả chính thức cho mỗi user. Giữ công cụ sửa kết quả/rerating đang hoạt động cho tới khi chuyển được chuỗi rating toàn cục và chứng minh tính lại các kỳ sau. Announcement/clarification đang cung cấp nghiệp vụ độc lập, vẫn giữ. Audit chung và command_receipts thay thế phần lịch sử lệnh trên hai bảng contest transitions.

### Quy ước triển khai contest đề xuất

Giữ thuật toán ở api/internal/contest/usecase/rating_algorithm.go và giá trị khởi điểm 1200. Điểm phạt tính bằng giây, cộng riêng từng bài đã AC: số giây từ lúc bắt đầu đến lúc nhận bài AC đầu tiên cộng 1200 giây mỗi lần sai trước đó. WA, TLE, MLE và runtime error của thí sinh tính sai; CE và lỗi hạ tầng không tính. Ánh xạ rõ mọi verdict terminal khác trước khi bật scoring. Bài chưa AC đóng góp 0 penalty. Hòa toàn bộ tiêu chí dùng hạng 1,1,3. Đề xuất sắp các kỳ rated theo (ends_at UTC, contest_id), cố định thứ tự khi đóng nhận bài. Kỳ sau chờ kỳ trước chốt hoặc bị hủy/unrated; bảng thi live vẫn hoạt động trong lúc chờ. Correction chạy lại từ kỳ bị ảnh hưởng.

## Bảy bảng xếp hạng, tối đa 70 dòng

| board SMALLINT | 1 | 2 | 3 | 4 | 5 | 6 | 7 |
|---|---|---|---|---|---|---|---|
| Ý nghĩa | Tổng EXP | Rating | Kim | Mộc | Thủy | Hỏa | Thổ |

ranking_entries(board, position, user_id, score, created_at, updated_at). Khóa chính (board, position), CHECK board 1..7, position 1..10, FK user_id. UNIQUE (board,user_id) DEFERRABLE INITIALLY DEFERRED cho hai người đổi chỗ trong một transaction. Ent cần mapping tương thích khóa kép; nếu generator hiện tại cần id, dùng repository SQL cho bảng này và đưa DDL vào nguồn Atlas diff để giữ nguyên PK đã duyệt.

POST /rankings/find nhận {"board":6}, trả {board, items:[{position,user_id,username,score}]}. Thiếu board, ngoài 1..7 hoặc gửi tên kiểu string trả lỗi validation theo apperr. Không có updated_at trong response, không có phân trang và không có endpoint tìm hạng cá nhân. Bảng rỗng trả items rỗng. FE chỉ render danh sách top 10. Chỉ hiện account active còn tồn tại; ban/xóa giữa hai lượt refresh thì lọc ngay khi đọc, chấp nhận tạm ít hơn mười vị trí.

Một Temporal Schedule ổn định lúc 00:00 Asia/Ho_Chi_Minh, overlap Skip. Workflow chỉ điều phối; Activity mở transaction PostgreSQL với snapshot nhất quán, lấy top 10 theo score DESC, user_id ASC. Các hệ chỉ nhận EXP dương, ánh xạ năm catalog ID cố định qua seed/lookup code thay vì tên i18n. Index nguồn (total_exp DESC,user_id), (rating DESC,user_id), (element_id,exp DESC,user_id). Lọc user hợp lệ trước LIMIT. Một activity upsert theo vị trí, giữ created_at của slot còn tồn tại, cập nhật cùng updated_at cho tất cả slot kể cả khi top không đổi, xóa slot thừa rồi commit. Mọi người đọc một bản hoàn chỉnh.

Dùng kỳ chạy theo ngày local từ workflow. Chống retry sau commit và xử lý cả bảy bảng rỗng bằng receipt bền vững unique theo operation/ngày, ghi cùng transaction. Mở rộng allowlist và expiry policy của command_receipts cho ranking.refresh.v1. Scope hệ thống, scope_id là ngày local YYYY-MM-DD, UUID xác định từ ngày đó, result_payload lưu số slot, không có audit_id hoặc expires_at. Mỗi ngày giữ một receipt nhỏ, kể cả kỳ rỗng. Tra ngày lớn nhất theo scope để bỏ lượt cũ. Serialize publish, bỏ lượt cũ đến sau kỳ mới; retention của receipt phải dài hơn cửa sổ retry/catch-up. Lỗi trước commit giữ bản cũ. Bootstrap chạy cùng workflow một lần. Lỗi kéo dài xem status Temporal, log kỳ và số slot từng board. Không thêm bảng snapshots, cache Redis hay cập nhật ranking trên đường nộp bài.
