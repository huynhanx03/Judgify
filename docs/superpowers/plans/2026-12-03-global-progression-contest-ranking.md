# Kế hoạch triển khai Judgify · Schema và ranking toàn cục

> **Superseded:** this is the historical implementation checklist. Its unchecked boxes no longer represent current source state. Use [the 2026-12-05 schema/runtime closeout plan](2026-12-05-schema-runtime-closeout.md) for remaining work. In particular, do not add `public_at`; the approved/current rule derives practice visibility from contest lifecycle.

**Mục tiêu** — một đường chấm, một tiến trình mỗi account, kết quả contest có thể đối soát và bảy top 10 cập nhật lúc nửa đêm.

**Kiến trúc** — PostgreSQL là nguồn trạng thái, JetStream giao việc chấm và sự kiện qua inbox/outbox. Temporal chạy job dựng ranking. Ent/Atlas quản lý schema; cập nhật HTTP, DTO, FE và quyền truy cập trong cùng lát cắt nghiệp vụ.

**Spec** — [Thiết kế và hợp đồng API](../specs/2026-12-03-global-progression-contest-ranking-design.md). Người triển khai có thể dùng superpowers:executing-plans để thực hiện theo checklist.

## Nguyên tắc thực hiện

- Kiểm kê diff đang có trước khi sửa. Problem, Material và Submission đã refactor một phần. Đối chiếu schema, migration, generated code và caller thực tế, không làm lại các thay đổi đã hoàn tất.
- Mỗi mục bắt đầu bằng tình huống thất bại ở handler/usecase/worker sở hữu nghiệp vụ. Chạy test đó trước và sau thay đổi. Dùng PostgreSQL integration cho khóa, thứ tự giao dịch và index. Model/DTO giữ thuần dữ liệu.
- Mỗi lát cắt build được với caller mới trước khi drop schema cũ. Sinh Ent và mocks bằng make generate khi contract đổi. Mỗi migration dùng make migrate-diff name=<ten>, đọc SQL, kiểm tra Atlas checksum. Giữ DDL đặc thù PostgreSQL trong nguồn schema được diff/verify.
- Baseline sạch là đường triển khai dev đã thống nhất. Chỉ áp dụng drop vào DB có dữ liệu sau khi kiểm đếm, đối soát, sao lưu và xác minh đường khôi phục. Không chạy migrate-clean trên migration đã áp dụng như một bước triển khai production.

## 1. Chuyển judge sang run duy nhất

- [ ] Đọc spec Submission trước đó, rà api/internal/{submission,judge,contest,cultivation,ports,infrastructure} và schema submission*.go, judge_spec.go, judge_attempt.go, judgement.go. Liệt kê FK, SQL viết tay, proto/event, cache, admin history và script seed vẫn dùng ID cũ.
- [ ] Qua entry point submit và consumer JetStream: cùng key/cùng hash trả submission cũ, khác hash trả conflict. Submit + run + outbox commit cùng nhau. Retry dùng run cũ, worker chỉ hoàn tất bằng epoch hiện tại. Rejudge tạo run mới; kết quả từ worker cũ đến muộn không đổi kết quả hiện hành.
- [ ] Lưu test results và verdict terminal atomically. Thay các đường đọc status/history, score, reward và SSE/WS bằng run ID. Kiểm tra chấm theo test package/version đã pin sau khi upload bản đề mới.
- [ ] Chỉ drop ba bảng judge cũ sau khi luồng solve và contest ở mục 4–6 đã bỏ FK/caller cuối. Regression: worker nhận cùng message hai lần, rejudge, redelivery sau commit và xem kết quả từng testcase.

## 2. Identity, profile và form attribute

- [ ] Sửa api/internal/ent/schema/{user,attribute_definition,user_attribute_value,status}.go, identity/usecase/{profile_schema,public_profile,profile_attributes,attribute_definition}.go, DTO, admin forms và website/modules/profile. Duy trì ID semantics của catalog statuses đã seed.
- [ ] Chuyển profile sang profile_public; đóng hồ sơ chặn profile, danh sách submission và source trực tiếp của người khác. Xóa privacy-version và cache cũ sau khi chuyển consumer. Kiểm tra session cache khi ban/đổi mật khẩu; giữ security_version và audit lý do ban trong transaction.
- [ ] Chuyển định danh field sang UUID ở FE, cache và API. Rà code nhận diện field hệ thống bằng key trước khi bỏ column. Validate required cả khi onboarding và khi xóa giá trị sau đó. Kiểm tra quyền admin/private, user_editable, validation thực ở BE.
- [ ] Test một chuỗi bật hồ sơ → người khác chỉ thấy field public → tắt → link và cache cũ mất quyền. Test riêng đổi ngôn ngữ vẫn nhận đúng attribute và không sửa được key i18n khi update.

## 3. Onboarding sau register/OAuth

- [ ] Sửa api/internal/onboarding, schema onboarding_trait_offer*.go, user_trait.go, cultivation/adapters/driven/db/{trait_offer,user_trait,reward_profile}.go và form onboarding. Tách quyền truy cập của account đang chờ onboarding khỏi account đã hoàn tất; vẫn cho phép quay lại trang chọn.
- [ ] Ràng buộc một offer mỗi user, sinh 1 root + 6 talent; xử lý xung đột concurrent insert bằng đọc offer thắng. Chọn đúng ba talent trong một transaction cùng hoàn tất onboarding. Offer cũ theo pre-session được xử lý dứt điểm ở thời điểm cutover.
- [ ] Bỏ tenant mixin của assignment; user tham gia hai hội vẫn trả đúng cùng bốn trait. Test OAuth và password cùng vào luồng này, refresh hai tab giữ offer, lựa chọn giả/trùng rollback, timeout sau commit trả assignment cũ.
- [ ] Chuyển consumer reward sang dữ kiện chốt ở mục 4 trước khi xóa hai bảng reward profile và chức năng admin thay cả bộ trait.

## 4. First solve và ledger toàn cục

- [ ] Sửa schema user_problem_solve*.go, progression_ledger_entry.go, solve_reward*.go, outbox_event.go và cultivation/adapters/driven/db/{solve_reward,solve_reward_inbox,solve_reward_ledger}.go. Chốt payload solve trước khi đổi producer, version payload nếu phải chạy cùng consumer cũ.
- [ ] Đổi trạng thái theo mọi AC còn hiệu lực của cặp user/problem, khóa cả trường hợp chưa có dòng bằng unique + insert/upsert. Ghi event version tuần tự và dữ kiện thưởng bất biến. Consumer transaction nhận inbox, kiểm version, ghi ledger và cập nhật balances.
- [ ] Cấp +20 với hiệu ứng cũ, sửa catalog cho +30 rồi rejudge mất AC cuối: ledger đảo đúng -20 và âm của từng element/tag/difficulty delta. Nếu còn AC khác thì không trừ. Áp event trùng không cộng hai lần. Tái AC sau reversal được cấp một lần mới.
- [ ] Giao version 2 trước 1, crash sau commit trước ACK, chạy đồng thời với purge outbox. Giữ dữ liệu tới khi consumer xác nhận trong DB; chứng minh worker sửa gap được sau restart. Sau đó mới xóa solve transitions, processed-transitions, FK vào judgement/reward profile và bảng solve cũ.
- [ ] Đổi unique và query user_stats, user_element_exps, user_difficulty_stats, user_tag_stats, cursor, ledger sang scope toàn cục. Với DB có dữ liệu: dedup solve theo user/problem và rebuild theo ledger đã đối soát. Xử lý grant trùng giữa các hội trước khi cutover. Không cộng cơ học các số dư.
- [ ] FindProblems lọc quyền trước, lấy solved cho toàn trang trong một batch hoặc EXISTS. Hai user đọc chung cache đề thấy dấu tick riêng. Chi phí DB không tăng theo số bài trên trang.

## 5. Ownership và vòng đời contest

- [ ] Sửa api/internal/{tenant,problem,material,contest,authctx,tenantctx}. Rà raw SQL, composite FK, RLS, Casbin, cache key, generated ownership hooks trước khi bỏ tenant ở bảng con. Giữ isolation nội dung chưa duyệt/đề thi dù thành tích toàn cục.
- [x] Gộp contest_draft_problems vào contest_problems. Pin problem_version_id khi mở thi. Public practice, test-package lookup và ordinary submission đều loại problem đang gắn với contest draft/upcoming/running; khi contest bị xóa/hủy hoặc kết thúc, problem tự xuất hiện lại. Không thêm `public_at`: release suy ra từ contest lifecycle nên dời lịch không cần đồng bộ timestamp thứ hai. Contest access tiếp tục đọc snapshot đã pin.
- [ ] Thu gọn contests, registrations, transitions theo spec. Map audit/receipt cho lệnh đổi trạng thái. Giữ tính năng admission đang dùng cho tới khi thay được hoặc chủ sản phẩm quyết định ngừng; ghi cụ thể contract nào bị thay trong PR.
- [ ] Test user ngoài hội không xem nội dung chưa duyệt, thí sinh hợp lệ xem qua contest, search/direct link không lộ; hết giờ đề đã duyệt tự xuất hiện, đề archive vẫn ẩn, bài practice từng public vẫn đọc được.

## 6. Standings live và lịch sử rating

- [ ] Chuyển contest/usecase/{admission_commands,contest_orchestrator,registration_commands,standing,rating,rerating}.go và consumer judge sang ngữ cảnh contest_problem_id. Kiểm tra điều kiện nhận bài tại server; ưu tiên job contest, giữ capacity cho practice. Chuyển inbox scoring sang run/version để bỏ consumer cuối của Judgement.
- [ ] Tính score từng bài theo submission nhận hợp lệ và verdict hiệu lực. Trial: sai 2 lần rồi AC phút 35 → 75 phút theo luật đề xuất; CE/system error không phạt. Job hoàn thành ngược thứ tự vẫn cho cùng kết quả. Practice sau giờ thi không vào standings.
- [ ] Bỏ freeze và JSON trùng sau khi FE đọc per-problem results. Đóng nhận bài và finalize là hai bước. Nộp ngay trước giờ đóng, được AC sau giờ đóng vẫn tính. Quyền xem source giữa hai người sau contest vẫn yêu cầu profile public và đã giải Problem.
- [ ] Xây chuỗi áp rating chung theo contest đã chốt và khóa writer để hai kỳ không cập nhật cùng một rating cũ. Ghi kết quả trước/sau cùng giao dịch; retry finalize không áp hai lần. Test hai kỳ kết thúc cùng giờ, kỳ trước còn run chờ, đồng hạng 1,1,3 và rating ban đầu 1200. Giữ lịch sử hiển thị tại profile, kiểm tra correction/rerating của hai kỳ liên tiếp. Contest standings vẫn live khi Temporal ranking dừng.

## 7. Top 10 và publish atomic

- [ ] Thêm schema ranking_entries theo spec. Kiểm DDL PostgreSQL thật: PK (board,position), CHECK, FK, UNIQUE deferred theo board/user, timestamp. Thêm source indexes, khóa catalog mapping năm hệ, đối chiếu seed bằng truy vấn DB. Kiểm tra EXPLAIN (ANALYZE, BUFFERS) với dữ liệu đủ lớn; account bị loại nhiều có thể khiến query đọc hơn 10 ứng viên.
- [ ] Thay ranking_projection.go bằng repository đọc/ghi slot của cultivation. Định nghĩa FindRankings(ctx, board) cho API và RefreshRankings(ctx, scheduledDay) cho activity. Lấy top 10 trong transaction snapshot nhất quán; tranh chấp snapshot/serialize thì retry cả transaction. Hai writer được serialize trước khi publish; writer đọc lại watermark sau khi giành quyền ghi.
- [ ] Mở rộng CHECK command_receipt_type_closed và command_receipt_expiry_policy trong api/internal/ent/schema/command_receipt.go theo spec. Dùng command_receipts của hệ thống, scope global, idempotency UUID xác định theo ngày lịch; không liên kết JWT/actor. Duy trì kỳ đã publish gần nhất ngay cả khi kết quả rỗng. Mỗi kỳ chạm timestamp của từng slot còn lại, giữ created_at, xóa vị trí thừa. Receipt cùng transaction. Chạy lại cùng kỳ hoặc kỳ cũ không ghi đè.
- [ ] PostgreSQL integration: 12 ứng viên có tie ở biên → đúng 10 theo user_id; A/B đổi chỗ; 10 xuống 8 rồi 0; crash trước commit; retry sau commit; hai reader chỉ thấy trước hoặc sau publish. Bảy board tổng cộng tối đa 70 dòng.

## 8. Temporal, HTTP và FE

- [ ] Wire Temporal client/worker bằng DI tại api/internal/infrastructure/{configuration,composition,worker}; tái sử dụng adapter Temporal hiện có của go-common. Cấu hình endpoint, namespace, queue và bật worker theo môi trường. Ensure schedule bằng ID ổn định qua nhiều pod, timezone Asia/Ho_Chi_Minh, cron 0 0 * * *, overlap Skip, retry/backoff hữu hạn. Dùng scheduled time ổn định khi workflow retry, bootstrap qua cùng workflow. Alert khi publish trễ quá một chu kỳ.
- [ ] Thay api/internal/cultivation/{domain,usecase}/ranking.go, adapters/driver/http/ranking.go, ports/cultivation.go và website/services/ranking.service.ts cùng caller. POST /rankings/find nhận board số; enum Go/TS dùng giá trị 1..7 cố định. Không đưa updated_at vào response hoặc UI; FE chỉ hiển thị top 10. Rút query xuống một board và join username. Bỏ page, cursor, reconciliation/privacy admin cũ khi đã chuyển tất cả caller.
- [ ] Test qua HTTP và service FE: board 6 đúng top Hỏa, board ngoài tập và string bị từ chối, empty list hợp lệ, private profile vẫn có điểm nhưng không mở được chi tiết, user suspended/deleted bị ẩn ngay. Xác nhận mọi nhãn board dịch được.
- [ ] Chạy một lượt bootstrap trên môi trường tích hợp, kiểm khi API và Temporal worker restart quanh 00:00, kiểm schedule không nhân bản. Đối chiếu điểm của cả bảy bảng với query độc lập trên nguồn.

## 9. Kiểm chứng và cutover

- [ ] Trước contract/drop: so sánh solve, balances theo từng loại delta, số contest/user, rank/penalty và lịch sử rating với fixture đã biết. Đọc ranking cũ để đối chiếu hai board có sẵn; năm board hệ đối chiếu user_element_exps. Đừng xóa SQL migration lịch sử chỉ vì rg còn thấy tên cũ.
- [ ] Tìm các identifier bị bỏ trong mã chạy, tests, SQL và website. Chạy make generate, make verify-generated, make verify-migrations, make verify-database-baseline, make test-unit, make test-integration, make test-race, make test-frontend, make verify-contracts. Ghi nhận riêng bước cần PostgreSQL/NATS/Temporal thật. Thành công khi schema từ DB sạch khớp generated client và suite chạy qua đường nghiệp vụ mới.
- [ ] Rollout DB có dữ liệu: thêm schema → chuyển/backfill theo mốc outbox → dừng ngắn writer cũ, drain hoặc chuyển đổi message còn trong JetStream → đối soát → đổi writer/readers → quan sát → drop sau cửa sổ rollback. Trước drop có thể quay reader và binary cũ khi dữ liệu tương thích; sau drop cần bản sao đã kiểm thử hoặc forward fix. Baseline dev sạch chỉ cần migrate, seed catalog và chạy bootstrap ranking.
