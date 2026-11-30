# Kế hoạch: Rà soát thành phần widget display

## Bối cảnh

Popover cho phép bật/tắt và chỉnh kiểu từng thành phần, nhưng một số phần bị CSS tự ẩn khi widget hẹp; preview dùng UTC thay vì múi giờ server. Rà soát sáu widget để điều khiển phản ánh đúng nội dung có thể hiển thị, giữ điều kiện dữ liệu và quyền riêng tư. Đặc tả hiện hành: `tasks/widget-part-style-plan.md`.

Giữ nguyên JSON, API và cấu hình đã lưu; không đổi ý nghĩa `hideParts`/`partStyles`. Không thêm thư viện. Không thể bảo đảm mọi nội dung vừa ở mọi kích thước: thiết kế co giãn, tránh tràn/chồng lấn và cho biết khi kích thước không đủ.

## Phụ thuộc

`WIDGET_DEFS`/`hideParts` → widget render → `DisplayCanvas` → editor và màn hình công khai. `/api/timezone` → editor preview → canvas → widget. Các lát widget độc lập; rà soát tổng hợp phụ thuộc các lát trước.

## Công việc

### 1. Đồng hồ và múi giờ preview

- Dùng `/api/timezone` như `PublicDisplay.svelte`; truyền múi giờ vào `DisplayCanvas` trong `DisplayEditor.svelte`. Xử lý lỗi tải rõ ràng, không giả vờ UTC là múi giờ thực.
- Sửa `ClockWidget.svelte` để nhãn zone bật không bị CSS ẩn chỉ vì ≤240px; bố trí phù hợp kích thước nhỏ, giữ bật/tắt `zone`/`date` và kiểu riêng.
- **Nghiệm thu:** preview và public dùng cùng timezone khác UTC, bao gồm qua ngày; trạng thái lỗi API rõ ràng; phần bật/tắt hoạt động ở layout hẹp/rộng.
- **Kiểm thử:** test tập trung và kiểm tra browser. **Phụ thuộc:** không. **Phạm vi:** M.

### 2. Kết nối và lịch tiếp theo

- Sửa `FooterWidget.svelte` và `UpcomingWidget.svelte`: không tự ẩn `badge`, `zone`, `organizer`, `duration` chỉ vì breakpoint; điều chỉnh responsive không ảnh hưởng trạng thái ngoại tuyến hoặc riêng tư.
- **Nghiệm thu:** mỗi phần bật/tắt đúng ở hai phía các ngưỡng 300px/220px; nội dung dài không chồng lấn; sự kiện riêng tư không lộ người tổ chức.
- **Kiểm thử:** test trạng thái có/không có lịch, private và browser ở kích thước hẹp/rộng. **Phụ thuộc:** không. **Phạm vi:** M.

### Checkpoint A

- Các lát 1–2 có test tập trung; kiểm chứng bằng browser ở kích thước thực tế, không chỉ SSR; so sánh preview với màn hình công khai. Ghi nhận kích thước không đủ và các kiểm thử chưa chạy.

### 3. Trạng thái và điều kiện hiển thị

- Sửa `StatusWidget.svelte`: khi phòng trống có lịch tiếp theo, `kicker` được bật có thể hiển thị độc lập với `title` và `organizer`; không hiển thị khi không có lịch hoặc trạng thái không xác định. Giữ bảo vệ sự kiện riêng tư.
- **Nghiệm thu:** nhãn hoạt động độc lập với tiêu đề/người tổ chức, không làm lộ nội dung riêng tư.
- **Kiểm thử:** tổ hợp bật/tắt và trạng thái đang họp, trống, không xác định, cuộc họp riêng tư. **Phụ thuộc:** không. **Phạm vi:** S.

### 4. Rà soát toàn bộ hợp đồng thành phần

- Lập ma trận từ `web/src/widgets/registry.js` cho sáu widget: mỗi phần chính/phụ, bật/tắt, kiểu riêng, điều kiện dữ liệu và kích thước. Đối chiếu render, editor, validator trong `display.go`, `display-layout.js`; sửa sai lệch xác nhận được, giữ tương thích dữ liệu cũ.
- **Nghiệm thu:** mọi thành phần có hành vi và điều kiện hiển thị rõ ràng; khác biệt có chủ đích được ghi lại; dữ liệu cũ vẫn đọc/lưu được.
- **Kiểm thử:** trạng thái có/không có dữ liệu, tên dài, private/offline, `vi`/`en`/`zh-CN`, style và hide/show từng phần. Nếu cần đổi schema/hợp đồng, dừng để thống nhất riêng.
- **Phụ thuộc:** 1–3. Chia nhỏ theo widget nếu cần.

### Checkpoint B — nghiệm thu

- Chạy test tập trung và `leedevkit test all --json`; kiểm thử browser trên môi trường dữ liệu thử theo `docs/dev-accounts.md`: editor, lưu/tải lại, public, kích thước hẹp/rộng, zoom và bàn phím.
- Ghi rõ kết quả, lỗi hoặc kiểm thử còn thiếu. Không khẳng định kiosk vật lý đã được kiểm thử nếu chưa thực hiện.

## Rủi ro

- Widget rất nhỏ hoặc font lớn không thể chứa mọi phần: xác định giới hạn có thể dùng và cảnh báo thay vì che nội dung lặng lẽ.
- Múi giờ API lỗi: trạng thái preview phải minh bạch và không làm hỏng cấu hình đã lưu.
- Dữ liệu lịch và riêng tư có điều kiện: kiểm thử nhiều trạng thái để không làm lộ thông tin cuộc họp.
