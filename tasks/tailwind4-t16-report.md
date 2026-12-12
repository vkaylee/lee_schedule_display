# Tailwind 4 — T16: rà CSS và production build

Ngày 2026-12-12. Phạm vi: migration từ `03893d3` và các thay đổi T14/T15 trong working tree. Những thay đổi widget/phòng riêng có trong lịch sử sau baseline không được quy toàn bộ cho migration.

## CSS giữ lại

| Nhóm | Lý do |
|---|---|
| `web/src/styles.css`: tokens, reset có chọn lọc, focus, `.workspace-content`, control shared và `.icon` | Có consumer xuyên component; `.icon` ở layer components để widget có thể override. Không import Preflight. |
| `Roles.svelte` `.perm-row`, `.audit-empty` | Có markup trực tiếp; rule scoped override cách trình bày global. `Bookings.svelte` cũng có audit empty riêng. |
| `DatabaseStats.svelte` `.db-stats-*`, `Devices.svelte` revoked | Có consumer theo trạng thái và responsive; scoped override global card/workspace. |
| `BookingComposer.svelte`, `Bookings.svelte` | Giữ override workspace, selector state/pseudo, responsive inclusive và tương tác; không thay rule thắng cascade bằng utility layered tương đương giả định. |
| `DisplayCanvas.svelte`, `WidgetNode.svelte`, `DisplayEditor.svelte`, `SpacingControl.svelte` | Grid/geometry, trạng thái editor, container con, reset biến theme, input tách cạnh và breakpoint cần CSS động/scoped. |
| `widgets/*.svelte` | Giữ theme/state, `--w-*`/`--p-*`, fixed canvas, sublayout, pseudo-element, container queries, fitting và DOM hooks. Class widget/sublayout được tạo động; tìm literal không đủ để chứng minh selector dead. |
| `PublicDisplay.svelte` | Alert và font shorthand diagnostics giữ scoped CSS; geometry/layout tĩnh đã chuyển utility. |

Đã xóa từng cụm declaration tĩnh tương ứng trong các lát T1–T15 sau kiểm consumer; kết quả rà bổ sung các nhóm trên không chứng minh được declaration nào dead nên không xóa theo suy đoán. Đây không phải chứng minh mọi selector còn lại đều có consumer hoặc mọi cascade đã được bao phủ.

## Build và dependency

- `tailwindcss` và `@tailwindcss/vite` khóa `4.3.5` trong package và lockfile. `styles.css` import theme/utilities với `prefix(tw)` và source Svelte explicit; không import Preflight. Vite plugin chạy lúc build.
- Cùng container toolchain UI và Python `gzip.compress(..., mtime=0)` như baseline: CSS `index-DnR6HAwE.css`, SHA-256 `c21feb4228f35e91e526d28a5036136795c4ae2b90a2fd42104a5a815117fb51`; **123269 raw / 20546 gzip bytes**, so baseline **134018 / 20861**, giảm **10749 / 315 bytes**. So sánh bao gồm thay đổi khác sau baseline.
- Vite báo 876 ms, wall 1.097 s; baseline đo riêng ở T1: 809 ms, wall 1.402 s. Mỗi bên một lần, cache/môi trường có thể khác, không kết luận hiệu năng. Lần thử `/usr/bin/time` đầu lỗi 127 vì binary không có; đo lại bằng Python thành công.
- Frontend build rồi `CGO_ENABLED=0 go build -trimpath` thành công. Build `.compose/Dockerfile.prod` thành công, local image `schedule-tailwind4-t16-check:local`, ID `sha256:7658253267e47a61b44f9240a370fb88319fcc3e25175da5fe426ac185b78003`; không chạy image, push hoặc deploy. Dockerfile build frontend, copy `dist` rồi build Go embed; final scratch image chỉ chứa binary/runtime. Source scan không thấy CDN CSS/JS trong HTML hoặc CSS đầu vào. Vite cảnh báo JS chunk minified 534.53 kB vượt 500 kB; không thay code-splitting ngoài phạm vi migration.
- Browser trên `ui-audit` tải public fixture: CSS `index-DnR6HAwE.css` và JS `index-WndajaQF.js` HTTP 200, tên khớp build mới; bốn widget render, console error 0. Network `leedevkit-artifact://playwright-2523757945/bc5c336606ec85afedab94efbb1745ec`; snapshot `leedevkit-artifact://playwright-2523757945/c1b3e3203f33b470ba0ccb3022b3db6d`; console `leedevkit-artifact://playwright-2523757945/df64de4869b4b3f3e7d6d5c4af18f218`. Đây là binary ui-audit, không phải container image production đang chạy.

## Giới hạn

Chrome/WebView 121 thực tế chưa nghiệm thu. Loading public chưa được cô lập để so parity. Synthetic offline/online không chứng minh transport outage; parity thời gian động và private-current preview có giới hạn như báo cáo T11. Không khẳng định so sánh toàn bộ màn hình/locale hoặc mọi CSS consumer.
