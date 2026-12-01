# Chuyển hàm nội bộ sang kiểu pool riêng

Status: Approved

## Mục tiêu và ranh giới

Loại `*sql.DB` khỏi chữ ký hàm nội bộ và khỏi các đường nghiệp vụ; dùng `*ReadDB`, `*WriteDB` theo trách nhiệm. `*sql.DB` vẫn cần tồn tại bên trong lớp quản lý pool để làm việc với `database/sql`; không xuất raw handle cho nghiệp vụ. Các kiểu `sql.Tx`, `sql.Rows`, `sql.Row`, `sql.Result` vẫn được dùng khi phù hợp.

- Đọc độc lập dùng read pool; ghi dùng write pool. Ngoại lệ duy nhất: đọc bên trong transaction ghi giữ nguyên transaction để bảo toàn tính nhất quán và kiểm tra quyền nguyên tử. Phân loại SQL theo hành vi, không theo tên method: `QueryRow` có thể thực hiện `UPDATE ... RETURNING`.
- `ReadDB` không cung cấp `Exec`; SQLite `query_only` bảo vệ tại runtime, kể cả SQL ghi qua `Query`/`QueryRow`. Go không phân biệt SQL đọc/ghi qua chữ ký method. Không dùng chung kết nối giả làm hai pool trong production.
- Không thay đổi API HTTP, schema hoặc chính sách phân quyền; giữ cấu hình WAL, giới hạn pool và danh tính publisher/subscriber SSE lịch. Giữ nguyên thay đổi chưa commit. Không commit nếu chưa được yêu cầu.

## Công việc

- [x] Kiểm kê mọi chữ ký, callback, biến và truy cập raw `*sql.DB` trong mã production và test; phân loại từng truy vấn, transaction, khởi động, worker, backup, SSE. Kiểm tra lại kết quả theo source hiện tại, không chỉ dựa vào tên hàm hay tên method.
- [x] Tại `database_pool.go`, cho `openDatabasePools` trả `*ReadDB`, `*WriteDB`; thêm đúng các method cần dùng, `Close`, `Stats` và transaction đọc khi cần. Giữ raw handle trong lớp pool; bảo đảm đóng tài nguyên trên mọi nhánh lỗi. Kiểm thử giới hạn, `query_only`, lỗi khởi tạo và đóng pool.
- [x] Chuyển startup, migration/bootstrap, cấu hình LDAP, worker và backup theo phân loại: đọc độc lập qua read pool; ghi qua write pool; migration chạy trước khi phục vụ. Nếu thư viện bắt buộc `*sql.DB`, cô lập lời gọi trong lớp pool, không truyền handle ra hàm nghiệp vụ. Kiểm thử khởi động, migration, worker và backup trên DB thử.
- [x] Chuyển auth, session, RBAC và SSE thống kê sang kiểu pool riêng; giữ fail-closed, hết hạn/thu hồi quyền và kiểm tra lại quyền trong transaction ghi. Kiểm thử quyền admin/non-admin và thu hồi session.
- [x] Chuyển handler và helper của rooms, bookings, series/preview/audit, devices/display, users/roles/LDAP và alerts theo từng lát; chuyển cả callback và helper liên quan. Đọc trong transaction ghi giữ nguyên `*sql.Tx`; transaction chỉ đọc dùng read pool và giữ snapshot. Kiểm thử từng nhóm sau khi chuyển.
- [x] Chuyển SSE lịch sao cho publisher và subscriber cùng nhận danh tính ổn định của write pool; kiểm thử thay đổi lịch vẫn phát đến subscriber, không rò kết nối. Chuyển thống kê SSE dùng `Stats()` của hai kiểu mà không mở raw handle.
- [x] Cập nhật fixture/test helper, loại wrapper tương thích và truy cập `.db` ngoài lớp pool. Thêm kiểm tra cấu trúc bằng Go AST hoặc kiểm tra tương đương: không còn `*sql.DB` trong chữ ký/biến production ngoài lớp pool, không còn truy cập raw handle ngoài lớp pool; không cấm các kiểu `database/sql` khác. Test xác nhận không thể truyền nhầm hai kiểu tại ranh giới có kiểu cụ thể.
- [x] **Kiểm thử cuối:** mở rộng test đóng write pool cho mọi nhánh đọc độc lập thực tế, kể cả audit, roles, LDAP, display và worker đọc; kiểm thử ghi với read pool `query_only`, đọc dữ liệu chưa commit trong transaction ghi, rollback, đồng thời WAL và SSE. Chạy `leedevkit test go --unit-only --json` sau từng lát và `leedevkit test all --json` cuối cùng; báo cụ thể phần thất bại hoặc không chạy được.

## Hoàn thành khi

Mọi hàm nội bộ production nhận pool đúng kiểu; không rò `*sql.DB` ngoài lớp pool. Các test và kiểm tra cấu trúc đạt; luồng xác thực, dữ liệu, transaction, SSE và startup giữ hợp đồng. Cập nhật trạng thái từng mục khi triển khai. Phương án gọn hơn là chỉ giữ `query_only`, nhưng không đáp ứng yêu cầu phân biệt pool bằng kiểu.
