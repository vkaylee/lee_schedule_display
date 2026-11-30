# Tách module widget và cấu hình đủ thành phần trong popover

Status: Implemented

## Mục tiêu
Tách 6 widget (`clock`, `branding`, `room`, `status`, `upcoming`, `footer`) thành các module/component riêng để mỗi widget tự định nghĩa đầy đủ thành phần chính lẫn phụ, nhãn hiển thị, quyền ẩn/hiện và cách dựng hình màu/`partStyles` riêng.

## Ràng buộc
- Giữ tương thích ngược cấu hình cũ (`hideParts`, `partStyles`, `subLayout`, `fontScale`, màu widget); không đổi API public hay quyền truy cập.
- Chỉ thành phần phụ mới cho phép nằm trong `hideParts`; mọi thành phần của widget (chính và phụ) đều cho phép cấu hình `partStyles` (`textColor`, `fontScale` 60–250%).
- Giữ chung khung kéo/thả/resize, layout lưới, bản xem trước và màn hình công khai trong `DisplayCanvas.svelte`.
- Đảm bảo đủ bản dịch `vi`, `en`, `zh-CN` và thao tác bàn phím/ARIA.

## Danh sách thành phần theo từng widget
- `clock`: `time` (Giờ — chính), `zone` (Múi giờ), `date` (Ngày tháng).
- `branding`: `eyebrow` (Nhãn phụ), `name` (Tên tổ chức — chính), `logo` (Logo / biểu tượng).
- `room`: `eyebrow` (Nhãn phụ), `name` (Tên phòng — chính), `accentBar` (Thanh màu bên).
- `status`: `pill` (Nhãn HIỆN TẠI), `icon` (Biểu tượng), `state` (Trạng thái — chính), `kicker` (Nhãn Sắp tới), `title` (Tiêu đề cuộc họp), `organizer` (Người tổ chức), `until` (Giờ kết thúc / tiếp theo), `remaining` (Thời gian còn lại), `progress` (Thanh tiến độ).
- `upcoming`: `heading` (Tiêu đề mục — chính), `count` (Số lượng lịch), `time` (Khung giờ — chính), `title` (Tiêu đề cuộc họp), `organizer` (Người tổ chức), `relative` (Nhãn Kế tiếp · Sau…), `duration` (Thời lượng họp).
- `footer`: `status` (Trạng thái kết nối — chính), `badge` (Trực tuyến / Ngoại tuyến), `zone` (Múi giờ).

## Công việc
- [x] Tạo module định nghĩa và component riêng cho từng widget dưới `web/src/widgets/` (`ClockWidget.svelte`, `BrandingWidget.svelte`, `RoomWidget.svelte`, `StatusWidget.svelte`, `UpcomingWidget.svelte`, `FooterWidget.svelte` và metadata chung `registry.js` thuần JS).
- [x] Cập nhật `web/src/display-layout.js` và `display.go`: đồng bộ danh sách phần hợp lệ cho `partStyles` (tất cả thành phần của widget, nâng giới hạn map lên số phần tối đa của `status`) và `hideParts` (chỉ thành phần phụ được phép ẩn).
- [x] Cập nhật `web/src/DisplayCanvas.svelte`: ủy quyền phần nội dung và CSS riêng của từng widget sang component tương ứng trong `web/src/widgets/`, giữ logic khung `.block`, `.canvas.fixed` và kéo/resize ở `DisplayCanvas.svelte`.
- [x] Cập nhật `web/src/DisplayEditor.svelte` và `web/src/i18n.js`: tab Chi tiết đọc danh sách thành phần và nhãn theo từng widget; thành phần chính không có checkbox ẩn (chỉ mở chỉnh màu và cỡ chữ %); bổ sung dịch `zh-CN`.
- [x] Cập nhật `display_test.go` và `web/src/display-layout.test.js` kiểm tra validation mới, SSR render từng widget và chạy `leedevkit test all --json`.

## Hoàn tất khi
Mỗi widget có module/component riêng; popover Chi tiết hiển thị đầy đủ cả thành phần chính và phụ đúng theo từng widget; chỉnh màu/% hoạt động cho cả thành phần chính lẫn phụ và toàn bộ `leedevkit test all --json` đạt.
