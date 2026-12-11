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

## Giới hạn công cụ

MCP nhiều lần đổi launcher namespace và trả `about:blank`, mất session UI. Chưa xác định nguyên nhân; không quy lỗi ứng dụng. Sau context mới đều mở root và đăng nhập lại; fixture đã lưu vẫn còn. `browser_run_code_unsafe` với filename input trả ENOENT, không tạo bằng chứng UI; dùng tools chuyên dụng.
