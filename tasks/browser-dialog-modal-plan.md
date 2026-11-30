# Kế hoạch: Thay browser dialog bằng modal

Status: Approved

## Phạm vi
- Thay các lời gọi native `alert`, `confirm`, `prompt` trong mã ứng dụng bằng modal; không bao gồm dialog hệ thống như chọn tệp, in hoặc cảnh báo rời trang của trình duyệt.
- Đã tìm thấy 9 lời gọi `window.confirm`: `web/src/App.svelte` (1), `Bookings.svelte` (3), `Devices.svelte` (1), `DisplayEditor.svelte` (3), `Rooms.svelte` (1). Chưa thấy `alert` hoặc `prompt` trong source khảo sát.
- Giữ nguyên nội dung, bản dịch, thứ tự xử lý và tác dụng phụ; hủy hoặc đóng modal không thực hiện thao tác. Không đổi API hay dữ liệu.

## Các bước
1. [x] Rà soát lại toàn bộ source frontend, gồm script nhúng và các cách gọi native dialog; lập danh sách luồng và nhánh hủy/đồng ý. Xác nhận nơi cần bảo vệ dữ liệu chưa lưu.
2. [x] Tạo modal xác nhận dùng chung nhỏ nhất phù hợp Svelte 5, không thêm dependency nếu không cần. Có tên truy cập, focus ban đầu phù hợp, giữ focus trong modal, Escape/đóng tương đương hủy và trả focus về nút mở; xử lý khi phần tử mở không còn tồn tại. Hành động nguy hiểm có nhãn rõ ràng.
3. [ ] Thay 9 lời gọi tại năm component; bảo toàn xử lý bất đồng bộ, lỗi, bản dịch và trạng thái editor. Kiểm tra đồng ý chạy đúng một lần; hủy, Escape và đóng không gọi thao tác hoặc làm mất thay đổi.
4. [x] Thêm test tự động vào gate hiện có, quét tất cả source frontend có thể thực thi, kể cả Svelte/script nhúng, để chặn các dạng gọi trực tiếp `alert`, `confirm`, `prompt`, bao gồm dạng global, `window`, `globalThis` và truy cập thuộc tính tĩnh. Dùng parser/dependency sẵn có nếu phù hợp; test chính kiểm tra fixture vi phạm và fixture hợp lệ, không nhầm biến hoặc văn bản thông thường. Nêu rõ giới hạn với alias hoặc mã sinh động thay vì tuyên bố chứng minh mọi đường chạy.
5. [ ] Thêm kiểm thử hành vi tự động phù hợp hạ tầng dự án: đồng ý/hủy cho các nhóm thao tác, lỗi và thay đổi chưa lưu; kiểm tra keyboard, focus, và không phát native dialog trong các luồng đã chạy. Nếu chưa có browser runner tự động phù hợp, không giả định Playwright MCP là CI; ghi rõ giới hạn và dùng kiểm tra trình duyệt bổ sung.
6. [ ] **Xác minh cuối:** chạy test mới qua gate, `leedevkit test all --json`; kiểm tra trình duyệt các luồng thay đổi và cả hai ngôn ngữ. Báo chính xác kết quả, gate bỏ qua/lỗi và giới hạn coverage.

Đã thay 9 lời gọi và kiểm tra thủ công luồng tài khoản/phòng; chưa kiểm tra đầy đủ các luồng còn lại. Chưa có browser runner tự động trong gate.

## Hoàn tất khi
- Không còn lời gọi browser dialog trong phạm vi kiểm tra; test chống tái xuất hiện chạy trong gate dự án và chứng minh phát hiện các mẫu bị cấm.
- Cả 9 luồng xác nhận giữ hành vi đúng; modal thao tác được bằng bàn phím và không mất dữ liệu khi hủy.
- Đã báo bằng chứng kiểm thử và những trường hợp kiểm tra tĩnh hoặc runtime chưa bao phủ.

Phương án ít mã hơn: viết modal riêng ngay trong từng màn hình; tránh component dùng chung nhưng lặp xử lý focus và dễ lệch hành vi.
