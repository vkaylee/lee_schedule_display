# Kế hoạch: Quản lý lịch và màn hình phòng họp

## Chuyển đổi sang Tailwind CSS 4

Kế hoạch ngày 2026-12-09, đã được người dùng duyệt; T0 baseline đã ghi tại [tailwind4-baseline.md](tailwind4-baseline.md), còn giới hạn responsive/role/WebView thực tế được liệt kê rõ. T1 đã tích hợp Tailwind/plugin 4.3.5 và Banner pilot; full gate đạt 3/3. Sau quyền người dùng, build mới chạy trên 8080 và đã kiểm UI đại diện, modal/drawer Banner cùng editor/public/Presence; review sau đó sửa bốn direct info consumers và khóa lookup kind kế thừa, full gate chạy lại đạt 3/3 và production image local build đạt. Còn runtime bản sửa cuối, info/header context, keyboard đầy đủ và WebView 121. Chi tiết: [tailwind4-t1-report.md](tailwind4-t1-report.md); chưa đạt checkpoint A. Mục tiêu: chuyển styling tĩnh sang Tailwind CSS 4, giữ giao diện, hành vi, cấu hình màn hình và theme động hiện hữu. Phiên bản stable từ npm `/latest` được kiểm tra trong lượt lập kế hoạch: `tailwindcss@4.3.5` và `@tailwindcss/vite@4.3.5`; kiểm tra lại trước khi cài, khóa phiên bản cụ thể và cập nhật `web/bun.lock` cùng lúc.

- Chi tiết phạm vi, quyết định cascade/Preflight, từng lát triển khai, acceptance và kiểm chứng: [tailwind4-migration-plan.md](tailwind4-migration-plan.md).
- Checklist: [todo.md](todo.md#chuyển-đổi-sang-tailwind-css-4).
- Hướng chọn: Vite plugin chính thức, CSS-first, prefix `tw:`, không bật Preflight; chuyển từng luồng, không viết lại logic nghiệp vụ hoặc thiết kế giao diện.
- Điểm chặn đầu tiên: pilot trên component dùng thật phải chứng minh utility thắng CSS legacy đúng chỗ và production build render đúng trên WebView Chrome 121. Không chuyển hàng loạt trước checkpoint này.
- T0/T1 đã có thay đổi mã và bằng chứng suite/build/browser theo báo cáo; chưa commit, push hoặc deploy production.

## Chi tiết widget theo trạng thái

Kế hoạch ngày 2026-12-03. Đã triển khai ghi đè theo trạng thái, giữ preview bốn kịch bản. Kiểm chứng tự động đạt; browser bản build mới đã kiểm tra preview, ghi đè/kế thừa/reset, lưu/tải lại, public/private và inspector 320–1440 px/zoom canvas. Chi tiết và giới hạn tại checklist; chưa nghiệm thu trên kiosk vật lý.

### Hành vi và hợp đồng
- Widget `status` có phạm vi chỉnh **Chung / Trạng thái đang xem**, mặc định phạm vi trạng thái. Inspector theo preview và chỉ hiện chi tiết áp dụng; chuyển preview không làm dirty hoặc mất bản chỉnh.
- Ba trạng thái cấu hình: `busy`, `available`, `unknown`. Preview `empty` dùng cấu hình `available`, với thông báo riêng `emptyMessage`; `unknown` có `unknownMessage`.
- Giữ `hideParts`/`partStyles` chung. Thêm `stateParts[state].visibility` (boolean, thiếu khóa là kế thừa) và `stateParts[state].partStyles` (ghi đè từng thuộc tính). Cho phép hiện lại chi tiết bị Chung ẩn; không cho ẩn chữ trạng thái chính.
- Thứ tự kiểu: ghi đè trạng thái, kiểu chi tiết chung, CSS mặc định. Giữ ghi đè `100` và giá trị bằng Chung; chỉ thao tác kế thừa mới xóa. Dọn map rỗng, không sao chép mặc định vào JSON.
- Hai note parts chỉ cấu hình trong trạng thái tương ứng, không thêm vào `hideParts`/`partStyles` chung. Thuộc tính note chưa ghi đè kế thừa `until` **chung** để giữ giao diện cũ; ghi đè `until` của trạng thái chỉ áp dụng giờ, không kéo theo note.
- Có reset từng thuộc tính, reset trạng thái và reset toàn widget. Bảo toàn riêng tư, điều kiện dữ liệu, cấu hình cũ; không thêm sửa văn bản, màu nền/layout từng trạng thái, mô phỏng offline hay dependency.
- Validation Go/JS thống nhất và giới hạn 32 KiB giữ nguyên; chỉ chấp nhận trường/trạng thái/chi tiết đúng phạm vi, boolean và kiểu màu/tỷ lệ hợp lệ. Không đổi DB schema hoặc quyền.

### Phụ thuộc và lát cắt
1. **Lưu/tải/clone:** mở rộng `displayBlock`/validation trong `display.go`, mirror `validDisplayLayout`, test POST → GET → clone. Nghiệm thu cấu hình cũ giữ nguyên; `false`/`100` không mất; dữ liệu sai không lưu một phần. Phụ thuộc: không.
2. **Render chung preview/public:** resolver thuần trong `display-layout.js`, metadata `widgets/registry.js`, CSS qua `DisplayCanvas.blockStyle`, visibility và note trong `StatusWidget.svelte`. Nghiệm thu kế thừa theo thuộc tính, show/hide, note độc lập, nhiều phòng/trạng thái và private; test SSR qua canvas thật. Phụ thuộc: 1.
3. **Inspector:** tái sử dụng `cleanBlock`, `togglePart`, `setPartStyle`, `resetPartStyle` trong `DisplayEditor.svelte`; thêm phạm vi, visibility ba lựa chọn, nhãn nguồn kế thừa, reset, bản dịch vi/en/zh-CN. Nghiệm thu chỉnh A không đổi B; Chung chỉ tác động giá trị kế thừa; save/reload giữ ghi đè và đổi preview không dirty. Phụ thuộc: 2.
4. **Nghiệm thu:** test regression trước code, kiểm tra browser preview/save/reload/public bằng bàn phím, khung hẹp/rộng, zoom/tên dài; báo rõ giới hạn. Phụ thuộc: 1–3.

**Checkpoint A sau 1–2:** hợp đồng và resolver có test xanh, rà diff trước inspector. **Checkpoint B sau 3:** trải nghiệm chỉnh/khôi phục đúng và preview/public đồng nhất.

### Kiểm chứng và rủi ro
- Chạy tuần tự do shared bun-cache: `leedevkit test go --unit-only --json`, `leedevkit test go --lint-only --json`; cuối cùng `leedevkit test all --json`, `git diff --check`.
- Browser tại `http://ui-audit:8080/` theo `docs/dev-accounts.md`; cần tài khoản thử có quyền thiết bị. Không đọc secrets hoặc tạo lại DB thử đang chạy để đổi mật khẩu nếu chưa được phép. SSR không thay thế kiểm thử tương tác.
- Frontend/backend phát hành cùng bản. Server mới đọc cấu hình cũ; phiên bản cũ có thể từ chối/làm mất trường mới khi đọc-ghi lại. Không chỉnh/lưu cấu hình mới bằng phiên bản cũ; giữ bản sao hợp lệ trước rollback.
- Khi vượt 32 KiB, báo lỗi và giữ bản chỉnh chưa lưu; không tăng giới hạn ngầm. Chưa khẳng định kiosk vật lý được kiểm thử.
- Kế hoạch chi tiết: `/home/elt1541/.claude/plans/shiny-spinning-harbor.md`. Checklist: [todo.md](todo.md#chi-tiết-widget-theo-trạng-thái).

## Admin xoá thiết bị đã thu hồi

- Chỉ admin được `DELETE /api/devices/{id}` với session, CSRF và Origin hợp lệ; đọc lại quyền và trạng thái trong transaction ghi. ID sai `400`, không quyền `403`, không tồn tại `404`, còn hoạt động `409`, thành công `204`.
- Thêm migration `devices.id` sang `INTEGER PRIMARY KEY AUTOINCREMENT`, giữ dữ liệu và constraints/index, tránh tab cũ thao tác nhầm thiết bị mới khi ID bị dùng lại. Không sửa migration đã phát hành.
- Lát 1: migration + regression test và endpoint admin-only + test từ chối/rollback/ID cũ. Lát 2: truyền `session.is_admin` xuống Devices, nút Xoá vĩnh viễn cạnh Kích hoạt lại trên thiết bị thu hồi, xác nhận tên/cảnh báo mất cấu hình, xử lý lỗi và tải lại danh sách.
- Không mở quyền `devices.manage`, không xoá hàng loạt, soft delete, framework mới hay thay đổi lịch. `ConfirmDialog.ask(text)` và các mẫu mutation/API hiện có được tái sử dụng.
- Checkpoint: `leedevkit test go --unit-only` mỗi lát; cuối cùng `leedevkit test all --json`, `git diff --check` và browser trên fixture riêng. Không xoá dữ liệu có sẵn hoặc tạo lại stack thử nếu chưa được phép.
- Kế hoạch chi tiết đã duyệt: `/home/elt1541/.claude/plans/melodic-popping-moore.md`. Checklist: [todo.md](todo.md#admin-xoá-thiết-bị-đã-thu-hồi).
- Kết quả ngày 2026-12-03: full gate đạt 3/3 không skip, review độc lập chưa phát hiện lỗi xác minh được. Sau khi người dùng cho phép tạo lại riêng stack UI thử và tạo role/tài khoản thử, browser binary mới xác nhận admin xoá `204`, huỷ không gửi DELETE, non-admin chỉ có `devices.manage` không thấy nút xoá nhưng vẫn thu hồi/kích hoạt lại, hai tab đổi trạng thái thì DELETE `409` giữ thiết bị và banner lỗi sau reload. Bổ sung test rollback riêng migration sau drop/rename, full gate vẫn 3/3; browser hồi quy clone/rename/save/public link, xoá bằng bàn phím và editor cũ trả `404` sau delete/create ID mới. Chi tiết/giới hạn tại checklist. Chưa commit, chưa áp dụng migration vào dữ liệu vận hành.

## Khóa sửa/hủy booking đã kết thúc

- Áp dụng cho lịch đơn và từng buổi trong chuỗi: cho phép sửa/hủy khi đang diễn ra, từ chối khi giờ kết thúc đã lưu `<=` giờ server; khi sửa, giờ kết thúc mới phải lớn hơn giờ server. Không đổi quy tắc tạo mới.
- Với sửa/hủy chuỗi phạm vi `all` hoặc `from`, từ chối toàn bộ nếu phạm vi có buổi đã kết thúc; kiểm tra cả ngoại lệ dời giờ và buổi chưa materialize. Không ghi một phần khi không thể xác minh.
- Triển khai theo thứ tự: (1) lịch đơn, (2) một buổi lặp, (3) phạm vi chuỗi; mỗi lát bao gồm backend trong transaction, UI Việt/Anh và regression test. Giữ nguyên quyền, version, audit, xử lý trùng phòng và dữ liệu lịch sử.
- Backend quyết định theo giờ server và trả lỗi phân biệt; UI vô hiệu hóa thao tác theo thời gian client và giải thích lỗi server khi hết hạn trong lúc thao tác. Kiểm tra lại trước khi ghi nếu xử lý kéo dài.
- Kiểm thử mốc trước/đúng/sau giờ kết thúc; giờ kết thúc mới quá khứ; đang diễn ra; ngoại lệ dời giờ; chuỗi trộn quá khứ và tương lai; rollback, version và audit. Chạy `leedevkit test go --unit-only` theo từng lát, `leedevkit test all --json` cuối cùng, và kiểm tra UI trên môi trường dev.
- Kế hoạch chi tiết: `/home/elt1541/.claude/plans/cozy-puzzling-scone.md`. Checklist: [todo.md](todo.md#khóa-sửahủy-booking-đã-kết-thúc).

## Bảo toàn lịch sử khi hủy phần đuôi

- Người dùng chọn lưu snapshot trong audit: vẫn xóa row phần đuôi khi hủy `from`, vẫn cho phép chủ động mở rộng chuỗi để tạo lại cùng ngày. Không thêm tombstone hoặc migration.
- Lưu metadata hiệu lực khi xóa trong `occurrence_audit.detail`; giữ actor/action/thời điểm và changes cũ. Buổi canceled/skipped chưa có audit dùng action `archive`, không tạo sự kiện cancel giả.
- API đọc snapshot độc lập với buổi được tạo lại, áp dụng quyền private trước khi trả; UI hiển thị “Trạng thái khi lưu trữ”. Lỗi lưu audit phải rollback cả thao tác.
- Test metadata, quyền, provenance, JSON sai, mở rộng lại chuỗi; thêm chu kỳ hủy lần hai cùng identity với privacy đổi hai hướng và actor khác. Nếu buổi canceled/skipped được tạo lại chỉ còn audit đã snapshot từ chu kỳ cũ, thêm event `archive` cho trạng thái mới, không ghi đè snapshot cũ hoặc tạo trùng khi đã có audit của chu kỳ hiện tại.
- Chạy full suite và kiểm thử browser nếu có binary mới mà không xóa dữ liệu thử ngoài quyền đã cấp. Không khôi phục được metadata đã mất trước bản sửa.
- Nghiệm thu chức năng ngày 2026-12-03: full suite đạt 3/3; browser build mới xác nhận chu kỳ hủy/tái tạo, nhãn archive cho skipped thiếu audit, snapshot cũ/mới độc lập trong lịch sử chuỗi và chung. Fixture DB thử được chuẩn bị riêng, thao tác nghiệp vụ qua UI; chi tiết và giới hạn review độc lập tại [todo.md](todo.md#khóa-sửahủy-booking-đã-kết-thúc).

## Context
Xây MVP cho dưới 10 phòng trong mạng nội bộ: quản trị viên quản lý lịch, trình duyệt kiosk hiển thị trạng thái phòng. Lịch lặp nâng cao, bảo vệ dữ liệu và không báo phòng trống sai là yêu cầu cốt lõi. Lịch hiện nằm trong ứng dụng; chưa xây kết nối hệ thống ngoài.

Repo hiện là skeleton Go/chi + SQLite (`main.go` mở DB nhưng chưa đưa vào handler), Svelte 5/Vite (`web/src/App.svelte` là placeholder), frontend embed vào binary. Giữ stack và tái dùng router/asset handler, driver SQLite, test `httptest`; không thêm framework khi chưa cần. `leedevkit.toml` cấu hình các gate unit, integration, lint. Chưa có đặc tả lưu trong repo được xác nhận; cuộc hội thoại là nguồn yêu cầu.

## Quyết định và giới hạn
- Một múi giờ IANA chung cấu hình cho hệ thống; lưu thời điểm tuyệt đối và quy tắc lặp theo giờ địa phương. Định nghĩa và kiểm thử chuyển giờ mùa hè trước khi hỗ trợ múi giờ có DST; không âm thầm đổi giờ không tồn tại hoặc mơ hồ.
- Chuỗi lặp hỗ trợ mỗi N ngày/tuần/tháng, nhiều thứ trong tuần, ngày tháng hoặc thứ tự thứ trong tháng, kết thúc theo ngày/số buổi/vô hạn. Ngày 31 không tồn tại thì bỏ qua. Xác định giới hạn hợp lý cho N, độ dài cuộc họp và đầu vào để tránh phép tính không có giới hạn.
- Kiểm tra trùng bằng khoảng nửa mở `[bắt đầu, kết thúc)` trong transaction ghi SQLite, bao gồm mọi occurrence giao cửa sổ và các ngoại lệ. Lịch một lần luôn được kiểm tra đúng thời điểm của nó, kể cả xa hơn 12 tháng. Với chuỗi: kiểm tra 12 tháng từ thời điểm hiện tại hoặc ngày bắt đầu trong tương lai, lấy mốc muộn hơn; hiển thị rõ ngày hết hạn kiểm tra. Kiểm tra định kỳ cửa sổ trượt 12 tháng, lưu cảnh báo có thể xử lý trong trang quản trị, không gửi email. Không khẳng định không có xung đột ngoài cửa sổ; khi phát hiện không tự hủy lịch.
- Ngoại lệ gắn với định danh occurrence gốc. Thao tác một buổi / từ buổi này / cả chuỗi phải nguyên tử, giữ hoặc xử lý rõ các ngoại lệ đã tồn tại. Nếu thay đổi quy tắc khiến không thể bảo toàn ngoại lệ, dừng và yêu cầu xác nhận theo chính sách sẽ chốt trước khi triển khai; không âm thầm xóa.
- Mặc định màn hình phòng không lộ tiêu đề/người tổ chức; họp riêng tư luôn ẩn. Mỗi thiết bị có danh tính và quyền chỉ đọc giới hạn phòng được gán, có thể thu hồi. Không đặt thông tin xác thực trong URL hoặc log. Tài khoản quản trị cùng quyền, xác thực ở server, giới hạn đăng nhập, session an toàn và CSRF; thiết lập HTTPS nội bộ tin cậy cho mật khẩu và danh tính thiết bị.
- Kiosk lưu bản lịch gần nhất để hiển thị khi gián đoạn; quá 15 phút từ lần đồng bộ thành công chuyển sang Không xác định. Kiểm thử đồng hồ lệch, dữ liệu không có, tab ngủ và phục hồi; dùng thời gian đơn điệu khi khả dụng và không tin thời gian máy bị điều chỉnh để kéo dài tuổi dữ liệu.
- Chỉ chuẩn bị trường nguồn/mã ngoài khi thiết kế DB cần thiết; không tạo adapter hay đồng bộ trước. Sao lưu SQLite nhất quán và kiểm tra khôi phục trong môi trường riêng, không ghi đè dữ liệu thật.

## Phụ thuộc
`bootstrap + đăng nhập` → `phòng` → `lịch một lần` → `thiết bị + kiosk` → `riêng tư/offline/i18n`.
`lịch một lần` → `lặp có giới hạn` → `ngoại lệ/sửa chuỗi` → `vô hạn + kiểm tra trượt/cảnh báo`. Các nhánh hội tụ ở kiểm thử đầu cuối, sao lưu và triển khai. Sửa schema theo migration có phiên bản, cập nhật mỗi lát thay vì dựng toàn bộ schema trước.

## Các lát triển khai
Mỗi tác vụ gồm lưu trữ + endpoint + UI phù hợp và test; vị trí file cụ thể chốt theo cấu trúc hiện có khi thực hiện. Mỗi checkpoint chạy `leedevkit test all --json` và kiểm thử thủ công các luồng đã hoàn thành; lỗi hoặc gate không chạy phải báo rõ.

1. **Tài khoản đầu tiên và đăng nhập.** Bootstrap an toàn bằng thao tác vận hành một lần; không có mật khẩu mặc định, không cho bootstrap lại khi đã có tài khoản. Session có hết hạn, đăng xuất, bảo vệ CSRF, giới hạn thử mật khẩu; không lộ secrets. Test đăng nhập đúng/sai, truy cập không quyền, bootstrap lặp. Dự kiến `main.go`, package auth/migration mới, `web/src/` và test. Phụ thuộc: không.
2. **Quản lý tài khoản.** Quản trị viên tạo, vô hiệu hóa và đặt lại mật khẩu tài khoản; ngăn vô hiệu hóa tài khoản quản trị cuối; thu hồi session khi cần, ghi nhật ký không chứa bí mật. Test quyền và các đường lỗi. Phụ thuộc: 1.

**Checkpoint A:** đăng nhập trên HTTPS nội bộ, quản lý hai tài khoản và xác nhận truy cập không đăng nhập bị từ chối. Chốt cách cấp chứng chỉ/triển khai HTTPS trước vận hành.

3. **Quản lý phòng.** Tạo, đổi tên, xem phòng; cấu hình quyền hiển thị tiêu đề/người tổ chức, mặc định ẩn. Không xóa dữ liệu lịch vô tình khi vô hiệu hóa phòng. Test hợp lệ, phân quyền, mặc định và lưu bền vững. Phụ thuộc: 1.
4. **Đặt lịch một lần.** Tạo/xem/sửa/hủy lịch phòng gồm tiêu đề, người tổ chức, riêng tư, thời gian; cho phép mọi giờ. Giao dịch kiểm tra và ghi nguyên tử, phát hiện trùng tại thời điểm thực tế kể cả lịch xa; cho phép hai buổi liền giờ, báo lỗi rõ. Test hai kết nối đặt đồng thời, biên thời gian và audit. Phụ thuộc: 3.

**Checkpoint B:** hai quản trị viên cùng thử đặt trùng; chỉ một ghi thành công, lịch còn nguyên sau khởi động lại.

5. **Ghép màn hình và hiển thị lịch.** Quản trị viên đăng ký/gán thiết bị phòng, thu hồi và xem lần kết nối cuối; kiosk chỉ đọc phòng được gán, hiển thị giờ, phòng, trống/đang họp và lịch tới. Test thiết bị khác phòng, thu hồi, trạng thái tại ranh giới và không lộ dữ liệu riêng tư trong payload. Phụ thuộc: 3–4.
6. **Mất mạng và dữ liệu cũ.** Đồng bộ định kỳ và tự phục hồi; sau 15 phút hoặc không có dữ liệu đáng tin hiển thị Không xác định, kèm lần đồng bộ cuối. Test ngắt mạng, tab ngủ, đổi đồng hồ, khôi phục. Phụ thuộc: 5.

**Checkpoint C:** thử kiosk thực tế với gián đoạn và thu hồi thiết bị; không xuất hiện thông tin riêng tư hoặc trạng thái trống không đáng tin.

7. **Lịch lặp có giới hạn.** Tạo/xem chuỗi với các quy tắc và ngày kết thúc/số buổi; kiểm tra các buổi trong cửa sổ đã chốt, kể cả occurrence giao biên. Test tháng thiếu ngày, tuần nhiều thứ, biên và múi giờ/DST. Ưu tiên thư viện recurrence được bảo trì nếu không có giải pháp sẵn; đánh giá license, tính đúng và giới hạn trước khi thêm dependency. Phụ thuộc: 4.
8. **Ngoại lệ một buổi.** Sửa/hủy một occurrence, giữ định danh gốc và kiểm tra trùng cả khi chuyển sang ngày khác; không làm thay đổi buổi khác. Test ngoại lệ di chuyển vào/ra cửa sổ và cạnh tranh ghi. Phụ thuộc: 7.

**Checkpoint D:** kiểm thử chuỗi qua tháng thiếu ngày, ngoại lệ và xung đột; so sánh UI, DB và kiosk.

9. **Sửa/hủy từ buổi này và toàn chuỗi.** Chia chuỗi nguyên tử và bảo toàn số buổi, ngoại lệ và lịch sử; xử lý thay đổi quy tắc theo chính sách được duyệt, từ chối nếu không thể bảo toàn an toàn. Test occurrence đầu/cuối, ngoại lệ trước/sau điểm chia, xung đột không gây ghi một phần. Phụ thuộc: 8.
10. **Lặp vô hạn và cảnh báo.** Cho chuỗi không có ngày kết thúc, hiển thị khoảng đã kiểm tra, chạy kiểm tra định kỳ trượt và lưu cảnh báo có thể xem/xử lý; chạy lại không nhân đôi cảnh báo, dọn trạng thái khi xung đột được giải quyết. Test lịch khởi đầu xa, xung đột mới vượt biên cũ, chạy lại và khởi động lại. Phụ thuộc: 9.

**Checkpoint E:** diễn tập xung đột xuất hiện sau khi cửa sổ dịch; không tự hủy, quản trị viên nhìn thấy cảnh báo; màn hình không báo trống sai.

11. **Song ngữ.** Giao diện quản trị Việt/Anh theo tài khoản, kiosk cấu hình riêng theo thiết bị; không dịch nội dung nhập. Test cả hai ngôn ngữ, lưu lựa chọn và hiển thị trạng thái lỗi. Phụ thuộc: 2, 5, 10.
12. **Sao lưu, khôi phục và vận hành.** Thêm quy trình sao lưu SQLite nhất quán, kiểm tra khôi phục trên bản sao; cấu hình lưu dữ liệu bền vững, múi giờ, HTTPS, khởi động lại kiosk và nhật ký không lộ secrets. Không thực hiện khôi phục đè dữ liệu thật nếu chưa được duyệt riêng. Test backup đang hoạt động và restore vào DB tạm. Phụ thuộc: 1–11.

**Checkpoint phát hành:** chạy toàn bộ gate, kiểm thử E2E thực trên trình duyệt: đăng nhập → tạo phòng → lịch đơn/lặp → sửa từng phạm vi → ghép kiosk → quyền riêng tư → mất mạng → cảnh báo → khôi phục backup tạm. Kiểm thử bảo mật server-side, đồng thời SQLite, quyền thiết bị và CSRF; ghi lại kết quả và rủi ro chưa xác minh.

## Kiểm thử và triển khai
- Theo `leedevkit.toml`: `leedevkit test all --json`; lặp nhanh với `leedevkit test go --unit-only --pattern <regex>` nếu phù hợp. Build hermetic dùng `leedevkit exec go -- <command>`; frontend cần `bun run --cwd web build` trước Go build vì `go:embed`.
- Các gate hiện tại chưa có E2E; thêm kiểm thử trình duyệt phù hợp hoặc ghi lại các bước thủ công, không tuyên bố có gate tự động khi chưa thiết lập.
- Trước mỗi lát đọc các rulebook tương ứng cho migration, bảo mật, giao diện và vận hành. Migration bảo vệ dữ liệu; rollback ưu tiên restore/roll-forward khi rollback phá dữ liệu.
- Sau khi người dùng duyệt và thoát plan mode: ghi kế hoạch vào `tasks/plan.md` và checklist `tasks/todo.md` theo yêu cầu skill, rồi mới triển khai nếu được yêu cầu. Hai file này chưa được tạo vì plan mode chỉ cho phép sửa file kế hoạch hiện tại.

## Organizer autocomplete

### Bối cảnh

Trường Organizer trong `BookingComposer.svelte` hỗ trợ nhập tự do nhưng chưa gợi ý tên đã dùng. Thêm danh sách tìm kiếm native `<datalist>`, giữ nhập tên mới và xếp gợi ý theo tần suất. Nguồn gồm booking đơn và occurrence chuỗi có `starts <= nowSec`; loại lịch/occurrence đã hủy và occurrence bị bỏ qua. Không đổi API/backend.

### Phụ thuộc

`Bookings.svelte` tải bookings + series → `normalizeBookings()` → helper thuần `organizerSuggestions(items, nowSec)` → prop đến `BookingComposer.svelte` → datalist trên input Organizer. `bookings-view.test.js` kiểm chứng logic eligibility, gộp và xếp hạng.

### Tác vụ và nghiệm thu

1. Thêm helper gợi ý và test cho biên quá khứ/hiện tại/tương lai, hủy, bỏ qua, tên rỗng/trùng, tần suất và tie ổn định. Không đổi semantics `normalizeBookings()`.
2. Tính gợi ý từ toàn bộ lịch đã tải và đồng hồ `nowSec`, truyền prop vào composer; không phụ thuộc tab, bộ lọc phòng hoặc tìm kiếm.
3. Gắn datalist native vào input hiện hữu. Giữ `required`, `maxlength="128"`, label, nhập tùy ý và luồng create/edit.

**Checkpoint:** `cd web && npm test`, `npm run lint`, `npm run build`; xác nhận helper test pass và kiểm tra tương tác bàn phím trên trình duyệt nếu môi trường browser khả dụng. Rà diff không thay đổi `DisplayEditor.svelte`.

## Đánh giá recurrence

`github.com/teambition/rrule-go` là ứng viên MIT, README mô tả port một phần RFC 2445; [mã nguồn](https://github.com/teambition/rrule-go/blob/master/rrule.go) cho thấy iterator bắt đầu từ `dtstart`, kiểm tra giới hạn số nhưng không xác thực DST gap/fold. Truy vấn xa có thể phải duyệt từ đầu; chưa có bằng chứng về phiên bản, tình trạng bảo trì và giới hạn công việc đủ đáp ứng yêu cầu. Chưa thêm dependency; cần kiểm tra phiên bản cố định, license và test DST, hiệu năng trước khi chọn. Prototype tự viết cũng chưa đạt các biên này.

## Điểm cần làm rõ trước tác vụ liên quan
- Nếu chỉnh hoặc tách chuỗi khiến occurrence gốc của ngoại lệ biến mất, từ chối thay đổi và yêu cầu xử lý ngoại lệ trước; không tự xóa.
- Với giờ địa phương không tồn tại hoặc mơ hồ do DST, từ chối và giải thích để người dùng chọn thời điểm khác.
- Nơi chạy HTTPS nội bộ và phương pháp cấp chứng chỉ tin cậy cho máy quản trị và kiosk.
- Khoảng kiểm tra 12 tháng là giới hạn có chủ đích; ghi rõ tới người dùng, kể cả đối với chuỗi có ngày kết thúc xa.
