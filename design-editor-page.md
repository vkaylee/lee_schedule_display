# Trang riêng chỉnh sửa thiết kế

Status: Approved

## Mục tiêu
Tách editor khỏi danh sách thiết bị thành trang làm việc toàn màn hình, ưu tiên canvas; giữ chức năng, dữ liệu, API và quyền hiện tại.

## Phạm vi và quyết định
- Dùng route hash riêng theo ID thiết bị, phù hợp điều hướng hiện tại; mở trực tiếp và tải lại vẫn vào đúng editor. Không thay route màn hình công khai.
- Danh sách thiết bị giữ nút Chỉnh sửa; editor có Quay lại và Lưu. Giữ tương tác hiện tại, sắp xếp lại thành canvas trung tâm, công cụ và thuộc tính hai bên; màn hình nhỏ dùng các pane hiện có.
- Chỉ người có quyền hiện tại được mở và lưu; xử lý thiết bị không tồn tại, bị thu hồi, lỗi tải và thiếu quyền. Không đổi API hoặc schema.
- Cảnh báo trước khi bỏ thay đổi chưa lưu: nút Quay lại, chuyển mục, Back/Forward; dùng cảnh báo trình duyệt khi tải lại, đóng tab hoặc rời website. Hủy phải giữ nguyên editor và dữ liệu. Không báo đã lưu khi yêu cầu lưu thất bại.

## Công việc
- [ ] Xác định route hash và cập nhật `web/src/permissions.js`, `web/src/App.svelte` để nhận diện editor, ẩn khung điều hướng thông thường và kiểm tra quyền; kiểm tra mở trực tiếp, tải lại, ID sai và thiếu quyền.
- [ ] Cập nhật `web/src/Devices.svelte`: nút Chỉnh sửa điều hướng đến route thiết bị; danh sách không còn gắn editor nội tuyến. Kiểm tra quay lại danh sách và không ảnh hưởng thao tác thiết bị khác.
- [ ] Tạo lớp trang editor tải thiết bị và danh sách phòng theo quyền hiện tại; truyền session/CSRF cho `web/src/DisplayEditor.svelte`. Xử lý loading, lỗi tải, thiết bị bị thu hồi hoặc không tồn tại; kiểm tra trạng thái tương ứng.
- [ ] Điều chỉnh bố cục `web/src/DisplayEditor.svelte` và canvas: thanh trên cùng, canvas ưu tiên, công cụ/thuộc tính hai bên; responsive, bàn phím, trạng thái focus và zoom. Giữ nguyên thao tác chỉnh sửa và preview.
- [ ] Tích hợp trạng thái `dirty` hiện có với cơ chế chặn điều hướng và `beforeunload`; xử lý đồng bộ lịch sử Back/Forward, lưu đang chạy và cleanup listener. Kiểm tra xác nhận, hủy, lưu thành công/thất bại và các trường độ phân giải chưa áp dụng.
- [ ] Bổ sung test cho route, phân quyền, tải dữ liệu, lưu và bảo vệ thay đổi chưa lưu; không chỉ kiểm tra chuỗi CSS. Kiểm tra thủ công luồng editor trên desktop và mobile, gồm Back/Forward và refresh.
- [ ] **Xác minh cuối:** chạy `leedevkit test all --json`; ghi rõ phase thiếu điều kiện hoặc thất bại. Kiểm tra trình duyệt qua Playwright với tài khoản phát triển có quyền tối thiểu, theo `docs/dev-accounts.md`; báo rõ nếu không thể xác minh.

## Hoàn thành khi
- Mở editor từ danh sách hoặc URL trực tiếp; tải lại đúng thiết bị mà không hiển thị danh sách phía dưới.
- Lưu và xem trước hoạt động như trước; thay đổi chưa lưu được bảo vệ trong các luồng rời trang nêu trên.
- Bố cục sử dụng được trên desktop và mobile; quyền, trạng thái lỗi và test liên quan được kiểm tra.
