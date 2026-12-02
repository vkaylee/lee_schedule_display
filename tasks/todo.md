# Checklist triển khai MVP

## Khóa sửa/hủy booking đã kết thúc

- [x] Lịch đơn: chặn backend, xử lý UI và test các mốc thời gian, lỗi, audit và version. Browser ngày 2026-12-02 xác nhận sửa/hủy khi đang diễn ra, chặn giờ kết thúc mới quá khứ; form mở trước khi lịch hết hạn, gửi sau giờ kết thúc cũ trả `409 booking_ended`, thông báo đúng, giờ đã lưu không đổi và nút sửa/hủy bị vô hiệu hóa.
- [x] Một buổi lặp: áp dụng cùng quy tắc với giờ kết thúc thực tế, bao gồm ngoại lệ dời giờ; cập nhật UI và test. Browser ngày 2026-12-02: dời buổi có định danh gốc ngày tương lai sang đang diễn ra, sửa tiếp trả 204; sau giờ kết thúc thực tế nút sửa/hủy disabled, hủy toàn chuỗi trả `409 booking_ended`. Xác nhận hủy mở trước hết hạn thực tế `15:44`, bấm lúc `15:44:07`: không gửi request hủy, hiện đúng “This occurrence has ended and cannot be canceled.”.
- [x] Checkpoint 1: kiểm thử luồng lịch đơn và một buổi lặp qua API và browser trên DB thử riêng; lỗi hết hạn khi form mở đã được server từ chối.
- [x] Phạm vi chuỗi: từ chối nguyên tử khi phạm vi có buổi đã kết thúc; kiểm tra ngoại lệ, buổi chưa materialize, UI và test. Hành vi lịch sử canceled/skipped có sẵn được theo dõi riêng bên dưới, không thay đổi trong tác vụ này.
  - [x] API `all`/`from`: thêm ma trận sửa/hủy với buổi đã kết thúc, chưa materialize, ngoại lệ dời hai hướng, đang diễn ra, canceled/skipped; kiểm tra rollback/version/audit khi từ chối.
  - [x] Sửa `from` không được suy ra toàn chuỗi từ dòng materialize sớm nhất; giữ rule lịch sử và kiểm tra lịch sử vẫn expand được.
  - [x] Chia cửa sổ kiểm tra lịch sử theo năm, kiểm thử vượt giới hạn một lần `Expand` và biên `ends == now`; kiểm tra lại thời gian trước ghi.
  - [x] Browser với backend mới ngày 2026-12-02 trên DB tmpfs đã được phép tạo lại: sửa/hủy `all` và `from` chứa buổi quá khứ trả `409 booking_ended` và thông báo đúng; nút sửa/hủy từng buổi quá khứ disabled; sửa phần đuôi tương lai và hủy từ buổi tương lai trả 204, giữ phần lịch sử. Lịch đơn đang diễn ra sửa/hủy 204; nhập giờ kết thúc mới quá khứ bị chặn.
  - [ ] Rà soát riêng hành vi có sẵn: hủy `from` xóa các row canceled/skipped trong phần đuôi cùng ngoại lệ của chúng. Chưa thay đổi chính sách lịch sử trong bản sửa khóa booking.
- [x] Checkpoint 2: `leedevkit test all --json` ngày 2026-12-02 đạt unit, integration và lint (3/3, không skip); browser backend mới đã xác nhận `all`/`from`, lịch đơn đang diễn ra, hết hạn khi form mở, ngoại lệ dời giờ và thông báo khi xác nhận hủy hết hạn cho lịch đơn lẫn buổi lặp. Lịch đơn kết thúc `15:39`, xác nhận lúc `15:39:22`: không gửi request hủy, hiện đúng “This booking has ended and cannot be canceled.”. Phòng thử hiển thị `Overdue`: worker quét ngay lúc startup khi chưa có phòng rồi mỗi giờ (`main.go:192`), chưa có lượt scan riêng cho phòng mới; không đổi worker trong tác vụ này. Console có 409 cố ý và 401 cả trước đăng nhập lẫn một đợt tải lại phiên; chưa điều tra 401 ngoài phạm vi khóa booking.
- Chi tiết: [plan.md](plan.md#khóa-sửahủy-booking-đã-kết-thúc).

Chi tiết, điều kiện nghiệm thu, kiểm thử và phụ thuộc: xem [plan.md](plan.md). Tác vụ 1 chưa hoàn tất: rủi ro giới hạn đăng nhập và kiểm thử trên hạ tầng proxy thực còn chặn triển khai; bằng chứng và đề xuất tại [auth-threat-model.md](auth-threat-model.md).

## Organizer autocomplete

- [x] Thêm helper gợi ý organizer theo tần suất, loại tương lai/hủy/bỏ qua; thêm test đơn vị.
- [x] Nối gợi ý vào BookingComposer bằng datalist, giữ nhập tự do.
- [x] Test frontend, lint, build; xác minh trên browser label, datalist binding, required/maxLength và nhập giá trị tự do.
- Plan chi tiết: [plan.md](plan.md#organizer-autocomplete).

- [ ] 1. Bootstrap tài khoản đầu tiên và đăng nhập an toàn. Tạm bỏ qua theo yêu cầu; các rủi ro và kiểm thử proxy thực vẫn chưa được giải quyết, không coi là sẵn sàng triển khai.
- [x] 2. Quản lý tài khoản quản trị. Đã kiểm thử API, giao diện, giao dịch cạnh tranh và rà soát bảo mật; checkpoint A vẫn phụ thuộc proxy triển khai thực.
- [ ] Checkpoint A: HTTPS, tài khoản và kiểm tra truy cập.
- [x] 3. Quản lý phòng và cấu hình riêng tư. Đã kiểm thử API, trình duyệt và lưu lịch khi phòng bị vô hiệu hóa; đã xử lý các điểm rà soát phòng.
- [ ] 4. Đặt lịch một lần, kiểm tra trùng nguyên tử. Đã có API, giao diện múi giờ chung, test cạnh tranh, DST và trình duyệt; đã bổ sung kiểm soát phiên bản, chặn lưu khi chưa tải múi giờ và thử lại trình duyệt trước thay đổi mới. Còn kiểm thử hạ tầng thực tại checkpoint B.
- [ ] Checkpoint B: đã kiểm thử API hai tài khoản đặt trùng đồng thời và mở lại DB giữ lịch; còn kiểm thử qua trình duyệt và khởi động lại trên hạ tầng thực.
- [ ] 5. Ghép thiết bị và hiển thị lịch trên kiosk. Đã có đăng ký, ghép, thu hồi, quyền đọc theo phòng; test API kiểm tra riêng tư và mốc an toàn khi lịch vượt 100 mục. Còn kiểm thử kiosk thực và trạng thái biên.
- [ ] 6. Xử lý mất kết nối và dữ liệu quá 15 phút. Đã kiểm thử Chrome chuyển Không xác định khi mất kết nối và phục hồi; test đơn vị kiểm tra lệch đồng hồ, độ trễ và biên cập nhật. Còn kiểm thử vòng đời/tab ngủ, hẹn giờ trễ trên kiosk thực và lưu lịch sau khởi động lại. Nếu thiết bị ngủ và thay đổi đồng hồ đồng thời mà trình duyệt không phát sự kiện, hai đồng hồ có thể không phát hiện được; luồng giao diện treo hoặc hẹn giờ trễ hơn 30 giây cũng có thể giữ trạng thái Trống quá hạn. Cần watchdog hiển thị độc lập hoặc giải pháp thiết bị tương đương; chưa đủ bảo đảm an toàn tuyệt đối. Cách xử lý hiện tại ưu tiên an toàn hơn hiển thị offline theo kế hoạch.
- [ ] Checkpoint C: kiểm thử kiosk, thu hồi và riêng tư.
- [x] 7. Tạo và xem lịch lặp có giới hạn. Đã tích hợp và kiểm thử ngày, tuần nhiều thứ, tháng (kể cả ngày 31 bỏ qua tháng thiếu và thứ tự thứ trong tháng), kết thúc theo ngày/số buổi, DST fail-closed, kết thúc xa và cửa sổ kiểm tra 12 tháng trên bản tích hợp + trình duyệt.
- [x] 8. Sửa hoặc hủy một buổi trong chuỗi. Đã tích hợp định danh `original_starts`, `version`, `occurrence_audit` và kiểm tra trùng nguyên tử; đã chạy test migration v16, cạnh tranh, restart, payload kiosk và trình duyệt bản tích hợp.
- [ ] Checkpoint D: đã kiểm thử chuỗi, ngoại lệ, xung đột và `series_scope` qua API/DB/Chromium trên DB tạm; còn đối chiếu lại trên kiosk vật lý thực tế.
- [x] 9. Sửa hoặc hủy từ buổi này hoặc toàn chuỗi. Đã hoàn tất `series_scope.go` (schema v16, `series_audit`, `version`, `canceled`, giữ/dời ngoại lệ và audit khi tách chuỗi, từ chối `409 exception_conflict` nếu mất giờ gốc, tự phát hiện trùng phần giữ lại dù ngoài 12 tháng, `cancel_from` dọn sạch `series_occurrences` và cắt `rule`), giao diện `Bookings.svelte` (Sửa/Hủy chuỗi, Sửa/Hủy từ buổi này, giữ nguyên duration khi sửa hàng loạt) và kiểm thử API + Chromium E2E trên DB tạm.
- [ ] 10. Lịch lặp vô hạn và cảnh báo xung đột định kỳ. Đã tích hợp materialization, coverage theo phòng, quét định kỳ, bảng cảnh báo bền vững và test trượt cửa sổ (`TestCheckpointESlidingWindowConflictAndKiosk` kiểm chứng tạo hai chuỗi ngoài biên 12 tháng, trượt cửa sổ 3 tháng làm lộ xung đột, không tự hủy chuỗi và tạo cảnh báo, kiosk không báo trống sai). Còn kiểm thử vận hành dài hạn/khởi động lại tiến trình thật; giới hạn năm 2400, DST và thiếu coverage fail-closed.
- [ ] Checkpoint E: đã kiểm thử tự động `TestCheckpointESlidingWindowConflictAndKiosk` (cửa sổ trượt lộ xung đột không tự hủy, sinh cảnh báo quản trị, kiosk đọc đúng trạng thái không báo trống sai); còn diễn tập thủ công trên hạ tầng vận hành thực.
- [ ] 11. Giao diện tiếng Việt và tiếng Anh. Đã song ngữ đầy đủ tài khoản quản trị, `DisplayCanvas`, `DisplayEditor`, `PublicDisplay`, `Devices`, `Bookings`, `Kiosk` và các thông báo lỗi/ngoại tuyến; Chromium trên DB tạm đã kiểm tra đổi ngôn ngữ tức thời, bền vững qua `reload`, `Design display`, `/display/{public_id}` (bao gồm lỗi 404/mất mạng), và `/kiosk`. Còn kiểm thử kiosk trên thiết bị vật lý thực.
- [ ] 12. Sao lưu, khôi phục thử và quy trình vận hành. Đã thêm `server backup SOURCE DESTINATION` và `TestBackupDuringCommitContention` (kiểm thử snapshot đồng thời lúc writer commit `DELETE` rollback journal: tạo snapshot nguyên vẹn hoặc thất bại sạch không để lại file dở dang), cùng diễn tập khôi phục DB tạm và chạy lại API không ảnh hưởng DB nguồn. Còn chốt chính sách vận hành (lưu trữ, mã hóa bản sao lưu, lịch chạy, RPO/RTO và diễn tập khôi phục thực địa).
- [ ] Checkpoint phát hành: đã vượt toàn bộ gate tự động (`leedevkit test all --json`) và kiểm thử Chromium E2E bản tích hợp trên DB tạm; còn chặn phát hành bởi Tác vụ 1 (rate-limit/TLS proxy thực), thiết bị kiosk vật lý (Checkpoint C/D/E) và chính sách vận hành sao lưu (Tác vụ 12).
