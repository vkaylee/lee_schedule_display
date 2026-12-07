# Schedule Display

Go API phục vụ SPA Svelte được embed trong binary. SQLite dùng driver Go `modernc.org/sqlite`.

## Yêu cầu

- Docker Compose và LeeDevKit cho môi trường container.
- Khi chạy trực tiếp: Go 1.26, Bun, Air (`go install github.com/air-verse/air@v1.67.4`).

## Đăng nhập quản trị

Ứng dụng mặc định phục vụ HTTP tại `127.0.0.1:8080`, với `APP_ORIGIN=http://localhost:8080`. Khi truy cập từ máy khác, cấu hình reverse proxy phục vụ HTTPS và đặt `APP_ORIGIN` thành origin HTTPS chính xác của trình duyệt. Chỉ cho proxy tin cậy truy cập backend HTTP; không công khai cổng backend. Riêng mạng dev tin cậy, có thể đặt `ENV_DEV=true` và `APP_ORIGIN` thành địa chỉ IP private HTTP, ví dụ `http://192.168.2.162:8080`; phiên dùng cookie `dev-session` không có cờ `Secure`. HTTP không mã hóa mật khẩu hay cookie, nên chỉ dùng trên LAN tin cậy với dữ liệu thử, không dùng trong production hoặc Wi-Fi/mạng không tin cậy. Tắt bằng cách bỏ `ENV_DEV` hoặc đặt `false`.

Để tính giới hạn đăng nhập theo IP client qua proxy, đặt `TRUSTED_PROXY_IP` thành đúng một địa chỉ IP nguồn mà backend nhìn thấy từ proxy. Proxy phải **xóa và ghi đè** `X-Real-IP` bằng IP client thực; không chuyển tiếp giá trị do client gửi. Không cho tiến trình hay container không tin cậy kết nối backend từ IP proxy: chúng có thể giả header. Đặc biệt, `127.0.0.1` không phân biệt proxy với tiến trình cục bộ khác. Khi dùng Docker, kiểm tra IP nguồn thực tế và chỉ cho proxy truy cập mạng backend. Backend bỏ qua `X-Forwarded-For`, và từ chối đăng nhập nếu proxy tin cậy không gửi đúng một IP hợp lệ. Nếu không cấu hình `TRUSTED_PROXY_IP`, giới hạn tính theo IP kết nối; khi đó các client qua cùng proxy có thể cùng bị chặn.

Login chỉ đếm lần xác thực thất bại theo IP + username đã trim/NFC: tối đa 3 lần/phút và 10 lần/15 phút; đăng nhập thành công reset đúng cặp. Không có hạn mức tổng IP, nên spray nhiều username vẫn có thể làm đầy tối đa 10.000 bucket. Bucket không hoạt động ít nhất 15 phút được janitor dọn mỗi phút; khi bảng đầy, username mới bị từ chối đến khi bucket hết hạn. `/setup` có limiter IP riêng 5 lần/15 phút. Bộ đếm lưu trong RAM, mất khi khởi động lại, không chia sẻ giữa các tiến trình và không ngăn tấn công phân tán hoặc đổi prefix IPv6 `/64`. Trước vận hành, cần đánh giá capacity, đặt hạn mức tổng tại proxy/mạng, cảnh báo và kiểm thử cấu hình proxy thực tế.

Sau khi build, tạo tài khoản đầu tiên bằng `DATABASE_PATH=/path/to/schedule.db ./schedule-display bootstrap admin`. Lệnh đọc mật khẩu từ stdin; yêu cầu 12–1024 byte và không chấp nhận bootstrap lại. Khi nhập từ terminal, tắt echo trước khi nhập, kết thúc stdin bằng Ctrl-D rồi bật lại echo; bảo vệ quyền truy cập DB và khóa TLS. Không truyền mật khẩu qua tham số dòng lệnh.

Quản trị viên có thể tạo, vô hiệu hóa tài khoản và đặt lại mật khẩu qua giao diện; tài khoản local mới có quyền chỉ đọc, không phải quản trị viên. Thao tác vô hiệu hóa hoặc đổi mật khẩu thu hồi mọi phiên (gồm cả refresh token) của tài khoản liên quan. Không thể vô hiệu hóa tài khoản hoạt động cuối cùng, vô hiệu hóa hoặc thu hồi quyền của quản trị viên hoạt động cuối cùng. Thao tác được ghi trong bảng `account_audit` không chứa mật khẩu hoặc token. Chưa có chức năng kích hoạt lại tài khoản hoặc khôi phục quyền quản trị tự động.

Quản trị viên có thể cấu hình thời hạn **Access token** (1–10080 phút (7 ngày), mặc định 15 phút) và **Refresh token** (1–720 giờ, mặc định 12 giờ; phải dài hơn access token) trong mục **Thời hạn token** của giao diện quản trị. Thay đổi chỉ áp dụng cho token được cấp mới từ lần đăng nhập hoặc làm mới tiếp theo; token và phiên đã cấp trước đó (kể cả phiên trước nâng cấp schema Goose v2) giữ nguyên thời hạn cũ và không tự chuyển đổi cơ chế. Khi access token hết hạn và người dùng còn refresh token hợp lệ, trình duyệt tự làm mới phiên bằng `POST /api/session/refresh` với xoay vòng token một lần và gia hạn theo hoạt động (sliding expiration). Lưu ý vận hành: phiên hoạt động liên tục có thể tồn tại vô hạn đến khi hết thời gian không hoạt động của refresh token hoặc bị đăng xuất/thu hồi tài khoản; ngoài môi trường dev cục bộ, bắt buộc phục vụ qua HTTPS tại reverse proxy để bảo vệ cookie xác thực.

Quản trị viên có thể chọn tiếng Việt, tiếng Anh hoặc tiếng Trung giản thể cho tài khoản và màn hình; nội dung lịch do người dùng nhập không được dịch. Đặt `APP_TIMEZONE` thành múi giờ IANA chung (mặc định `UTC`) trước khi chạy; giao diện nhập và hiển thị theo múi giờ này, từ chối giờ không tồn tại hoặc mơ hồ do DST. Không đổi múi giờ tùy tiện khi đã có lịch lặp. Đọc `tasks/auth-threat-model.md` trước khi triển khai.

Màn hình công khai chưa có watchdog độc lập: nếu luồng trình duyệt bị treo hoặc hẹn giờ trễ quá 30 giây, màn hình có thể tiếp tục báo Trống sau khi cuộc họp bắt đầu. Nếu thiết bị ngủ và đồng hồ bị chỉnh đồng thời mà không có sự kiện vòng đời, hai đồng hồ có thể không phát hiện sai lệch. Không dùng màn hình làm nguồn quyết định phòng trống đáng tin cậy cho đến khi có watchdog độc lập hoặc giải pháp thiết bị tương đương và kiểm thử thực tế.

## Màn hình thiết bị công khai

Trong danh sách thiết bị, chọn **Thiết kế màn hình**, nhập chiều rộng và chiều cao thực tế (1–8192 pixel), áp dụng rồi chỉnh các khối và lưu. Kéo cạnh hoặc góc để đổi kích thước; dùng các ô tọa độ để chỉnh bằng bàn phím. Có thể thêm lớp chữ và hình chữ nhật, chồng lớp và thay đổi thứ tự trước/sau; văn bản giới hạn 512 byte UTF-8. Điều chỉnh số hàng khi cần thêm không gian; bố cục không đổi khi đổi độ phân giải. Thiết bị cũ chưa khai báo độ phân giải tiếp tục dùng cách hiển thị cũ. Kiểm tra nội dung trên thiết bị thực vì khối nhỏ có thể bị tràn. Mỗi thiết bị hoạt động có URL `/display/{id}` không cần đăng nhập; ID dễ đoán và bất kỳ ai có thể truy cập URL đều xem được tên phòng, tên tổ chức, logo, trạng thái và giờ lịch. Nếu phòng bật tùy chọn tương ứng, API có thể trả tiêu đề và người tổ chức của cuộc họp không riêng tư; cuộc họp riêng tư không trả hai trường này. Thu hồi thiết bị ngắt truy cập màn hình; ngừng phòng chỉ ẩn dữ liệu phòng đó. Logo chỉ nhận đường dẫn nội bộ, ví dụ `/logo.png`; hiện chưa có chức năng tải logo.

Màn hình và trang lịch nhận tín hiệu thay đổi qua SSE, sau đó tải lại dữ liệu từ API theo quyền hiện có. Khi kết nối gián đoạn, màn hình vẫn tải định kỳ mỗi 30 giây và trang lịch mỗi 60 giây. SSE chỉ thông báo trong cùng tiến trình; nếu chạy nhiều instance, thay đổi từ instance khác có thể chờ polling. Reverse proxy cần hỗ trợ stream không đệm và timeout dài hơn heartbeat; kiểm thử trên cấu hình thực tế trước vận hành.

### Đăng nhập Active Directory (LDAP)

LDAP tùy chọn. Admin nội bộ cấu hình trong mục LDAP của giao diện: URL `ldaps://ad.example.internal:636`, Bind DN, Base DN và mật khẩu tài khoản dịch vụ. Hỗ trợ `ldap://` và `ldaps://`; LDAPS xác minh chứng chỉ hệ thống và hostname. LDAP không mã hóa làm lộ mật khẩu trên mạng. Nút kiểm tra kết nối thực hiện bind và kiểm tra Base DN, không lưu cấu hình. Mật khẩu tài khoản dịch vụ lưu dạng rõ trong DB theo yêu cầu vận hành; bảo vệ file DB, sao lưu và quyền truy cập như secret. API không trả mật khẩu; để trống trường mật khẩu để giữ giá trị đã lưu. Tài khoản dịch vụ chỉ cần quyền tìm kiếm người dùng. Định danh lưu là `objectGUID`, không lưu mật khẩu AD. Người dùng AD được tạo lần đăng nhập đầu tiên ở quyền chỉ đọc; local admin có thể cấp/thu hồi quyền quản trị trong mục Tài khoản. Mỗi yêu cầu xác thực phiên kiểm tra AD; khi lỗi kết nối, dùng thành công gần nhất đến hết phiên (12 giờ), còn khi AD xác nhận không hợp lệ thì phiên bị thu hồi. Cấu hình không an toàn hoặc thiếu trường bắt buộc bị từ chối khi lưu. Sau nâng cấp schema lên phiên bản 23, cấu hình môi trường LDAP cũ không còn được nạp; nhập lại qua giao diện admin.

## Sao lưu thử nghiệm

Sau khi build, chạy `./schedule-display backup /path/to/schedule.db /path/to/new-backup.db`. Nguồn được mở chỉ đọc; SQLite tạo snapshot nhất quán. Khi dùng rollback journal, snapshot có thể chặn commit và khiến ứng dụng trả lỗi `SQLITE_BUSY`; chưa kiểm thử và xử lý đầy đủ tương tranh này. Chỉ sao lưu khi đã dừng ghi cho đến khi cơ chế chờ và kiểm thử đồng thời được xác minh. Đích phải chưa tồn tại, không có hậu tố `-wal`, `-shm`, `-journal`, và nằm trên filesystem hỗ trợ hard link; bản sao có quyền `0600`. Không dùng bản sao lưu làm DB đang chạy. Bảo vệ thư mục sao lưu, quyền truy cập và vị trí lưu như dữ liệu gốc; chưa có mã hóa hay chính sách lưu giữ tự động. Nếu tiến trình bị dừng đột ngột, thư mục ẩn `.sqlite-backup-*` có thể còn lại và chứa dữ liệu nhạy cảm; kiểm tra trước khi xóa thủ công.

Để diễn tập, sao chép bản sao lưu đến một đường dẫn mới trong môi trường riêng, mở bằng SQLite và chạy `PRAGMA integrity_check`, sau đó kiểm tra dữ liệu và luồng nghiệp vụ. Không khôi phục đè DB thật nếu chưa được duyệt riêng. Cần chốt lịch sao lưu, lưu giữ, mã hóa và mục tiêu khôi phục trước vận hành.

### Nâng cấp và khôi phục schema (Goose)

- **DB hỗ trợ:** ứng dụng dùng Goose (`goose_db_version`); DB rỗng được tạo mới, DB Goose được nâng cấp khi khởi động. DB cũ dùng `user_version` 19–23 không còn được nâng cấp trực tiếp và bị từ chối mà không thay đổi. Để giữ dữ liệu, sao lưu và dùng bản phát hành trước có hỗ trợ chuyển đổi Goose trên bản sao trước khi dùng bản này; không sửa tay version. DB lạ, trạng thái version mâu thuẫn và version Goose tương lai cũng bị từ chối.
- **Trước nâng cấp:** dừng ứng dụng (mô hình một instance), tạo bản sao lưu nhất quán bằng `./schedule-display backup`, sau đó diễn tập khôi phục sang đường dẫn riêng và kiểm tra `PRAGMA integrity_check`.
- **Điều kiện dừng và kiểm tra sau nâng cấp:** nếu log migration báo lỗi, phiên bản tương lai hoặc lỗi kiểm tra khóa ngoại/schema, giữ ứng dụng ở trạng thái dừng và không sửa tay `goose_db_version` hay `user_version`. Sau nâng cấp thành công, xác nhận log version mới, kiểm tra `GET /api/health` và luồng đăng nhập/lịch trước khi mở lưu lượng.
- **Đường khôi phục:** không dùng down migration để quay lại bản cũ khi có dữ liệu quan trọng. Để quay về sau khi migration đã commit, dừng ứng dụng, khôi phục bản sao lưu trước nâng cấp bằng quy trình đã kiểm thử và chạy lại binary cũ; dữ liệu ghi sau thời điểm sao lưu sẽ mất nếu không đối chiếu lại.

## Docker production

Build image tại máy này (đặt `APP_IMAGE` để chọn tag khác):

```sh
./build-prod.sh
```

Dùng file Compose mẫu trên máy chạy ứng dụng. Nếu máy đó khác máy build, chuyển image bằng `docker save`/`docker load` hoặc registry; đồng thời chuyển file Compose. Không dùng `latest` để thay thế bản cũ nếu cần rollback.

```sh
export APP_ORIGIN=https://schedule.example.com
# Đặt APP_IMAGE nếu đã build hoặc chuyển image với tag khác.
docker compose -p schedule-prod -f docker-compose.prod.example.yml up -d
```

Compose mount `/etc/localtime` của host ở chế độ chỉ đọc để log ứng dụng dùng múi giờ host; cấu hình này yêu cầu host có file `/etc/localtime`. `APP_TIMEZONE` vẫn điều khiển thời gian nghiệp vụ độc lập. Timestamp do Docker hoặc hệ thống thu thập log thêm vào có thể dùng múi giờ khác. Compose giữ SQLite trong volume `schedule_data`, chỉ chạy một instance và mặc định chỉ mở cổng trên loopback. Với reverse proxy HTTPS trên cùng host, chuyển tiếp đến `127.0.0.1:8080`. Với proxy trên máy khác, đặt `APP_BIND_ADDRESS` thành IP mạng của host ứng dụng và cấu hình firewall chỉ cho IP proxy truy cập cổng đã publish; xác minh firewall áp dụng cho traffic Docker và kiểm tra truy cập từ một máy khác bị chặn. `APP_BIND_ADDRESS=0.0.0.0` mở cổng trên mọi IPv4 interface, không tự giới hạn nguồn truy cập.

Để ghi IP client và giới hạn đăng nhập theo IP qua proxy, đặt `TRUSTED_PROXY_IP` thành IP kết nối trực tiếp mà ứng dụng nhìn thấy, không nhất thiết là IP mạng của proxy. Nếu IP đó là Docker gateway dùng chung, chỉ tin gateway sau khi đã bảo đảm không có nguồn không tin cậy nào khác kết nối được backend qua gateway. Proxy phải ghi đè `X-Real-IP`; xem hướng dẫn trusted proxy ở trên. Bảo đảm proxy hỗ trợ SSE. Thay `APP_PORT` nếu cổng đã được dùng. `APP_ORIGIN` phải là origin HTTPS thực tế; đổi `APP_TIMEZONE` trước khi tạo lịch. Bảo vệ volume và bản sao lưu như secret. Không dùng `docker compose down -v` vì sẽ xóa dữ liệu.

### Docker rootless trên Linux

Nếu Docker rootless chạy bằng systemd user, bật linger cho tài khoản chạy Docker để daemon và container không dừng khi đóng phiên SSH cuối. Chạy bằng chính tài khoản đó; lệnh đầu cần quyền quản trị:

```sh
sudo loginctl enable-linger "$(id -un)"
loginctl show-user "$(id -un)" -p Linger
systemctl --user enable docker.service
systemctl --user is-active docker.service
```

Kiểm tra `Linger=yes` và service đang `active`. Sau đó đóng tất cả phiên SSH của tài khoản, đăng nhập lại và xác nhận `systemctl --user is-active docker.service` và `docker ps` cho thấy service và container vẫn chạy. Nếu service chưa chạy, khởi động bằng `systemctl --user start docker.service` trước khi chạy Compose. `enable` cấu hình tự khởi động; không tự khởi động service đang dừng.

### Thiết lập admin

Tạo admin lần đầu qua giao diện web khi chưa có tài khoản nào:

1. Khởi động container và xem mã thiết lập một lần trong log (`SETUP REQUIRED: open .../setup and use one-time setup token: ...`):

```sh
docker compose -p schedule-prod -f docker-compose.prod.example.yml logs app
```

2. Mở `/setup` trên trình duyệt, nhập mã thiết lập, tên đăng nhập và mật khẩu (12–1024 byte) để tạo tài khoản quản trị đầu tiên (`is_admin=1`). Sau khi tạo thành công, mã thiết lập bị hủy ngay lập tức và `/setup` tự khóa.

Hoặc tạo admin lần đầu bằng CLI khi container đang chạy:

```sh
stty -echo
docker compose -p schedule-prod -f docker-compose.prod.example.yml exec -T app bootstrap admin
# Nhập mật khẩu, nhấn Enter rồi Ctrl-D; sau đó chạy:
stty echo
```

Lệnh đọc mật khẩu từ stdin; không truyền mật khẩu qua tham số. Nếu gián đoạn, chạy `stty echo` để bật lại hiển thị. Trước nâng cấp, dừng ứng dụng, sao lưu và kiểm tra khôi phục như mục Goose ở trên; giữ image tag cũ để rollback cùng bản sao lưu phù hợp. Chưa cấu hình TLS, sao lưu tự động hoặc giám sát trong Compose mẫu.

## Phát triển

Chạy tại `http://localhost:8080` trên chính máy phát triển:

```sh
export APP_PORT=8080
leedevkit dev up
leedevkit dev ps
# Xem cổng được Docker cấp:
docker compose -p lee-schedule-display-dev port go 8080
```

Nếu thay `APP_PORT`, đặt `APP_ORIGIN` khớp origin trình duyệt, ví dụ `http://localhost:8081`. Compose publish cổng trên mọi interface của máy chủ; chỉ mở cổng trên mạng tin cậy. Container cũng lắng nghe trên mạng Docker, nên chỉ kết nối nó với các container tin cậy. `LISTEN_ADDR` có thể thay đổi địa chỉ lắng nghe khi chạy trực tiếp; nếu mở ra ngoài loopback, phải bảo đảm chỉ reverse proxy tin cậy truy cập được. SQLite dev nằm trong volume `dev_data`; `leedevkit dev down` giữ dữ liệu, còn `leedevkit dev clean` xóa volume và dữ liệu.

Khi `ENV_DEV=true`, mỗi lần server khởi động, tài khoản `DEV_USERNAME` được tạo nếu chưa có hoặc đặt lại mật khẩu thành `DEV_PASSWORD`; các phiên của tài khoản này bị thu hồi. Tài khoản khác và dữ liệu còn lại không đổi. Compose mặc định `DEV_USERNAME=playwright-dev` và `DEV_PASSWORD` lấy từ `PLAYWRIGHT_DEV_PASSWORD` (nếu không đặt thì dùng `DevTest-2026-only`). Có thể ghi đè `DEV_USERNAME` và `DEV_PASSWORD`; mật khẩu phải có 12–1024 byte. Tài khoản đang bị vô hiệu hóa không tự kích hoạt lại. Khi chạy trực tiếp với `ENV_DEV=true`, phải đặt cả hai biến `DEV_USERNAME` và `DEV_PASSWORD`. Không bật chế độ này với dữ liệu thật hoặc trên mạng không tin cậy: mật khẩu dev mặc định đã công khai.

Chạy trực tiếp ngoài container:

```sh
bun install --cwd web
air
```

Air build lại Svelte, sau đó build và khởi động lại Go khi mã nguồn thay đổi. Tải lại trình duyệt tại cổng được Docker cấp để xem thay đổi. Không có browser HMR.

## Build và kiểm thử

```sh
leedevkit test all --json
```

Test chạy trên stack riêng, build frontend trước mỗi gate. Lần đầu cần mạng để tải image và dependencies. Bun package cache nằm trong volume test `lee-schedule-display-test-bun-cache`, giữ lại giữa các lần chạy; `node_modules` và `dist` vẫn tách riêng. Chỉ dùng volume cache với các run LeeDevKit tin cậy cùng máy, cùng thư mục khóa tạm và provider hỗ trợ `config`; run trùng cache bị từ chối. Không chia sẻ volume giữa CI runner hoặc Docker client không cùng hệ thống khóa, hoặc giữa các mức độ tin cậy khác nhau. Cache có thể bị hỏng hoặc bị sửa; Bun không bảo đảm phát hiện mọi sửa đổi. Nếu nghi ngờ cache không còn tin cậy, ngừng mọi run và quản trị viên phải kiểm tra, thay cache theo quy trình riêng; không dùng dữ liệu dev. Kiểm thử hoặc build trực tiếp:

```sh
bun run --cwd web build
go test ./...
go build -o schedule-display .
./schedule-display
```

Bước build frontend bắt buộc trước `go test` hoặc `go build` trên checkout mới. Đặt `DATABASE_PATH` để chọn đường dẫn SQLite; mặc định `schedule.db`. `DB_MAX_READ_CONNS` đặt giới hạn kết nối đọc (số nguyên dương, mặc định `3`); pool ghi tối đa 1 kết nối. Thay đổi cần khởi động lại. SQLite dùng WAL; database in-memory không được hỗ trợ. API kiểm tra trạng thái: `GET /api/health`.

### Bearer token cho widget Hiện diện

Nút **Kiểm tra nguồn** trong cấu hình widget gửi thử cấu hình đang nhập với ID nhân viên đầu tiên và ngày hiện tại theo `APP_TIMEZONE`, không cần lưu. Chỉ quản trị viên được dùng. Kết quả hiển thị có mặt/chưa có mặt hoặc lỗi riêng: IP private bị chặn, DNS, timeout/kết nối, mã HTTP, dữ liệu sai chuẩn/ngày hoặc token đã lưu không đọc được. Request không cập nhật layout/cache, không trả body nguồn, URL hay token. Token mới nhập được dùng trực tiếp; bỏ trống dùng token đã lưu chỉ khi URL giữ nguyên. Test thành công với token mới chưa chứng minh server đã cấu hình khóa lưu trữ.

Trong cấu hình widget, quản trị viên nhập **Bearer token mới** (chỉ giá trị token, không thêm `Bearer `), hoặc chọn **Xóa Bearer token**, rồi lưu bố cục. Bỏ trống giữ token hiện tại. API không trả lại token hoặc ciphertext; token mã hóa lưu trong cấu hình widget phía server, còn bản sao lưu bố cục `display_config_backups` loại bỏ ciphertext. Đổi URL khi đã có token yêu cầu thay thế hoặc xóa token để tránh gửi nhầm nguồn.

Đặt `PRESENCE_TOKEN_KEY` thành khóa ngẫu nhiên 32 byte mã hóa Base64, cấp qua secret manager hoặc biến môi trường bảo vệ trước khi dùng tính năng. Khóa dùng AES-256-GCM mã hóa token thành trường `encryptedBearerToken` trong cấu hình widget của `devices.display_config`, ràng buộc với thiết bị và URL. Không đặt khóa trong Git, log hay cùng bản sao lưu DB. Thiếu khóa vẫn dùng được nguồn không xác thực; lưu token mới trả lỗi, token đã lưu không thể đọc và backend không gửi request không xác thực thay thế. Khóa sai định dạng khiến server từ chối khởi động.

Giữ nguyên khóa qua các lần khởi động; sao lưu khóa riêng bằng hệ thống quản lý secret. Muốn đổi khóa, xóa token đã cấu hình, thay khóa rồi nhập lại token từ dịch vụ nguồn; không có cơ chế tự chuyển mã giữa các khóa. Khi nghi lộ token, thu hồi ở dịch vụ nguồn rồi thay token trong widget. Không thêm bảng hoặc migration mới cho token; ciphertext nằm trong `devices.display_config`, nên bản sao lưu toàn bộ DB vẫn chứa ciphertext và phải bảo vệ tách riêng với khóa.

HTTP kèm Bearer token được phép theo yêu cầu triển khai nội bộ: token truyền dạng rõ và có thể bị nghe lén hoặc sửa đổi; giao diện cảnh báo, HTTPS vẫn được khuyến nghị. Mặc định chặn đích private/LAN/loopback. Với một nguồn LAN đã được phê duyệt, đặt biến môi trường server `PRESENCE_SOURCE_PIN=attendance.example:80=192.168.50.11` (thay hostname/IP bằng máy nguồn thực tế), rồi khởi động lại ứng dụng; Compose cần tạo lại container để nhận biến mới. Không tự tạo lại stack thử nghiệm có DB tmpfs nếu chưa được duyệt.

Pin chỉ áp dụng đúng hostname và cổng đã khai báo, kết nối trực tiếp tới một IPv4 RFC 1918, không dùng DNS cho đích này. URL widget vẫn dùng hostname ban đầu; HTTP Host/TLS certificate verification giữ nguyên. Không chấp nhận wildcard, CIDR, nhiều đích, IP literal ở phía hostname, loopback hay metadata. Các đích khác vẫn kiểm tra DNS/IP như trước; không bật proxy môi trường hoặc redirect. Biến sai định dạng khiến server từ chối khởi động. Chỉ quản trị triển khai được đổi pin; đổi IP cần kiểm tra lại quyền sở hữu máy nguồn và token trước khi khởi động lại. Xóa biến để thu hồi ngoại lệ. Pin không chứng minh máy nguồn truy cập được từ container và không mã hóa HTTP.
