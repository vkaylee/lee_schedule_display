# T1 — Tailwind 4 và Banner pilot

Ngày thực hiện: 2026-12-10. Trạng thái: **T1 hoàn tất (full gate + production image + Playwright kiểm chứng binary mới); Checkpoint A qua theo quyết định người dùng ghi nhận thiếu thiết bị Chrome/WebView 121 để tiếp tục T2–T16**.

## Thay đổi

- Khóa `tailwindcss` và `@tailwindcss/vite` ở `4.3.5`; kiểm tra lại npm `/latest`, license MIT và peer Vite gồm major 8. Bun cập nhật lockfile; không chủ động nâng dependency ngoài phạm vi.
- Vite dùng plugin chính thức trước plugin Svelte.
- `styles.css` import riêng theme/utilities, prefix `tw`, không import Preflight; `source(none)` và `@source "./**/*.svelte"` chỉ lấy Svelte dưới frontend source, không quét worktree/dist/test artifacts. Khi lát sau đưa class vào JS phải đăng ký nguồn JS phù hợp.
- `@theme inline` ánh xạ semantic token Banner tới biến cũ, không đổi màu/radius hiện hữu.
- Banner giữ API, text escaping, icon, role, extra class và DOM hooks. Class trạng thái dùng mapping đầy đủ; không nội suy tên utility.
- Xóa declaration base/variant Banner legacy; giữ override margin có chủ đích trong modal/drawer và `header-alert` caller. Không bật important toàn cục.
- Bổ sung assertion SSR vào test hiện hữu đã có trong gate: bốn kind, role mặc định/explicit, extra class, decorative icon và escaping. Đây là characterization test bảo toàn hành vi, không tuyên bố test này RED cho thay đổi CSS. Lần đầu assertion kỳ vọng escape `>` không khớp output Svelte; đã sửa kỳ vọng đúng, test đạt trước khi đổi CSS.

## Kết quả tự động

- `leedevkit test go --unit-only --json`: passed unit; integration/lint chủ động skip trong focused run.
- `leedevkit test go --lint-only --json`: passed lint; unit/integration chủ động skip trong focused run.
- `leedevkit test all --json`: **passed 3/3**, unit/integration/lint, không skip, exit 0. Frozen install/frontend build qua setup gate.
- Build binary UI mới bằng overlay thử đã đạt. Không thay auth hoặc backend.
- `git diff --check`: sạch trong lượt kiểm tra.
- Production Docker image đã build thành công trong lượt bổ sung cuối, gồm frozen frontend install và Go embed vào scratch; chưa chạy/deploy image hoặc kiểm WebView 121 thực tế.

Build frontend baseline riêng sau frozen install: Vite 809ms, đo wall-time 1.402s. Build UI pilot: Vite 857ms. Hai phép đo đơn lẻ không đủ kết luận hiệu năng, cache/môi trường chạy có khác biệt. Lần đo đầu thiếu dependency trong container disposable và trả exit 127; đã bổ sung frozen install rồi đo lại, không che lỗi.

## Artifact CSS pilot

Đo trong container UI, cùng Python gzip cách baseline:

- `web/dist/assets/index-cEOLgu0S.css`: **135465 bytes raw**, **21418 bytes gzip**.
- SHA-256: `bf2c5f7f4f8c66e9e3d6de3c147871251840ace033c94b1f362d708caf09f791`.
- So baseline 134018/20861: tăng **1447 bytes raw**, **557 bytes gzip**. Đây là chi phí pilot, chưa có mục tiêu giảm CSS toàn app.
- Có utility prefix, border solid, width/left-color theo trạng thái, radius dùng `var(--radius-md)` và màu dùng semantic variables.
- Không còn rule `.ui-banner` base/variant cũ; còn hai contextual selector modal/drawer chỉ chỉnh margin.
- Không có reset heading/control đặc trưng Preflight. Tailwind có compatibility initializer cho custom properties trong `@layer properties`; đó không phải Preflight.
- Browser đã tải đúng artifact mới và xác nhận computed styles ở các context được ghi bên dưới. Chưa kiểm mọi context của Banner.

## Vướng mắc UI và bảo toàn fixture

App baseline `ui-audit:8080` vẫn chạy binary cũ để giữ fixture. Đã build pilot mới trong container, dùng SQLite backup API tạo **bản sao DB thử** và thử chạy cổng 8081 để không dừng baseline hoặc ghi lên DB gốc.

- `/tmp` của container không cho exec binary (`permission denied`, exit 126); chuyển binary tạm sang `/usr/local/bin/tailwind4-pilot` rồi chạy được.
- Playwright mở `http://ui-audit:8081/` trả **`net::ERR_BLOCKED_BY_CLIENT`**. Không sửa allowlist, proxy hoặc đổi bảo vệ browser để vượt lỗi.
- Đã dừng process pilot tạm; process baseline cổng 8080 vẫn giữ nguyên. DB/binary pilot tạm còn trong container, không phải file tracked và chưa xóa fixture.

Bước cần quyền tiếp theo: khởi động lại riêng service UI thử để build mới lên endpoint được phép `ui-audit:8080`, rồi tạo lại fixture vì DB tmpfs mất khi dừng. Quyền khởi động lại trước đó cấp để hoàn tất baseline, không tự suy rộng thành quyền xóa fixture cho lần nâng build này.

## Bổ sung: UI build mới trên 8080

Người dùng đã trả lời **“Cho phép”** cho việc khởi động lại riêng `ui-audit` và tạo lại fixture giả. Đã chạy Compose `up -d --no-deps --force-recreate ui-audit` trong project `schedule-ui-audit`; không chạy `up` toàn stack, không thay service dev/production hoặc allowlist. DB thử tmpfs cũ mất đúng phạm vi được duyệt. Build mới thành công; browser tải `/assets/index-cEOLgu0S.css` HTTP 200, **135465 bytes**.

Browser MCP hai lần đổi session ngoài dự kiến, làm mất refs/context; đã mở lại endpoint gốc và đăng nhập bằng placeholder, không đọc secret/cookie/storage. Trước fixture cuối, Accounts xác nhận `admin / You / System admin`. Không có lần đăng nhập thất bại; không tạo tài khoản hoặc reset mật khẩu.

### Fixture tạo lại qua UI

- Phòng và thiết bị giữ tên synthetic của baseline để đối chiếu; display locale Tiếng Việt.
- Booking ngày **2026-12-10 UTC, 00:00–23:30**, cùng title/organizer giả. Khác ngày/giờ baseline để có booking còn hiệu lực; không dùng countdown/clock làm pixel-regression oracle.
- Room widget gán phòng; Presence col 0, row 7, width 12, height 3. Hai ID `001/002`, tên nhiều dòng/contact và fake URL theo baseline. Save hiện `Synced`, public/preview hiển thị `1/2`.
- Không gán Status/Upcoming, nên `Không xác định` vẫn là fixture chưa đủ cấu hình, không phải kết luận hồi quy.

### Kết quả quan sát

- Auth, Rooms, Bookings, editor và public render đầy đủ; ảnh đã xem trực tiếp. **Rooms screenshot 1280×720 giống byte-for-byte baseline**, cả hai SHA-256 `99ca04f4538049cc1921c998c006cd2ad041a9f3d7ecc6cc543d17126355718d`; bằng chứng này chỉ áp dụng màn hình/fixture Rooms đã chụp, không suy ra toàn app.
- Banner success/error giữ border trái 4px, padding `13.6px 16px`, font `14.72px`, line-height `21.344px`, radius `11.2px`. Warning thật trong composer chọn Daily / No end date (không lưu series), role `status`, nền `rgb(255, 251, 235)`, viền trái `rgb(217, 119, 6)`, margin-top **0px** trong drawer.
- Error trong modal tạo bằng validation tên phòng vượt 128 byte UTF-8, không tạo bản ghi. Margin-top **0px**, role `alert`; Escape đóng modal. Chưa coi là kiểm keyboard/focus-trap toàn diện.
- Đối chiếu bằng Python 9 thuộc tính computed (`display`, color/background, borderLeft, padding, fontSize/fontWeight/lineHeight, radius) của error Banner, language trigger và logout với artifact baseline: **khớp toàn bộ**. Text Banner trong workspace vẫn `rgb(51, 65, 85)` như baseline; không đổi thành semantic ink chỉ vì utility đã khai báo.
- Public tại 1280×720 giữ canvas padding `20.48px`, gap `13.6px`, body/canvas height `1987.65625px`, font `16px/24px`, màu `rgb(15, 23, 42)`. Tên Presence giữ `white-space: pre-wrap`; contact dưới status, không thành cột thứ ba.
- Đã xem Banner error tiếng Anh, Việt, Trung; kiểm wrap zh-CN tại viewport **320×720** và warning drawer tại **1280×1100**, sau đó trả viewport 1280×720. Chưa có baseline 320px nên chỉ xác nhận smoke/wrap, không tuyên bố pixel parity mobile.
- Console session cuối chỉ có hai `/api/session` 401 trước đăng nhập; không có warning/runtime error mới trong bản thu. Public screenshot có lúc hiện nhãn dữ liệu Presence có thể đã cũ cho ID 002; bản computed trước đó chưa có nhãn. Chưa xác định nguyên nhân, không quy cho CSS hoặc tuyên bố runtime Presence đã nghiệm thu.

### Artifacts bổ sung

Artifact prefix: `leedevkit-artifact://playwright-2506922314/`, trừ Auth ở session `playwright-2031224546`. Tồn tại theo launcher tới khi operator cleanup.

| Bằng chứng | Artifact ID |
|---|---|
| Auth screenshot (session 2031224546) | `76ffc618953dc69574b297e46cf1712a` |
| Rooms success screenshot | `8ede1d33f73a49d4350d8ca5b159f409` |
| Success computed | `a0c492cf081741ea0359d6ec9894d574` |
| Bookings error/success screenshot | `e16c9610d05cf828e1341b820d78070d` |
| Bookings + controls computed | `ad6f53b900ae0ed9bb6650b2693839f4` |
| Warning drawer screenshot / computed | `3fa82118ed589158b617c6062313bbd1` / `88fa2f8cac80b5b2fc5b6cb6c44dd358` |
| Modal error screenshot / computed | `f903df07d0c2ce331810ebdff35193a4` / `182ec0e1d442562239a9671361153679` |
| Editor screenshot / computed | `3a5460eae1c31f886309ce7d26b6221d` / `7ddd77a15a71aed35e3ada143435b116` |
| Public screenshot / computed | `f0778962de9f7e986ac92f65bd38b27c` / `b52f13318f19043d532008dcaae5ab30` |
| Vietnamese Banner computed | `87899a25860b9d53f52911c7a17deb3c` |
| zh-CN 320px screenshot / computed | `5274e71b76073cbb19ec8db43eb4fa38` / `ec6b4a10a9bd62e3c27b2ad7c957756d` |
| Console | `a9c3310a09c9cc644fe8a4142de3a132` |

## Bổ sung: review và sửa lỗi consumer còn sót

Review độc lập phát hiện hai lỗi T1, đã kiểm tra source và sửa:

1. Bốn `<p class="ui-banner ui-banner--info">` trong Bookings (hai nhánh scan) và BookingComposer (conflict review/summary) vẫn phụ thuộc CSS legacy đã xóa. Đã chuyển đủ bốn consumer sang cùng utility tĩnh info; giữ nguyên `<p>`, icon, nội dung rich text, không thêm live-region role hoặc thay logic. Không khôi phục global CSS để che lỗi. Do đây là layout CSS, dùng kiểm source/artifact thay cho unit test chỉ dò chuỗi; runtime bốn nhánh này **chưa được kiểm lại trên binary mới**.
2. Mapping object nhận khóa kế thừa `constructor/toString/__proto__`, làm rò function/object vào class và nhận sai viền 4px. Thêm test SSR kiểm output không rò member kế thừa: **RED** với `AssertionError: unknown kinds must not leak inherited object members into rendered markup`, rồi sửa bằng `Object.hasOwn` và derived variant. Test focused **GREEN**; kind lạ giữ fallback transparent.

Sau sửa, `leedevkit test all --json` chạy lại: **passed 3/3**, failed/blocked/skipped 0, exit 0 (00:51:53–00:53:00 UTC ngày 2026-12-10). `git diff --check` sạch.

Production build local bằng `.compose/Dockerfile.prod` **đạt exit 0 sau sửa**: Tailwind/plugin 4.3.5, Vite build 940ms, cùng CSS `index-cEOLgu0S.css`; JS mới `index-I40SdX5j.js`. Local tag `schedule-tailwind4-t1-check:local`, manifest list `sha256:77ce5edf426d3579832bad3138e779b16289e43b26bbbdba1b945aa4b9a2bce0`. Không chạy image, publish registry hoặc deploy.

Kiểm bàn phím trên binary UI trước hai sửa cuối: modal mở focus Room name; Shift+Tab về nút Close; thêm Shift+Tab đưa focus tới browser chrome/body, lần tiếp theo về Cancel trong modal với focus-visible và outline xanh solid 3px. Không kết luận trap tuần hoàn hoàn hảo. MCP sau đó đổi session sang about:blank, nên forward wrap/return-focus chưa hoàn tất. Artifacts session `playwright-2241620399`: initial `09e45fe87893a16556c0602a7ac36645`, Close `d559da4ba6158b4ffc4a8adbf5341410`, browser-boundary `5818549535cedde2a287953c5bffbf36`, Cancel/focus-visible `3f2b9bef10f95debde29ca1a5e51b26f`.

## Gate tiếp theo

Đã được người dùng cho phép recreate riêng `ui-audit:8080` ngày 2026-12-10 để nạp binary mới chứa hai sửa cuối của T1. Trên binary mới (`index-cEOLgu0S.css` + `index-I40SdX5j.js`), đã kiểm chứng runtime:

- `Bookings` scan details info banner (`.health-compact-body .ui-banner--info`): padding `13.6px 16px`, borderLeft `4px solid rgb(82, 98, 119)`, bg `rgb(241, 245, 249)`, radius `11.2px`, margin `12px 0px`.
- `BookingComposer` conflict review & summary info banners (`.conflict-review .ui-banner--info`, `.conflict-summary .ui-banner--info`): marginTop `0px`, padding `13.6px 16px`, borderLeft `4px solid rgb(82, 98, 119)`, bg `rgb(241, 245, 249)`, radius `11.2px`.
- Modal keyboard/focus (`Create room`): focus ban đầu vào `#room-name`, Tab tuần tự qua các control trong modal, Escape đóng modal và trả focus về nút `Create room`.
- Console: chỉ có 2 `401 /api/session` trước đăng nhập, không có warning hoặc runtime error mới.

Giới hạn nghiệm thu thiết bị: chưa có thiết bị Chrome/WebView 121 thực tế (Playwright chạy HeadlessChrome 157); phần nghiệm thu thiết bị dừng và được ghi nhận theo lựa chọn của người dùng để tiếp tục triển khai T2–T16 tuần tự. Chưa commit/push/deploy production.
