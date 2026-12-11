# Tailwind 4 — baseline trước chuyển đổi

Ngày: 2026-12-09. Mốc mã ứng dụng: `03893d3`; chưa thay dependency hoặc source ứng dụng. Kế hoạch: [tailwind4-migration-plan.md](tailwind4-migration-plan.md).

## Môi trường và quyền thao tác

Người dùng đã cho phép khởi động lại riêng stack UI thử và tạo fixture giả. Đã khởi động đúng hai service `ui-audit`, `presence-fake` trong Compose project `schedule-ui-audit`; không tạo lại hoặc tác động DB dev/production. DB thử nằm trên tmpfs; fixture không bền khi container dừng.

Đăng nhập bằng form và secret placeholder theo `docs/dev-accounts.md`, không đọc mật khẩu/cookie/storage token. UI Accounts xác nhận tài khoản `admin`, nhãn `You`, vai trò `System admin`. Dùng tài khoản duy nhất được tài liệu cung cấp để tạo fixture và kiểm tra quản trị; chưa có bằng chứng role thấp quyền trong lượt baseline này.

## Kiểm chứng tự động

`leedevkit test all --json`: **passed**, exit 0; unit/integration/lint đạt **3/3**, failed/blocked/skipped đều 0. Setup gate cài frozen lockfile và build frontend. Không chạy lại suite trên mã không đổi chỉ để lặp bằng chứng.

Stack UI khi khởi động đã build frontend và Go binary bằng overlay thử được cấu hình sẵn. Đây không phải production Docker image hoặc nghiệm thu TLS production.

## CSS baseline chuẩn

Đo trong container UI sau build mới bằng Python `gzip.compress(..., mtime=0)`:

| Thuộc tính | Giá trị |
|---|---|
| Artifact | `web/dist/assets/index-DMQDjcHK.css` |
| Raw | 134018 bytes |
| Gzip | 20861 bytes |
| SHA-256 | `1f9cec2a74f17fc5b0a7572a417495728b6b563da20a7d4fdfca228a8e853d33` |

Browser tải `/assets/index-DMQDjcHK.css` trả HTTP 200, body 134018 bytes, khớp kích thước artifact build mới. Đo raw/gzip cuối migration trong cùng toolchain container để so sánh được. Số gzip 20901 bytes đo trước đó trên host không dùng làm baseline chuẩn vì môi trường nén khác.

Chưa đo riêng thời gian frontend build; thời lượng full gate không đại diện cho build frontend. Khi cần so sánh hiệu năng build, bổ sung phép đo riêng trước T1 trong cùng môi trường thay vì suy ra từ gate.

## Fixture đã tạo qua UI

- Một phòng tên dài `Tailwind baseline — Phòng thử tên dài 20261209`, cho phép hiện title/organizer đối với booking không private.
- Một booking giả ngày 2026-12-09, 14:00–23:30 theo UTC của stack; tiêu đề `Tailwind baseline — kiểm tra bố cục lịch`, organizer `Fixture Organizer`.
- Một thiết bị giả `Tailwind baseline display 20261209`, locale display Tiếng Việt.
- Layout mặc định, gán phòng cho widget Room; thêm Presence tại col 0, row 7, width 12, height 3 để không chồng widget cũ; save hiện `Synced`.
- Presence dùng fake source theo `docs/dev-accounts.md`, không token. ID `001`: tên giả hai dòng và `Ext. 1001`; ID `002`: tên giả và `Ext. 2002 — contact dài`.

Không lưu public display identifier vào tài liệu này. Sau khi booking hết ngày, muốn so sánh ảnh phải đưa UI về cùng fixture thời gian hợp lệ hoặc ghi rõ chênh lệch thời gian; không coi thay đổi đồng hồ/countdown là hồi quy CSS.

## Bằng chứng hình ảnh và computed styles

Ảnh đã mở và kiểm tra trực tiếp; không phải chỉ lưu tệp.

| Nội dung | Artifact URI |
|---|---|
| Auth, 1280×720 | `leedevkit-artifact://playwright-868450439/fe213157e1eeeea05f4faf185449a4b4` |
| Rooms, saved banner và tên dài | `leedevkit-artifact://playwright-868450439/683c98e0680ae8aa9d35285520198811` |
| Booking composer, focus input | `leedevkit-artifact://playwright-868450439/b16aea5300a783e4a3079435a8642a6d` |
| Bookings, timeline và error banner | `leedevkit-artifact://playwright-868450439/0be8e41897d4dbb778ef47296dd807d0` |
| Editor, preview và Presence | `leedevkit-artifact://playwright-868450439/d0306f1736a64c1af5f5f0fad60ae716` |
| Public display và Presence | `leedevkit-artifact://playwright-868450439/15ebb22a56ceaa525f942b0d8a5f091f` |
| Auth computed styles | `leedevkit-artifact://playwright-868450439/1ce0698a2fc12c1e1ac3b1404d3fb166` |
| Editor computed styles | `leedevkit-artifact://playwright-868450439/f71ecad211bff11e56ad8399fdf62f2e` |
| Public computed styles và CSS response | `leedevkit-artifact://playwright-868450439/c61a888142bfc9269785dd7469b90c76` |
| Bookings/error banner computed styles | `leedevkit-artifact://playwright-868450439/31f79a17dd0b849efc1296da7365f85a` |
| Console warning/error | `leedevkit-artifact://playwright-868450439/3777b8fa0dbce99e7572e6bc3678c418` |

Artifact tồn tại theo launcher cho tới khi operator cleanup; không phải file tracked trong git. Cần xuất/lưu riêng trước khi dọn launcher nếu muốn giữ baseline lâu dài.

### Quan sát có thể dùng đối chiếu

- Auth card và controls render đầy đủ; font, border, radius và nền không trắng/trống.
- Rooms và booking có banner thật cho cả success/error, dùng được làm pilot Banner ở T1.
- Editor/Public Presence hiển thị `1/2`, ID, tên hai dòng; contact nằm **dưới status**, không thành cột thứ ba. Hai trạng thái có mặt/chưa có mặt hiển thị đúng fake API.
- Public body/font: 16px/24px, màu `rgb(15, 23, 42)`; canvas padding 20.48px, gap 13.6px tại viewport 1280×720; public layout fluid cao khoảng 1987.66px với fixture hiện tại.
- Public Presence block rộng 1239.0625px, cao 574.5px, padding 20.48px, border `1px solid rgba(15, 23, 42, 0.08)`, radius 16px.

## Bản đồ cascade và hợp đồng cần giữ

- `styles.css`: tokens, reset box-sizing/body, focus-visible, icon, Banner, modal/drawer và các selector rộng `.workspace-content input/select/textarea/button/ul/li`.
- Không xóa rule global khi mới chuyển một consumer; Banner có cả consumer bên trong/ngoài workspace.
- Scoped CSS Svelte và CSS unlayered thắng normal utilities trong layer; từng thuộc tính phải chuyển ownership, không chỉ thêm class.
- Giữ `.presence-item`, `.presence-more`, `[hidden]`, `.block-actions`, `.resize` và các class nội dung được WidgetNode dùng đo clipping.
- Giữ inline grid/scale/position và CSS variables `--w-*`, `--p-*`; giữ reset biến ở container con.
- Presence có container breakpoint 270/560px; giữ contact dưới status và tên nhiều dòng. Không đổi sang viewport breakpoint.
- No-Preflight: kiểm border style, font control và margin heading/list rõ ràng khi chuyển từng phần.

## Hiện trạng nền và giới hạn

- UI Bookings báo conflict scan overdue sau khi tạo phòng mới. Đây là hiện trạng **trước migration**, không sửa ngoài phạm vi; baseline giữ ảnh error banner này.
- Status/Upcoming trong layout fixture còn `Không xác định` vì chưa gán phòng cho hai widget đó. Room và Presence đã cấu hình; không tuyên bố đã nghiệm thu busy/available của hai widget chưa gán.
- Editor cảnh báo một widget clock có thể clipping ở canvas hiện tại. Đây là baseline cũ; không xóa cảnh báo để ảnh đẹp hơn.
- Console ghi hai resource errors `401 /api/session` khi chưa đăng nhập/public lifecycle; không thấy warning hoặc resource error khác trong bản console đã lưu. Lỗi một lần đo SHA trong browser do HTTP không có `crypto.subtle` là lỗi biểu thức kiểm tra, đã thay bằng đo bytes; hash lấy từ container.
- Browser baseline là **HeadlessChrome 157.0.8103.15**, viewport 1280×720, không phải WebView 121. User-Agent Chrome 121 do người dùng cung cấp xác định mục tiêu; kiểm thử thiết bị thực vẫn chưa thực hiện.
- Chưa có baseline ảnh 320/768/1024/1440px hoặc toàn bộ locale/role. Công cụ chạy snippet đổi viewport bị lỗi schema/filename; không thay đổi DOM/style để giả viewport. Bổ sung bằng công cụ resize khả dụng trước lát có thay đổi responsive tương ứng.
- Chưa thử keyboard trap toàn diện, reduced-motion hoặc offline. Screenshot có focus input không chứng minh toàn bộ accessibility.

## Kết luận T0

Đã hoàn tất baseline tự động, CSS build mới và các màn hình đại diện trên browser khả dụng; fixture còn chạy để dùng pilot T1. Các giới hạn responsive/role/WebView được ghi rõ, không tính là đã kiểm chứng. Không có mã ứng dụng hoặc dependency bị thay đổi; chưa commit/push/deploy. T1 là lát tiếp theo; checkpoint A chưa đạt vì chưa có Tailwind pilot hoặc bằng chứng WebView mục tiêu.
