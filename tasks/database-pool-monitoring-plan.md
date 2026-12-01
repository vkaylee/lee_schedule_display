# Pool SQLite và giám sát qua SSE

Status: Approved

## Mục tiêu

Tách pool ghi tối đa 1 kết nối và pool đọc mặc định 3 kết nối; quản trị viên xem thống kê trực tiếp qua SSE trong giao diện cài đặt.

## Ràng buộc

- `DB_MAX_READ_CONNS` là số nguyên dương, mặc định 3; giá trị không hợp lệ khiến ứng dụng báo lỗi khi khởi động. Thay đổi chỉ áp dụng sau khi khởi động lại. Pool ghi cố định 1.
- Mọi thao tác ghi, transaction có ghi và các bước đọc cần tính nhất quán trong transaction dùng pool ghi; không chuyển transaction giữa hai pool. Kiểm tra cả ghi gián tiếp và công việc nền.
- Cấu hình SQLite/WAL và các pragma theo từng kết nối, xử lý `busy_timeout`, kiểm tra tương thích backup, migration, bootstrap và các process khác. SQLite `:memory:` tách biệt theo kết nối: xác định phương án chia sẻ an toàn hoặc từ chối cấu hình không hỗ trợ, không để hai pool âm thầm thấy dữ liệu khác nhau. Không thay đổi schema nếu không cần; kiểm tra rollback phiên bản cũ với WAL và dữ liệu hiện có.
- SSE cùng origin chỉ dành cho quản trị viên; xác thực và kiểm tra quyền phía server, xử lý hết hạn hoặc thu hồi quyền. Xác minh cơ chế session tương thích `EventSource`; không đưa token vào URL. Không phát thông tin nhạy cảm. Stream có heartbeat, giới hạn tài nguyên, hỗ trợ proxy và giải phóng khi ngắt.
- Thống kê từ `database/sql.DB.Stats()` theo từng pool của process phục vụ SSE; bộ đếm chờ đặt lại khi process khởi động lại. Không tuyên bố số liệu là tổng của nhiều instance.

## Công việc

- [x] Khảo sát toàn bộ nơi khởi tạo và sử dụng database, transaction, job, backup và SSE hiện có; phân loại đường đọc/ghi và xác định nơi cần giữ tính nhất quán. Ghi nhận các luồng không thể chuyển sang pool đọc an toàn. Đặc biệt giữ SSE lịch hoạt động: `schedule_events.go` hiện dùng con trỏ `*sql.DB` làm khóa cho publisher và subscriber, nên hai phía phải dùng cùng danh tính sau khi tách pool.
- [x] Viết kiểm thử cấu hình mặc định, giá trị hợp lệ/không hợp lệ và khởi tạo hai pool; thêm `DB_MAX_READ_CONNS` vào tài liệu cấu hình triển khai.
- [x] Tạo và đóng hai pool an toàn; xác minh WAL, pragma trên từng kết nối, giới hạn kết nối, các đường lỗi và chế độ SQLite được hỗ trợ. Chạy migration/bootstrap trên pool ghi trước khi phục vụ đọc.
- [x] Định tuyến các truy vấn đọc độc lập sang pool đọc; giữ ghi và toàn bộ transaction liên quan trên pool ghi. Bổ sung kiểm thử đồng thời, khóa, rollback, tính nhất quán, backup và các luồng nghiệp vụ có nguy cơ.
- [x] Thêm endpoint SSE thống kê có kiểm tra quyền, gửi snapshot ngay khi kết nối và sau mỗi 5 giây; xử lý heartbeat, client chậm, hủy kết nối, hết hạn/thu hồi quyền và cấu hình proxy. Kiểm thử cả đường cho phép và từ chối.
- [x] Thêm mục chỉ đọc trong giao diện cài đặt quản trị: giới hạn, đang mở, đang dùng, đang rảnh, số lần chờ, tổng thời gian chờ cho từng pool; ghi chú cấu hình env, số liệu theo process và thời gian cập nhật. Kết nối `EventSource`, tự kết nối lại, báo trạng thái đang tải/mất kết nối/dữ liệu cũ, đóng khi rời trang; hỗ trợ i18n và trợ năng.
- [ ] Kiểm thử cuối: chạy `leedevkit test all --json`; kiểm tra trên trình duyệt với tài khoản admin và tài khoản không có quyền, xác nhận SSE cập nhật, mất mạng/kết nối lại, thu hồi quyền, trạng thái dữ liệu cũ và giải phóng kết nối. Kiểm tra cấu hình mặc định/tùy chỉnh, tải đọc-ghi đồng thời, backup và khôi phục/rollback trên dữ liệu thử; báo rõ kiểm tra không chạy được. (Còn chưa chạy: thử mất mạng/reconnect trực tiếp trên trình duyệt và thử rollback bằng binary phiên bản cũ.)

## Hoàn thành khi

Giới hạn ghi/đọc và định tuyến hoạt động đúng, không mất tính toàn vẹn dữ liệu; giao diện admin nhận thống kê SSE mỗi 5 giây và phục hồi sau ngắt; người không có quyền không đọc được stream. Không triển khai trước khi kế hoạch được duyệt.
