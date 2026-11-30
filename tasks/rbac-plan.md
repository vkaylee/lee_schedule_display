# Kế hoạch triển khai RBAC

Status: Đang triển khai schema; RBAC chưa được thực thi, không triển khai production cho đến khi hoàn tất và review bảo mật.

## Mục tiêu và phạm vi

- Phân quyền toàn ứng dụng, không phân theo phòng hoặc chủ sở hữu. Mỗi tài khoản có một vai trò tùy chỉnh; admin hệ thống là đặc quyền riêng.
- Admin hệ thống quản lý tài khoản, vai trò và quyền. Chỉ admin hệ thống được cấu hình LDAP và thời hạn token. Không cho vô hiệu hóa hoặc hạ quyền admin hoạt động cuối cùng.
- Tài khoản local và LDAP mới mặc định nhận Viewer. Các tài khoản non-admin hiện có được chuyển sang Viewer.
- Chính sách quyền được kiểm tra ở server; giao diện chỉ phản ánh quyền. Từ chối mặc định nếu không xác định được danh tính hoặc quyền.

## Danh mục quyền đề xuất

| Mã quyền | Phạm vi |
|---|---|
| `rooms.read` | Xem phòng và trạng thái. |
| `rooms.manage` | Tạo, sửa, kích hoạt hoặc vô hiệu hóa phòng; đổi tùy chọn công khai tiêu đề/người tổ chức. Bao gồm `rooms.read`. |
| `bookings.read` | Xem lịch đơn, lịch lặp và preview; ẩn tiêu đề và người tổ chức của lịch riêng tư. |
| `bookings.private.read` | Xem đầy đủ thông tin lịch riêng tư. Bao gồm `bookings.read`. |
| `bookings.manage` | Tạo, sửa, hủy lịch và chuỗi lịch lặp. Bao gồm `bookings.private.read`. |
| `alerts.read` | Xem cảnh báo xung đột và trạng thái quét; ẩn thông tin riêng tư. |
| `alerts.acknowledge` | Xác nhận cảnh báo. Bao gồm `alerts.read`. |
| `devices.read` | Xem danh sách, trạng thái và cấu hình thiết bị; không trả `public_id`. |
| `devices.link.read` | Xem URL màn hình công khai. Bao gồm `devices.read`. |
| `devices.manage` | Tạo, đổi tên, nhân bản, thu hồi, kích hoạt lại và đổi ngôn ngữ thiết bị. Bao gồm `devices.link.read`. |
| `displays.manage` | Thiết kế và lưu cấu hình màn hình. Bao gồm `devices.read`. |

Viewer mặc định có `rooms.read`, `bookings.read`, `alerts.read`, `devices.read`. Preview lịch lặp yêu cầu `bookings.read` cùng xác thực và CSRF; preview không cấp quyền lưu lịch. Với cảnh báo, giữ hành vi hiện tại luôn ẩn tiêu đề/người tổ chức riêng tư, kể cả khi có `bookings.private.read`; người được phép xem chi tiết qua API lịch.

Thay đổi có chủ đích so với hiện tại: Viewer không còn thấy chi tiết lịch riêng tư hoặc URL màn hình. API phải ẩn tiêu đề và người tổ chức riêng tư ở server, kể cả trong preview, cảnh báo, cấu hình và response lỗi. Quyền xem lịch hoặc cảnh báo vẫn cho xem thời gian, phòng, cờ private và ID/version cần cho vận hành; không coi chúng là thông tin bí mật theo chính sách này. Không trả `public_id` giúp giảm lộ URL, nhưng không biến màn hình công khai thành tài nguyên riêng tư: người biết URL vẫn xem được màn hình hoạt động. Clone sao chép cấu hình nguồn và tạo URL mới; `devices.manage` cho phép cả hai hành động.

Phương án đơn giản hơn: giữ Viewer đọc đầy đủ, không tách `bookings.private.read` và `devices.link.read`; ít thay đổi hợp đồng hơn nhưng cấp rộng thông tin nhạy cảm.

## Quyết định kiến trúc (dự thảo ADR)

- **Bối cảnh:** quyền hiện tại phụ thuộc `is_admin` và HTTP method; app dùng dữ liệu dùng chung và màn hình công khai. RBAC thay đổi ranh giới quyền và hợp đồng trả dữ liệu.
- **Quyết định:** role tùy chỉnh toàn ứng dụng với tập quyền cố định; admin hệ thống riêng; Viewer là mặc định; quyền được kiểm tra server-side và dữ liệu riêng tư được lọc trước khi trả.
- **Phương án khác:** giữ admin/viewer hiện tại đơn giản hơn nhưng không đáp ứng role tùy chỉnh; phân quyền theo phòng phức tạp hơn và ngoài phạm vi.
- **Hệ quả:** cần migration, audit, kiểm thử toàn bộ route và cập nhật UI/API; Viewer cũ mất quyền xem chi tiết lịch riêng tư và URL thiết bị. Quyền quản lý phòng có thể ảnh hưởng nội dung công khai.
- **Vận hành:** triển khai theo phần rollout bên dưới; bảo vệ DB/backup, diễn tập khôi phục, theo dõi thất bại và review bảo mật độc lập. Người chịu trách nhiệm: chủ hệ thống, cần chỉ định trước phát hành.
- **Trạng thái:** dự thảo; chưa triển khai, chưa review bảo mật độc lập.

## Ranh giới hệ thống

- Admin cố định quản lý tài khoản, cấp/thu hồi admin, tạo/sửa/xóa/gán vai trò, cấu hình LDAP và thời hạn token. Không đưa các quyền này vào bộ chọn role tùy chỉnh.
- Xem phiên, đổi ngôn ngữ, làm mới phiên và đăng xuất của chính mình là chức năng tự phục vụ. Giữ xác thực, CSRF và kiểm tra trạng thái tài khoản.
- Health, timezone và màn hình công khai `/display/{id}` giữ hợp đồng hiện tại. Tác vụ quét xung đột và materialize lịch là công việc nội bộ; bootstrap và backup là thao tác vận hành cục bộ, không thuộc RBAC web.
- `rooms.manage` có thể thay đổi dữ liệu hiển thị công khai. `display_rooms.go` hiện có thể trả tiêu đề/người tổ chức lịch không riêng tư theo cấu hình phòng; sửa mô tả không khớp trong `README.md` và xác nhận chính sách khi cập nhật threat model.
- Không xóa vai trò đang được sử dụng; yêu cầu admin chuyển các tài khoản trước. Ghi audit thay đổi vai trò và quyền, không ghi mật khẩu hoặc token.

## Ma trận endpoint hiện tại → quyền dự kiến

Ma trận là hợp đồng đề xuất, chưa phải enforcement hiện hành. Các route quản lý role/audit mới phải được thiết kế riêng và chỉ dành cho admin. `HEAD` tự động theo `GET` của `http.ServeMux` phải tuân thủ cùng quyền; method/path không khai báo không được cấp quyền mặc định. Kiểm tra cả router ngoài và mux trong `main.go`.

| Method và route | Quyền hoặc điều kiện |
|---|---|
| `GET`, `HEAD /api/health`; `GET /api/timezone` | Công khai. |
| `GET /api/display/{id}` | Công khai theo hợp đồng hiện tại; thiết bị hoạt động. |
| `POST /api/login`; `POST /api/session/refresh` | Xác thực theo thông tin đăng nhập hoặc refresh cookie; không yêu cầu role. |
| `GET /api/session`; `PUT /api/session/language`; `POST /api/logout` | Phiên của chính người dùng; giữ Origin/CSRF khi áp dụng. |
| `GET /api/admin/token-lifetime`; `PUT /api/admin/token-lifetime` | Admin hệ thống. |
| `GET /api/admin/ldap`; `POST /api/admin/ldap/test`; `PUT /api/admin/ldap` | Admin hệ thống; test LDAP thực hiện kết nối ngoài nhưng không lưu cấu hình. |
| `GET`, `POST /api/users`; `POST /api/users/{id}/disable`; `POST /api/users/{id}/password`; `POST /api/users/{id}/admin` | Admin hệ thống; kiểm tra lại trong transaction và bảo vệ admin cuối cùng. |
| `GET /api/rooms` | `rooms.read`. |
| `POST /api/rooms`; `POST /api/rooms/{id}` | `rooms.manage`. |
| `GET /api/bookings`; `GET /api/series` | `bookings.read`; ẩn tiêu đề/người tổ chức khi private nếu không có `bookings.private.read`, kể cả occurrence và trường kế thừa. |
| `POST /api/series/preview` | `bookings.read`; có CSRF, không lưu; lọc mọi thông tin xung đột riêng tư. |
| `POST /api/bookings`; `POST /api/bookings/{id}`; `POST /api/bookings/{id}/cancel` | `bookings.manage`. |
| `POST /api/series`; `POST /api/series/{id}`; `POST /api/series/{id}/cancel` | `bookings.manage`, kể cả response preview khi tạo bị xung đột. |
| `POST /api/series/{id}/occurrences/{original}`; `POST /api/series/{id}/occurrences/{original}/cancel` | `bookings.manage`. |
| `GET /api/alerts`; `GET /api/alerts/status` | `alerts.read`; ẩn tiêu đề/người tổ chức riêng tư, vẫn trả ID, thời gian, cờ private và version cần vận hành. |
| `POST /api/alerts/{id}/acknowledge` | `alerts.acknowledge`. |
| `GET /api/devices` | `devices.read`; chỉ trả `public_id` khi có `devices.link.read`. |
| `GET /api/devices/{id}/display` | `devices.read`; kiểm tra dữ liệu cấu hình có lộ URL/ID công khai hay nội dung riêng tư. |
| `POST /api/devices`; `POST /api/devices/{id}/clone`; `PUT /api/devices/{id}/name`; `POST /api/devices/{id}/revoke`; `POST /api/devices/{id}/reactivate`; `PUT /api/devices/{id}/language` | `devices.manage`; kiểm tra response create/clone không lọt quyền. |
| `POST /api/devices/{id}/display` | `displays.manage`; xác thực tham chiếu phòng, không suy ra quyền thay đổi thiết bị hoặc phòng. |

Các nhóm route đã đối chiếu registration tại `auth.go`, `users.go`, `rooms.go`, `bookings.go`, `series.go`, `series_scope.go`, `series_preview.go`, `alerts.go`, `devices.go`, `display.go` và router trong `main.go`. Cần hoàn tất kiểm tra response và đường dữ liệu trước khi xem ma trận là đủ để triển khai.

## Kết quả rà soát response hiện tại

- `bookings.go` trả nguyên `title`/`organizer`; `series.go` trả cả trường cha và occurrence sau kế thừa/ghi đè. Phải lọc riêng từng đối tượng theo `private` hiệu lực.
- `series_preview.go` ẩn tên và ID xung đột riêng tư; builder còn được dùng trong response 409 khi tạo series. Đã sửa rò trường kế thừa từ chuỗi riêng tư trong preview, cảnh báo và màn hình công khai; test response 409 gồm xung đột thông thường và tự xung đột đã đạt.
- `alerts.go` hiện ẩn title/organizer riêng tư, vẫn trả ID, thời gian, version và cờ private; giữ hợp đồng này.
- `devices.go` hiện trả `public_id` trong list và response clone; clone sao chép cấu hình. `GET /api/devices/{id}/display` trả cấu hình thay vì `public_id`, nhưng cấu hình chứa tham chiếu phòng và dữ liệu tùy chỉnh; cần kiểm tra dữ liệu do người dùng nhập trước khi chốt projection.
- `display_rooms.go` chỉ trả title/organizer lịch không riêng tư khi phòng bật cờ tương ứng. Các lỗi đã khảo sát dùng thông điệp cố định; chưa chứng minh toàn bộ đường gián tiếp không rò dữ liệu.

## Công việc

### 1. Hợp đồng và threat model

- [x] Kiểm kê `method + route → quyền` theo route hiện tại, gồm lịch lặp, từng occurrence, preview, xác nhận cảnh báo, clone thiết bị và endpoint quản trị. Route mới hoặc chưa khai báo phải bị từ chối mặc định; cần cập nhật ma trận khi thêm API.
- [ ] Kiểm tra mọi đường trả lịch riêng tư hoặc `public_id`, gồm list, preview, conflict, cấu hình, response lỗi và truy cập gián tiếp; xác định chính xác trường cần ẩn.
- [ ] Hoàn tất tài liệu API sau khi chốt ma trận quyền. Đã bổ sung threat model đề xuất và chỉnh sai lệch README về nội dung màn hình; cần review độc lập và xác định chủ sở hữu trước phát hành.
- [ ] Ghi quyết định kiến trúc, phương án migration/rollback và người chịu trách nhiệm; thực hiện review bảo mật độc lập trước phát hành theo chính sách dự án.

### 2. Schema và migration

- [ ] Thêm bảng vai trò, quyền của vai trò và liên kết tài khoản–vai trò; danh mục mã quyền cố định do ứng dụng định nghĩa. Đã thêm migration ban đầu; còn xác minh toàn vẹn, danh mục quyền và security review.
- [ ] Giữ `is_admin` là nguồn xác định admin hệ thống. Migration gán Viewer cho tài khoản hiện có và mới; local tạo qua API đã chỉ định `is_admin=0`, LDAP cũng chỉ định 0. Còn kiểm tra đầy đủ mọi đường tạo, invariant và cơ chế mặc định schema.
- [ ] Ghi audit tạo/sửa/xóa vai trò và gán/thu hồi quyền. Đã thêm bảo vệ admin hoạt động cuối cùng khi vô hiệu hóa và thu hồi admin LDAP, với kiểm tra trong transaction; review độc lập phạm vi này không tìm thấy lỗi. Test đồng thời thu hồi admin đã đạt trong suite; review toàn bộ RBAC vẫn chưa hoàn tất.
- [ ] Kiểm tra DB mới và DB nâng cấp: số lượng tài khoản, admin, vai trò, dữ liệu lịch/thiết bị, khóa ngoại và khả năng chạy lại hoặc phục hồi khi migration thất bại. Đã thêm test ràng buộc khóa ngoại theo DSN production; còn kiểm tra dữ liệu đại diện và quy trình phục hồi.

### 3. Backend

- [ ] Thay điều kiện theo HTTP method trong `auth.go` bằng kiểm tra quyền tường minh cho từng hành động; bảo đảm mọi handler được bảo vệ và không chỉ dựa vào UI. Các thao tác quản lý thiết bị kiểm tra `devices.manage`, ghi cấu hình màn hình kiểm tra `displays.manage` trong transaction; danh sách và cấu hình thiết bị kiểm tra `devices.read` (bao gồm quyền dẫn xuất); hai route đọc cảnh báo kiểm tra `alerts.read` hoặc `alerts.acknowledge`; xác nhận cảnh báo kiểm tra `alerts.acknowledge` trong transaction. Route phòng kiểm tra `rooms.read` hoặc `rooms.manage`, với quyền ghi được kiểm tra lại trong transaction. Hai route đọc lịch và preview kiểm tra `bookings.read` hoặc quyền dẫn xuất; tạo, sửa và hủy lịch đơn, chuỗi lịch lặp và occurrence kiểm tra `bookings.manage` trong transaction; test quyền scope `all` và `from` đã đạt; review độc lập commit `35f8d59` không phát hiện bypass trong phạm vi lịch lặp, nhưng chưa review toàn bộ RBAC.
- [ ] Đọc quyền hiệu lực từ DB khi xử lý request; không tin quyền cũ trong token. Thay đổi hoặc thu hồi quyền có hiệu lực từ request tiếp theo; thất bại kiểm tra quyền phải đóng mặc định.
- [ ] Áp dụng redaction nhất quán cho lịch riêng tư và `public_id` ở mọi đường dữ liệu; giữ xác thực, Origin/CSRF và hợp đồng màn hình công khai. Đã thêm redaction cho list booking/series và device, gồm trường riêng tư kế thừa; review độc lập list booking/series không phát hiện lỗi high/medium. Còn kiểm tra preview, config và các đường khác.
- [ ] Cung cấp API admin quản lý vai trò, gán vai trò và xem audit RBAC; kiểm tra đầu vào, giao dịch, quyền admin cuối cùng và lỗi đồng thời.

### 4. Giao diện

- [ ] Trả quyền hiệu lực trong session; thêm UI admin quản lý vai trò và gán vai trò. UI ẩn hoặc chặn thao tác không được cấp, nhưng backend vẫn quyết định.
- [ ] Tách tải dữ liệu trang tổng quan, lịch và thiết bị theo quyền. Một API trả `403` không được làm hỏng toàn bộ trang hoặc làm lộ dữ liệu được cache trước đó.
- [ ] Xử lý thay đổi quyền trong phiên: làm mới trạng thái UI khi gặp `403`, xóa dữ liệu không còn được phép, không tự phát lại thao tác ghi.
- [ ] Kiểm tra điều hướng trực tiếp, trạng thái trống/lỗi, thao tác bàn phím và nhãn truy cập.

### 5. Kiểm thử và phát hành

- [ ] Test cho phép/từ chối từng route và phụ thuộc quyền; gọi API trực tiếp, thử method/path khác, role không hợp lệ, lỗi DB và quyền bị thu hồi khi phiên còn sống.
- [ ] Test lịch `private` và `public_id` không lọt qua list, preview, alert, cấu hình hoặc response phụ; kiểm tra riêng `rooms.manage` ảnh hưởng hiển thị công khai. Đã bổ sung test Viewer bị chặn clone, role `devices.manage` được clone, sai CSRF bị chặn và thu hồi quyền có hiệu lực; cần hoàn tất toàn bộ ma trận.
- [ ] Test tự nâng quyền, admin cuối cùng, local/LDAP, xóa role đang dùng, audit, migration, self-service và màn hình công khai. Thêm test UI theo quyền; không coi việc ẩn nút là kiểm thử backend.
- [ ] Chạy `leedevkit test all --json` và kiểm thử UI phù hợp; báo rõ các kiểm tra không chạy. Hoàn tất review bảo mật độc lập và xử lý findings trước phát hành.

## Rollout và khôi phục

1. Sao lưu DB nhất quán, diễn tập khôi phục sang môi trường riêng và thử migration trên bản sao đại diện.
2. Đối chiếu tài khoản, admin, vai trò và quyền; thông báo Viewer mất quyền xem chi tiết lịch riêng tư và URL màn hình. Admin cấp quyền bổ sung qua role tùy chỉnh khi cần.
3. Sau nâng cấp, kiểm tra đăng nhập, lịch riêng tư, thiết bị, màn hình công khai, quyền bị thu hồi và audit. Dừng mở lưu lượng nếu kiểm tra thất bại.
4. Xác định điểm rollback an toàn trước khi chuyển hành vi. Sau migration, chỉ quay về binary cũ bằng quy trình khôi phục backup đã kiểm thử; dữ liệu ghi sau backup cần đối chiếu riêng. Khi khôi phục gây mất dữ liệu không thể chấp nhận, chọn roll-forward hoặc quy trình phục hồi đã duyệt.

## Hoàn tất khi

Mọi route được gán chính sách; Viewer và role tùy chỉnh chỉ truy cập đúng quyền; migration giữ dữ liệu và admin; kiểm thử và review bảo mật đạt; vận hành có bằng chứng nâng cấp, khôi phục và rủi ro còn lại.
