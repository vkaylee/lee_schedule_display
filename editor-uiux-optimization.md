# Tối ưu UIUX trang thiết kế

Status: Approved — implementation in progress

## Mục tiêu và phạm vi
Biến editor thành workspace vừa viewport: canvas trung tâm giữ đúng tỷ lệ, công cụ gọn, panel theo ngữ cảnh. Tiếp nối thay đổi tách trang đang có trong checkout; không thay API, dữ liệu layout, quyền hoặc màn hình công khai. Không mở rộng sang khôi phục draft khi hết phiên; lỗi này phải được báo riêng, không coi đã giải quyết.

## Quyết định giao diện
- Header: Quay lại, tên thiết bị, trạng thái lưu, nút Lưu chính. Toolbar: Thêm widget, bật/tắt panel, độ phân giải, Vừa màn hình/Vừa ngang, zoom.
- Desktop ≥1024px: canvas ở giữa; panel phải khoảng 320px, có thể đóng, hai tab Lớp / Thuộc tính. Không thêm sidebar trái thường trực. Khi chưa chọn widget, tab Thuộc tính có hướng dẫn rõ.
- Tablet/mobile <1024px: canvas là vùng chính; panel mở dạng sheet có nút đóng, quản lý focus và Escape, không ép canvas thành cột hẹp. Không phụ thuộc nhấp phải hoặc kéo thả để chỉnh sửa.
- Vừa màn hình là mặc định. Đo cả chiều rộng và chiều cao vùng canvas thực tế, thay cách ước lượng từ chiều cao cửa sổ; trừ padding và toolbar. Mở/đóng panel hoặc resize phải cập nhật tỷ lệ, không thay tọa độ đã lưu.
- Layout chưa có độ phân giải: dùng khung xem trước tạm 16:9, ghi rõ “Kích thước xem trước”; không tự ghi width/height, đổi lưới hoặc đánh dấu dirty. Chọn và áp dụng độ phân giải thật vẫn qua thao tác hiện có.
- Chỉ widget được chọn hiện khung và tay nắm; giảm nhãn/biểu tượng chồng lên canvas. Chế độ Xem trước ẩn lớp công cụ, không mở màn hình công khai thay cho dữ liệu nháp.
- Giữ design token và icon hiện có. Điều khiển trang độc lập không phụ thuộc ngầm vào ancestor dashboard; không áp CSS quản trị lên widget bên trong canvas.

## Công việc
- [ ] **Khung trang:** chỉnh `DisplayEditorPage.svelte` và `DisplayEditor.svelte` thành header/toolbar/workspace trong `100dvh`, có `min-height: 0`; canvas cuộn hai chiều khi zoom, panel cuộn riêng; tại mức zoom trình duyệt lớn hoặc chiều cao nhỏ phải vẫn tới được điều khiển, không cắt mất nội dung.
- [ ] **Canvas và zoom:** cập nhật `DisplayCanvas.svelte`, `display-layout.js` để nhận kích thước viewport editor thực tế, căn giữa khung, mặc định fit; thêm khung xem trước legacy không làm đổi config. Kiểm tra tỷ lệ landscape/portrait, fit, zoom và tọa độ kéo/resize sau khi thu phóng.
- [ ] **Panel theo ngữ cảnh:** tái sử dụng lớp/thuộc tính hiện có, đưa inspector desktop vào tab thay popover nổi; giữ lựa chọn khi đổi tab/đóng panel. Trên mobile dùng sheet, focus trap, Escape và khôi phục focus; tránh hai inspector cùng hoạt động. Tách component chỉ khi giúp quản lý vòng đời rõ hơn.
- [ ] **Toolbar và trạng thái:** đưa thêm widget vào thư viện bật/tắt; nhóm độ phân giải/zoom; giữ mẫu mặc định và mở public display dưới nhóm thao tác phụ. Giữ nguyên validation, xác nhận xóa, phản hồi đang lưu/lỗi; có trạng thái đang tải, tải lỗi và thử lại. Cập nhật `i18n.js` cho nhãn mới.
- [ ] **Phân cấp thị giác và khả năng dùng:** dùng token cho nút/input, khoảng cách và trạng thái chọn; giảm chrome trên canvas, bổ sung Xem trước và Thoát xem trước luôn truy cập được. Kiểm tra focus, nhãn icon, thao tác tọa độ bằng bàn phím và không truyền màu trạng thái đơn độc.
- [ ] **Test hành vi:** bổ sung test tỷ lệ theo viewport thật, legacy preview không sửa config, panel/selection/preview và tọa độ sau zoom; không chỉ regex CSS. Kiểm tra hồi quy lưu, tải lại, dirty guard và canvas công khai.
- [ ] **Xác minh cuối:** chạy `leedevkit test all --json`; Playwright trên bản build mới tại 1440×900, 1280×720, 768×1024, 390×844 và browser zoom 200%. Chụp/đọc screenshot; thử thêm/chọn/sửa widget, đổi panel, zoom, lưu/refresh, hủy rời trang và lỗi lưu. Nếu cần tạo lại ui-audit thì xác nhận trước vì mất DB tmpfs.

## Điều kiện nghiệm thu
- Ở desktop 1280×720, fit hiển thị trọn khung thiết kế và toolbar; không cuộn toàn trang chỉ để tới nút Lưu hoặc xem đáy canvas.
- Đóng panel tăng diện tích canvas; mở lại không mất selection/draft. Mobile không tràn ngang trang và mọi công cụ có lối truy cập rõ.
- Zoom và Xem trước không đổi dữ liệu hoặc trạng thái dirty; layout cũ không bị tự chuyển độ phân giải. Public display không thay đổi hình thức vì CSS editor.
- Báo bằng chứng test và screenshot của bản cuối; nêu rõ kiểm tra chưa chạy hoặc lỗi ngoài phạm vi. Không tự commit.

## Kết quả triển khai
- Đã triển khai workspace, viewport canvas thực, panel Lớp/Thuộc tính, sheet responsive, thư viện widget và chế độ xem trước; không tự đổi độ phân giải legacy.
- `leedevkit test all --json`: đạt unit/integration/lint 3/3, full_regression=true. `git diff --check`: đạt.
- Playwright: ảnh desktop 1280×720 và mobile 390×844; đo fit 1280×720 và 1440×900, tablet 768×1024 có sheet/focus isolation, mobile không tràn trang; đóng panel mở rộng canvas, preview không đổi dirty; thêm/sửa chữ, lưu và tải lại; hủy cảnh báo rời trang giữ draft đều đạt.
- Browser chạy build trước hai chỉnh sửa cuối: return sau Escape của hộp độ phân giải và bản dịch Preview; hai chỉnh sửa đã qua test đầy đủ, chưa nạp lại container để xem trực tiếp.
- Chưa nghiệm thu browser zoom 200%, kéo/resize sau zoom, lỗi HTTP khi lưu và hình thức public display. Lỗi mất draft khi session hết hạn nằm ngoài phạm vi, chưa sửa. Chưa commit.

## Đợt sửa và nghiệm thu tiếp — 2026-12-12
- Sửa focus sheet: đợi DOM bỏ inert trước khi trả focus; giữ opener ngoài sheet khi chuyển Lớp/Thuộc tính; lấy active canvas control khi mở từ canvas; có fallback nút Panel khi opener mất; trả focus khi chuyển breakpoint desktop sang mobile.
- Sửa focus khi đóng Thuộc tính: đợi tab Lớp render, không focus node đã bị tháo hoặc còn inert; fallback về nút tab trong panel.
- Sửa Escape: đóng độ phân giải trước khi thoát Preview; panel đã đóng không nhận Escape của Thuộc tính; canvas xử lý Escape của kéo/resize ở capture và chặn handler editor chạy tiếp.
- Thêm `web/src/editor-workspace.test.js` vào unit gate. Bốn test focus/Escape ban đầu đều thất bại trước sửa và đạt sau sửa; bổ sung hai test event ownership. Đây là test trích hàm, không thay thế browser E2E.
- `leedevkit test all --json` bản cuối: passed, unit/integration/lint 3/3, failed=0, skipped=0, full_regression=true; báo cáo `/tmp/editor-focus-verification.json`. `git diff --check`: đạt.
- Browser đã nạp build đầu đợt, đăng nhập admin và tạo/mở thiết bị thử; các sửa focus sau đó chưa được nạp lại để nghiệm thu browser. Công cụ `browser_run_code_unsafe` lỗi xử lý filename, không thực thi snippet. Thử CSS zoom không phải browser zoom 200%, không tính là nghiệm thu.
- Chặn nghiệm thu còn lại tại cuối đợt focus: handle resize/nhãn kéo nằm trong canvas transform nên quá nhỏ khi fit mobile. Browser zoom 200%, tọa độ kéo/resize, lỗi HTTP khi lưu, public display và browser của bản focus cuối vẫn chưa đạt đủ bằng chứng. Không kết luận hoàn tất nghiệm thu; chưa commit.

## Sửa điều khiển canvas thu nhỏ
- `DisplayCanvas.svelte`: đưa nút kéo/Thuộc tính/Preview trạng thái ra khỏi vùng transform; overlay resize dùng hitbox 44×44 CSS px, bám widget được chọn qua ResizeObserver/MutationObserver. Ẩn tay nắm giữa cạnh khi cạnh quá ngắn để giảm chồng hitbox.
- `WidgetNode.svelte`: tắt chrome trong widget khi bounded editor dùng overlay; truyền cờ qua container con. Public display không tạo observer selection hoặc overlay.
- Di chuyển bằng pointer trên nút riêng hỗ trợ mouse/touch/pen; giữ keyboard nudge/resize. Widget con lấy đúng DOM child-grid và số cột/hàng của container cha.
- Test bổ sung kiểm tra bounded overlay và quy đổi tọa độ root/nested tại scale 0.25, 0.5, 1, 2. Lần thử focused đầu không chạy được vì thiếu svelte/compiler; full gate có setup dependencies đã chạy thành công.
- Bản cuối `leedevkit test all --json`: 3/3, failed=0, skipped=0, full_regression=true (`/tmp/editor-overlay-accepted.json`); `git diff --check`: đạt.
- Browser bản overlay cuối tại 390×844: assert nút kéo cao ít nhất 44px, tay nắm 44×44px, trang không tràn ngang; chụp và xem `overlay-mobile.png`. Snapshot hình cho thấy chrome đã tách khỏi nội dung.
- Thử kéo thực bị phiên browser hết hạn trước thao tác; không tính là đạt. Chưa nghiệm thu đầy đủ browser zoom 200%, pointer resize/move, save HTTP failure, public display. Chưa commit.

## Sửa pointer drag — bản cuối
- Phát hiện toolbar drag snap theo vị trí tuyệt đối ngoài canvas; chuyển sang delta pointer chia kích thước bước lưới đã scale, làm tròn độc lập vị trí toolbar. Test qua scale 0.25/0.5/1/2, gồm dịch nhỏ qua ranh giới ô không làm widget nhảy.
- Browser tái hiện kéo chuột bị `pointercancel` do native drag. Thêm `preventDefault()` ở pointerdown trước capture; test kiểm tra default action bị chặn.
- Browser bản cuối tại 390×844: resize widget room từ 12×1 thành 11×3; kéo toolbar làm vị trí từ x=0/y=1 thành x=1/y=2; assert DOM grid-area `3 / 2 / span 3 / span 11` đạt. Lưu, assert Synced, reload và assert vị trí/kích thước vẫn đúng đều đạt.
- `leedevkit test all --json`: 3/3 passed, failed=0, skipped=0, full_regression=true (`/tmp/editor-pointer-final.json`). `git diff --check`: đạt trước lần reload cuối; không đổi code sau đó.
- Chưa nghiệm thu browser zoom 200%, pointer trực tiếp trên nested container, HTTP save failure và public display. Chưa commit.

## Nghiệm thu bổ sung trên bản pointer cuối
- Widget lồng: tạo container 4×3 và text con 4×2 qua UI; resize text thành 3×2 rồi kéo sang x=1/y=1. Assert DOM grid-area `2 / 2 / span 2 / span 3` đạt trên desktop 1440×900.
- Lỗi lưu: tạm mô phỏng riêng fetch POST layout trả HTTP 503 trong browser (không phải lỗi server thật). UI hiện mã lỗi và thông báo draft còn nguyên, không báo Synced; tọa độ text con giữ nguyên. Khôi phục fetch, bấm Save lại, assert Synced đạt.
- Public display: mở liên kết UI sau lưu; assert canvas hiện và không có selection-overlay/selection-tools/block-actions/resize/editor-toolbar. Chụp và xem `public-final.png`; không có chrome editor. Layout thử cố ý chồng widget nên ảnh không dùng làm baseline so sánh pixel.
- Viewport CSS 720×450 (kích thước CSS tương ứng 1440×900 ở zoom 200%): không tràn ngang, nút Save trong viewport, canvas còn dùng được; fallback chiều cao nhỏ cho phép cuộn dọc. Chụp và xem `editor-reflow.png`.
- Sheet tại viewport nhỏ: mở Panel, Escape, assert focus về nút Panel, inspector hidden và stage không inert đều đạt.
- Native browser zoom 200% vẫn chưa chạy: Control++ không đổi innerWidth/dpr; browser_run_code_unsafe lỗi filename nên không có CDP/browser-level zoom. Không coi viewport tương đương là chứng nhận native zoom.
- Không sửa code trong đợt nghiệm thu này; không chạy lại suite không đổi. Full regression gần nhất vẫn `/tmp/editor-pointer-final.json` 3/3. Chưa commit.
