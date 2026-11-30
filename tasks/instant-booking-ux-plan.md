# Tối ưu UI/UX xem lịch và đặt lịch tức thì

Status: Done

## Mục tiêu

Khi người dùng đăng nhập vào app, thấy ngay tình trạng phòng trống/bận, lịch hôm nay và có thể đặt/sửa lịch trong 1–2 thao tác mà không rời ngữ cảnh lịch đang xem.

## Hiện trạng

- `web/src/App.svelte`: mặc định vào `#overview` (3 thẻ KPI), chưa hiển thị lịch hay thao tác đặt phòng trực tiếp; thêm tầng `workspace-header` lặp tiêu đề và `bookingComposerOpen` ẩn toàn bộ điều hướng khi mở form.
- `web/src/Bookings.svelte`: chỉ có danh sách thẻ dọc; đặt `health-compact` phía trên nội dung chính; chưa có trạng thái phòng hiện tại hay bảng timeline theo phòng × giờ để bấm đặt nhanh.
- `web/src/BookingComposer.svelte`: chiếm toàn trang (`composer-page`), che khuất lịch hiện có nên khó đối chiếu giờ trống khi điền form.

## Ràng buộc

- Không thay đổi API Go, xác thực, CSRF, logic DST/múi giờ hay Public Display (`/display/:id`).
- Giữ nguyên `<ConfirmDialog>` (không dùng `alert`/`confirm`/`prompt`, đảm bảo `web/src/no-native-dialogs.test.js` pass).
- Mọi chuỗi UI mới có bản dịch `vi`, `en`, `zh-CN` trong `web/src/i18n.js` (đảm bảo `web/src/i18n.test.js` pass).
- Đảm bảo accessibility theo `.agent/rules/design-rules.md`: không chỉ dùng màu để biểu thị trạng thái, điều hướng bàn phím đầy đủ, focus trap & `Esc` cho drawer/modal, tôn trọng `prefers-reduced-motion`.

## Thiết kế chi tiết

### 1. Điểm vào & Điều hướng (`web/src/App.svelte`)
- Đổi mặc định `parseViewFromHash` từ `'overview'` sang `'bookings'`.
- Sắp xếp lại thứ tự tab: `Lịch phòng` → `Phòng` → `Thiết bị` → `Tổng quan` → `Tài khoản` → `Thời hạn token` (admin).
- Bỏ `workspace-header` (`<h1>Lịch phòng họp</h1>`) để đẩy nội dung chính lên sát topbar; giữ `header-alert` khi có lỗi phiên.
- Bỏ trạng thái ẩn trang `bookingComposerOpen` / `isBookingComposerPage`; truyền `defaultOrganizer={session.username}` xuống `<Bookings>`.

### 2. Logic trạng thái phòng & Timeline (`web/src/bookings-view.js`)
- `computeRoomAvailability(rooms, scheduleItems, nowSec, zone)`:
  - Tính trạng thái từng phòng `active`: `busy` nếu có item `live`, ngược lại `free`.
  - Phòng `free`: tính `freeUntil` (lịch sắp tới gần nhất trong ngày hoặc sau đó) và `quickRange` (làm tròn lên mốc 15 phút kế tiếp; mặc định 30 phút, co lại vừa khoảng trống nếu `freeUntil` còn 15–29 phút, hoặc bỏ qua khoảng hẹp hơn 15 phút để gợi ý khoảng trống kế tiếp).
  - Phòng `busy`: trả cuộc họp đang diễn ra (`ends` gần nhất) và `quickRange` bắt đầu ngay sau `current.ends` (hoặc khoảng trống >= 15 phút tiếp theo).
- `buildTimelineModel(rooms, scheduleItems, dateStr, zone)`:
  - Lọc các item không `canceled`/`skipped` giao với ngày `[dayStart, dayEnd)` theo `zone`, kẹp biên hiển thị cho lịch vắt qua đêm.
  - Khung giờ mặc định `07:00–20:00`, tự mở rộng nếu có lịch sớm hoặc muộn hơn.
  - Phân lane chồng lấn cho các item trùng giờ trong cùng phòng để render không đè nhau.

### 3. Màn hình Xem & Book tức thì (`web/src/Bookings.svelte`)
- Thu gọn phần `health-compact` thành pill trạng thái cạnh múi giờ khi `scanHealthy` và không có alert mới; chỉ mở `health-panel` khi scan lỗi/quá hạn hoặc còn alert chưa xác nhận.
- **Dải trạng thái phòng tức thời (Live Room Strip)** ngay đầu màn hình:
  - Mỗi phòng `active` hiển thị trạng thái **Trống** / **Đang họp** (kèm icon + chữ), mốc thời gian kế tiếp và nút **Đặt ngay** / **Đặt tiếp** mở Drawer điền sẵn phòng + `quickRange`.
- **Hai chế độ xem: `Timeline` (mặc định) & `Danh sách`**:
  - Toolbar gồm chuyển chế độ `Timeline` / `Danh sách`, điều hướng ngày (`<` `Hôm nay` `>` + `<input type="date">`), lọc phòng và tìm kiếm.
  - **Timeline Phòng × Giờ**: cột trái sticky tên phòng; vạch giờ hiện tại khi xem hôm nay; mỗi ô trống 30 phút là `<button>` có `aria-label` rõ phòng + khung giờ, bấm để mở Drawer prefill đúng phòng và giờ; bấm khối lịch để mở Drawer sửa/hủy.
  - **Danh sách & tab `Chuỗi lịch`**: giữ đầy đủ bộ lọc `Đang & sắp tới` / `Đã trôi qua` / `Đã hủy / Bỏ qua` và luồng quản lý chuỗi.

### 4. Slide-over Drawer đặt lịch (`web/src/BookingComposer.svelte`)
- Dùng `<dialog class="ui-drawer">` với `showModal()` (focus trap, đóng bằng `Esc` hoặc click backdrop khi `!busy`), giữ nguyên bảng lịch phía sau để đối chiếu giờ trống.
- Bước `form` dùng bố cục 1 cột gọn; khi chuyển sang bước `conflicts` hoặc `summary` của chuỗi lặp, tự mở rộng thành modal rộng (`min(94vw, 56rem)`).
- Hỗ trợ `request.prefill` (`roomId`, `startDate`, `startTime`, `endDate`, `endTime`) và `defaultOrganizer` (điền sẵn khi tạo mới, cho phép sửa).
- Giữ đồng bộ hash `#bookings/new` và `#bookings/edit`.

### 5. Styles, Icons & i18n (`web/src/styles.css`, `web/src/Icon.svelte`, `web/src/i18n.js`)
- Bổ sung CSS cho `.ui-drawer` (trượt phải trên desktop, sheet trên `< 640px`, tôn trọng `prefers-reduced-motion`), Room Strip và Timeline grid.
- Bổ sung icon `chevron-left`, `chevron-right` trong `Icon.svelte`.
- Bổ sung đầy đủ bản dịch `zhCN` trong `i18n.js` cho mọi chuỗi mới.

## Công việc

- [x] Viết test cho `computeRoomAvailability` và `buildTimelineModel` trong `web/src/bookings-view.test.js`, rồi triển khai logic trong `web/src/bookings-view.js`.
- [x] Cập nhật `web/src/App.svelte` (mặc định `#bookings`, thứ tự nav, bỏ chrome thừa, bỏ `isBookingComposerPage`, truyền `defaultOrganizer`).
- [x] Chuyển `web/src/BookingComposer.svelte` sang `<dialog>` Drawer hỗ trợ `prefill` và `defaultOrganizer`.
- [x] Cập nhật `web/src/Bookings.svelte` với Live Room Strip, Timeline Phòng × Giờ, giữ chế độ Danh sách & Chuỗi lịch.
- [x] Cập nhật `web/src/styles.css`, `web/src/Icon.svelte` và `web/src/i18n.js`.
- [x] Chạy `leedevkit test all --json` và kiểm thử trình duyệt (Playwright) trên desktop & mobile.

## Kiểm chứng

- `leedevkit test all --json` pass toàn bộ (`go test ./...`, `bun run --cwd web build`, `bookings-view.test.js`, `i18n.test.js`, `no-native-dialogs.test.js`, `go vet ./...`).
- Kiểm tra bằng Playwright trên stack thử (`docs/dev-accounts.md`): vào app thấy ngay lịch hôm nay & trạng thái phòng, đặt nhanh từ Room Strip, bấm slot trống trên Timeline mở Drawer đúng phòng/giờ, đóng bằng `Esc`, responsive trên mobile.

## Hoàn tất khi

Người dùng mở app thấy ngay phòng nào đang trống/bận và lịch trong ngày, bấm 1 chạm vào phòng hoặc slot giờ trống là mở Drawer đặt được ngay mà không mất ngữ cảnh, toàn bộ test và build đều xanh.
