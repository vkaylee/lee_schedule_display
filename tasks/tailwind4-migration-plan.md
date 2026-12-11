# Kế hoạch chuyển đổi sang Tailwind CSS 4

Ngày lập: 2026-12-09. Trạng thái: **người dùng đã duyệt; T0 baseline đã thực hiện, T1 đã viết mã/qua full gate và kiểm UI đại diện trên 8080; checkpoint A còn mở vì thiếu context và nghiệm thu thiết bị**. Bằng chứng: [tailwind4-baseline.md](tailwind4-baseline.md), [tailwind4-t1-report.md](tailwind4-t1-report.md).

## 1. Mục tiêu và phạm vi

Chuyển styling tĩnh của frontend Svelte sang Tailwind CSS 4 theo từng luồng đang hoạt động. Giữ nguyên thiết kế, logic nghiệp vụ, quyền truy cập, nội dung ba ngôn ngữ, API và JSON cấu hình màn hình. Không coi việc cài package là hoàn tất chuyển đổi.

Phiên bản stable trả về từ npm `/latest` trong lượt khảo sát: **`tailwindcss@4.3.5` và `@tailwindcss/vite@4.3.5`**. Metadata plugin khai báo Vite `^5.2.0 || ^6 || ^7 || ^8`, phù hợp Vite `^8.4.0` trong dự án. Trước khi triển khai, kiểm tra lại stable thuộc major 4 và peer dependencies; ghi phiên bản thực tế vào checklist, khóa hai package cùng phiên bản cụ thể và cập nhật Bun lockfile. Không dùng prerelease hoặc nâng major ngoài phạm vi.

Chrome/WebView 121 người dùng cung cấp vượt mức Chrome 111 tối thiểu trong tài liệu Tailwind 4. Đây không phải bằng chứng đã kiểm thử production CSS hoặc toàn bộ thiết bị đang vận hành.

### Ngoài phạm vi

- Không thay Svelte/Vite, thêm component framework, dark mode hoặc thiết kế lại màn hình.
- Không thay DB, API, quyền, lịch lặp, cấu hình widget hoặc thuật toán bố trí.
- Không loại bỏ mọi inline style: hình học, màu và tỷ lệ do dữ liệu quyết định vẫn cần CSS variables/inline style.
- Không commit, push hoặc deploy nếu chưa được yêu cầu riêng.

## 2. Hiện trạng đã khảo sát

- `web/package.json`: Svelte 5, Vite 8.4, chưa có Tailwind. `web/vite.config.js` chỉ có plugin Svelte.
- `web/src/main.js` nhập một CSS global là `styles.css` rồi mount `App.svelte`.
- `web/src/styles.css`: token semantic, reset tối thiểu, focus, component chung và các selector rộng như `.workspace-content button`.
- Phần lớn component có `<style>` scoped. `App.svelte`, `DisplayEditor.svelte`, `Bookings.svelte`, `BookingComposer.svelte` lớn; phải chia theo vùng giao diện, không đổi toàn file một lượt.
- `DisplayEditor` và `PublicDisplay` dùng chung `DisplayCanvas`; canvas render qua `widgets/WidgetNode.svelte` và các widget con.
- Canvas/WidgetNode có hình học inline, spacing, grid đệ quy và `--w-*`/`--p-*`. Có DOM hooks phục vụ đo clipping và ẩn dòng Presence.
- Presence hiện có contact bên dưới status, container queries tại 270px và 560px. Không khôi phục bố trí contact theo cột riêng từ phiên bản cũ.
- Gate trong `leedevkit.toml` đã cài frontend bằng frozen lockfile, build frontend, chạy test JS được liệt kê cùng Go và lint frontend. Chưa có gate E2E tự động được cấu hình.
- `.compose/Dockerfile.prod` dùng Bun build frontend rồi embed `web/dist` vào Go binary. Phải kiểm chứng cả production path, không chỉ Vite development.

Khảo sát dựa trên đọc/tìm trực tiếp source và một lượt khảo sát component riêng. Coverage metadata đã kiểm tra các đường dẫn dựa vào; graph symbol lookup không trả kết quả dùng được do lỗi tham số công cụ. Không coi index là bằng chứng kiểm tra toàn bộ source. `web/bun.lock` được đọc trực tiếp vì coverage báo freshness `not_tracked`.

## 3. Quyết định kỹ thuật

### 3.1. Cấu hình CSS-first, Vite plugin chính thức

Thêm `tailwindcss` và `@tailwindcss/vite` vào devDependencies; giữ plugin Svelte. Không thêm PostCSS, CDN hoặc `tailwind.config.js` khi không cần.

Dùng prefix **`tw:`** cho utilities, ví dụ `tw:flex`, `tw:items-center`, `tw:hover:opacity-90`. Prefix tránh trùng class nghiệp vụ sẵn có như `block`, `fixed`, `inset`, `container`; không giải quyết thay cho thiết kế cascade.

### 3.2. Không bật Preflight trong đợt chuyển đổi

Dùng import riêng theo tài liệu chính thức, không nhập toàn bộ `tailwindcss`:

```css
@layer theme, base, components, utilities;
@import "tailwindcss/theme.css" layer(theme) prefix(tw);
@import "tailwindcss/utilities.css" layer(utilities) prefix(tw);
```

Giữ reset tối thiểu hiện hữu. Vì không có Preflight, các utility phải chỉ rõ style cần thiết: không mặc định `border` tự có `solid`, không dựa vào reset margin của heading, padding của control hoặc font kế thừa. Pilot phải kiểm tra trường hợp này. Không bật Preflight vào cuối kế hoạch như một bước dọn tự động; đó là thay đổi hành vi toàn ứng dụng cần quyết định riêng.

### 3.3. Token và source scanning

- Giữ các CSS variables semantic hiện tại làm nguồn giá trị trong giai đoạn chuyển tiếp. Dùng `@theme inline` để ánh xạ semantic utility tới biến hiện hữu khi phù hợp; tên mới phải tránh vòng tham chiếu hoặc xung đột với `--font-*`, `--radius-*`, `--shadow-*` sẵn có.
- Không đổi bảng màu, font, radius, spacing hoặc breakpoint để chạy theo mặc định Tailwind. Khi giá trị cũ chưa có token, giữ giá trị chính xác hoặc bổ sung token có ý nghĩa.
- Giới hạn source scanning vào thư mục frontend cần thiết bằng cấu hình CSS được xác minh với phiên bản cài. Kiểm tra build từ working directory gốc lẫn frontend; không quét `web/dist`, test artifacts hoặc `.claude/worktrees`.
- Không dựng class bằng `bg-${color}-500` hoặc nội suy giá trị runtime. Dùng mapping chứa class hoàn chỉnh cho tập trạng thái hữu hạn; dùng variables/inline cho giá trị cấu hình liên tục. Không safelist hàng loạt.

### 3.4. Cascade: chuyển quyền sở hữu từng thuộc tính

CSS unlayered, gồm nhiều CSS scoped Svelte, thắng normal declarations trong layer utilities. Chỉ thêm class Tailwind rồi giữ declaration cũ không chứng minh đã chuyển đổi.

- Với mỗi vùng chuyển, lập danh sách thuộc tính đang do selector nào sở hữu. Chuyển declaration tĩnh sang utility rồi xóa declaration cũ tương ứng; giữ class DOM nếu logic hoặc selector khác còn dùng.
- Với CSS global dùng chung, chỉ chuyển rule đã kiểm kê consumer sang `@layer base`/`components` theo phạm vi nhỏ và kiểm tra toàn bộ consumer. Không bọc toàn bộ stylesheet hoặc mọi scoped style vào layer trong một lần.
- Giữ CSS đặc thù động unlayered khi đó là override có chủ ý và ghi rõ lý do; tránh utility cùng sở hữu chính thuộc tính ấy.
- Không dùng cấu hình `important` toàn cục hoặc thêm `!important` hàng loạt để vượt cascade. Declaration `!important` hiện hữu cho allocation phải được đánh giá riêng, không xóa máy móc.
- Không dùng `@apply` để đổi tên CSS cũ rồi gọi đó là migration. Ưu tiên utility trong markup; component dùng lại hiện tại vẫn giữ API. Nếu thật sự cần Tailwind directive trong `<style>` scoped, dùng `@reference` theo tài liệu, tránh phát sinh bản sao theme/utilities.

### 3.5. CSS động được giữ có chủ đích

Giữ các giá trị grid, drag/resize, vị trí popover, scale canvas, timeline, progress và theme từng part. Giữ fallback và thứ tự ưu tiên Common/state/per-part; giữ reset theme ở container con. CSS chuyên biệt cho container queries, pseudo-elements hoặc animation được giữ nếu biểu diễn bằng utility làm hợp đồng khó kiểm chứng hơn.

Kết thúc phải có danh mục CSS còn lại kèm lý do. Không đặt tiêu chí tùy tiện như xóa 100% CSS hay giảm một tỷ lệ dòng cố định.

## 4. Đồ thị phụ thuộc

```text
Baseline + kiểm kê cascade (T0)
  → pipeline Tailwind + pilot Banner (T1)
  → primitives/dialogs (T2) → auth/navigation shell (T3)
                            → quản trị phòng/quyền (T4)
                            → thiết bị/DB stats (T5)
                            → booking form (T6)
                            → lịch list/timeline (T7) → lịch sử/chi tiết (T8)

T1 + T2 → Presence pilot trong renderer hiện tại (T9)
       → widgets đơn giản (T10) → status/upcoming (T11)
       → canvas/WidgetNode dùng chung (T12)
       → editor: preview/layers (T13) → inspector (T14)
       → public display shell (T15)

T3–T15 → dọn CSS và nghiệm thu production (T16)
```

Chạy tuần tự là mặc định để tránh cùng sửa `styles.css` và shared test cache. Nếu triển khai song song sau này, chỉ tách component độc lập sau khi token/cascade thống nhất; không chạy nhiều gate dùng shared Bun cache cùng lúc.

## 5. Quy tắc kiểm chứng cho mọi lát

**V1 — tự động:** `leedevkit test go --unit-only --json`, sau đó `leedevkit test go --lint-only --json`, chạy tuần tự; `git diff --check`. Setup gate thực hiện frozen install và frontend build. Không gọi focused pass là full regression.

**V2 — UI:** dùng ứng dụng build mới tại `http://ui-audit:8080/`, theo `docs/dev-accounts.md`, tài khoản quyền thấp nhất phù hợp. Kiểm tra đúng account/role, chỉ dùng secret placeholders từ tài liệu; không đọc secret/token. Không tạo lại DB, đổi mật khẩu hoặc xóa fixture có sẵn để vượt lỗi đăng nhập. Nếu cần fixture mới có ghi dữ liệu, chốt phạm vi môi trường và quyền thao tác trước; không dùng dữ liệu vận hành.

Mỗi lát kiểm tra trạng thái loading/empty/error/disabled có liên quan, vi/en/zh-CN, bàn phím/focus và console/network. Đo computed style/bounding box cho thay đổi cascade, không chỉ chụp screenshot. So sánh screenshot cùng dữ liệu và viewport; đồng hồ/thời gian động phải cố định bằng fixture hợp lệ hoặc được ghi nhận khi so sánh.

**V3 — checkpoint:** `leedevkit test all --json`, không che gate lỗi/skip; review diff và bằng chứng UI trước bước tiếp theo. Tests SSR bảo vệ markup/nội dung nhưng không xác nhận CSS, layout hay clipping thực tế.

Nếu thêm test JS mới, phải nối nó vào gate liệt kê trong `leedevkit.toml`; không giả định file mới sẽ tự chạy. Tránh thêm test chỉ kiểm tra chuỗi tên class mà bỏ qua hành vi.

## 6. Các tác vụ triển khai

Mỗi tác vụ dưới đây phải đạt V1 và V2 trong phạm vi liên quan. File test hoặc gate chỉ sửa khi thật sự cần bảo vệ hợp đồng; giữ lát tối đa khoảng 5 file, tách tiếp nếu vượt.

### T0 — Baseline và bản đồ cascade

**Phụ thuộc:** không. **Quy mô:** nhỏ; tài liệu/bằng chứng, không đổi runtime.

**File:** kế hoạch này và `tasks/todo.md`; screenshot/artifact theo công cụ UI.

**Nghiệm thu:**
- Ghi baseline build, gate, kích thước CSS raw/gzip và ảnh các nhóm màn hình bằng fixture không chứa dữ liệu cá nhân thật.
- Kiểm kê consumer của global controls, DOM hooks và các thuộc tính phải giữ; xác nhận WebView mục tiêu và môi trường thử được phép.
- Lỗi nền hoặc UI không truy cập được phải ghi rõ; không lấy lỗi cũ làm lý do bỏ kiểm chứng migration.

**Kiểm chứng:** V3 baseline; V2 chụp auth, booking, editor/preview và Presence/public. Chưa chạy các bước này trong lượt lập kế hoạch.

### T1 — Tailwind pipeline và một Banner dùng thật

**Phụ thuộc:** T0. **Quy mô:** vừa, 5 file.

**File:** `web/package.json`, `web/bun.lock`, `web/vite.config.js`, `web/src/styles.css`, `web/src/Banner.svelte`.

**Nghiệm thu:**
- Hai package stable major 4 cùng phiên bản được khóa; frozen install và production frontend build hoạt động, không nâng package ngoài phạm vi.
- Prefix, scan path, token bridge và no-Preflight chạy đúng; chuyển một Banner thật để chứng minh CSS được generate và declaration legacy không lấn utility.
- Banner lỗi/thành công và các màn hình chưa chuyển không đổi hình thức; border, font, heading và controls không bị reset ngầm.

**Kiểm chứng:** V1/V2; kiểm tra CSS artifact có utility pilot, computed style đúng và không chứa utility phát sinh do quét worktree/build output.

### Checkpoint A — Khả thi trước chuyển hàng loạt

Chỉ qua khi T0–T1 đạt V3; UI chưa chuyển giữ baseline; render pilot trên Chrome/WebView 121 hoặc ghi rõ chưa có thiết bị và dừng phần nghiệm thu thiết bị. Lỗi cascade/pipeline phải giải quyết ở đây.

### T2 — Dialog và control chung

**Phụ thuộc:** T1. **Quy mô:** vừa.

**File:** `Modal.svelte`, `ConfirmDialog.svelte`, `LanguageMenu.svelte`, `Icon.svelte`, `styles.css` trong `web/src/`.

**Nghiệm thu:**
- Dialog mở/đóng đúng, Escape/Tab và trả focus không đổi; icon giữ kích thước và ngôn ngữ menu không tràn.
- Global rules chỉ dọn khi biết đủ consumer; controls ngoài component đã chuyển không bị đổi.
- Focus-visible, disabled và reduced-motion được giữ.

**Kiểm chứng:** V1/V2 cho form trong modal, confirm hủy/xác nhận trên fixture được phép và chọn ba locale. Không thực hiện thao tác hủy/xóa dữ liệu thật chỉ để thử nút.

### T3 — Đăng nhập và khung quản trị

**Phụ thuộc:** T2. **Quy mô:** nhỏ về số file; chia vùng markup trong file lớn.

**File:** `web/src/App.svelte`, `web/src/styles.css`.

**Nghiệm thu:**
- Auth form, loading, lỗi, password visibility và navigation giữ hành vi.
- Header/sidebar/content đúng ở 320/768/1024/1440px; trang theo quyền không bị lộ hoặc mất.
- Không thay script xử lý session, CSRF hoặc routing để phục vụ CSS.

**Kiểm chứng:** V1/V2; role thấp quyền và admin theo tài khoản sẵn có, đăng nhập/đăng xuất bình thường.

### T4 — Quản lý phòng và quyền

**Phụ thuộc:** T3. **Quy mô:** vừa.

**File:** `web/src/Rooms.svelte`, `web/src/Roles.svelte`, phần CSS liên quan trong `web/src/styles.css`.

**Nghiệm thu:**
- Bảng/list/form, validation và permission controls giữ trạng thái và layout responsive.
- Tên dài, empty/error và focus trong modal không tràn hoặc mất nội dung.
- Không đổi payload/quyền hoặc logic mutation.

**Kiểm chứng:** V1/V2 bằng fixture được phép và các thao tác không phá dữ liệu sẵn có.

### Checkpoint B — Nền UI quản trị

Sau T2–T4: V3; rà toàn bộ consumer của global controls đã chỉnh, xác nhận không đổi CSS các màn hình còn lại.

### T5 — Thiết bị và DB stats

**Phụ thuộc:** T3. **Quy mô:** vừa.

**File:** `web/src/Devices.svelte`, `web/src/DatabaseStats.svelte`, phần CSS liên quan trong `web/src/styles.css`.

**Nghiệm thu:**
- Danh sách thiết bị, trạng thái và lối vào editor giữ layout; các thao tác chỉ hiện đúng quyền.
- Stats/loading/error giữ số liệu và cách đọc, không thêm chart hoặc đổi logic dữ liệu.
- Không gọi thao tác xóa/thu hồi thật khi chưa có fixture và quyền thử tương ứng.

**Kiểm chứng:** V1/V2 với tên dài, list rỗng và quyền phù hợp.

### T6 — Form tạo và sửa booking

**Phụ thuộc:** T2–T3. **Quy mô:** nhỏ về số file; một luồng hoàn chỉnh.

**File:** `web/src/BookingComposer.svelte`, phần CSS liên quan trong `web/src/styles.css`.

**Nghiệm thu:**
- Toàn bộ form đơn/lặp, validation, privacy và chọn phạm vi sửa giữ cách hoạt động.
- Các input, select, checkbox, lỗi và action footer không bị lệch do thiếu Preflight hoặc cascade.
- Không thay rule ngày giờ, recurrence hoặc quyền.

**Kiểm chứng:** V1/V2 trên draft/fixture được phép; bàn phím, màn hình hẹp và thông báo trùng lịch.

### T7 — Xem lịch dạng list và timeline

**Phụ thuộc:** T6. **Quy mô:** nhỏ về số file, chỉ vùng xem lịch.

**File:** `web/src/Bookings.svelte`, phần CSS liên quan trong `web/src/styles.css`.

**Nghiệm thu:**
- List/timeline, filters và status hiển thị đúng với nhiều phòng, tên dài và khoảng thời gian khác nhau.
- Giữ inline geometry của timeline và scroll/sticky hiện có.
- Những phần history/detail chưa chuyển trong cùng file vẫn theo baseline.

**Kiểm chứng:** V1/V2; booking liền giờ/trùng, empty và trạng thái đang diễn ra/đã kết thúc.

### T8 — Chi tiết và lịch sử booking

**Phụ thuộc:** T7. **Quy mô:** nhỏ về số file, vùng độc lập còn lại.

**File:** `web/src/Bookings.svelte`, phần CSS liên quan trong `web/src/styles.css`.

**Nghiệm thu:**
- Chi tiết, history, audit, private và lỗi giữ nội dung/khả năng đọc.
- Dialog/controls sửa/hủy từng phạm vi giữ disabled và nhãn theo quyền/thời gian.
- Không thay điều kiện mutation hoặc snapshot lịch sử.

**Kiểm chứng:** V1/V2 trên fixture; chỉ thử mutation nếu phạm vi ghi dữ liệu được phép.

### Checkpoint C — Luồng quản trị hoàn chỉnh

Sau T5–T8: V3; auth → xem phòng → đặt/xem lịch → thiết bị. Rà CSS global đã dọn và so sánh baseline ba locale.

### T9 — Presence trong renderer hiện tại

**Phụ thuộc:** T1–T2. **Quy mô:** nhỏ, chuyển widget rủi ro cao sớm.

**File:** `web/src/widgets/PresenceWidget.svelte`; `web/src/display-layout.test.js` khi cần bổ sung hợp đồng markup.

**Nghiệm thu:**
- Contact tiếp tục nằm bên dưới status; tên nhiều dòng, ID, default/reverse/compact giữ thứ tự và căn cột.
- `[hidden]`, đo dòng, `+N`, clipping, container queries 270/560px và màu per-part/custom theme giữ nguyên.
- Không thay dữ liệu nhân viên, polling hoặc thông tin chẩn đoán; dùng dữ liệu giả khi chụp ảnh.

**Kiểm chứng:** V1/V2; ma trận Presence tại mục 7, đo thực tế trong cả preview và public.

### T10 — Widget đơn giản

**Phụ thuộc:** T9. **Quy mô:** vừa, 4 file.

**File:** `ClockWidget.svelte`, `BrandingWidget.svelte`, `RoomWidget.svelte`, `FooterWidget.svelte` trong `web/src/widgets/`.

**Nghiệm thu:**
- Nội dung, locale, typography, căn lề và theme custom giữ nguyên trong preview/public.
- Giữ các class mà clipping detector đang truy vấn.
- Font scale và tên phòng/brand dài không tràn ngoài baseline.

**Kiểm chứng:** V1/V2; fixed/fluid canvas, các kiểu căn và theme.

### T11 — Status và Upcoming

**Phụ thuộc:** T10. **Quy mô:** vừa.

**File:** `web/src/widgets/StatusWidget.svelte`, `web/src/widgets/UpcomingWidget.svelte`, `web/src/display-layout.test.js` khi cần.

**Nghiệm thu:**
- Busy/available/empty/unknown, privacy, stale và thông tin lịch sắp tới giữ đúng nội dung.
- Giữ fallback Common/state/per-part, show/hide và progress động.
- Preview/public cùng cấu hình cho kết quả đồng nhất; nhiều phòng không nhiễm theme.

**Kiểm chứng:** V1/V2 với bốn preview, dữ liệu thiếu, private và màu/font override.

### Checkpoint D — Widget trước khung hình học

Sau T9–T11: V3; nghiệm thu Presence và theme trước khi chỉnh WidgetNode/canvas, giúp phân biệt nguồn hồi quy.

### T12 — Canvas và WidgetNode dùng chung

**Phụ thuộc:** T11. **Quy mô:** vừa.

**File:** `web/src/DisplayCanvas.svelte`, `web/src/widgets/WidgetNode.svelte`, `web/src/display-layout.test.js` khi cần.

**Nghiệm thu:**
- Grid, drag/resize, spacing/margin, allocation, scale và cảnh báo clipping đúng như trước.
- Container con reset biến theme đúng; giữ hook `.block-actions`, `.resize`, các selector đo nội dung và CSS variables động.
- Không đổi JSON layout hoặc thuật toán position/size để làm utility dễ viết hơn.

**Kiểm chứng:** V1/V2; nested containers, fixed/fluid, resize và preview/public cùng layout.

### T13 — Editor: toolbar, layers và preview

**Phụ thuộc:** T12. **Quy mô:** nhỏ về số file, vùng giao diện xác định.

**File:** `web/src/DisplayEditor.svelte`, CSS liên quan trong `web/src/styles.css` nếu có.

**Nghiệm thu:**
- Chọn layer, ẩn/khóa, toolbar, resolution, zoom và preview scenarios giữ hành vi.
- Popover nằm trong viewport; giữ tọa độ inline, stacking và focus.
- Chuyển preview không làm dirty hoặc mất draft; vùng inspector chưa chuyển không bị ảnh hưởng.

**Kiểm chứng:** V1/V2 ở 320/768/1024/1440px và Fit screen/Fit width/Zoom.

### T14 — Editor: inspector và spacing

**Phụ thuộc:** T13. **Quy mô:** vừa.

**File:** `web/src/DisplayEditor.svelte`, `web/src/SpacingControl.svelte`, CSS liên quan trong `web/src/styles.css` nếu có.

**Nghiệm thu:**
- Controls Common/state, kế thừa, reset, màu, font và spacing giữ trạng thái/giá trị.
- Save/reload/clone trên fixture giữ JSON như trước; lỗi lưu giữ draft.
- Không xóa explicit `false`/`100`, đổi giới hạn payload hoặc thay validation.

**Kiểm chứng:** V1/V2; cấu hình cũ, override, nested containers, bàn phím và lỗi lưu có kiểm soát.

### T15 — Public display shell

**Phụ thuộc:** T12–T14. **Quy mô:** nhỏ.

**File:** `web/src/PublicDisplay.svelte`, vùng display trong `web/src/App.svelte` nếu cần, CSS liên quan trong `web/src/styles.css`.

**Nghiệm thu:**
- Public shell, loading/offline/error và diagnostics không bị reset font/nền/overflow.
- Cùng cấu hình render đồng nhất với preview, giữ privacy và stale/unknown; CSS không che cảnh báo quan trọng.
- Các class/hook diagnostics vẫn hoạt động, không thu thêm dữ liệu cá nhân.

**Kiểm chứng:** V1/V2; đổi kích thước, mất/kết nối lại trong môi trường thử phù hợp và reload build mới.

### Checkpoint E — Editor và kiosk

Sau T12–T15: V3; nghiệm thu trên Chrome/WebView 121 thực tế cho Presence, canvas và public shell. Trình duyệt Playwright mới không thay thế bằng chứng thiết bị này.

### T16 — Dọn CSS và nghiệm thu production

**Phụ thuộc:** T3–T15. **Quy mô:** mỗi lượt tối đa 5 file; tách tiếp nếu còn nhiều cleanup.

**File:** `web/src/styles.css`, scoped styles đã kiểm kê, kế hoạch/checklist. Không sửa hàng loạt toàn bộ component trong một diff cuối.

**Nghiệm thu:**
- Xóa declaration trùng/dead chỉ sau khi kiểm consumer; có danh mục CSS còn giữ và lý do, không còn hai nguồn sở hữu vô ý cho cùng thuộc tính.
- Đo lại CSS raw/gzip và thời gian build theo cùng cách với baseline; giải thích tăng đáng kể, không áp ngưỡng tùy tiện hoặc giữ cả hai bộ style chỉ để test xanh.
- Production build qua frontend → Go embed hoạt động; không phụ thuộc CDN/runtime compiler, không lỗi CSS/JS mới và mọi giới hạn kiểm thử được ghi rõ.

**Kiểm chứng:** V3; build production image theo `.compose/Dockerfile.prod` sau khi xác nhận môi trường build được phép, không deploy; browser trên artifact mới và WebView 121. Rà diff dependency/lockfile và source scan; review toàn bộ thay đổi trước bàn giao.

## 7. Ma trận kiểm thử trọng điểm

| Nhóm | Trường hợp cần kiểm |
|---|---|
| Quản trị | 320/768/1024/1440px; loading/empty/error/disabled; vi/en/zh-CN; role phù hợp; tên dài; bàn phím/focus; reduced motion |
| Presence | Container 269/270/271 và 559/560/561px; thêm 480px như điểm mẫu, không coi là breakpoint hiện hữu; default/reverse/compact; có/không contact hoặc ID; tên nhiều dòng/contact dài; ít/nhiều dòng; `+N` và `[hidden]` |
| Presence state/theme | Present/absent/unknown, stale từng dòng/toàn nguồn, rỗng; foreground/background/accent và per-part; font scale; trái/giữa/phải |
| Widgets | Busy/available/empty/unknown; private; nhiều phòng; show/hide; Common/state overrides; theme container con không rò |
| Canvas/editor | Fixed/fluid, resolution thực tế người dùng đang dùng và 1920×1080 mẫu; preview/public; nested containers; drag/resize; margin/padding; zoom; popover sát cạnh |
| Production | Frozen install trong môi trường build Linux; frontend artifact được Go embed; CSS tải được và utility pilot có hiệu lực; Chrome/WebView 121 thực tế |

Không cần nhân chéo toàn bộ mọi trường hợp. Lát liên quan chạy các biên trọng yếu; checkpoint chạy các luồng đại diện với cùng fixture. Chênh lệch pixel phải được giải thích; không cập nhật baseline để che lỗi.

## 8. Rủi ro và cách kiểm soát

| Rủi ro | Kiểm soát |
|---|---|
| Scoped/unlayered CSS thắng utility | Chuyển quyền sở hữu từng thuộc tính; kiểm computed style; không dùng important toàn cục |
| Tailwind trùng class nghiệp vụ | Prefix `tw:`; giữ DOM hooks không kèm declaration thừa |
| Preflight đổi toàn ứng dụng | Không import Preflight; explicit border/font/spacing khi cần |
| Token defaults làm lệch thiết kế | Giữ semantic variables và giá trị cũ; kiểm radius/font/shadow có tên trùng |
| Runtime class không được generate | Mapping class hoàn chỉnh hoặc CSS variables; kiểm artifact production |
| Container queries đổi sang viewport | Giữ ngữ nghĩa container và đúng ngưỡng hiện hữu |
| Theme động/inline mất ưu tiên | Giữ `--w-*`, `--p-*`, fallback, allocation và reset container con |
| Tests SSR xanh nhưng UI sai | Bắt buộc V2 và WebView 121; ghi rõ bước bị chặn |
| Frozen install/native dependency lỗi Linux | Đưa pipeline vào T1, kiểm container build trước chuyển hàng loạt |
| CSS tăng do legacy song song | Đo baseline/final; dọn từng vùng sau nghiệm thu, không giữ CSS trùng vô thời hạn |

## 9. Rollback và bàn giao

Mỗi lát phải có diff riêng, trạng thái chạy được và bằng chứng kiểm thử. Chỉ tạo commit khi được yêu cầu; checkpoint không tự cấp quyền commit/push/deploy.

Nếu lát chưa đạt, không chuyển sang lát phụ thuộc. Khi cần rollback mã đang làm, bảo toàn thay đổi của người dùng và xác nhận phạm vi trước thao tác ghi đè khó phục hồi; không chạy reset/clean toàn repo. Bản rollback phát hành dùng artifact trước đã biết tốt, chỉ khi có phê duyệt vận hành riêng. Không có DB migration trong kế hoạch này.

Hoàn tất khi các lát đạt nghiệm thu, full gate xanh không skip không giải thích, visual evidence đủ phạm vi, WebView mục tiêu đã được kiểm hoặc ghi rõ chưa nghiệm thu, và CSS giữ lại có lý do. Không báo hoàn tất toàn bộ nếu chỉ cài Tailwind hoặc mới đổi lớp quản trị.

## 10. Nguồn chính thức đã đối chiếu

- https://registry.npmjs.org/tailwindcss/latest — phiên bản trả về `4.3.5` trong lượt lập kế hoạch.
- https://registry.npmjs.org/@tailwindcss%2fvite/latest — phiên bản plugin `4.3.5`, peer Vite gồm major 8.
- https://tailwindcss.com/docs/installation/using-vite — plugin chính thức và tích hợp Vite.
- https://tailwindcss.com/docs/preflight — tách theme/utilities để không bật Preflight; prefix khi import riêng.
- https://tailwindcss.com/docs/detecting-classes-in-source-files — source paths, class hoàn chỉnh và giới hạn nội suy.
- https://tailwindcss.com/docs/upgrade-guide — prefix v4 và các khác biệt cần đối chiếu; dự án chưa dùng v3 nên không chạy migration tool v3→v4 máy móc.
- https://tailwindcss.com/docs/compatibility — mức trình duyệt tối thiểu.

## 11. Trạng thái kiểm chứng của lượt lập kế hoạch

Đã đọc source/config, kiểm tra coverage metadata, đọc tài liệu chính thức/npm metadata và khám phá lệnh `leedevkit --help`, `leedevkit test --help`, `leedevkit targets`. Chỉ chỉnh tài liệu kế hoạch/checklist. Chưa cài package, chạy test suite, build ứng dụng hoặc kiểm thử browser/thiết bị. Công cụ EnterPlanMode báo lỗi schema; không tuyên bố đã vào chế độ đó. Vẫn giữ phạm vi lập kế hoạch, không sửa mã ứng dụng.
