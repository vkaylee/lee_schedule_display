# Mô hình đe dọa: Đăng nhập quản trị

Trạng thái: cần rà soát độc lập trước khi đưa vào sử dụng. Người chịu trách nhiệm vận hành: chủ hệ thống, cần chỉ định trước khi triển khai.

## Tài sản và ranh giới

Mật khẩu và phiên quản trị bảo vệ quyền quản lý lịch, tài khoản và thiết bị. Trình duyệt, mạng nội bộ, máy chủ HTTP và SQLite là các ranh giới tin cậy riêng. Người truy cập mạng và trang web bên ngoài đều có thể gửi yêu cầu không đáng tin. Người có quyền quản trị máy chủ hoặc đọc DB/backup nằm ngoài phạm vi xác thực ứng dụng.

## Đe dọa và kiểm soát cần xác minh

- Giả mạo/mò mật khẩu: mật khẩu băm bằng thuật toán chuẩn, lỗi đăng nhập chung; login chỉ đếm credential thất bại theo IP + username đã trim và chuẩn Unicode NFC, tối đa 3 lần/phút và 10 lần/15 phút. Đăng nhập thành công xóa bucket đúng identity; không có cap tổng theo IP nên spray nhiều username còn là rủi ro. Bucket in-memory tối đa 10.000, janitor dọn identity không hoạt động ít nhất 15 phút mỗi phút; khi đầy, identity mới bị từ chối đến khi bucket hết hạn. Bộ đếm mất khi restart và không chia sẻ giữa instance. `/setup` giữ hạn mức riêng 5 lần/15 phút theo IP. Bootstrap chỉ qua thao tác vận hành cục bộ hoặc qua `/setup` kèm one-time setup token 32 byte ngẫu nhiên in ra stdout lúc khởi động (chỉ sinh khi bảng `users` trống, lưu trong RAM, so sánh constant-time, giới hạn thử theo IP, hủy ngay khi tạo xong tài khoản đầu tiên hoặc khởi động lại). Bảo vệ quyền đọc log container như quyền quản trị máy chủ.
- Sửa hoặc phát lại yêu cầu: TLS tại reverse proxy cho truy cập ngoài localhost, backend HTTP chỉ kết nối tới proxy tin cậy, access token và refresh token ngẫu nhiên (lưu bản băm phía server), cookie HttpOnly/Secure/SameSite=Strict, xoay vòng refresh token một lần mỗi lượt làm mới, bảo vệ Origin/CSRF riêng cho refresh (`X-CSRF-Token` + double-submit cookie); không tin header proxy từ nguồn bất kỳ. HTTP chỉ dùng trực tiếp trên localhost.
- Thời hạn token và gia hạn phiên: quản trị viên cấu hình thời hạn access token (1–10080 phút (7 ngày), mặc định 15 phút) và refresh token (1–720 giờ, mặc định 12 giờ; luôn dài hơn access token). Cấu hình mới chỉ áp dụng cho token cấp sau khi lưu; phiên cũ trước nâng cấp giữ hạn cũ không tự chuyển sang cơ chế refresh. Mỗi lần refresh thành công gia hạn thời hạn refresh theo hoạt động (sliding expiration), nên phiên dùng liên tục có thể kéo dài vô hạn trừ khi bị thu hồi khi đăng xuất, vô hiệu hóa tài khoản, đổi mật khẩu hoặc hết thời gian không hoạt động. Cần đánh giá rủi ro phiên kéo dài vô hạn theo chính sách bảo mật trước khi vận hành trên hạ tầng thật.
- Chối bỏ: không ghi thông tin xác thực hoặc token vào log; audit thay đổi tài khoản thuộc tác vụ tiếp theo.
- Lộ thông tin: không đặt mật khẩu/token trong URL, argv, log hoặc lỗi; bảo vệ quyền đọc SQLite và bản sao lưu.
- Cạn tài nguyên: giới hạn kích thước request, tốc độ đăng nhập và thời gian xử lý; theo dõi lỗi và hạn mức. Hệ thống đơn nút không bảo đảm chống tấn công phân tán.
- Leo thang quyền: từ chối mặc định ở server; kiểm tra mọi endpoint quản trị và thu hồi phiên khi đăng xuất.

## Rà soát độc lập

Rà soát độc lập xác minh timeout đọc body và cookie `__Host-`. Có thể cấu hình một IP proxy tin cậy để xác định IP client; proxy phải ghi đè `X-Real-IP`, và backend phải được cách ly khỏi mọi nguồn khác có cùng IP. Rà soát phát hiện giới hạn IPv6 theo từng địa chỉ có thể bị vượt; rate limit login hiện hành được giới hạn theo identity, dung lượng 10.000 bucket và fail-closed khi đầy; bộ đếm reset sau khởi động lại và không chia sẻ giữa instance. Chủ hệ thống cần xử lý các rủi ro này và kiểm thử proxy thực tế trước vận hành; chưa kiểm thử tấn công động.

## Đề xuất xử lý trước vận hành

- Ứng dụng giới hạn IPv6 theo prefix `/64`, IPv4 theo địa chỉ sau chuẩn hóa. `/64` có thể chặn nhầm người cùng mạng và không ngăn đổi prefix; cần kiểm thử NAT, xem xét hạn mức theo tài khoản và hạn mức tổng theo mạng thực tế, không khóa tài khoản vô thời hạn.
- Khi bảng identity login 10.000 bucket đầy, ứng dụng fail-closed cho identity mới đến khi janitor dọn bucket hết hạn (tối đa khoảng 16 phút từ lần sai cuối với chu kỳ janitor 1 phút); không evict bucket còn hiệu lực. Không có IP-wide cap nên spray nhiều username vẫn có thể làm đầy bảng. Cần capacity phù hợp và kiểm thử trước triển khai.
- Bộ đếm hiện mất khi khởi động lại và không chia sẻ giữa tiến trình. Chọn cách lưu bền vững/chia sẻ hoặc biện pháp bù tại proxy, kiểm thử khởi động lại và giới hạn số tiến trình trước vận hành. Không coi các đề xuất này là biện pháp đã triển khai.

## Kiểm thử ngày 2026-11-27

- `leedevkit test all --json`: unit, integration, lint đều đạt; không có gate E2E được cấu hình.
- Chrome headless qua Caddy 2.8.4 HTTPS và backend riêng với DB tạm: mật khẩu sai, đăng nhập đúng, tải lại, đăng xuất và tải lại đều đạt. Trình duyệt bỏ qua kiểm tra chứng chỉ CA thử; chưa xác minh chuỗi tin cậy trên thiết bị thực tế.
- Với cùng Caddy, `curl --cacert` xác minh chứng chỉ CA thử. Gửi các header `X-Real-IP` giả khác nhau từ cùng client vẫn dùng chung hạn mức và nhận 429 sau khi hết lượt; kiểm thử dùng DB và mạng tạm, không phải cấu hình triển khai thực tế. Chưa xác minh cách ly backend, nguồn IP, IPv6 hay giới hạn ở proxy trên hạ tầng thực.

## Ranh giới thiết bị kiosk (đang triển khai)

Mã thiết bị là bearer token riêng theo phòng, chỉ cấp một lần và lưu bản băm tại máy chủ; phải bảo vệ mã như mật khẩu, không ghi vào URL hoặc log. Kiosk chỉ đọc dữ liệu phòng được gán, kiểm tra thu hồi và trạng thái phòng trên server; tiêu đề và người tổ chức họp riêng tư không xuất hiện trong payload. Trình duyệt giữ mã trong sessionStorage, nên mọi script cùng origin có thể đọc: cần bảo vệ origin, kiểm soát XSS và hạn chế truy cập máy kiosk. Khi mất mạng, thu hồi không thể có hiệu lực ngay tại màn hình; dữ liệu cũ phải chuyển Không xác định sau tối đa 15 phút. Trình duyệt hiện xóa lịch khi phát hiện mất mạng, nhưng không thể đảm bảo chuyển trạng thái khi luồng giao diện treo hoặc thiết bị ngủ mà không phát sự kiện. Watchdog hiển thị độc lập hoặc giải pháp thiết bị tương đương chưa có; đây là rủi ro chặn vận hành. Cần rà soát bảo mật độc lập, thử thiết bị thật và gián đoạn trước vận hành.

## RBAC toàn ứng dụng (đề xuất, chưa triển khai)

- Tài sản gồm chi tiết lịch riêng tư, URL màn hình công khai, cấu hình phòng/thiết bị, quyền tài khoản và audit. Trình duyệt và người dùng có phiên là nguồn không tin cậy; server và SQLite là ranh giới thực thi. Người quản trị máy chủ hoặc người đọc DB/backup nằm ngoài ranh giới RBAC.
- Kẻ tấn công có thể giả request, lợi dụng endpoint thiếu kiểm tra, sửa role để tự nâng quyền, truy xuất dữ liệu qua preview/cảnh báo hoặc dùng phiên sau khi bị thu hồi quyền. Đề xuất kiểm tra quyền ở server theo từng hành động, từ chối mặc định, đọc quyền hiện tại trên mỗi request, bảo vệ CSRF và kiểm tra lại trong transaction khi thay đổi đặc quyền.
- Viewer dự kiến không xem tiêu đề/người tổ chức lịch riêng tư và `public_id`; phải kiểm tra redaction ở mọi response và dữ liệu cache. Màn hình công khai vẫn truy cập được bằng URL: không coi ID là bí mật bảo đảm cách ly. Phòng có thể cho phép công khai tiêu đề/người tổ chức lịch không riêng tư.
- Thay đổi role, gán quyền và thao tác quản trị cần audit tối thiểu, không chứa mật khẩu, token hoặc payload nhạy cảm. Bảo vệ audit khỏi sửa trái phép theo khả năng hệ thống; chính sách lưu giữ và chủ sở hữu cần xác định trước vận hành.
- Request bị từ chối vẫn tiêu thụ tài nguyên; giữ giới hạn hiện có và kiểm thử giới hạn preview. Sao lưu trước migration, kiểm tra toàn vẹn và diễn tập khôi phục; cân nhắc mất dữ liệu sau thời điểm backup khi rollback.
- Rủi ro còn lại: rò URL màn hình, XSS cùng origin, cấu hình phòng công khai nhầm, quyền quá rộng và quyền truy cập DB/backup. Chủ hệ thống cần chỉ định người chịu trách nhiệm, rà soát khi đổi luồng dữ liệu/quyền và tổ chức review bảo mật độc lập trước phát hành. Các kiểm soát RBAC nêu trên chưa được triển khai hoặc xác minh.

## SSE thông báo thay đổi lịch (đang triển khai)

- Tài sản: quyền truy cập phiên, trạng thái thiết bị và thời điểm thay đổi lịch. Stream quản lý dùng cookie phiên và quyền đọc lịch; stream màn hình dựa trên ID thiết bị công khai hiện có. Mỗi thông báo chỉ là tín hiệu vô danh, không chứa nội dung lịch hoặc ID phòng; thời điểm phát vẫn có thể tiết lộ có hoạt động.
- Kẻ tấn công có thể mở nhiều kết nối, đọc stream sau khi bị thu hồi quyền, hoặc lợi dụng proxy đệm/giữ kết nối. Giới hạn số stream và thời gian ghi, kiểm tra quyền và trạng thái thiết bị trong suốt kết nối, dùng heartbeat và kiểm thử proxy; snapshot vẫn được API hiện tại kiểm soát quyền. Tín hiệu mất khi kết nối gián đoạn được bù bằng tải lại và polling.
- Rủi ro còn lại: ID màn hình công khai không phải bí mật an toàn; stream một process không đồng bộ tức thời giữa các instance; giới hạn nội bộ không thay thế giới hạn tổng ở proxy. Chủ hệ thống cần kiểm thử cấu hình mạng/proxy thực tế và rà soát trước phát hành.

## Rủi ro còn lại và vận hành

Mạng nội bộ không thay thế TLS. Trước vận hành, chủ hệ thống phải chỉ định cách cấp chứng chỉ tin cậy, bảo vệ máy chủ và backup, quy trình khôi phục quyền quản trị, xử lý các rủi ro hạn mức nêu trên và kiểm thử proxy trên hạ tầng thực. Rà soát lại mô hình khi thêm API quản trị, thiết bị kiosk, proxy hoặc tích hợp ngoài.
