# Cây widget cho display editor

Status: Approved (2026-12-04)

## Mục tiêu và quyết định đề xuất
Cho phép container chứa text, rectangle, widget nghiệp vụ và container khác; giữ layout cũ. Dùng composition bằng dữ liệu + Svelte component, không `abstract class`, plugin framework hay dependency mới.

- Giữ `config.blocks` là danh sách gốc và các trường hiện tại; chỉ `container` có `children` và lưới riêng `cols`/`rows`. Không đổi toàn bộ schema sang `props`/`style` mới.
- `text`/`rectangle` là widget lá; `clock`, `branding`, `room`, `status`, `upcoming`, `footer` vẫn là component nghiệp vụ cố định. `parts`, `partStyles`, `stateParts` tiếp tục hoạt động; chưa biến chúng thành node người dùng sửa tự do.
- Chỉ hỗ trợ container **grid** trước, tái dùng CSS Grid và thao tác bắt lưới. Row/column, nhóm/giải nhóm và chỉnh cấu trúc Status để sau khi có nhu cầu thực tế.
- Widget nghiệp vụ tự nhận dữ liệu đã tính; không fetch trong widget lá. `roomId` thuộc từng widget, không kế thừa từ container; không thay quyền truy cập hoặc dữ liệu lịch công khai.
- Phương án ít công hơn: giữ parts cố định, không lưu cây. Không chọn vì không đáp ứng widget lồng widget.

## Hợp đồng và giới hạn
- Cấu hình cũ thiếu `version` được hiểu là v1, không tự ghi lại khi đọc. Cây dùng `version: 2`; reader mới từ chối version không hỗ trợ, không âm thầm bỏ children.
- Giữ `blockKey = id || type` và quy tắc ID hiện tại; container mới có ID dạng `layer_*`. Key phải duy nhất toàn cây; clock/branding/footer vẫn tối đa một mỗi loại toàn cây. Không ép đổi ID layout cũ.
- `x/y/w/h` luôn theo lưới cha trực tiếp. Container có `cols`/`rows` nguyên 1–32; child phải nằm trong khung; thứ tự mảng quyết định chồng lớp giữa các sibling. Đổi độ phân giải chỉ co giãn node gốc, không đổi lưới nội bộ.
- Giữ tối đa **32 node tổng cộng**, tính cả container; tối đa **4 cấp node**, gốc là cấp 1; giữ giới hạn request **32.768 byte**. Chỉ container được có children; chặn key trùng, sai kiểu, vượt khung và chuyển node vào chính nó/hậu duệ.
- Chỉ nhận text thuần và thuộc tính allowlist; không HTML, CSS hay biểu thức tùy ý. Style container không vô tình ghi đè style nội bộ widget nghiệp vụ; spacing/overflow được xác định rõ.
- Bảo toàn thay đổi chưa commit. Không sửa `tasks/plan.md`, `tasks/todo.md` hoặc thay thế kế hoạch cũ trong bước lập kế hoạch này.

## Công việc theo thứ tự
1. [x] **Chốt contract và fixture chung** trong `display.go`, `web/src/display-layout.js` và test hiện có: v1/v2, container, ID, count/depth, bounds, text/style. Giữ fixture JSON dùng chung cho Go/JS để tránh validator lệch nhau. Kiểm tra: flat fixture không đổi; nested fixture round-trip; dữ liệu sai bị từ chối mà không mất config đã lưu.
2. [x] **Thêm thao tác cây thuần** vào `display-layout.js`: tìm node/cha, cập nhật, thêm/xóa subtree, đổi thứ tự sibling, chuyển cha. Giữ API nhỏ, không tạo tree store riêng. Chuyển cha dùng tọa độ đích hợp lệ, clamp theo lưới đích, không hứa giữ vị trí pixel. Kiểm tra assert-based trong `display-layout.test.js`: không sửa cây cũ, không cycle, key ổn định, limit áp dụng toàn cây.
3. [x] **Hoàn thiện backend traversal** tại `display.go`, `display_rooms.go`, `devices.go`: validation, load/rescale, đối chiếu room cũ/mới khi lưu, thu thập room cho public display và xóa liên kết room không hoạt động khi clone đều duyệt hậu duệ. Kiểm tra API: nested save/load/clone, room inactive giữ nguyên được nhưng gán mới bị chặn; lịch riêng tư và quyền truy cập không đổi.
4. [x] **Tách renderer đệ quy tối thiểu** từ `DisplayCanvas.svelte` sang `web/src/widgets/WidgetNode.svelte`; canvas giữ viewport/zoom, node giữ frame và render children/component hiện có. `registry.js` thêm metadata container/text/rectangle cần thiết, không registry thứ hai hoặc factory. Giữ CSS scope, trạng thái lịch, clipping và cleanup observer đúng từng node. Kiểm tra: snapshot/SSR cũ không đổi; preview và public display render cùng cây.
5. [x] **Cập nhật editor và tương tác** trong `DisplayEditor.svelte`, renderer và `i18n.js`: danh sách lớp thành cây có thu gọn, chọn node cha/con, thêm vào container đang chọn, đổi cha bằng điều khiển rõ ràng, đổi thứ tự trong cùng cha; inspector chỉnh lưới container. Kéo/resize chỉ trong cha trực tiếp, có bàn phím, focus, Escape/hủy; ngăn sự kiện child chọn/kéo nhầm cha. Xóa container xác nhận xóa cả subtree; chọn lại node hợp lệ. Kiểm tra: thao tác node sâu, lớp bị che, zoom, touch, hủy thao tác và cảnh báo chưa lưu.
6. [x] **Chốt rollout/rollback trước khi bật lưu v2**: triển khai backend hỗ trợ v2 trước frontend; không cho client v1 ghi đè cây v2 bằng bản phẳng, thêm kiểm tra tương thích tại save boundary nếu cần. Sao lưu config trước lần ghi v2 đầu tiên. Binary cũ không an toàn với cây; rollback phải dùng binary còn đọc v2 hoặc phục hồi bản v1 đã sao lưu với phê duyệt rõ ràng, không tự flatten làm mất dữ liệu.
7. [ ] **Xác minh cuối**: chạy `leedevkit test all --json` (gates hiện tại có Go, các JS test, build và lint); bổ sung fixture vào các test đã được runner gọi. Kiểm tra trình duyệt editor/public: layout cũ, cây 4 cấp, room nhiều cấp, busy/available/unknown/stale, portrait/landscape, save/reload/clone, bàn phím/touch/zoom và quyền hạn. Dùng role tối thiểu theo `docs/dev-accounts.md`; báo riêng pass/fail/skip, không coi kế hoạch là bằng chứng test.

## Hoàn tất khi
Layout phẳng vẫn hiển thị như cũ; container lồng nhau chỉnh/lưu/tải lại/clone đúng; public display lấy đủ room trong cây mà không lộ thêm dữ liệu; input sai không thay config đã lưu; đạt kiểm tra tự động và trình duyệt nêu trên.

## Bằng chứng lập kế hoạch
Đã triển khai bước 1–6; migration mới là `00009_display_config_backup.sql`, chưa áp dụng vào DB dev chính. Giữ nguyên `parts`/`stateParts`, quyền xóa thiết bị và migration 00008 hiện có. Quyết định/rollout: `docs/widget-composition-rollout.md`.

`leedevkit test all --json` lần cuối đạt toàn bộ unit/integration/lint (`full_regression: true`, 3 passed, 0 failed/skipped), gồm chỉnh xử lý Escape và shared boundary fixtures. `git diff --check` đạt. Shared fixtures kiểm tra Go/JS: v1/v2, cây 4 cấp/5 cấp, tổng node, key trùng, bounds và màu rectangle. Review độc lập phát hiện padding 0 và validation rectangle; đã sửa, có regression check.

Trình duyệt trên stack thử đã kiểm tra: layout cũ, thêm hai container lồng nhau/text, đổi cha ra gốc rồi vào lại, chỉnh nội dung, bàn phím Arrow/F2/Escape và trả focus, save/reload, public display, clone và kéo trong cha khi zoom 125%/độ phân giải portrait. Chưa kiểm thử đầy đủ bằng thiết bị touch thật, mọi trạng thái phòng lồng nhau hoặc toàn bộ ma trận responsive. Synthetic pointer không tương đương touch thật; phát sinh `NotFoundError` do không có pointer capture thật, không tính là pass. Bước 7 giữ mở cho phần UI còn thiếu.

Graph search bị lỗi schema `query and semantic_query are mutually exclusive`; dùng source trực tiếp và coverage best-effort, không giả định graph đầy đủ. Không commit/push.
