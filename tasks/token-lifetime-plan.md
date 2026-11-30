# Cấu hình thời hạn token

Status: Approved

## Mục tiêu

Quản trị viên cấu hình riêng thời hạn access token và refresh token; phiên tự gia hạn khi hoạt động. Hệ thống hiện dùng session cookie 12 giờ, chưa có refresh token riêng.

## Quyết định và giới hạn

- Giá trị đã duyệt: access token 15 phút, refresh token 12 giờ; giới hạn nhập lần lượt 1–10080 phút (7 ngày; cập nhật từ giới hạn ban đầu 60 phút) và 1 giờ–30 ngày. Refresh token phải có thời hạn dài hơn access token.
- Mỗi lần refresh thành công cấp access token và refresh token mới theo cấu hình hiện hành. Token đã cấp giữ thời hạn cũ; thay đổi cấu hình không thu hồi phiên.
- Refresh token xoay vòng một lần, hết hạn theo thời gian không hoạt động; không đặt giới hạn phiên tuyệt đối. Phiên hoạt động liên tục có thể tồn tại vô hạn.
- Token là giá trị ngẫu nhiên, lưu bản băm phía server; cookie HttpOnly, Secure, SameSite, bảo vệ Origin/CSRF. Không ghi token vào log. Chỉ quản trị viên đọc/sửa cấu hình.
- Phiên cũ sau nâng cấp giữ hiệu lực đến hạn 12 giờ ban đầu, không tự chuyển thành phiên refresh; người dùng đăng nhập lại khi hết hạn. Không ảnh hưởng token thiết bị.

## Công việc

- [x] Xác nhận giá trị mặc định, giới hạn nhập và hành vi phiên cũ; rà soát `tasks/auth-threat-model.md` cùng chính sách xác thực, migration và API trước khi đổi mã.
- [x] Thêm cấu hình bền vững và migration SQLite theo cơ chế hiện có; kiểm tra nâng cấp DB cũ, giá trị mặc định, lỗi cấu hình và khôi phục theo quy trình dự án.
- [x] Thêm API quản trị đọc/cập nhật cấu hình, kiểm tra quyền, CSRF, kiểu dữ liệu và khoảng giá trị; kiểm thử từ chối người không có quyền và đầu vào không hợp lệ.
- [x] Sửa `auth.go`: cấp access/refresh token khi đăng nhập; lưu hạn độc lập; tạo endpoint refresh xoay vòng nguyên tử, chống dùng lại; đăng xuất và thu hồi tài khoản thu hồi cả phiên. Giữ phiên cũ theo quyết định trên.
- [x] Xử lý refresh đồng thời giữa request và tab: một token chỉ được dùng thành công một lần; phối hợp phía trình duyệt hoặc cơ chế an toàn tương đương, không để tranh chấp thông thường gây đăng xuất sai hoặc làm mất hiệu lực bảo vệ phát lại.
- [x] Cập nhật giao diện quản trị và luồng gọi API trong `web/src/`: hiển thị đơn vị, giới hạn và lỗi; tự refresh khi cần, thử lại request an toàn có giới hạn, không lặp vô hạn; khi refresh thất bại yêu cầu đăng nhập lại.
- [x] Cập nhật tài liệu vận hành và mô hình đe dọa: hiệu lực cấu hình, nâng cấp/rollback, thu hồi, rủi ro phiên vô hạn và yêu cầu HTTPS.
- [ ] Kiểm chứng cuối: đã chạy `leedevkit test all --json` (unit/integration/lint đạt) và `web/src/api.test.js`; chưa chạy kiểm thử trình duyệt Playwright (do stack `schedule-ui-audit` đang chạy từ trước với mật khẩu không rõ) và chưa rà soát bảo mật độc lập sau hợp nhất.

## Hoàn tất khi

Quản trị viên lưu được hai thời hạn hợp lệ; phiên hoạt động tự gia hạn an toàn, phiên hết hạn yêu cầu đăng nhập lại; token cũ và phiên trước nâng cấp tuân theo chính sách trên. Không triển khai trước khi kế hoạch được duyệt.
