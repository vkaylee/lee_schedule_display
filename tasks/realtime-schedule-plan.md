# Cập nhật lịch gần realtime

Status: Approved

## Mục tiêu

Màn hình phòng và trang quản lý lịch nhận thay đổi gần như tức thời qua SSE; giữ polling hiện tại làm dự phòng. Không sửa logic trạng thái “Không xác định” ở ranh giới booking trong phạm vi này.

## Ràng buộc

- SSE chỉ báo dữ liệu thay đổi, không chứa thông tin lịch riêng tư; dữ liệu vẫn lấy qua API và quyền hiện có.
- Chỉ phát thông báo sau commit thành công; không phát cho giao dịch rollback hoặc preview. Không ghi đè dữ liệu form đang chỉnh sửa.
- Giữ polling màn hình phòng 30 giây và trang quản lý 60 giây; tải lại ngay khi kết nối hoặc kết nối lại. Giới hạn tải trùng và xử lý phản hồi cũ về sau.
- Không giả định broadcast trong bộ nhớ hoạt động giữa nhiều process. Với triển khai nhiều instance, polling vẫn là dự phòng; xác định topology trước khi cam kết realtime liên instance.

## Quyết định kỹ thuật

- Chủ sở hữu: chủ hệ thống; trạng thái: đã duyệt triển khai. SSE cùng origin chỉ phát tín hiệu vô danh; API hiện tại vẫn thực thi quyền và trả dữ liệu.
- So với polling nhanh, SSE giảm độ trễ khi lịch thay đổi; WebSocket hai chiều không cần thiết. Kết nối SSE có heartbeat, giới hạn tài nguyên và kiểm tra lại quyền; polling vẫn dự phòng khi mạng hoặc proxy ngắt kết nối.
- Event trong bộ nhớ chỉ đến client cùng process; nhiều instance chỉ bảo đảm polling cho đến khi có cơ chế thông báo chia sẻ. Chủ hệ thống xác minh proxy không đệm stream, timeout và topology trước vận hành.
- Không cần migration dữ liệu. Rollback bằng cách triển khai lại phiên bản trước; client cũ và API snapshot vẫn tương thích. Xác minh ngắt mạng, khôi phục kết nối, thu hồi quyền và bảo toàn form trước khi phát hành.

## Công việc

- [ ] Khảo sát route, xác thực thiết bị/session, thời hạn và thu hồi quyền; xác định mọi đường ghi ảnh hưởng dữ liệu hai trang, gồm booking, series, occurrence và thay đổi phòng liên quan. Kiểm tra proxy/timeout và topology triển khai trước khi chọn endpoint.
- [ ] Thêm endpoint SSE phù hợp cho từng loại client và bộ thông báo tối giản; kiểm tra quyền lúc kết nối và trong thời gian kết nối, dọn kết nối khi đóng/hết quyền, hỗ trợ heartbeat và tránh proxy buffering. Không thêm dependency nếu stdlib đủ.
- [ ] Phát tín hiệu sau commit ở các đường ghi đã xác định; gom tín hiệu nếu cần, không chặn giao dịch bởi client chậm. Kiểm tra lỗi/rollback không phát tín hiệu.
- [ ] Kết nối SSE cho `web/src/PublicDisplay.svelte`; khi nhận tín hiệu hoặc kết nối lại, gọi lại `sync()`, giữ polling 30 giây và đồng hồ mỗi giây. Đảm bảo tín hiệu đến trong lúc đang tải không bị mất.
- [ ] Kết nối SSE cho `web/src/Bookings.svelte`; tải lại qua luồng hiện có, giữ polling 60 giây, xử lý refresh session và ngắt kết nối khi rời trang; giữ nguyên nội dung form đang sửa.
- [ ] Kiểm thử cuối: backend kiểm tra auth, thu hồi quyền, commit/rollback và client chậm; frontend kiểm tra nhận sự kiện, kết nối lại, polling dự phòng, request đồng thời và bảo toàn form. Kiểm tra thực tế hai trang bằng hai phiên: tạo/sửa/hủy booking và series, ngắt/kết nối lại mạng, xác nhận cập nhật và không lộ lịch riêng tư. Chạy các test/gate theo `leedevkit` và báo rõ giới hạn.

## Tiêu chí hoàn thành

Hai trang cập nhật sau thay đổi đã commit mà không chờ chu kỳ polling khi SSE hoạt động; tự phục hồi sau mất kết nối; không làm yếu quyền truy cập. Logic “Không xác định” quanh 8:00 giữ nguyên.
