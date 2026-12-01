# Kế hoạch tối ưu SOLID và DRY

Status: Approved

Baseline và regression `leedevkit test all --json`: passed (unit, integration, lint). Playwright trên DB thử: đã kiểm tra nhánh cảnh báo chưa xử lý/đã xác nhận, ẩn lịch riêng tư, mở sửa hai bên, xác nhận cảnh báo, hộp thoại hủy và hủy một buổi. Đã lưu sửa giờ một buổi và xác nhận cảnh báo biến mất. Đã thử Tab/Shift+Tab và nhấn Enter khi focus ở nút quét; snapshot sau đó bị hệ thống từ chối nên chưa xác nhận kết quả. Chưa kiểm tra trạng thái loading/lỗi hoặc điều hướng bàn phím đầy đủ.

## Mục tiêu và giới hạn

Giảm trùng lặp và làm rõ trách nhiệm tại các điểm đã rà soát, không thay đổi hành vi. Giữ nguyên API, schema, mã lỗi HTTP, CSRF/RBAC, privacy, transaction, thứ tự kiểm tra và thời điểm phát SSE sau commit. Không thêm dependency, interface, package hoặc migration nếu chưa có nhu cầu thực tế. Không thay đổi các chỉnh sửa sẵn có ngoài phạm vi công việc. Không khẳng định đã rà soát toàn bộ codebase.

## Công việc

- [x] **1. Baseline và bảo vệ hành vi:** chạy `leedevkit test all --json`, lưu kết quả; kiểm tra test hiện có và bổ sung characterization test thiếu cho validation room/title/organizer, JSON sai định dạng hoặc thừa trường/nội dung, giới hạn body, quyền/CSRF/session, conflict, idempotency, rollback, privacy và các trạng thái cảnh báo. Phân biệt lỗi baseline với lỗi mới; không refactor khi chưa có kiểm chứng phù hợp.
- [x] **2. Validation lịch:** đối chiếu `bookings.go`, `occurrence.go`, `series_preview.go`, `series_scope.go`; trích helper nhỏ cho quy tắc room/title/organizer thực sự tương đương. Giữ riêng validation thời gian, version, hủy và mapping lỗi từng luồng. Kiểm thử giá trị rỗng, khoảng trắng, giới hạn độ dài và giá trị ngoài giới hạn ở từng đường vào.
- [x] **3. JSON nghiêm ngặt:** so sánh decoder trong các handler booking, room, series và user. Nếu hợp đồng tương đương, dùng helper nhận body limit; giữ từ chối unknown fields, trailing JSON, kích thước và HTTP status từng route. Nếu khác biệt không thể giữ rõ ràng, giữ code riêng; test các trường hợp biên trước và sau.
- [x] **4. Actor và quyền trong transaction:** đối chiếu SQL tại `bookings.go`, `rooms.go`, `occurrence.go`, `series.go`, `series_scope.go` và caller liên quan. Chỉ trích helper nhận transaction cho phần tương đương; giữ nguyên write lock, session/refresh, CSRF, permission, fail-closed và mapping 401/403/lỗi DB. Test quyền cho phép/từ chối, session hết hạn/thu hồi, CSRF và cập nhật đồng thời; không gom toàn bộ mutation.
- [x] **5. Cửa sổ recurrence:** so sánh `expandSeriesWindow` trong `series_preview.go` với `updateSeriesScope` trong `series_scope.go`. Bảo vệ khác biệt series vô hạn: create dùng `from = anchor`, update dùng `from = rule.Start`; chỉ trích phần chung nếu vẫn giữ hai hành vi. Test hữu hạn/vô hạn, start trong quá khứ/tương lai, horizon, DST, conflict và rollback.
- [x] **6. Tách trách nhiệm tạo series:** rà `storeSeriesWithOptions` trong `series.go`; nếu có lợi rõ ràng, tách các bước validation, conflict hoặc ghi dữ liệu thành helper nội bộ nhỏ. Giữ transaction duy nhất, thứ tự thực thi, idempotency, atomicity, audit và SSE sau commit. Chạy test xung đột đồng thời, idempotency, exceptions và rollback.
- [ ] **7. UI cảnh báo:** gom phần markup/action lặp tại `web/src/Bookings.svelte` bằng snippet nhỏ; giữ khác biệt acknowledged/unresolved, privacy, trạng thái disabled và hành động xác nhận. Build frontend; kiểm tra cả hai nhánh, edit/cancel từng bên, tải/lỗi và bàn phím bằng test UI phù hợp hoặc kiểm tra thủ công có ghi kết quả.
- [x] **8. LDAP và các trách nhiệm còn lại:** đánh giá tách đăng ký LDAP khỏi `registerUserHandlers` tại `users.go` chỉ khi giúp thay đổi độc lập rõ ràng; giữ nguyên routes, phân quyền và lỗi. Không tách `BookingComposer.svelte` hoặc `App.svelte` theo kích thước; chỉ tách logic khi xác định được ranh giới và test cụ thể. Nếu lợi ích không đủ, ghi quyết định bỏ qua.
- [ ] **9. Kiểm chứng cuối:** chạy lại `leedevkit test all --json`, đối chiếu baseline; xác nhận unit, integration, lint và build frontend theo target thực tế, báo rõ mọi lỗi hoặc bước không chạy. Review diff, kiểm tra không đổi contract/schema/dependency và không ảnh hưởng chỉnh sửa có sẵn; báo test UI thủ công và rủi ro còn lại.

## Thứ tự và hoàn tất

Bước 1 trước mọi refactor; bước 2–3 độc lập sau baseline; bước 4–6 thực hiện tuần tự do cùng chạm mutation/transaction; bước 7–8 có thể thực hiện độc lập sau bước 1; bước 9 cuối cùng. Mỗi bước là diff nhỏ, chạy test liên quan trước khi chuyển bước. Nếu helper làm sai lệch contract hoặc tăng độ phức tạp, giữ cách cũ và ghi lý do. Chỉ bắt đầu triển khai sau khi kế hoạch được phê duyệt.
