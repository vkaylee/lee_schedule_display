# T7/T8 — bằng chứng browser bổ sung ngày 2026-12-10

## Phạm vi và trạng thái

T7/T8 đã có mã migration; bằng chứng được bổ sung theo thời gian trong báo cáo, các dòng “chưa” ở phần đầu mô tả mốc kiểm trước và được thay thế bởi phần bổ sung bên dưới. Không đổi mã nghiệp vụ trong lượt kiểm này. Không commit/push/deploy. Full automated gate mới nhất: 13:04–13:05 UTC, 3/3 passed, không skip.

Đã thông báo trước và recreate **riêng** `ui-audit` theo quyền T2–T16 đã duyệt để nạp sửa `.alert-note`. DB tmpfs cũ bị mất; không đụng dữ liệu vận hành. Đăng nhập qua form bằng placeholder secret, xác nhận `admin` / `You` / `System admin` trước tạo fixture. Không đọc secret hoặc token.

## Fixture đã lưu qua UI

- Room 1: `T7 Room A — Long meeting room name for responsive acceptance`.
- Room 2: `T7 Room B`.
- `T7 Live then past`: Room 1, 2026-12-10 11:30–11:45 UTC.
- `T7 Adjacent Alpha`: Room 1, 2026-12-10 11:45–12:30 UTC; sửa thành `T8 Audit Beta`, organizer `Fixture organizer`.
- `T8 Daily series`: Room 2, bắt đầu 2026-12-11 14:00–15:00 UTC, hàng ngày, 2 buổi.
- `T8 Private fixture`: Room 1, 2026-12-11 16:00–17:00 UTC, private.
- `viewer-t8`: tài khoản giả tạo thành công, role mặc định `Viewer` xác nhận trong account list. Đóng browser context trước đăng nhập Viewer; không tạo tài khoản để vượt lỗi đăng nhập.

## Kết quả đã kiểm

### T7 timeline

- Snapshot sau save và runtime có booking với `.is-live`; sau thời gian thực chuyển sang `.is-past`. Không giả đồng hồ.
- Hai booking liền giờ dùng cùng lane; inline left/width tiếp nối đúng. Không coi đây là multi-lane.
- 768/1024/1440px: fixture hiện và document không tràn ngang.
- **Sửa bằng chứng sticky:** phép đo đầu `t7-timeline-768.json` chọn nhầm `.workspace-nav`; không dùng để chứng minh timeline scroll. Phép đo mới tìm scroll ancestor của `.tl-room-cell`, xác nhận đúng `.tl-scroll`: clientWidth 660, scrollWidth 1036, scrollLeft 180, room x trước/sau cùng 54, position sticky, viewport/document 768px.
- Tại 1024px, booking 15 phút có physical width 18.375px, booking kế tiếp bắt đầu sớm hơn mép hộp khoảng 1.375px. Inline geometry vẫn liền nhau. Border/padding `.tl-event` đối chiếu `git show HEAD` không đổi; chưa có so sánh runtime HEAD cùng fixture nên **chưa kết luận parity** ở điểm này, không sửa ngoài phạm vi.

### T8 audit, series và keyboard

- Edit title/organizer thành công qua UI. History có Updated, Created, actor admin; old/new title và organizer đủ.
- History 320px: rect x19/y105.34375/width282/height429.3125, trong viewport; focus Close. Escape đóng dialog và focus trở lại History trên đúng card `T8 Audit Beta` bằng assertion riêng.
- Chuỗi 2 buổi tạo thành công. Mở occurrences, hiện ngày 11/12 và 12/12, có Edit/Cancel occurrence và Edit/Cancel from here. 320px document không tràn; đã xem ảnh full page.
- Chuyển vi/en/zh-CN qua menu; series metadata hiển thị, document 320px không tràn. **Disclosure occurrences bị đóng khi đổi locale**, vì vậy không coi các artifact vi/zh là bằng chứng expanded occurrences ở cả ba locale.
- Series zh-CN 768px không tràn trang; history series 768px có Created và nằm trong viewport.
- Past filter: `T7 Live then past` có Edit và Cancel booking disabled; History enabled.

### Private và quyền

- Admin thấy title và Private badge trên fixture.
- Viewer đăng nhập fresh context, header `viewer-t8`; role Viewer đã xác nhận từ account list lúc tạo; navigation không có Accounts. List không chứa title private, organizer trống; không có mutation controls. 1280 và 320px không tràn trang.
- Viewer mở private History: heading `History: (Private)`, lỗi `Could not load history for this booking.`, không lộ title; dialog 320px trong viewport và focus Close. Đây là **bằng chứng nhánh lỗi**, không phải history loaded thành công hoặc chứng minh API status cụ thể.
- Emulate reduced motion thành công; không có visible live dot lúc kiểm (booking đã kết thúc), nên chưa có bằng chứng animation của live indicator thực sự tắt.

## Artifact chính

Đường dẫn dưới đây thuộc launcher state; dùng MCP resource URI nếu client không truy cập được filesystem. Không coi artifact tồn tại là đã đọc mọi nội dung.

| Nội dung | Artifact/URI |
|---|---|
| Live timeline save | `/home/elt1541/.local/state/leedevkit/artifacts/playwright-255066109/f1eccd0c7c313216f98be660fbc79887-t7-live.json` |
| 1024 physical boxes | `/home/elt1541/.local/state/leedevkit/artifacts/playwright-255066109/0b9ad35ffd5e455d0b72dace4b104189-t7-adjacent-boxes.json` |
| 1440 timeline | `leedevkit-artifact://playwright-255066109/7525d1d258929488a4dcc8579f1d0a88` |
| Audit 320 old/new | `/home/elt1541/.local/state/leedevkit/artifacts/playwright-255066109/c829a76c5c81b293a3e447843c2d5f13-t8-audit-old-new-320.json` |
| Escape/focus return | `leedevkit-artifact://playwright-255066109/350345f022a2c4645b8cd6cb79fba1a8` |
| Expanded series 320 assertion | `leedevkit-artifact://playwright-1826884908/e0764c6ead3f2ca9f45cd57fa0c66b09` |
| Expanded series 320 image, đã xem | `leedevkit-artifact://playwright-1826884908/e7036540edd7253d91029fb3acbeb517` |
| VI series 320 | `leedevkit-artifact://playwright-1826884908/3ce7bb4626235c1cafcc708b61dbc407` |
| ZH series 320 | `leedevkit-artifact://playwright-1826884908/1b3e4e7507e96e93bc627f1142638910` |
| Past disabled actions | `/home/elt1541/.local/state/leedevkit/artifacts/playwright-507658317/3f6039f4c96f66421672acc427242114-t8-ended-verified.json` |
| Viewer privacy | `/home/elt1541/.local/state/leedevkit/artifacts/playwright-1877444299/c83f11d708e11b50bb8c643a8e1a12be-t8-viewer-privacy.json` |
| Viewer 320 | `leedevkit-artifact://playwright-1877444299/3098b9eb0c227af43da919a55e8711f9` |
| Viewer private history error | `leedevkit-artifact://playwright-1877444299/96937f29ced8debb9f691ff2d2fa9a56` |
| **Đúng timeline sticky/scroll** | `/home/elt1541/.local/state/leedevkit/artifacts/playwright-1877444299/ac49b3d697c6d33c35a36c6fd28ec450-t7-timeline-sticky-corrected.json` |

## Bổ sung nghiệm thu 12:49–13:46 UTC

- Seed có kiểm soát trong `/tmp/schedule-ui-audit.db` của riêng service `ui-audit`: clone metadata chuỗi giả `T8 Daily series` thành `T7 Overlap synthetic`, tạo 2 occurrence dời +30 phút và 2 active alert trong transaction. Không sửa user/session/schema hoặc DB vận hành. Fixture này dùng kiểm UI, **không chứng minh API cho phép lưu overlap**.
- Timeline hai booking cùng phòng trùng giờ: hai lane có khoảng cách, không đè theo chiều dọc, giao nhau theo chiều thời gian; đạt assertion 1024px và 320px. Mobile sticky/scroll đạt; đã xem ảnh `leedevkit-artifact://playwright-3916701522/405012eac27efdf35a88147192f310f2`.
- `.alert-note` hiển thị trên build mới: computed `rgb(82, 98, 119)`, khớp `--ink-muted: #526277`. Artifact `leedevkit-artifact://playwright-3916701522/e41bab0a8bf60bc97bba8baed89ad383`.
- Replay các declaration timeline từ HEAD ngay trong DOM với cùng fixture: physical gap booking ngắn hiện tại và replay đều **-1.375px**; hai hộp cùng width/x. Đây là replay CSS có khôi phục DOM, **không phải standalone HEAD build**; có chênh y 5.28125px vì typography ancestor trong replay không đầy đủ. Giữ hạn chế có sẵn, không sửa sizing nghiệp vụ trong migration. Artifact `leedevkit-artifact://playwright-3916701522/fe731156a073ce162067b20afcaa31c3`.
- Sửa riêng occurrence qua UI: Room 2 sang Room 1, title `T8 Exception edited`, thành công; drawer ở 320px trong viewport. Sau đó xác nhận hủy riêng fixture (đã thông báo trước): `Occurrence canceled.`, next occurrence chuyển 12/12. Canceled list có title, actor/time và không có nút mutation. History có Updated/Canceled và old/new. Artifacts `leedevkit-artifact://playwright-3916701522/f9138bb5de8bf96626dfb82d62aed87b`, `leedevkit-artifact://playwright-3916701522/04ad83bcb1d809173416c65918f345b7`, `leedevkit-artifact://playwright-3916701522/673a503f73b727a9674de2385758e202`.
- Seed skipped cho occurrence thứ hai của chuỗi giả; list hiện `Skipped on creation`, không có nút mutation. Active alert có thể còn nhãn Conflicting do fixture seed; không dùng fixture này chứng minh worker reconcile.
- Seed booking live `T7 Motion fixture` trong DB thử; reduced motion kiểm **3 indicator đang hiện** có animation `none`. Artifact `leedevkit-artifact://playwright-3916701522/3ae572ffd8a346fd2ff9927675def4d2`.
- Full `leedevkit test all --json && git diff --check`: 13:04:26–13:05:31 UTC, unit/integration/lint **3/3 passed**, failed/blocked/skipped 0, exit 0.
- Luồng checkpoint bổ sung: auth → xác nhận role → Rooms → Bookings → Devices; tạo device giả `Tailwind display fixture` qua UI, mở editor. Kiểm Rooms vi, Devices zh-CN 320px và Bookings alerts/timeline zh-CN 320px; en đã có nhiều bằng chứng phía trên. Không coi đây là visual diff toàn màn hình so baseline cả ba locale.

T7/T8 đã đủ bằng chứng cho các nhánh migration đại diện nêu trên. Giữ giới hạn: chưa standalone HEAD runtime; chưa thử mutation toàn chuỗi/from trên browser trong lượt này (controls/nhãn đã có, logic không đổi); WebView 121 thực tế chưa nghiệm thu. Checkpoint C vẫn mở phần so sánh baseline global/ba locale đầy đủ. T9 phụ thuộc T1–T2 theo kế hoạch, không phụ thuộc Checkpoint C; có thể chuyển lát độc lập này mà không đóng sai checkpoint.

## Còn mở và bước tiếp

1. Multi-lane/active conflict và computed màu `.alert-note` trên build mới: chưa có fixture. Review read-only riêng cho biết flow UI bình thường từ chối overlap đã biết; skip/reschedule phải clear conflict. Cần kiểm chứng setup fixture giả có kiểm soát trong DB tmpfs theo quyền đã có; không bỏ kiểm tra API hoặc sửa auth để ép lưu. Không coi overlap bị từ chối là multi-lane thành công.
2. So sánh runtime baseline cho booking ngắn ở 1024px; giải thích khác biệt trước khi đóng parity.
3. Kiểm các phạm vi occurrence/series, trạng thái canceled/skipped và disabled liên quan còn thiếu; bổ sung viewport/locale đại diện, không nhân chéo toàn ma trận.
4. Reduced motion với indicator thực sự hiện; Checkpoint C luồng quản trị và baseline ba locale.
5. T9–T16 chưa làm trong lượt này; không đóng T7/T8 hoặc Checkpoint C để vượt dependency. Chrome/WebView 121 vật lý vẫn chưa nghiệm thu.

## Bổ sung UTC 2026-12-11 10:02–10:11

- Đăng nhập lại qua form, xác minh Accounts `admin / You / System admin`, đi Rooms → Bookings → Devices ở 1280×720: hai phòng và fixture thiết bị hiện, document không tràn ngang. Artifact `leedevkit-artifact://playwright-1804121248/c5ad6fce2de1bb57313894823dd9821c`.
- Resize 320×720; chọn lần lượt vi/en/zh-CN qua language menu, xem Rooms, Bookings và Devices từng locale: 9 trang có heading dịch tương ứng, document không tràn ngang. Artifact `leedevkit-artifact://playwright-181511661/c24bfd6128daeb0bb2066dc481f54768`. Khôi phục English qua UI; artifact `leedevkit-artifact://playwright-181511661/d341c7cd6a0d1b7c0c9d4f12d838807b`. Lần khôi phục đầu click trong cùng evaluate quá sớm nên option chưa tồn tại; snapshot xác nhận menu đã mở, click dedicated thành công. Đây là smoke responsive/locale, **không phải visual diff standalone baseline ba locale**.
- Console session ghi hai lỗi 401 `/api/session`; không xác định được cả hai ở trước/sau đăng nhập chỉ từ log này: `leedevkit-artifact://playwright-181511661/e739f3aaff62c68c2211cb32d4e59b01`. Login và Accounts role đã xác nhận; không suy diễn nguyên nhân 401.
- Mở Create booking, chọn Daily để chuẩn bị fixture kiểm all/from. Trước khi chọn phòng, namespace đổi, selector không tồn tại; probe xác nhận `about:blank`, body rỗng `leedevkit-artifact://playwright-4166831282/6a9e876f42f11516bb6bd116a2167ee8`. Chưa tạo series/chạy mutation, không tính pass. Fixture T7/T8 cũ đã mất khi `ui-audit` từng được recreate trước lượt này; DB hiện chỉ có fixture T11. Không khôi phục mù.
- Không đổi code hoặc chạy lại suite. Checkpoint C vẫn mở: còn đối chiếu baseline global/ba locale, scope all/from; bằng chứng lịch sử ở trên giữ nguyên giới hạn.

## Bổ sung UTC 2026-12-11 10:18–10:26 — scopes trên fixture giả

- Sau đăng nhập lại và Accounts xác nhận `admin / You / System admin`, tạo qua UI series giả `T8 scope test synthetic` tại phòng Beta, daily 3 buổi 13–15/12. UI xác nhận `Series created.`; không sửa DB/auth trực tiếp. Fixture còn lưu trong tmpfs, không cleanup.
- `Edit entire series` đổi title thành `T8 entire edited synthetic`; `Series updated.` và cả ba occurrence giữ title mới. Artifact `leedevkit-artifact://playwright-4166831282/b589bfd506d0c3f93a0e2487c2a946f6`.
- Context reset một lần; đăng nhập fresh context, xác minh role lại. `Edit from here` tại 14/12 đổi title thành `T8 from edited synthetic`. UI `Series updated.`; 13/12 giữ title trước, 14 và 15/12 nhận title mới, 3/3 checks đạt: `leedevkit-artifact://playwright-138026298/839dfcb44ee927fb2b7d718efd2f473f`.
- Sau thông báo thao tác, xác nhận `Cancel from here` chỉ trên occurrence 15/12 của series giả: UI `Series canceled from selected occurrence.`, 13 và 14 còn, 15 không còn trong active occurrences. Artifact `leedevkit-artifact://playwright-138026298/5e4e7ab4ed66b003e0321868071b6c93`.
- Xác nhận `Cancel series` chỉ với series giả gốc 13/12: UI `Entire series canceled.`, card `(Canceled)` không có Edit/Cancel series, series tách ngày 14 vẫn active. History chứa Created, Updated old/new, Split prior, Canceled và Canceled series cùng actor; 4/4 checks đạt. Artifact `leedevkit-artifact://playwright-138026298/48a22f1a139b60756586a23ce5640b2c`. Probe đầu tìm sai chuỗi `Series canceled.` trả false dù UI thực tế ghi `Entire series canceled.`; assertion sửa dùng chuỗi thật, không giấu kết quả đầu: `leedevkit-artifact://playwright-138026298/6a60659ef4acb1b4e7fd244685e71128`.
- Scopes edit/cancel all/from trên fixture đã có browser evidence đại diện; chưa thay standalone HEAD runtime parity hoặc so sánh visual baseline global/ba locale của Checkpoint C. Không đổi code, không chạy lại suite cho docs/browser.

## Biên responsive 2026-12-11

- RED trên binary `ui-audit` hiện hành: tại 560px, `.repeat-segmented` có 4 cột và `.form-grid-2` có 2 cột, trong khi baseline dùng `@media (max-width: 560px)` và yêu cầu 1 cột. Artifact `leedevkit-artifact://playwright-3333825545/aa30e22e006ed92845858ef5c995b5c7`.
- Tại 720px, `.tl-room-col` có flex-basis 152px thay vì 112px theo baseline inclusive; artifact `leedevkit-artifact://playwright-3333825545/93a3c9967273c04c61cfcbfae308c675`.
- Đã đổi toàn bộ variant 560/640px trong composer và 720px trong bookings sang media query inclusive. Mốc 640px cũng đối chiếu CSS drawer gốc `styles.css`, chưa có RED browser riêng. Build Vite thành công; CSS xuất `@media (width<=560px)`, `<=640px`, `<=720px`. Đây là kiểm build, không phải GREEN trên DOM thật.
- Focused unit 10:48:10–10:48:35 UTC và lint 10:48:35–10:48:51 UTC đạt; integration chủ động skip, không phải full regression. `git diff --check` đạt trước cập nhật tài liệu. Lệnh build đầu thiếu Vite do chưa cài dependencies trong service; `bun install --frozen-lockfile` rồi build thành công.
- Probe bổ sung trên DOM binary cũ, sau đăng nhập và xác nhận `admin / You / System admin`: chèn tạm đúng hai rule CSS biên dịch và class mới, khôi phục trong `finally`. 560px: cột `[2,2,4]` thành `[1,1,1]` (`leedevkit-artifact://playwright-487187197/ad4f7c88c0f977a4148b01237c55f776`); 720px: flex-basis và width 152px thành 112px (`leedevkit-artifact://playwright-487187197/11f9904d20eb4387a99eeb4ce893f61e`). Đây là mô phỏng CSS trên DOM thật, không phải kiểm binary mới hay toàn bộ variant.
- Tại 640px đã xác nhận RED drawer trên binary cũ: width 528px, height/max-height 720px và header padding `16px 20.8px`, thay vì layout bottom-sheet inclusive; artifact `leedevkit-artifact://playwright-1478851004/adf2704e6ee3667540937f9ecd2fcd89`. Chèn tạm một phần CSS build và class mới: width 640px, max-height 662.4px, padding `14.4px 16px`; khôi phục class/style trong `finally`. Artifact `leedevkit-artifact://playwright-1478851004/8f56c00acb7c2ae4b19dbde4cb59d1f2`. Đây chỉ là mô phỏng, không phải binary mới.
- Full `leedevkit test all --json && git diff --check` sau sửa: 11:56:45–11:57:55 UTC, unit/integration/lint 3/3 passed, failed/blocked/skipped 0. Không thay thế nghiệm thu browser binary mới.
- Full gate 12:20–12:21 UTC trên working tree đang thay đổi: integration và lint đạt, unit lỗi `Rooms.svelte missing zh-CN translation for: Enter a room name.` tại `web/src/i18n.test.js:39`; log `.test_logs/infra-1251470976/go-unit-tests.log`. Thông báo cho phiên khác hết hạn, không được giao do khác chế độ quyền.
- Sau đó bản dịch đã xuất hiện trong `web/src/i18n.js` do thay đổi bên ngoài phiên này. Full `leedevkit test all --json` chạy lại 12:56:36–12:57:36 UTC: unit/integration/lint 3/3 passed, failed/blocked/skipped 0. Không suy ra binary `ui-audit` đã cập nhật.
- Kết quả binary mới tại các biên được bổ sung bên dưới; các kiểm browser khác và Checkpoint C vẫn phải đối chiếu đầy đủ.

## Binary mới sau recreate 2026-12-11

- Theo quyền recreate lâu dài của người dùng, đã thông báo mất DB tmpfs, xác minh Compose project/service và sao lưu business rows không gồm auth tại `/tmp/ui-audit-business-before-recreate-20261211-v2.json`. Recreate riêng `ui-audit`, khôi phục chọn lọc bằng transaction và kiểm foreign key; scan/coverage giữ dữ liệu khởi tạo mới, không khôi phục mù timestamps. Đăng nhập và xác minh `admin / You / System admin` trước kiểm UI.
- CSS binary mới `index-4CKwmbue.css`: 560px ba grid một cột (`leedevkit-artifact://playwright-2058555494/e64101eb4d6c52236e7611c6bffc3a13`); 559px một cột (`leedevkit-artifact://playwright-2058555494/ad4eaaf6964f108b1c5ad9e9143e2563`), 561px hai/hai/bốn cột (`leedevkit-artifact://playwright-2058555494/d599014b9cbcf04118cfdc488b967d3f`).
- Drawer 639 và 640px dùng bottom sheet; 640px width 640px, max-height 662.4px, header padding `14.4px 16px` (`leedevkit-artifact://playwright-2058555494/409cab9c6586902ad5ad92b1d536b8b8`); 641px width 528px, max-height 720px (`leedevkit-artifact://playwright-2058555494/5e57f49e731d97370072a698c3163a60`). 639px: `leedevkit-artifact://playwright-2058555494/00aa4c3a5d1f60e6373c0866a9c00b45`.
- Timeline 719/720px flex-basis 112px, 721px 152px: `leedevkit-artifact://playwright-2058555494/562f5a1634edab09bbe541d77ae66a27`, `leedevkit-artifact://playwright-2058555494/ed4c9ee35f9876dd3adba382a2230d72`, `leedevkit-artifact://playwright-2058555494/99a6d9e3186676af198cfdc3349ba04c`. Đây là computed style trên binary mới, không dùng CSS injection. Chưa có regression test browser lưu trong suite.
- Public fixture khôi phục hiển thị cả bốn widget, nhưng room1 hiện rỗng và room2 có booking tương lai; không coi đây là busy parity: `leedevkit-artifact://playwright-2058555494/a248c7b12b123d04f6032299d2de6fde`. Checkpoint C vẫn mở vì chưa có visual baseline ba locale đầy đủ.

- List trên binary mới: tại 720px card time có `flex: 1 1 100%`, border dưới, filters `flex-start`, search `max-width: none`; tại 721px card trở lại `0 0 152px`, border phải, filters `flex-end`, search `max-width: 256px`. Artifacts `leedevkit-artifact://playwright-3823380191/9865b620151fb61fad45a00caaa0659e` và `leedevkit-artifact://playwright-3823380191/b29263a15c4aa4445ab03cdcfb9987fc`.

- Drawer rộng trên bước resolve conflicts của draft chuỗi giả (không tạo/lưu chuỗi): 640px width 640px, max-height 662.4px, chỉ border trên, radius trên `15.2px`, header `14.4px 16px`; 641px kiểm riêng. Artifacts `leedevkit-artifact://playwright-3823380191/57f509570d3a2f3d460b1a822db8336a`, `leedevkit-artifact://playwright-3823380191/1796239fc42c9ffb5f7222956916efe7`.

## Khảo sát Checkpoint C locale ngày 2026-12-11

- Browser context mới sau lần namespace reset bắt đầu bằng en; không chứng minh ứng dụng đổi locale qua đăng nhập. Smoke 320px trên context trước đã kiểm Rooms/Bookings/Devices ở cả vi/en/zh-CN: `leedevkit-artifact://playwright-181511661/c24bfd6128daeb0bb2066dc481f54768`.
- Ảnh hiện trạng 1440px xác minh được: Rooms en `leedevkit-artifact://playwright-262749702/b4bd380510b2c043c14769a749343d7c`, Rooms zh-CN `leedevkit-artifact://playwright-262749702/69a6c619b4844580f27c8384a8135160`, Bookings zh-CN `leedevkit-artifact://playwright-262749702/623b0cec27696f192ef7646e96efc1ab`. Ảnh đặt tên vi `leedevkit-artifact://playwright-262749702/898d86eab3533833557656c56b52f0ba` thực tế hiển thị zh-CN, không tính là vi. Các ảnh này không phải visual diff baseline.
- Ảnh hiện trạng 1280×720 Rooms cùng fixture: vi `leedevkit-artifact://playwright-262749702/abfbe461377f7794c577c4548f705264`, en `leedevkit-artifact://playwright-262749702/1d61b4b97965c1d0b8f954ca051725ac`, zh-CN `leedevkit-artifact://playwright-262749702/3fdd05ec18fe87a21ef92132ab5a162b`; chưa có ảnh baseline tương ứng nên chưa tính visual diff.
- Baseline `03893d3` build cách ly thành công: binary `.claude/worktrees/agent-a56dc016ed5f73c2d/.baseline-runtime/source/baseline-ui-audit` SHA-256 `8e949f5e30dd847c92a666c2ef1b8b0f5105c636c091dff58c99400a92ad6632`; CSS SHA-256 `1f9cec2a74f17fc5b0a7572a417495728b6b563da20a7d4fdfca228a8e853d33` khớp baseline đã ghi. Build Go offline ban đầu thất bại vì thiếu module; build lại trong container cách ly có tải module thành công, không dùng secret/DB. Khảo sát cũ so với HEAD của worktree khác, không chứng minh diff với checkout hiện tại.
- Recreate riêng `ui-audit` sang binary baseline sau backup nghiệp vụ `/tmp/ui-audit-business-before-baseline-20261211.json`; đăng nhập form và xác nhận `admin / You / System admin`, transaction nạp hai phòng giả. Rooms 1280×720 baseline và bản migration trước thay đổi widget song song khớp byte PNG ở cả ba locale: vi baseline `leedevkit-artifact://playwright-4229156993/4e205f22bb46564ccd8d58415e7aea91`, en `leedevkit-artifact://playwright-4229156993/9b7a349e19f256b4b605ad10695105aa`, zh-CN `leedevkit-artifact://playwright-4229156993/9459fbcd207a75ddc28b56b4fb3391d0`; ảnh hiện tại tương ứng ở trên. Đây là so sánh Rooms đại diện, không phải toàn bộ trang hay viewport.
- Full `leedevkit test all --json` 14:16:28–14:17:29 UTC: unit/integration/lint 3/3 passed, không skip; `git diff --check` đạt.
- Service thử đã recreate lại theo compose gốc, nạp business rows từ backup trong transaction, foreign key check đạt; không khôi phục auth hoặc scan/coverage. Đăng nhập lại, Accounts xác nhận admin/System admin; public fixture đúng tên và bốn widget `leedevkit-artifact://playwright-4229156993/e385b03f503fff342c8f8c10ccb60f32`. Booking busy cũ đã hết giờ, không dùng làm bằng chứng busy.
- Draft composer zh-CN tại 640px: chọn checkbox riêng tư, snapshot xác nhận checked và nhãn giải thích ẩn title/organizer trên public; đóng không gửi form. Artifact `leedevkit-artifact://playwright-262749702/249879a70028da2ad87e912fac39a1ba`. Đây là kiểm điều khiển, không chứng minh lưu hoặc public privacy.
- Rà diff global `styles.css` từ `03893d3` tới HEAD: các nhóm bị chuyển gồm auth, banner, modal, drawer và icon; tìm consumer Svelte xác nhận hook modal, drawer, banner còn tại component và các consumer info trực tiếp. Đây là rà selector, không thay visual baseline/cascade test.

## Giới hạn công cụ

MCP nhiều lần đổi launcher namespace và trả `about:blank`, mất session UI. Chưa xác định nguyên nhân; không quy lỗi ứng dụng. Sau context mới đều mở root và đăng nhập lại; fixture đã lưu vẫn còn. `browser_run_code_unsafe` với filename input trả ENOENT, không tạo bằng chứng UI; dùng tools chuyên dụng.
