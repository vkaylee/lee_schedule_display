# T11 — Status/Upcoming: triển khai và kiểm chứng đang mở

## Phạm vi

- Chuyển layout, spacing, typography tĩnh sang utility `tw:` trong `StatusWidget.svelte` và `UpcomingWidget.svelte`.
- Giữ script, fitting, nội dung/bản dịch, privacy, theme/state/per-part CSS, container queries, reduced motion và inline progress động.
- Chưa đóng T11; chưa chuyển Checkpoint D hoặc T12.

## Bổ sung ngày 2026-12-11 (giờ địa phương; log UTC 2026-12-10)

### Hồi quy được phát hiện và sửa

Review độc lập phát hiện private upcoming title nhận cả `tw:font-[650]` và `tw:font-[550]`. Browser trên binary trước sửa xác nhận actual `650`, expected `550`:

- RED: `leedevkit-artifact://playwright-2033142751/e5bb29791d6ec0682ca1f1b5a95059e3`.
- Sửa markup để mỗi nhánh chỉ nhận một utility weight: private `550`, normal `650`. Không thay logic privacy.
- Dùng `tw:[justify-self:end]` thay `tw:justify-self-end` để giữ chính xác declaration cũ `end`, tránh chênh lệch computed `flex-end`. Chưa đo lại toàn bộ baseline sau sửa này.

### Browser sau build mới

Tạo lại riêng `ui-audit` theo quyền đã có, thông báo mất DB tmpfs trước khi chạy. Khôi phục chỉ các bảng fixture giả rooms/devices/bookings; không đọc/khôi phục bảng auth hoặc secrets. Lần khôi phục đầu sai chỉ số cột timestamp bị CHECK constraint chặn, transaction không commit; đã kiểm các bảng rỗng rồi khôi phục đúng. Điều chỉnh thời gian booking giả về hiện tại.

Public fixture:

- Private title computed weight `550`, normal title `650`.
- Private text `Private meeting`; không có organizer riêng tư trong row.
- Tổng 6 lịch, hiện 2, ẩn 4; mọi row ẩn có computed `display:none`; more hiện `+4 more meetings`.
- Artifact GREEN: `leedevkit-artifact://playwright-2033142751/b0e647937b5baf543f52677e3c82bd0f`.

Editor sau đăng nhập form và xác minh admin/navigation:

- Busy, available/upcoming, available/empty, unknown đã chọn qua control preview.
- Busy có progress `33%`; ghi chú empty/unknown xuất hiện đúng nhánh.
- Màu title Common `rgb(185,28,28)` có hiệu lực ở nhánh có title.
- Nội dung widget phòng bên cạnh không đổi trong cả bốn trường hợp. Đây là kiểm cô lập nội dung, chưa đủ chứng minh cô lập mọi biến theme.
- Artifact: `leedevkit-artifact://playwright-2167647125/f11f89c59a2470f634466c2852e89bdd`.
- Probe đầu giữ reference button cũ sau rerender cho kết quả sai; probe sửa lấy control mới và mở lại popover sau mỗi lựa chọn đã đạt. Không dùng probe đầu làm evidence pass.

Browser context nhiều lần đổi namespace và trở về `about:blank`. Kiểm preview fitting cuối không chạy được vì không còn widget; không tính là pass. Không xác định nguyên nhân reset từ bằng chứng hiện có.

## Bổ sung UTC 2026-12-11

- Public fixture đã hết phần lớn lịch theo thời gian: còn một row, `+0 more meetings` bị ẩn. Không dùng kết quả này để kiểm lại overflow.
- Trên binary hiện tại, đo duration ở widget rộng 612.73px: reverse có computed `justify-self: start`; tạm bỏ class reverse trong DOM cho kết quả `end`, khôi phục class cho lại `start`. Đây là kiểm cascade trên cùng widget, không phải nghiệm thu cấu hình default lưu sẵn hay so sánh lại toàn baseline. Artifact: `leedevkit-artifact://playwright-351074078/27f0b8e046f40f8f03df8146fa18b3d7`.
- Sau khi mở trang đăng nhập, form xuất hiện trong probe nhưng `browser_fill_form` báo `#username` không tồn tại. Không có bằng chứng sai mật khẩu; chưa đăng nhập được ở lượt này. Lỗi xảy ra sau nhiều lần context reset trước đó, nên dừng thay vì lặp lại máy móc. Không tính các kiểm editor chưa chạy là pass.
- Lượt tiếp theo đăng nhập form thành công; trang Accounts xác nhận `admin`, `You`, `System admin`. Trang Devices hiện nút `Design display` trong probe, nhưng click ngay sau đó báo không tìm thấy. Chưa xác định nguyên nhân; không chạy được kiểm editor mới, dừng thay vì lặp lại cùng blocker. Artifact xác minh vai trò: `leedevkit-artifact://playwright-3225168037/7c2b6ab5512b889c05ed000162ac96d6`.
- UTC 02:28, mở editor thành công sau đăng nhập và xác minh `admin / You / System admin` qua trang Accounts. Preview settled có hai upcoming rows đều `display:grid`, `+0 more meetings` ẩn, không `clip-warning`; title thường `650`, private `550`. Bốn widget đồng thời giữ màu riêng: Common title đỏ `rgb(185,28,28)`, title widget dark `rgb(248,250,252)`, unknown note đỏ; đây là kiểm đại diện cô lập màu, chưa kiểm mọi biến/theme transition. Artifact: `leedevkit-artifact://playwright-2823302362/0119542d7d0ccc14af159c05616c8be5`.
- Đã mở Details; trước thao tác visibility, namespace đổi từ `playwright-2823302362` sang `playwright-3127715863`. Probe sau đó ghi URL `about:blank`, body rỗng: `leedevkit-artifact://playwright-3127715863/c7e11f6786e10e5d4c18e78fb05f30a1`. Không thực thi được visibility mutation; không tính pass.
- `browser_run_code_unsafe` chưa chạy được: gửi `filename:""` bị validator từ chối; filename không rỗng được hiểu là source file và báo `ENOENT`. Nhiều lần gọi lặp cùng input không thêm bằng chứng và vi phạm nguyên tắc không retry máy móc; không quy lỗi này cho app, không tính là kiểm UI. Cần sửa cách gọi theo schema hoặc sửa adapter bởi maintainer; không sửa ngoài repo trong phạm vi migration.
- UTC 02:38, representative state visibility hoạt động: chọn Organizer `false` qua control; target không còn organizer, widget phòng bên cạnh vẫn có `Minh Nguyen`, select giữ `false`. Artifact: `leedevkit-artifact://playwright-3127715863/a00fa822cae5567558f8c25992b218f2`. Đây là draft chưa save; chưa chứng minh save/reload hoặc Common fallback đầy đủ. Probe explicit fontScale `100` bị context reset trước khi điền, không tính pass. Không ghi layout draft vào DB.
- UTC 03:54–03:56: explicit scale `100` đã kiểm trên draft: điền cùng giá trị mặc định không phát sinh override (probe đầu không tính pass); đổi `105` rồi `100` tạo nhãn `Override`, CSS `--p-title-scale:1`, title `15.68px`; widget dark bên cạnh giữ `rgb(248,250,252)`. Artifact: `leedevkit-artifact://playwright-3057821112/283550e3d13d97f323c94450aafdf5a8`. Chưa save/reload.
- Reduced motion trên indicator/progress đang hiện: media query true; ba beacon `animation:none / 0s`; hai progress `33%`, `animation:none`, `transition:0s`, đều có width dương. Artifact: `leedevkit-artifact://playwright-3057821112/04593319f87944249242db8605f0f43c`. Ảnh full editor đã xem: `leedevkit-artifact://playwright-3057821112/ec3e8016360f1d146c2d8e920026640d`.
- Sau đó mở preview popover, tool kế tiếp đổi namespace `playwright-3057821112` sang `playwright-3949520650`, snapshot rỗng; không tính các state transition chưa chạy là pass. Không lưu draft.
- UTC 04:05–04:08: chuyển Status Alpha sang empty qua preview control giữ badge `Synced`; màu/title/note các widget khác không bị kéo theo. Beta empty dùng đúng state override vàng `rgb(253,224,71)` / `--p-emptyMessage-scale:1.15`, unknown note đỏ / `1.1`. Artifacts: `leedevkit-artifact://playwright-3949520650/1e4091e3b098af752be26341e58cc6ca` và `leedevkit-artifact://playwright-3949520650/73051a69d112433ba7f4ee49f7f2293a`.
- Public cùng saved config hiện empty/unknown với cùng text, màu, weight, scale. Font-size ban đầu khác vì widget public rộng `612.73px`, preview `359.42px` (container-relative typography); không kết luận mismatch. Probe tạm ép riêng chiều rộng public về `359.421875px`, rồi khôi phục style: empty note `15.088px`, unknown `14.432px`, khớp preview. Đây là parity đại diện note tại width chuẩn hóa, không phải toàn bộ geometry hoặc busy/private parity. Artifacts public: `leedevkit-artifact://playwright-3949520650/ead8a00b8eeca42d9ae68d037a5afa5d`; normalized: `leedevkit-artifact://playwright-3949520650/050911d2e38c3fa2a89ab12022be0906`. Ảnh public đã xem: `leedevkit-artifact://playwright-3949520650/de5b6787116435f0a765cc3bb23dfa5d`.
- UTC 04:10, positive preview fitting đã kiểm bằng geometry probe tạm trong DOM: giảm upcoming height xuống `180px`, chờ 12 rAF; hai row có `[hidden]` và `display:none`, more hiện `+2 more meetings`, không `clip-warning`. Khôi phục nguyên style rồi chờ 12 rAF: height `243.1875px`, hai row hiện `display:grid`, `+0` ẩn `display:none`. Không sửa/saved config. Artifact: `leedevkit-artifact://playwright-3949520650/ab0c1f5653b119ec11cfb245fb5379f2`.
- UTC 04:12, upcoming breakpoint/sublayout matrix trên binary hiện tại đạt 18/18: default/reverse/compact × content width 219/220/221/439/440/441px. Duration row 3 tại ≤220, row 1 phía trên; default/compact col 2 rồi 3 từ 440px, reverse col 1; booking sang col 2 từ 440px. `justify-self:end` có computed `end` đúng ở default/compact >220px, reverse giữ `start`. Không row ẩn trong height 440px. Probe khôi phục nguyên class/style; đây là DOM geometry probe, không save config. Artifact: `leedevkit-artifact://playwright-3949520650/5a071593a5cb68ea222756b99c80d44e`.
- UTC 04:14: runtime stale event branch kiểm bằng `window.dispatchEvent(new Event('offline'))` sau khi public đã tải data: heading `SAVED SCHEDULE`, `No meetings in saved data`, ba Status `Unknown`, cảnh báo connection lost kèm last-updated hiện. Dispatch `online` để yêu cầu phục hồi; probe phục hồi bị namespace reset nên chưa xác minh. Đây là synthetic event, không phải transport outage và không kiểm saved rows có nội dung. Không đọc/sửa storage, token hoặc auth. Artifact: `leedevkit-artifact://playwright-3949520650/8c26426f577bb3cfcf5a7c07bc6f05b6`.
- UTC 04:21, gom stale/recovery probe vào một `browser_evaluate` có giới hạn 10 giây: offline event hiện `SAVED SCHEDULE` và alert; online event phục hồi `UPCOMING`, alert null, Status `Available/Available/Unknown`. Network vẫn kết nối; không gọi đây là transport outage. Artifact: `leedevkit-artifact://playwright-45445968/840d7b67dbcaa330cac7dd2c525a3cbb`.
- UTC 04:22–04:24: sau kiểm schema và xác nhận đúng hai phòng/bảy bookings giả, dịch thời gian riêng fixture trong DB tmpfs `ui-audit` về hiện tại trong transaction. Backup business rows trước đổi: `/tmp/t11-times-before-e5tei8pb.json` bên trong container; không đổi auth/schema hoặc DB vận hành. Saved rows populated và recovery đạt 5/5 assertions: `SAVED SCHEDULE` chứa 7 rows (current + 6 upcoming), time range có ngày/năm, bỏ relative countdown, private chỉ `Private meeting`/không organizer/weight `550`; online event trả `UPCOMING` 6 rows và relative, alert null. Đây vẫn là synthetic event, không phải transport outage. Artifact: `leedevkit-artifact://playwright-45445968/b007ae5d9d244409d6342e3da4581e97`. Ở fluid public hiện tại widget cao khoảng `479px`, sáu row đều vừa; không dùng `+0` này thay evidence overflow trước đó.
- UTC 04:31–04:34: busy title Hide `false` làm mất title, vẫn giữ organizer và title widget bên cạnh. Chọn Inherit khôi phục title đỏ Common `rgb(185,28,28)`, badge Synced. State color `#16a34a` đổi riêng target sang `rgb(22,163,74)`, widget bên cạnh giữ `rgb(248,250,252)`; `Inherit style again` khôi phục Common đỏ và Synced. Không save draft. Artifacts hide: `leedevkit-artifact://playwright-326116033/1b38139724a75f721ef63f03de1816fe`; state color: `leedevkit-artifact://playwright-326116033/18f69f45c17ef4b70f6b1402c78ce061`; restored assertion pass: `leedevkit-artifact://playwright-326116033/28bc444c2af0a6f078c31627844452e0`.
- Sau đó kiểm Common visibility Upcoming dùng nhầm select (Upcoming dùng checkbox, không giống Status state select), nên selector không khớp; probe tiếp theo cũng đổi sang namespace `playwright-907865545`. Không tính pass và không quy lần selector sai này cho app. Không sửa code hoặc chạy lại suite; gate lịch sử bên dưới giữ nguyên.

- UTC 04:58–04:59: Upcoming Common visibility qua checkbox đạt: bỏ Meeting title khiến title count `0`, organizer thường vẫn `Lan Tran`, hai durations và hai Status titles giữ nguyên. Check lại khôi phục thường/private weights `650/550`, private organizer null, badge Synced. Không save draft. Artifacts hide: `leedevkit-artifact://playwright-1722165111/cfa8527030f2904772f5723be9c91fc7`; restored pass: `leedevkit-artifact://playwright-1722165111/166130aa7c701f9f82b5a90b11d395ff`.

## Gate đã chạy

- `leedevkit test go --unit-only --json`: passed, UTC 22:40:31–22:41:02; integration/lint skipped có chủ đích.
- `leedevkit test go --lint-only --json`: passed, UTC 22:41:03–22:41:22; unit/integration skipped có chủ đích.
- `leedevkit test all --json && git diff --check`: passed, UTC 22:55:34–22:56:44; unit/integration/lint 3/3, failed 0, blocked 0, skipped 0, exit 0.
- Full gate mới `leedevkit test all --json && git diff --check`, UTC 2026-12-11 05:05:42–05:06:55: passed, unit/integration/lint 3/3, failed 0, blocked 0, skipped 0, exit 0. Output: `/tmp/claude-1000/-home-elt1541-lee-lee-schedule-display/d4ca48ed-a7d9-46bc-9958-4c9b70d8314d/tasks/bv8lo53mp.output`.
- Không thêm source-text test để chứng minh visual layout; lỗi font-weight được tái hiện bằng computed style trước sửa và kiểm lại trên binary mới.

## Còn mở trước đóng T11

- Stale empty/populated và phục hồi đã kiểm bằng synthetic offline/online event; không tuyên bố transport outage đã kiểm, không đọc/sửa browser storage/token.
- Status representative show/hide, Common/state/per-part fallback, `false` và explicit `100`, Upcoming Common title visibility đã có browser evidence; chưa save/reload override cùng lượt.
- Cô lập theme nhiều phòng đã kiểm đại diện màu/scale qua empty transition; còn busy/private parity đầy đủ, không thay kiểm này bằng note parity đã chuẩn hóa width.
- Preview hai row và positive `+2`/`[hidden]`/phục hồi fitting đã kiểm bằng geometry probe có khôi phục; upcoming breakpoint/sublayout matrix binary hiện tại đạt 18/18. Chưa đối chiếu lại toàn baseline cho Status.
- `justify-self` default/reverse và reduced motion trên indicator/progress đang hiện đã có evidence đại diện; chưa đối chiếu lại toàn baseline.
- Chrome/WebView 121 vật lý chưa nghiệm thu. Full gate không thay bằng chứng thiết bị.

Không commit, push hoặc deploy.
