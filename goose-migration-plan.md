# Chuyển SQLite migration sang Goose

Status: Approved (2026-11-30)

## Mục tiêu và ràng buộc

Dùng Goose quản lý migration mới; bảo toàn dữ liệu DB SQLite hiện có, hỗ trợ `user_version` 19–23 và DB mới. Một instance; không giả định zero-downtime. Không sửa hoặc xóa DB thật khi phát triển, kiểm thử hay triển khai thử; mọi thử nghiệm dùng bản sao. Không tự đánh dấu DB lạ là đã migrate.

## Công việc

- [ ] **Kiểm chứng tích hợp:** xác minh tài liệu và phiên bản Goose với `modernc.org/sqlite`, nhúng migration, transaction, dùng cùng connection và cơ chế version của Goose. Làm thử nghiệm trên DB tạm, đặc biệt PRAGMA foreign_keys ngoài transaction. Nếu không đảm bảo an toàn, dừng và đề xuất phương án khác.
- [ ] **Khóa hành vi cũ bằng test:** tạo fixture đại diện version 19–23 có dữ liệu và quan hệ; kiểm tra upgrade, dữ liệu, foreign key, version không hỗ trợ và schema không hợp lệ. Bổ sung ca lỗi giữa chuỗi và vi phạm foreign key phải rollback.
- [ ] **Xây dựng chuyển đổi một lần:** DB legacy được nhận diện chặt chẽ, nâng lên schema 23 bằng các bước cũ trong transaction; xác minh schema và `foreign_key_check` trước khi ghi baseline Goose. Thiết kế sao cho lỗi hoặc gián đoạn không để trạng thái được đánh dấu thành công nhưng schema chưa hoàn tất; kiểm thử khởi động lại ở từng ranh giới. Không giả định Goose cho phép ghi baseline trong transaction cho đến khi xác minh API.
- [ ] **Tạo migration khởi tạo Goose:** dùng schema version 23 làm baseline cho DB mới; DB đã chuyển đổi không chạy lại DDL khởi tạo. Version và lịch sử Goose trở thành nguồn quản lý duy nhất cho migration mới; xác định xử lý nhất quán `user_version` cũ và không chấp nhận DB có cả hai nguồn trạng thái mâu thuẫn.
- [ ] **Tích hợp startup:** chạy migration trước phục vụ request; log version và lỗi không chứa dữ liệu nhạy cảm; từ chối schema lạ, version tương lai và trạng thái chuyển đổi không xác định. Giữ khả năng khởi động lại an toàn.
- [ ] **Kiểm tra tương đương và hỏng hóc:** so sánh schema có ý nghĩa giữa DB mới và từng fixture nâng cấp (cột, default, constraint, khóa, index); kiểm tra dữ liệu, chạy lại, lỗi khôi phục foreign key, ngắt/khởi động lại và rollback. Test SQLite trên file tạm, không chỉ `:memory:`.
- [ ] **Tài liệu vận hành:** mô tả DB được hỗ trợ, backup SQLite nhất quán, restore thử, điều kiện dừng, kiểm tra sau nâng cấp và đường khôi phục. Sau commit, quay về bản cũ bằng restore có thể mất dữ liệu ghi sau backup; không coi down migration là khôi phục an toàn.
- [ ] **Xác minh cuối:** khám phá mục tiêu bằng `leedevkit --help`, `leedevkit test --help`, `leedevkit targets`; chạy kiểm thử migration tập trung và các gate dự án áp dụng, bao gồm `leedevkit test all --json` khi cấu hình cho phép. Báo rõ lệnh, kết quả và phần không chạy.

## Tiêu chí hoàn thành

DB mới và DB legacy 19–23 nâng thành công, dữ liệu và ràng buộc được giữ; lỗi không tạo trạng thái hoàn tất giả; schema tương đương; DB không hỗ trợ bị từ chối mà không thay đổi. Có bằng chứng backup/restore trên fixture. Không thực hiện chuyển đổi DB người dùng nếu chưa được duyệt riêng.
