# Xử lý trùng lịch lặp

Status: Approved — đang triển khai

## Mục tiêu và quyết định UX

Cho người đặt biết buổi nào trùng, trùng lịch nào và tự chọn cách xử lý; không tự hủy hoặc sửa lịch của người khác. Khi tạo, cho chọn bỏ qua từng buổi hoặc tất cả buổi trùng, đổi giờ/phòng từng buổi, hoặc quay lại sửa cả chuỗi. Không chọn sẵn bỏ qua. Trước khi tạo, tóm tắt các ngoại lệ, phạm vi đã kiểm tra và cảnh báo chuỗi vô hạn có thể phát sinh trùng sau đó. Sau khi tạo, thể hiện buổi bỏ qua như ngoại lệ, phân biệt với buổi đã đặt.

Khi worker phát hiện trùng về sau, cảnh báo tại chuỗi và buổi liên quan; cho người có quyền đổi giờ/phòng hoặc hủy riêng buổi đó. Không tự quyết định lịch nào được ưu tiên, không tự gửi thông báo ra ngoài; cân nhắc kênh thông báo riêng khi có yêu cầu.

## Hiện trạng

`series.go` trả lỗi trùng khi tạo, chưa trả chi tiết lịch liên quan. `alerts.go` quét xung đột giữa các series trong cửa sổ 12 tháng; xác nhận alert không đồng nghĩa đã xử lý. `web/src/Bookings.svelte` đã tải alerts và trạng thái quét, nhưng lỗi lưu còn chung. Lịch đơn vẫn được đối chiếu đồng bộ khi tạo/sửa; không giả định worker đã quét lịch đơn với series. Màn hình công khai có quy tắc ẩn thông tin lịch riêng tư tại `display_rooms.go`.

## Ràng buộc và hợp đồng

- Bảo toàn API hiện tại cho client cũ: yêu cầu tạo không chỉ rõ ngoại lệ vẫn từ chối toàn bộ khi có xung đột; không tạo chuỗi một phần. Bản xem trước chỉ cung cấp thông tin, không giữ phòng.
- Server kiểm tra lại toàn bộ lựa chọn trong cùng transaction ghi chuỗi và ngoại lệ. Nếu lịch thay đổi sau xem trước, trả danh sách trùng mới; không lưu một phần. Xác thực, CSRF và quyền sửa được áp dụng ở server cho mọi đường dẫn.
- Danh sách theo ngày/giờ, có phân trang hoặc giới hạn rõ và báo khi chưa đầy đủ. Mỗi buổi liệt kê các lịch giao nhau và thời gian giao nhau; lịch riêng tư hoặc không đủ quyền chỉ hiện “Lịch bận” và thời gian cần thiết, không lộ tên, người chủ trì hoặc ID/đường dẫn suy ra nội dung. Không giả định policy riêng tư hiện có đã đáp ứng; xác minh và dùng đúng policy.
- Buổi nhận diện bằng `original_starts` của chuỗi, thời gian hiển thị theo múi giờ và locale hiện hành; xử lý ranh giới, DST, giờ/phòng thay thế và chồng chéo giữa các buổi trong chính chuỗi. Giữ ngoại lệ qua worker, sửa chuỗi, hủy từ một buổi, khởi động lại.
- Hạn kiểm tra là ngày thực tế server đã kiểm tra, không hứa vô hạn; phân biệt chưa kiểm tra/lỗi worker với không có xung đột. Không báo đặt thành công cho buổi bị bỏ qua hoặc đang trùng. Không mở rộng kênh thông báo, thêm dependency hay sửa dữ liệu dev thật.

## Hợp đồng triển khai bước đầu

- Dùng occurrence hiện có, khóa `(series_id, original_starts)`: buổi bỏ qua ghi `canceled=1`, có audit riêng cho việc bỏ qua; buổi chuyển giờ/phòng dùng override. Worker `ON CONFLICT DO NOTHING` không hồi sinh hoặc ghi đè. Khi sửa rule khiến ngoại lệ mất mốc gốc, tiếp tục từ chối với `exception_conflict`; hủy từ buổi dùng hành vi cắt chuỗi hiện hành. Phân biệt “bỏ qua khi tạo” với “đã hủy” dựa trên audit chỉ khi truy vấn ổn định và không làm lộ dữ liệu; nếu không thể, thiết kế lưu trạng thái tương thích trước khi triển khai.
- Preview là snapshot tư vấn, không giữ phòng; xác nhận phải tính lại trong transaction có khóa ghi, không dựa vào snapshot. Quyết định ngoại lệ phải tham chiếu đúng mốc trong rule và được xác thực lại. Cần cơ chế chống tạo trùng khi client gửi lại sau timeout, không tự retry không kiểm soát.
- Xung đột phát hiện muộn giữ nguyên hai buổi và đánh dấu cần xử lý, không ưu tiên theo thứ tự tạo. Màn hình công khai không tuyên bố phòng rảnh hoặc lịch xác nhận khi đang có xung đột liên quan; dùng trạng thái không xác định theo cơ chế coverage hiện có, kiểm tra lại ngay cả trước lần quét kế tiếp. Khi hết xung đột và coverage còn hợp lệ, khôi phục trạng thái bình thường; scan lỗi/quá hạn vẫn không xác định.
- Kiểm tra quyền riêng tư ở API, không dựa vào ẩn trên UI. Chính sách hiển thị lịch riêng tư trong API đăng nhập chưa được xác minh đầy đủ: mặc định không trả tiêu đề/người tổ chức/ID cho lịch riêng tư trong contract mới; chỉ mở rộng nếu policy cho phép rõ ràng. Không thay đổi API cũ ngoài phạm vi đã duyệt.
- Chưa xác định có cần migration hay không. Nếu không thể phân biệt trạng thái hoặc chống retry an toàn bằng cấu trúc hiện tại, thiết kế migration và khả năng khôi phục trước khi thay schema; không xóa dữ liệu. Audit hiện không có snapshot trước/sau, không xem là cơ chế rollback dữ liệu.

## Công việc

- [ ] Chốt hợp đồng với code hiện có: rà API tạo/sửa/hủy, biểu diễn exception, quyền riêng tư, conflict alerts/worker và các client; xác định cách lưu buổi bỏ qua không bị materialize lại. Chốt trạng thái xung đột sau phát hiện, quy tắc ưu tiên hiển thị công khai và phục hồi; không tự đánh dấu buổi trùng là đã giữ phòng chắc chắn. Nếu cần migration, thiết kế tương thích DB cũ, kiểm thử nâng cấp, sao lưu và đường khôi phục không mất dữ liệu trước khi triển khai.
- [ ] Viết test trước cho API xem trước và quyền: finite/unbounded, một/nhiều lịch trùng, lịch đơn/lặp/ngoại lệ, phân trang và che dữ liệu riêng tư. Bổ sung API xem trước không ghi dữ liệu, trả buổi gốc, các khoảng trùng được phép xem, phạm vi thực sự đã kiểm tra và trạng thái chưa kiểm tra/lỗi. Giữ định dạng lỗi cũ cho client cũ.
- [ ] Viết test trước cho tạo chuỗi có lựa chọn ngoại lệ; mở rộng API tạo bằng trường tùy chọn cho bỏ qua hoặc đổi phòng/giờ theo `original_starts`. Kiểm tra đầu vào, quyền và xung đột của từng buổi thay thế; lưu rule, buổi và ngoại lệ nguyên tử. Từ chối quyết định lỗi thời hoặc trùng mới bằng `409` kèm thông tin được phép; kiểm thử đồng thời, rollback và retry không tạo bản sao.
- [ ] Bảo vệ vòng đời ngoại lệ: test worker chạy lại, restart, sửa một buổi/cả chuỗi, hủy từ buổi, DST và các mốc xa. Worker không tạo lại buổi bị bỏ qua, không ghi đè thay đổi; nêu rõ hành vi khi quy tắc sửa khiến ngoại lệ cũ không còn khớp, tránh âm thầm mất dữ liệu.
- [ ] Hoàn thiện cảnh báo phát hiện muộn dựa trên cơ chế hiện có: test tạo/cập nhật/giải quyết cảnh báo lặp lại, quyền xem và chỉnh sửa, đổi giờ/phòng hoặc hủy một buổi, cùng trạng thái worker lỗi/phục hồi. Không tự hủy lịch; không rò dữ liệu lịch riêng tư. Kiểm tra màn hình công khai không khẳng định phòng rảnh/đã đặt chắc chắn khi dữ liệu không đáng tin.
- [ ] Xây luồng tạo trong UI theo component sẵn có: giữ nguyên dữ liệu form, danh sách theo ngày với chi tiết lịch trùng, xử lý từng buổi hoặc bỏ qua tất cả có xác nhận; kiểm tra giờ/phòng thay thế và tóm tắt trước khi tạo. Khi `409` hoặc mất mạng, giữ lựa chọn hợp lệ, yêu cầu kiểm tra lại; chỉ báo thành công sau commit. Hỗ trợ bàn phím, focus dialog, screen reader, mobile và bản dịch mọi locale dự án.
- [ ] Bổ sung trạng thái sau tạo: thể hiện buổi bỏ qua, cảnh báo chưa xử lý và màn hình xử lý riêng buổi; phân biệt đã giải quyết, chưa kiểm tra và lỗi. Nội dung và liên kết lịch đối chiếu tuân thủ quyền; không dựa vào màu sắc để biểu thị trạng thái.
- [ ] Xác minh cuối: chạy `leedevkit test all --json`; chạy test tập trung và kiểm thử trình duyệt trên DB thử theo `docs/dev-accounts.md`: một/nhiều xung đột, lịch riêng tư, bỏ qua/đổi phòng/giờ, xác nhận lỗi thời, worker phát hiện muộn/lỗi/phục hồi, restart, mobile và bàn phím. Kiểm tra nâng cấp/khôi phục nếu có migration; báo rõ mọi kiểm tra không chạy được.

## Hoàn tất khi

Người dùng thấy đúng lịch trùng được phép xem, hiểu phạm vi kiểm tra và chủ động quyết định từng ngoại lệ; dữ liệu nguyên tử, không lộ lịch riêng tư và cảnh báo muộn xử lý được mà không làm mất lịch khác. Client cũ tiếp tục an toàn.
