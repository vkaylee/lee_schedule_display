# Môi trường Playwright riêng

Stack này chỉ dùng dữ liệu thử, không mount volume `dev_data`. SQLite nằm trên tmpfs và mất khi container dừng. Không đưa dữ liệu thật vào stack này; mạng Docker được chia sẻ với môi trường dev, chỉ kết nối các container tin cậy.

1. Khởi chạy môi trường dev bằng `leedevkit dev up` để tạo mạng Docker.
2. Tệp riêng `~/.config/leedevkit/lee-schedule-display/playwright.env` chứa biến `PLAYWRIGHT_DEV_PASSWORD`, chỉ dành cho dữ liệu thử, quyền `600`. `secrets_file` trong `leedevkit.toml` trỏ tới tệp này. Không đọc hoặc in giá trị mật khẩu vào ngữ cảnh agent, log hay repository. Khi thiết lập máy mới, người dùng tạo tệp này với mật khẩu ngẫu nhiên tối thiểu 12 byte; không dùng mật khẩu thật.
3. Với stack chưa tồn tại, chạy `env -u PLAYWRIGHT_DEV_PASSWORD docker compose --env-file "$HOME/.config/leedevkit/lee-schedule-display/playwright.env" -p schedule-ui-audit -f .compose/docker-compose.playwright.yml up -d --build`. Container tạo DB mới và bootstrap tài khoản `admin` mỗi lần khởi động. Tệp mới không đổi mật khẩu container đang chạy: phải hỏi người dùng trước khi tạo lại container, vì DB thử trên tmpfs sẽ bị xóa. Nếu đăng nhập thất bại, dừng và báo lỗi; không tự tạo tài khoản hay đặt lại mật khẩu.
4. Khởi động lại phiên MCP để nhận cấu hình secrets. MCP truy cập `http://ui-audit:8080` qua mạng Docker; điền tên tài khoản `admin` và chuỗi tên secret `PLAYWRIGHT_DEV_PASSWORD` vào form bằng `browser_fill_form` hoặc `browser_type`. Playwright tự thay secret nội bộ; không lấy giá trị từ tệp. Xác nhận tài khoản và vai trò sau đăng nhập. Không mở cổng app thử trên host. Có thể tạo phòng, lịch và thiết bị mẫu qua giao diện.

Bản build thử dùng Go overlay để chấp nhận HTTP origin `ui-audit` và dùng cookie `dev-session` không có cờ `Secure`. Đây là ngoại lệ **chỉ dành cho dữ liệu giả trên mạng Docker tin cậy**; traffic và cookie không được mã hóa. Bản build thông thường vẫn giữ nguyên HTTPS và cookie `__Host-session` bảo mật. Overlay dừng build nếu mã nguồn không còn khớp.
5. Dừng bằng `docker compose -p schedule-ui-audit -f .compose/docker-compose.playwright.yml down`. Dữ liệu thử sẽ mất. Lệnh không xóa dữ liệu dev chính.

Đổi endpoint MCP trong `leedevkit.toml` về `http://go:8080` nếu cần dùng DB dev chính. Không áp dụng mật khẩu thử hay lệnh bootstrap này cho môi trường thật.

## Fake API hiện diện

Stack Playwright có service `presence-fake`, không mở cổng host. URL cấu hình widget **chỉ trong bản build Playwright mới**:

```text
https://presence-fake:8080/attendance?id={id}&date={date}
```

- ID `001`: trả hai giờ hợp lệ, widget hiện **Có mặt**.
- ID `002` (và ID khác): trả `{"times":[]}`, widget hiện **Chưa có mặt**.
- ID `003`: trả HTTP 503, widget báo không khả dụng hoặc giữ dữ liệu cũ.
- ID `004`: trả `{"times":null}`, kiểm tra phản hồi sai chuẩn không bị tính là vắng.
- Ngày phải là `YYYY-MM-DD`; giờ giả dùng `+07:00`, thuộc ngày được hỏi.

Go overlay chỉ ánh xạ đúng host `presence-fake:8080` sang HTTP nội bộ trong bản build thử. Không tắt TLS hay chặn SSRF của production; không cho redirect hoặc chuyển tới host khác. Không cấu hình URL này trên bản chạy thật. Mạng browser chỉ chứa container tin cậy.

Chạy riêng fake API mà không tạo lại app/DB thử:

```sh
env -u PLAYWRIGHT_DEV_PASSWORD docker compose --env-file "$HOME/.config/leedevkit/lee-schedule-display/playwright.env" -p schedule-ui-audit -f .compose/docker-compose.playwright.yml up -d --no-deps presence-fake
leedevkit exec go -- python3 -I .compose/fake-presence.py --self-test
```

Nếu `ui-audit` đang chạy bản cũ, cần tạo lại app để nạp overlay mới. Thao tác làm mất DB thử trên tmpfs; phải được người dùng cho phép trước. Không tự dùng `up` toàn stack để nâng cấp bản đang chạy.
