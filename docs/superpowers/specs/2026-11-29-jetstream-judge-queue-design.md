# NATS JetStream cho hàng đợi chấm bài

**Trạng thái: Draft, chờ duyệt.** Đây là tài liệu thiết kế; chưa có thay đổi code hay migration.

## Mục tiêu

Chuyển backlog chấm bài từ PostgreSQL `judge_jobs` sang NATS JetStream để nhiều worker/pod cùng lấy việc từ một hàng đợi bền vững. Sau khi chuyển, xóa bảng `judge_jobs` và các phần code chỉ phục vụ hàng đợi PostgreSQL.

PostgreSQL vẫn giữ nguồn trạng thái nghiệp vụ: submission, judge specification bất biến, lịch sử từng lần chạy, kết quả, lease/fencing và outbox. JetStream là nguồn backlog và phân phối message, không phải nguồn duy nhất để trả lời submission đang ở trạng thái nào.

## Bối cảnh hiện tại

`judge_jobs` hiện vừa là hàng đợi vừa giữ nhiều trách nhiệm:

- trạng thái ready, leased, retry-wait, done, cancelled, dead;
- lane, priority, số lần retry tối đa và thời điểm được chạy;
- lease owner, token hash, hạn lease và heartbeat;
- bộ chọn job theo lane, năng lực worker, giới hạn toàn cục và giới hạn theo user;
- số liệu hàng đợi cho trang vận hành;
- khóa liên kết giữa `judge_attempts`, `judge_specs`, rejudge và cancellation.

Vì vậy chỉ xóa bảng rồi thêm consumer NATS là chưa đủ. Các trách nhiệm này phải được phân về đúng nơi: backlog sang JetStream; trạng thái submission và attempt sang các bảng nghiệp vụ; bộ giới hạn worker sang consumer pull cùng transaction claim; retry có thời hạn lưu ở attempt; số liệu hàng đợi đọc từ broker và attempt.

Hiện Judgify dùng outbox PostgreSQL cho sự kiện, nhưng nhánh reward-delivery vẫn khởi tạo Forge cục bộ. Go-common chưa có JetStream adapter; package `consumer`, `outbox` và `inbox` đã cung cấp các hợp đồng dùng chung để xây adapter đó.

## Các phương án đã cân nhắc

1. **Giữ `judge_jobs` làm nguồn queue.** PostgreSQL `SKIP LOCKED` và lease hiện tại xử lý được nhiều worker, nhưng không đạt mục tiêu chuyển backlog sang broker phân tán; không chọn.
2. **JetStream làm queue, PostgreSQL giữ attempt và trạng thái nghiệp vụ.** Outbox ghi ý định phát message cùng transaction nhận/rejudge; worker nhận message từ durable pull consumer rồi claim một attempt có fencing trong PostgreSQL. Đây là phương án được chọn.
3. **Dùng NATS KV/Redis để giữ job hoặc lease.** Tạo thêm một nguồn trạng thái cho retry, cancellation và fencing, trong khi JetStream đã là message store. Không chọn; NATS KV và cache không nằm trong scope.

## Phạm vi

- Thêm adapter NATS JetStream cho hợp đồng MQ/outbox dùng chung trong go-common; dùng `pkg/mq/consumer`, `pkg/mq/outbox` và `pkg/mq/inbox` thay vì để Judgify phụ thuộc API riêng của NATS ở các use case.
- Chuyển các luồng Judgify hiện đang dùng Forge sang NATS, gồm durable reward-delivery; gỡ Forge khỏi go-common và Judgify sau cutover.
- Tạo queue dispatch bền vững cho judge jobs; bỏ entity, repository, SQL query, test và migration phụ thuộc `judge_jobs`.
- Giữ PostgreSQL làm nguồn chuẩn cho aggregate submission, specification thực thi, attempts, kết quả, audit và outbox.
- Dùng Inbox cho consumer có thể hoàn tất hiệu ứng DB trong một transaction ngắn. Không bọc toàn bộ thời gian chạy sandbox trong một transaction Inbox.
- Cấu hình NATS local trong hạ tầng Judgify; production stream và quyền subject do hạ tầng triển khai quản lý.

## Ngoài phạm vi

- NATS KV làm L2 cache hoặc thay Redis.
- Exactly-once delivery giữa PostgreSQL, NATS và sandbox. Thiết kế cung cấp at-least-once delivery cùng thao tác idempotent/fenced.
- Đưa source code, input/output test hay dữ liệu lớn vào message. Message chỉ mang identity và routing metadata; worker tải execution plan từ PostgreSQL và asset store.
- Đổi API submit, hợp đồng kết quả chấm, chính sách verdict, hoặc giao diện SSE/WebSocket.
- Thay đổi membership/tenant model.

## Kiến trúc đích

```mermaid
flowchart LR
    API[API nhận submission / rejudge]
    DB[(PostgreSQL\nsubmission + judge_specs + attempts + outbox)]
    RELAY[Outbox relay]
    JOBS[(JetStream JUDGIFY_JOBS\nDurable work queue)]
    WORKER[Judge workers\nshared pull consumer]
    SANDBOX[Sandbox]
    EVENTS[(JetStream JUDGIFY_EVENTS\nDomain event stream)]
    REALTIME[Realtime / projection consumers]
    CLIENT[Client SSE / WebSocket]

    API -->|một DB transaction| DB
    DB --> RELAY
    RELAY -->|PubAck| JOBS
    JOBS --> WORKER
    WORKER --> DB
    WORKER --> SANDBOX
    WORKER -->|finalization + outbox| DB
    RELAY -->|event route| EVENTS
    EVENTS --> REALTIME
    REALTIME --> CLIENT
```

`JUDGIFY_JOBS` và `JUDGIFY_EVENTS` tách riêng retention: ack job thì xóa khỏi work queue; event có thể cần nhiều consumer độc lập và retention để replay. Không dùng một WorkQueue stream cho cả hai loại.

## Nguồn dữ liệu và thay thế `judge_jobs`

| Trách nhiệm hiện tại | Sau chuyển đổi |
|---|---|
| `judge_jobs.id` | Giữ cùng `job_id` như identity ổn định của dispatch trong `judge_specs`; dùng làm `Nats-Msg-Id`. Không cần một row queue riêng. |
| `submission_id`, `generation`, `judge_spec_id` | Identity trong message và `judge_specs`; PostgreSQL xác minh quan hệ khi claim. |
| `lane`, `base_priority` | Routing/scheduling metadata bất biến gắn với specification/dispatch. NATS subject dùng nhóm routing có giới hạn; priority không đưa thành key cardinality cao. |
| `max_attempts` | Chính sách bất biến gắn với dispatch/specification. `judge_attempts.attempt_number` là số lần chạy nghiệp vụ; delivery count của NATS không thay thế nó. |
| ready / retry-wait | Message chưa ack trong JetStream. `retry_at` của lần attempt lỗi là thời điểm chuẩn để kiểm tra retry có được chạy chưa. |
| leased, lease owner, token hash, heartbeat, lease expiry | Thuộc active row trong `judge_attempts`; lease và token được cập nhật/kiểm tra trong transaction PostgreSQL. |
| done / cancelled / dead | Trạng thái submission và terminal attempt; không lưu thêm một trạng thái queue song song. Poison message trước khi tạo attempt được đưa vào parking stream. |
| `last_error_*` | Failure metadata trên attempt tương ứng; không ghi đè lịch sử lỗi trước đó. |
| queue counts | API vận hành lấy active/retry/terminal từ attempts và submission. JetStream pending/in-flight/redelivery được xuất thành metrics; Grafana đặt các chỉ số broker cạnh trạng thái nghiệp vụ. API không cần kết nối broker chỉ để đọc thống kê. |
| `origin_cid`, traceparent | Outbox metadata/NATS headers được khôi phục vào context worker; các attempt vẫn giữ correlation cần thiết để tra cứu. |

`job_id` được giữ để không phá API rejudge/replay và các log hiện có. `judge_attempts.job_id` đổi thành khóa tới `judge_specs.job_id` (hoặc cột dispatch identity tương đương), không còn FK tới `judge_jobs`.

## Luồng submit và phát job

1. API xác thực submission, chọn lane/capability và tạo identity dispatch ổn định.
2. Một transaction PostgreSQL ghi submission, immutable `judge_specs`, chính sách retry/routing và hai outbox intent nếu cần: `judge.dispatch_requested.v1` cho worker; `submission.queued.v1` cho event nghiệp vụ/realtime hiện có. Không gọi NATS khi đang giữ transaction.
3. Outbox relay route event dispatch qua allowlist tới subject của `JUDGIFY_JOBS`, chờ JetStream `PubAck`, rồi mới đánh dấu outbox event đã publish.
4. Nếu relay chết sau PubAck nhưng trước khi ghi trạng thái outbox, lần chạy sau có thể publish trùng. `Nats-Msg-Id=job_id` giúp loại trùng trong duplicate window của stream; tính đúng vẫn dựa vào claim idempotent ở PostgreSQL vì cửa sổ dedupe của broker có giới hạn.
5. Khi NATS hoặc relay tạm ngưng, submission và outbox vẫn bền vững trong PostgreSQL. Relay tiếp tục phát khi broker hoạt động; outbox backlog phải có metric, cảnh báo và ngưỡng admission để DB không tăng vô hạn.

Message chứa tối thiểu `tenant_id`, `job_id`, `submission_id`, `generation`, `judge_spec_id`, lane/capability key và thời điểm tạo. Header mang event ID, correlation ID và trace context. Không gửi source code, email, token, nội dung test hay payload có kích thước lớn.

## Worker, claim, fencing và ack

1. Worker dùng durable **pull consumer** chung theo nhóm tương thích. Nó chỉ pull khi còn slot sandbox cục bộ; không nạp backlog vô hạn vào memory. `MaxAckPending` giới hạn tổng message chưa ack của consumer. Với nhiều nhóm capability, admission PostgreSQL vẫn áp dụng giới hạn toàn cục và per-user trong transaction claim.
2. Worker kiểm tra envelope, mở tenant scope, rồi mở transaction claim: khóa submission/spec, kiểm tra generation còn hiệu lực, cancellation, compatibility, retry deadline, giới hạn concurrency; đánh dấu attempt trước đã lease-lost nếu lease hết hạn; tạo attempt kế tiếp với lease owner, worker boot, token hash, lease expiry. Chỉ một attempt active được phép tồn tại cho cùng dispatch.
3. Lease token ngẫu nhiên vẫn là capability bí mật; DB chỉ lưu hash. Mọi heartbeat, phase transition, cancellation acknowledgement và finalization đều phải khớp attempt ID, token hash, worker/boot ID và lease chưa hết hạn. Message delivery number không phải fencing token.
4. Trong khi xử lý, worker gia hạn lease ở DB và báo `InProgress` cho JetStream để broker không giao lại message còn đang chạy. Khi heartbeat/ack extension thất bại, worker dừng hoặc bị fence trước khi ghi kết quả.
5. **Thành công:** transaction finalization ghi kết quả, attempt terminal, submission aggregate và outbox; sau commit worker mới gửi ack đồng bộ. Nếu ack mất, message redelivery thấy submission/attempt đã terminal và ack lại mà không tạo judgement/reward lần hai.
6. **Lỗi hạ tầng có thể retry:** transaction đóng attempt với failure metadata và `retry_at`; sau commit gửi `NakWithDelay`. `retry_at` trong PostgreSQL là nguồn chuẩn, NAK chỉ là tín hiệu đánh thức. Nếu message tới sớm do crash giữa commit và NAK, worker tính thời gian còn lại rồi NAK tiếp.
7. **Lỗi nghiệp vụ/đã hết attempt:** transaction ghi trạng thái terminal của submission và outbox sự kiện; sau commit ack message. Không dùng `MaxDeliver` để đếm số lần chấm.
8. **Lỗi transport tạm thời** (DB không truy cập được, chưa claim được): không tăng `attempt_number`; NAK với backoff chung. Lỗi envelope không thể xử lý được đưa vào parking stream có metadata lỗi đã giới hạn, rồi mới ack message gốc.

Số attempt tối đa do Judgify quyết định; `MaxDeliver`/backoff của JetStream là lớp bảo vệ cho delivery và sự cố hạ tầng. Cấu hình hai giới hạn riêng để reconnect/DB outage không bị tính thành một lần chấm.

## Capability, fairness và giới hạn concurrency

- Không để một worker nhận job mà worker đó không thể chạy. Dispatch được partition theo các capability profile đã được duyệt và lane có số lượng giới hạn; worker chỉ pull từ các durable consumer phù hợp với capability mà nó đã đăng ký.
- Giữ weighted fairness giữa `contest`, `regular` và `maintenance` trong scheduler của worker, không trông chờ thứ tự toàn cục giữa nhiều subject.
- NATS giới hạn số message in-flight của từng durable consumer. PostgreSQL claim transaction vẫn giữ global/per-user admission: khóa phạm vi cần thiết, đếm attempt active chưa hết lease rồi tạo attempt nguyên tử. Khi giới hạn không cho phép claim, message được NAK có delay, không bị ack mất.
- Cấu hình routing phải giữ cardinality hữu hạn theo capability catalog; không đưa user ID, submission ID hay tenant ID vào tên stream/consumer.

## Retry, cancellation, rejudge và idempotency

- **Retry:** attempt lưu số lần, phân loại lỗi, `retry_at`, thời gian bắt đầu/kết thúc. Broker giữ cùng message dispatch chưa ack và giao lại sau delay. Reconnect hoặc redelivery không tạo attempt mới trước `retry_at`.
- **Cancellation:** transaction cập nhật submission thành cancelled. Attempt đang chạy biết cancellation qua heartbeat/phase check và tự dừng; queued message không thể bị thu hồi nguyên tử theo từng ID khỏi stream, nên khi được giao nó kiểm tra DB, thấy generation đã huỷ và ack như stale. Cancellation không phụ thuộc việc xóa message khỏi NATS.
- **Rejudge:** transaction tạo generation/spec/dispatch mới và dispatch outbox; generation cũ được đánh dấu terminal/cancelled theo quy tắc hiện có. Dispatch cũ redelivery chỉ được ack sau khi DB xác nhận nó không còn active.
- **Duplicate:** outbox có thể publish trùng; JetStream có thể redeliver; cả hai là hành vi bình thường. Unique identity, attempt claim, lease fence và finalization idempotency ngăn hiệu ứng nghiệp vụ lặp.
- **Inbox:** dùng `pkg/mq/inbox` cho consumer event ngắn có thay đổi DB trong cùng transaction: claim `(consumer, message_id)`, áp dụng thay đổi, commit inbox và business writes, rồi ack. Không mở transaction Inbox trong thời gian sandbox chạy; judge worker dựa vào `judge_attempts` và submission transition để xử lý trùng.

## SSE/WebSocket và event nghiệp vụ

Judge command stream không gửi thẳng tới trình duyệt. Worker chỉ phát trạng thái qua transaction PostgreSQL + outbox như hiện tại. Event stream có retention và consumer độc lập cho notification, projection và realtime; API/WS chỉ gửi trạng thái mới nhất, DB vẫn là nguồn để client tải lại hoặc bắt kịp sau disconnect. Consumer phải bỏ qua event trùng hoặc cũ theo aggregate version.

## NATS và cấu hình vận hành

- **Local:** một NATS server có JetStream và file storage; chỉ nhằm dev/test, không phải HA.
- **Production:** JetStream cluster ba node, file storage, stream replication factor 3 để chịu lỗi một node; yêu cầu quorum để publish tiếp tục được xác nhận.
- Runtime app dùng credentials quyền hẹp: outbox publisher chỉ publish subject được phép; worker chỉ consume/ack consumer tương ứng; không có quyền quản trị stream.
- Tạo/sửa stream và consumer bằng cấu hình hạ tầng hoặc provisioning job, không âm thầm tự tạo tài nguyên với quyền admin khi API/worker khởi động.
- `JUDGIFY_JOBS`: WorkQueue retention, explicit ack, durable pull consumers, giới hạn message size/bytes, `DiscardNew` khi đầy để publish thất bại rõ ràng và outbox giữ việc; không tự expire job chưa ack theo TTL tùy tiện.
- `JUDGIFY_EVENTS`: Limits retention, explicit durable consumers cho projection và consumer theo instance cho broadcast; giới hạn tuổi/dung lượng theo thời gian replay đã thống nhất.
- `JUDGIFY_PARKING`: giữ poison message, lỗi parse/contract và metadata chẩn đoán; có công cụ redrive có kiểm soát, giữ nguyên `job_id` nhưng tạo delivery identity mới khi cần vượt dedupe window.
- Config NATS thuộc một mục `nats` trong `config.yaml`/settings: endpoint, credentials, TLS, namespace, stream/consumer names, pull batch/timeout, ack wait, max ack pending, retry/backoff và shutdown timeout. Bí mật chỉ lấy qua env/secret store.
- Không dùng NATS KV, không đổi L2 Redis.

## Migration và cutover

Không sửa lại migration đã chạy; tạo migration Atlas tiến tới và giữ dữ liệu đang có.

1. Provision NATS streams/consumers và credentials; triển khai go-common JetStream adapters cùng test/integration support.
2. Thêm dispatch identity và queue policy vào `judge_specs`; thêm lease expiry/retry deadline vào `judge_attempts`; thay FK attempt từ `judge_jobs` sang dispatch identity. Backfill từ `judge_jobs` trước khi xóa bảng.
3. Chạy bản Judgify có outbox dispatch mới. Trước cutover, dừng intake ngắn hạn và dừng worker cũ; chờ in-flight attempts hoàn tất hoặc lease hết hạn/reconcile. Không chạy đồng thời worker PG và JetStream trên cùng dispatch.
4. Tạo dispatch outbox intent cho mọi job cũ chưa terminal, chuyển tiếp đủ qua PubAck; đối chiếu số job pending với NATS pending trước khi bật worker JetStream.
5. Bật worker JetStream, xác nhận claim/finalization/retry/cancellation và realtime; sau đó drop `judge_jobs`, FK/index cũ, code repository/reaper/queries và config Forge.
6. Giữ migration preflight/assertion để không drop nếu còn leased attempt sống, thiếu dispatch identity, thiếu outbox intent hoặc mismatch số job chưa terminal.

Nếu chỉ chạy fresh database ở local, migration vẫn phải tạo schema đích không có `judge_jobs`; không dựa vào Ent auto-migrate lúc runtime.

## Logging, tracing và metrics

- Span chính: `mq.publish`/outbox route, `mq.consume`, `judge.claim`, `judge.prepare`, `judge.compile`, `judge.run`, `judge.finalize`, DB query và sandbox call.
- Truyền correlation ID, traceparent, event ID và job ID qua message; message tạo trace cho lần xử lý mới có liên hệ tới producer bằng parent/link phù hợp với tuổi backlog, không giữ một span mở xuyên qua thời gian chờ hàng giờ.
- Log có `job_id`, `submission_id`, `generation`, `attempt_number`, `worker_id`, `delivery_count`, `lane`, `outcome`, `duration_ms` khi phù hợp; không log source, token, test data. ID không dùng làm Prometheus label.
- Metrics: outbox oldest age/pending; JetStream pending, ack-pending, redelivery, publish ack latency, bytes; active attempts, lease loss, retry delay, DLQ/parking count; queue age và throughput theo lane/capability có cardinality giới hạn.
- Cảnh báo khi không có quorum, publish bị từ chối do đầy stream, outbox age tăng, consumer pending/in-flight tăng dài hạn, lease loss bất thường hoặc parking stream có message.

## Kiểm thử và tiêu chí chấp nhận

1. Go-common có unit tests cho routing, message metadata, ack/retry/dead-letter/shutdown và integration tests với NATS JetStream container dùng chung cho suite; không khởi tạo container mới cho từng test.
2. Judgify intake/rejudge chỉ commit khi submission/spec/outbox cùng thành công; lỗi append outbox rollback toàn transaction.
3. NATS tắt hoặc mất quorum không làm mất submission đã commit; outbox phát lại khi broker phục hồi.
4. Crash sau PubAck trước khi cập nhật outbox tạo duplicate message nhưng chỉ một active attempt/hiệu ứng kết quả.
5. Crash worker sau claim làm message redeliver; attempt hết lease được đánh dấu lease-lost, attempt kế tiếp chạy; stale worker không heartbeat/finalize được.
6. Commit finalization rồi mất ack không tạo judgement, solve reward hay event nghiệp vụ trùng.
7. Retry trước `retry_at` không bắt đầu; lỗi hạ tầng không tiêu hao budget chấm; hết budget tạo terminal submission và ack.
8. Cancel queued/running, rejudge generation mới, stale generation và duplicate delivery đều đạt trạng thái đúng.
9. Worker không tương thích không chạy job; giới hạn toàn cục/per-user và lane fairness giữ qua nhiều pod.
10. API vận hành không truy vấn `judge_jobs`; trạng thái nghiệp vụ đến từ PostgreSQL, còn backlog broker đến từ metrics JetStream trên Grafana. Mọi consumer event DB ngắn dùng Inbox transaction đúng boundary.
11. Không còn import Forge, file data directory, config, test hay architecture exception sau cutover.
12. Luồng trạng thái WebSocket/SSE vẫn đọc trạng thái từ DB và bắt kịp theo aggregate version sau reconnect.

## Quyết định cần duyệt

Spec chốt: **JetStream là durable queue; xóa `judge_jobs`; PostgreSQL vẫn giữ aggregate/spec/attempt/fence/outbox; Redis tiếp tục là cache; Inbox chỉ cho consumer transaction ngắn; không dùng NATS KV.** Phần cần xem kỹ nhất là cutover và việc chuyển lane/capability/global limit khỏi query claim hiện tại.

## Tài liệu tham khảo

- [JetStream concepts and delivery semantics](https://docs.nats.io/concepts/jetstream)
- [Pull consumers and MaxAckPending](https://docs.nats.io/learn/jetstream/pull-consumers)
- [JetStream stream configuration and duplicate window](https://docs.nats.io/learn/jetstream/your-first-stream)
- [JetStream cluster replication and quorum](https://docs.nats.io/learn/topologies/jetstream-in-a-cluster)
