# Padding/margin cho screen và mọi widget

Status: Approved — triển khai theo yêu cầu 2026-12-04
Ngày: 2026-12-04

## Mục tiêu và hợp đồng
- Screen và mọi widget, kể cả container/rectangle, có padding/margin đều bốn cạnh hoặc riêng Trên/Phải/Dưới/Trái. Inspector mặc định liên kết; “Mặc định” bỏ override, `0` là override thật. Spacing không phụ thuộc trạng thái status.
- Thêm `spacing?: { padding?: number | Edges, margin?: number | Edges }` tại root config và từng block; `Edges = { top, right, bottom, left }`, đủ bốn cạnh. Mỗi số nguyên `0–128`, đơn vị px thiết kế. Từ chối null, mảng, khóa lạ, thiếu cạnh, số âm/lẻ/ngoài khoảng; kiểm tra đồng nhất Go/JS.
- Giữ nguyên trường scalar `padding`/`margin` cũ và cách hiển thị legacy khi không có override mới. Từng thuộc tính trong `spacing` thắng thuộc tính legacy tương ứng; không tự đổi dữ liệu lúc đọc. Editor khi sửa dùng `spacing`, xóa scalar tương ứng để tránh reset làm giá trị cũ xuất hiện lại. JSON lưu được `0`; reset bỏ thuộc tính và dọn object rỗng. Không migration DB, không dependency mới.
- Screen margin là inset trong khung độ phân giải: canvas nhỏ lại bên trong, không tăng kích thước màn hình; padding nằm trong canvas. Widget margin nằm trong vùng grid được cấp; padding nằm trong border widget. Giữ x/y/w/h, gap và quan hệ cha-con; không kế thừa spacing, không margin âm, không thêm gap editor.
- Dùng CSS box model; giữ responsive/fixed/zoom và nền cũ nếu thiếu override. Trường hợp vùng quá nhỏ: không kích thước âm/scroll ngoài screen; cảnh báo clipping, không âm thầm sửa giá trị đã lưu.
- Đây là mở rộng schema v1/v2 hiện có; backend mới phải có trước editor mới. Backend cũ strict sẽ từ chối `spacing`: không tuyên bố rollback về binary cũ tương thích dữ liệu mới.

## Công việc, theo thứ tự
- [x] **1. Regression/hợp đồng:** thêm fixture hợp lệ/bất hợp lệ trong `testdata/widget-composition.json`, assertion trong `display_composition_test.go` và `web/src/display-layout.test.js`. Kiểm tra scalar legacy, spacing mới, `0`, từng thuộc tính ưu tiên, reset và cây lồng nhau. Test mới phải thất bại trước triển khai.
- [x] **2. Backend:** thêm kiểu spacing nhỏ, decode/validate nghiêm ngặt trong `display.go`; áp dụng cho root và mọi loại block. Giữ giới hạn cây/payload, strict unknown fields, branding legacy và backup raw. Xác minh GET/POST/reload, clone và public API giữ đủ bốn cạnh/zero, input sai trả 400 không đổi config đã lưu.
- [x] **3. Renderer:** thêm helper resolve/style tối thiểu trong `web/src/display-layout.js`; cập nhật `DisplayCanvas.svelte` và `widgets/WidgetNode.svelte`. Dùng khung screen có inset và canvas grid bên trong; widget dùng margin/padding trên box hiện có nếu đủ. Điều chỉnh scale/hit-testing theo grid thực, không thêm wrapper cho mọi node nếu không cần. SSR xác nhận style và fallback legacy, không mutation config.
- [x] **4. Inspector:** dùng một control spacing nhỏ tái sử dụng trong `DisplayEditor.svelte`, thay các input padding/margin rời hiện có; screen có cùng nhóm. Liên kết/mở bốn cạnh, reset riêng padding/margin, nhãn số và nút có accessible name; mở liên kết giữ nguyên các cạnh, liên kết lại dùng cạnh trên cho cả bốn. Chế độ liên kết chỉ là UI, suy ra từ giá trị, không lưu thêm config. Cập nhật vi/en/zh-CN trong `i18n.js`; giữ đường save mọi trường root mới.
- [ ] **5. Kiểm tra cuối:** chạy `leedevkit test all --json` và `git diff --check`. Dùng Playwright MCP tại `http://ui-audit:8080/`, đăng nhập theo `docs/dev-accounts.md`; kiểm tra screen/widget/container lồng, bốn cạnh khác nhau, zero/reset, save/reload/public, drag/resize chuột và bàn phím, zoom/mobile/portrait/landscape, clipping và status đổi preview không đổi spacing. Nếu chưa kiểm tra touch thật hoặc browser bị chặn, ghi rõ; không coi SSR là bằng chứng hình học browser.

## Ghi nhận triển khai
- Dùng allocation wrapper chỉ khi widget có spacing override (legacy dùng `display: contents`); clip phần vượt ô vì CSS border-box vẫn có kích thước sàn bằng padding/border. Screen margin dùng grid inset trong khung cố định, không padding trực tiếp lên khung. Giá trị đã lưu không bị clamp.
- Regression đã chứng minh RED trước backend/helper mới; kiểm tra API bao gồm read/save/public/clone và từ chối null. Review nguồn phát hiện và sửa grid có track bằng zero cùng việc xóa một cạnh làm mất ba cạnh còn lại.
- Kiểm tra cuối code: `leedevkit test all --json` PASS 3/3 (unit/integration/lint), full_regression=true, không skip; `git diff --check` PASS. Dev restart qua wrapper thành công, `/api/health` trả `{"status":"ok"}`, asset đang phục vụ có control/renderer spacing mới. Chưa commit/push.
- Browser UI bị chặn ở đăng nhập `admin` bằng secret quy định: `Invalid username or password.` Đã dừng, không reset tài khoản/tạo lại stack. Chưa xác minh hình học/drag/resize/touch/responsive bằng browser; bước 5 chưa hoàn tất.

## Hoàn tất khi
Layout cũ không đổi nếu chưa chỉnh; spacing mới giữ đúng sau reload và ở public display; bốn cạnh/zero/reset đúng trên mọi loại widget và screen; grid/drag/resize không lệch; kiểm tra cuối có kết quả và giới hạn rõ ràng. Chưa tự commit, merge, push hoặc restart dev khi chỉ lập kế hoạch.
