# TOTP MFA và email OTP cho Judgify

Thiết kế đã được duyệt và triển khai. Phạm vi gồm đăng ký authenticator bằng QR hoặc khóa nhập tay, yêu cầu bước hai sau password/OAuth, mã dự phòng một lần, và mã email dùng một lần cho password reset. Passkey và các biện pháp chống spam mới nằm ngoài phạm vi; password reset tiếp tục dùng các giới hạn hiện có.

## Ranh giới giữa hai repo

| Thành phần | Trách nhiệm |
|---|---|
| `go-common/pkg/security/totp` (package mới) | Dùng `github.com/pquerna/otp` để sinh secret ngẫu nhiên, URI đăng ký và QR PNG từ cùng secret. Hàm xác minh nhận secret, mã và thời điểm, trả về bước thời gian khớp. Judgify gọi package trực tiếp. |
| `go-common/pkg/security/otp` | Sinh mã số 8 chữ số và HMAC digest được ràng buộc với challenge/purpose; service chịu trách nhiệm lưu digest, hết hạn và consume nguyên tử. |
| Judgify Identity | Xác thực user, quản lý setup và challenge, mã hóa secret, lưu bằng Ent, tiêu thụ mã, quyết định cấp session. Gin chuyển request và ghi cookie sau khi use case thành công. |
| FE | Hiển thị QR hoặc khóa nhập tay từ cùng một response. Khi đăng nhập, hiển thị ô nhập mã nếu BE yêu cầu. |

Profile tương thích với ứng dụng Authenticator: SHA-1 theo giao thức TOTP, 6 chữ số, chu kỳ 30 giây, secret ngẫu nhiên 20 byte. Mã đi qua API dưới dạng chuỗi để giữ số 0 ở đầu. Chấp nhận bước hiện tại và lệch tối đa một bước mỗi chiều. Backend chỉ chấp nhận bước mới hơn bước đã dùng của chính credential đó. Nếu nhiều bước cùng khớp, chọn bước khớp mới nhất. Xem [RFC 6238](https://www.rfc-editor.org/rfc/rfc6238) và [pquerna/otp](https://github.com/pquerna/otp).

## API và trạng thái

Các path dưới đây tương đối với API hiện có. Response dùng envelope chung của Judgify. Tên trường là hợp đồng với FE.

| Thao tác | Hợp đồng |
|---|---|
| `POST /auth/2fa/totp/setup` | Yêu cầu session đã đăng nhập, CSRF hợp lệ và xác thực gần đây. Trả `setup_id`, `qr_data_url` (PNG), `setup_key` (Base32), `expires_at`. Issuer là Judgify, account label là username. Đề xuất TTL 10 phút. |
| `POST /auth/2fa/totp/confirm` | Nhận `setup_id, code`. Khớp user, session, hạn dùng và mã trước khi kích hoạt. Trả bộ mã dự phòng để người dùng lưu. |
| Password login / OAuth finalize hiện tại | Tài khoản chưa bật TOTP nhận kết quả đăng nhập hiện tại. Tài khoản đã bật nhận `status=mfa_required, challenge_id, expires_at`. Đề xuất challenge sống 5 phút. |
| `POST /auth/2fa/verify` | Dùng pre-session và CSRF hiện có. Nhận `challenge_id, method, code`; method là `totp` hoặc `recovery_code`. Sau khi xác minh mới đi qua luồng cấp session và ghi cookie hiện tại. |
| `POST /auth/2fa/totp/disable` | Yêu cầu phiên đã xác thực gần đây, CSRF và bằng chứng mới từ TOTP hoặc một mã dự phòng còn hiệu lực. Vô hiệu hóa credential, các mã dự phòng và challenge liên quan. User có thể đăng ký thiết bị mới qua setup. |

Setup có ba trạng thái: chưa đăng ký → đang chờ → đã bật. Hai tab cùng session gửi setup đồng thời phải nhận cùng setup còn hạn. Session khác không đọc được khóa của setup đó. Setup hết hạn có thể thay mới; confirm cũ phải thất bại. Khi đã bật, endpoint setup không trả lại secret. QR và khóa nhập tay chỉ hiện trong màn hình thiết lập, response dùng `Cache-Control: no-store`. Loại secret, URI, QR, TOTP và mã dự phòng khỏi log, tracing và analytics.

## Mã email cho password reset

Forgot-password hỗ trợ email code và vẫn nhận reset token link cũ. Challenge ID ngẫu nhiên được trả cùng shape cho user hợp lệ và decoy; địa chỉ nhận được resolve từ recovery contact đã xác minh ở backend. Mã có 8 chữ số, digest HMAC được bind vào challenge và purpose, còn payload giao cho Resend được mã hóa trong outbox. Bản ghi reset dùng `proof_format` (`link` hoặc `email_code`); record cũ mặc định là `link`. Reset yêu cầu đúng một proof, consume trong transaction cùng thay password và revoke session theo luồng hiện tại. TOTP enrollment vẫn còn hiệu lực sau khi reset password.

## Lưu trữ và tính nhất quán

- Tận dụng bảng `credentials` với `type=totp`. Unique hiện có trên `(user_id,type)` phù hợp cho một authenticator mỗi user. Dùng một hàng trong suốt vòng đời, kể cả khi đăng ký lại. Phần dữ liệu TOTP có cấu trúc rõ ràng trong `credential_data`: secret đã mã hóa xác thực, key ID, định danh và hạn của setup đang chờ, session sở hữu setup và bước thời gian đã dùng gần nhất. `active` cho biết credential đã kích hoạt; tạo setup phải gán rõ `active=false`. Khi tắt, xóa vật liệu khóa cũ. JSON trong Ent tự nó không mã hóa.
- Một challenge đăng nhập ngắn hạn trong PostgreSQL gắn với user, pre-session, phương thức đăng nhập ban đầu, phiên bản bảo mật của user, phiên bản đăng ký TOTP, hạn dùng và thời điểm tiêu thụ. Các bảng `auth_mfa_challenges` và `auth_mfa_recovery_codes` giữ trạng thái consume; thay đổi hay tắt factor làm challenge cũ mất hiệu lực qua generation. Dùng transaction hoặc cập nhật có điều kiện để hai request không cùng tiêu thụ một challenge hoặc một bước TOTP.
- Cấp 10 mã dự phòng ngẫu nhiên độc lập, đề xuất 128 bit mỗi mã, chỉ hiển thị ở lần kích hoạt. Lưu digest từng mã cùng phiên bản đăng ký và thời điểm sử dụng. Một mã dự phòng cho phép hoàn tất bước hai sau password/OAuth. Khi thay thiết bị, user có thể dùng mã dự phòng để đăng nhập và một mã còn lại để xác nhận tắt factor. Nếu mất response chứa bộ mã, user còn authenticator có thể xác thực để tắt rồi đăng ký lại.
- Đặt quyết định yêu cầu MFA **trước khi tạo auth session, refresh token hoặc issuance receipt** trong cả hai use case. Các handler `loginSession` và `oauthFinalizeLoginSession` hiện đòi `SessionID` ngay sau bước đầu; cần hỗ trợ cả kết quả challenge. Giữ cơ chế pre-session, OAuth completion ticket và idempotency hiện có. Retry bước đầu với cùng lệnh trả cùng kết quả hợp lệ. Ở bước cuối, tiêu thụ challenge, đánh dấu bằng chứng đã dùng và cấp session phải cùng thành công hoặc cùng rollback. Retry cùng lệnh đã commit dùng quy tắc receipt hiện tại, không tạo phiên thứ hai.

## Vận hành

TOTP secret được mã hóa bằng AEAD với key ID và context gắn user/credential. OTP email dùng key HMAC có domain separation và key ID. Giữ key cũ trong cấu hình khi cần verify dữ liệu còn hạn sau rotation; key mới dùng cho lần issue tiếp theo. Migrations additive cần được apply trước khi backend/frontend mới phục vụ traffic. Judgify local dùng cấu hình key hiện có; staging cần secrets thật cùng Resend/OAuth để chạy end-to-end.

## Tiêu chí nghiệm thu

1. Quét QR và nhập khóa thủ công cho cùng tài khoản tạo cùng mã ở cùng thời điểm. Setup bỏ dở không khóa user ngoài tài khoản.
2. Setup hết hạn, thuộc session khác, mã sai, mã quá cửa sổ hoặc bước đã dùng đều không kích hoạt/cấp phiên. Confirm thành công ghi nhận luôn bước TOTP vừa dùng.
3. Với MFA đã bật, cả password và OAuth đều trả challenge sau bước đầu; kiểm tra DB lẫn cookie để chứng minh session chỉ xuất hiện sau bước hai. Tài khoản chưa bật vẫn login như hiện tại.
4. Hai request đồng thời dùng cùng challenge, cùng bước TOTP trên hai challenge, hoặc cùng mã dự phòng chỉ được dùng bằng chứng một lần. Nếu tạo session thất bại, transaction không làm mất mã dự phòng.
5. Tắt và bật lại tạo secret mới, thu hồi mã dự phòng cũ. Reset mật khẩu không làm yếu yêu cầu bước hai. UI chỉ thông báo đã bật sau khi BE confirm thành công.
