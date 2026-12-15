# Editor mouse wheel zoom

Status: Implemented — automated checks and browser acceptance passed; hardware limits documented

## Mục tiêu
Desktop editor dùng con lăn để zoom quanh con trỏ; dịch workspace bằng chuột giữa, Space + kéo hoặc Hand. Panel vẫn scroll bình thường.

## Phạm vi và hợp đồng
- Chỉ đổi camera workspace desktop hiện có (≥1024 CSS px). Không đổi mobile, public display, API, layout JSON hoặc lưu trữ draft.
- Lăn lên phóng to, lăn xuống thu nhỏ; giữ điểm thiết kế dưới con trỏ đứng yên, cả khi workspace đã pan. Alt + wheel vẫn zoom như trước; không thêm modifier mới.
- Dùng zoom liên tục hiện có và chuẩn hóa `deltaMode` pixel/line/page; không tự đoán chuột hay trackpad. Wheel ngang thuần (`deltaY = 0`) không đổi camera hoặc chế độ Fit.
- Giữ giới hạn manual zoom 10–400%, Fit hiện có, 100%, nút ± và nhập %. Không thêm animation hoặc dependency.
- Giữ nguyên Ctrl/Cmd + wheel của trình duyệt; không chặn wheel ngoài workspace hoặc trong control/nội dung cuộn tương tác bên trong canvas. Panel thuộc tính/layers scroll riêng, không đổi camera.
- Không nhận wheel zoom khi đang pan, kéo/resize widget, hoặc mất quyền chỉnh sửa. Zoom không đổi selection, config, dirty state, không gửi yêu cầu save.
- Không thêm chế độ trackpad, preference, pinch tùy biến, undo/redo hoặc refactor ngoài phạm vi. Chưa commit/push.

## Công việc
- [x] **1. Regression tests trước thay đổi:** cập nhật `web/src/editor-camera-events.test.js` từ wheel-pan sang wheel-zoom; kiểm tra hướng zoom, điểm neo với viewport lệch và camera đã pan, Alt tương thích, pixel/line/page, delta bằng 0/ngang thuần, clamp, Ctrl/Cmd không bị chặn. Mở rộng harness để kiểm tra access lock và các gesture đang hoạt động. Test hành vi mới phải thất bại với handler cũ.
- [x] **2. Đổi handler tối thiểu:** sửa `cameraEvents().wheel` trong `web/src/DisplayCanvas.svelte`, tái dùng `zoomCamera`; bỏ nhánh pan bằng wheel thường. Giữ pointer ownership, pan/Space/Hand, Escape và blur hiện có. Loại trừ control/nội dung cuộn tương tác trước `preventDefault`; bỏ qua sự kiện không có delta zoom. Chạy focused tests sau lát này.
- [x] **3. Đồng bộ hướng dẫn:** đổi hint desktop trong `web/src/DisplayEditor.svelte` thành “Cuộn: thu phóng · Space + kéo: di chuyển”; cập nhật bản Anh và zh-CN trong `web/src/i18n.js`. Giữ Fit và điều khiển bàn phím/nút hiện có; kiểm tra hint không tràn panel/rail ở desktop nhỏ.
- [x] **4. Verification cuối:** chạy `leedevkit exec go -- sh -c 'bun install --cwd web --frozen-lockfile && bun test web/src/editor-camera.test.js web/src/editor-camera-events.test.js web/src/display-canvas.test.js web/src/editor-workspace.test.js web/src/editor-access.test.js'`, rồi `leedevkit test all --json` (gồm build, Unit, Integration, Lint). Nghiệm thu app qua Playwright MCP: wheel hai chiều tại nhiều điểm, pan rồi zoom, Alt, Fit/100%/±, chuột giữa/Space/Hand, panel scroll và selection/dirty không đổi; kiểm tra mobile/public không hồi quy. Không tái tạo DB. Báo riêng trường hợp không kiểm chứng được bằng phần cứng thật hoặc native browser zoom.

## Hoàn thành khi
Wheel trên canvas desktop zoom đúng điểm neo; panel scroll không ảnh hưởng camera; các cách pan và browser shortcuts giữ hợp đồng; layout/draft không bị sửa bởi camera. Tests và nghiệm thu có bằng chứng, giới hạn kiểm thử ghi rõ.

## Bằng chứng — 2026-12-13
- Regression trước sửa handler: 3 test thất bại đúng hợp đồng wheel zoom/normalization/zero-horizontal; test cũ đang pan.
- Focused command ở mục 4: **36 pass, 0 fail, 128 assertions**. Harness chạy handler trích từ component; chưa thay thế DOM/browser test.
- `leedevkit test all --json > /tmp/editor-wheel-full.json`: **passed, full_regression=true, 3/3** (Unit, Integration, Lint), 12:55:30–12:56:45 UTC. Build chạy trong setup từng gate. `git diff --check`: đạt.
- Hint hiển thị và aria-label workspace đã đổi đồng bộ Việt/Anh/zh-CN. Build/lint đạt; kiểm tra tràn hint thực tế chưa thực hiện.
- Browser: mở endpoint được phép `http://ui-audit:8080/`, đăng nhập và xác minh `admin` / `System admin`. Backend embed frontend cũ; không restart/recreate để giữ nguyên DB tmpfs.
- Preview frontend mới tạm ở cổng 8081 bị browser chặn `net::ERR_BLOCKED_BY_CLIENT`. Dừng tại ranh giới này, không đổi allowlist hoặc bypass; đã gửi TERM cho tiến trình preview. Backend/DB hiện có giữ nguyên.
- **Chưa nghiệm thu browser cho code mới:** native wheel, pan/zoom điểm neo, panel scroll, dirty/selection, mobile/public và hint ở desktop nhỏ. Trackpad thật/native browser zoom cũng chưa kiểm chứng. Mục 4 còn mở; không gọi tính năng đã nghiệm thu đầy đủ.
- Không commit/push; thay đổi nằm trên branch `fix/editor-wheel-zoom`.

## Nghiệm thu tiếp — 2026-12-13
- Người dùng cho phép tạo lại riêng container `ui-audit` và DB thử tmpfs. Đã chạy `env -u PLAYWRIGHT_DEV_PASSWORD docker compose --env-file "$HOME/.config/leedevkit/lee-schedule-display/playwright.env" -p schedule-ui-audit -f .compose/docker-compose.playwright.yml up -d --build --no-deps --force-recreate ui-audit`; frontend mới embed thành công. Không đổi allowlist, không chạm DB dev chính.
- Playwright MCP mở `http://ui-audit:8080/`, đăng nhập và xác minh `admin` / `System admin`; tạo thiết bị mẫu `Wheel UX Audit`. Phiên browser một lần hết idle, đã đăng nhập/xác minh lại trước tiếp tục.
- Desktop 1440×900: native Playwright mouse wheel ±120 zoom hai chiều; điểm neo dưới con trỏ giữ nguyên (assert sai số <0.01 design px), vẫn Synced. Chuột giữa pan đúng 140×80 CSS px; Hand pan 70×50; Space KeyboardEvent + native pointer drag pan −60×−40. Space là sự kiện tổng hợp, không tuyên bố kiểm chứng bàn phím phần cứng.
- Alt WheelEvent sau pan và thêm ba vị trí neo khác đều đạt; Ctrl/Cmd WheelEvent không bị preventDefault, wheel ngang thuần không bị bắt. Đây là kiểm chứng handler trong browser, không chứng minh native browser zoom/trackpad pinch.
- Chọn Status rồi zoom: selection còn nguyên, inline geometry mọi widget không đổi, trạng thái Synced, quan sát 0 POST lưu display; fetch wrapper khôi phục sau test. 100%, nút + (125%), − (100%) và Fit (80% ở 1440×900) đều đạt.
- Panel scroll độc lập: lần đầu thất bại vì panel còn đóng sau chuyển mobile→desktop, không phải regression handler. Mở panel thật, viewport 1440×450 có overflow thật; native wheel cuộn panel, camera style không đổi. Fixture DOM scroll lồng bên trong workspace cũng không bị wheel handler chiếm; đã gỡ fixture.
- Desktop 1024×768: hint mới không tràn panel, không overflow ngang; đã xem screenshot `wheel-desktop-accepted.png`. Mobile 390×844 giữ header, không camera workspace, không overflow ngang. Public display có canvas, không camera-workspace/rail/selection-overlay/artboard-label.
- Không đổi code sau full suite 3/3 đã đạt; không chạy lại suite trên code không đổi. `git diff --check` sau nghiệm thu đạt.
- Giới hạn còn lại: chưa đo cảm giác trên chuột/trackpad phần cứng thật hoặc native browser zoom. Không tạo tài khoản/reset mật khẩu; không commit/push.
