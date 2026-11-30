# Chuyển SQLite migration sang Goose

Status: Approved (2026-11-30)

## Mục tiêu và ràng buộc

Dùng Goose quản lý migration mới; bảo toàn dữ liệu DB SQLite hiện có, hỗ trợ `user_version` 19–23 và DB mới. Một instance; không giả định zero-downtime. Không sửa hoặc xóa DB thật khi phát triển, kiểm thử hay triển khai thử; mọi thử nghiệm dùng bản sao. Không tự đánh dấu DB lạ là đã migrate.

## Công việc

- [x] **Kiểm chứng tích hợp:** xác minh tài liệu và phiên bản Goose với `modernc.org/sqlite`, nhúng migration, transaction, dùng cùng connection và cơ chế version của Goose. Làm thử nghiệm trên DB tạm, đặc biệt PRAGMA foreign_keys ngoài transaction.
- [x] **Khóa hành vi cũ bằng test:** tạo fixture đại diện version 19–23 có dữ liệu và quan hệ; kiểm tra upgrade, dữ liệu, foreign key, version không hỗ trợ và schema không hợp lệ. Bổ sung ca lỗi giữa chuỗi và vi phạm foreign key phải rollback.
- [x] **Xây dựng chuyển đổi một lần:** DB legacy được nhận diện chặt chẽ, nâng lên schema 23 bằng các bước cũ trong transaction; xác minh schema và `foreign_key_check` trước khi ghi baseline Goose.
- [x] **Tạo migration khởi tạo Goose:** dùng schema version 23 làm baseline cho DB mới; DB đã chuyển đổi không chạy lại DDL khởi tạo. Version và lịch sử Goose trở thành nguồn quản lý duy nhất cho migration mới; `PRAGMA user_version` đưa về `0` khi hoàn tất và từ chối trạng thái mâu thuẫn.
- [x] **Tích hợp startup:** chạy migration trước phục vụ request; log version và lỗi không chứa dữ liệu nhạy cảm; từ chối schema lạ, version tương lai và trạng thái chuyển đổi không xác định. Giữ khả năng khởi động lại an toàn.
- [x] **Kiểm tra tương đương và hỏng hóc:** so sánh schema có ý nghĩa giữa DB mới và từng fixture nâng cấp (cột, default, constraint, khóa, index); kiểm tra dữ liệu, chạy lại, lỗi khôi phục foreign key, ngắt/khởi động lại và rollback trên file SQLite tạm.
- [x] **Tài liệu vận hành:** mô tả DB được hỗ trợ, backup SQLite nhất quán, restore thử, điều kiện dừng, kiểm tra sau nâng cấp và đường khôi phục trong `README.md`.
- [ ] **Xác minh cuối:** chạy kiểm thử migration tập trung và `go vet ./...`; `leedevkit test all --json` còn phụ thuộc hoàn thiện thay đổi frontend ngoài phạm vi (`web/src/App.svelte` thiếu `api.js`).

## Tiêu chí hoàn thành

DB mới và DB legacy 19–23 nâng thành công, dữ liệu và ràng buộc được giữ; lỗi không tạo trạng thái hoàn tất giả; schema tương đương; DB không hỗ trợ bị từ chối mà không thay đổi. Có bằng chứng backup/restore trên fixture. Không thực hiện chuyển đổi DB người dùng nếu chưa được duyệt riêng.
