# T9 — Presence, 2026-12-10

## Mã và ranh giới

`web/src/widgets/PresenceWidget.svelte`:
- Lát 1: chuyển layout tĩnh `head`/`title`/`count`/`stale-banner`/`list`/`item`/`badge`/`dot`/`empty-box` sang literal utility `tw:`.
- Lát 2: chuyển tiếp `identity`/`name`/`id`/`status-wrap`/`contact`/`row-stale`/`more`/`empty`, typography tĩnh (`font-weight`, `line-height`, `text-transform`, `truncate`, `overflow-wrap`, `text-pretty`, `tabular-nums`) và kích thước icon (`tw:w-[0.98em] tw:h-[0.98em]` v.v.); xóa declaration tương ứng khỏi `<style>` (tổng diff `PresenceWidget.svelte`: +29 / -164).
- Không đổi `<script>`, dữ liệu nhân viên, polling, `fitPresence`, theme variables, geometry hoặc payload JSON.

Giữ scoped CSS có chủ đích cho:
- `font-size`, `letter-spacing`, `color` gắn `--w-font-scale`, `--w-ls`, `--p-*-scale`, `--p-*-fg` và `white-space: pre-wrap` (giữ cascade và các source-text invariant hiện hữu trong `web/src/display-layout.test.js`).
- State/theme colors & borders (`is-present`, `is-unknown`, `is-active`, `is-absent`, `.has-custom-fg`, `.has-custom-accent`), `[hidden]` `display: none`.
- `.presence-item` `grid-template-columns: minmax(0, 3fr) minmax(0, 2fr)`, `.presence-status-wrap { align-items: flex-start; }`, `.canvas.fixed`, `.has-custom-align`, `.sublayout-reverse`, `.sublayout-compact` và `@container` `560px` / `270px`.

## Gate

- Lát 1 focused (`unit`, `lint`, `git diff --check`): passed 2026-12-10 13:55–13:56 UTC; full regression 14:02–14:03 UTC passed 3/3.
- Lát 2 focused (`unit` 15:33:26–15:33:54 UTC, `lint` 15:33:54–15:34:10 UTC, `git diff --check`): passed (phase khác skipped có chủ đích).
- **Full `leedevkit test all --json && git diff --check` sau lát 2:** **passed** 2026-12-10 15:46:10–15:47:07 UTC; unit/integration/lint 3/3, failed/blocked/skipped 0, exit 0.

## Fixture và build

Đã recreate riêng `ui-audit` trong quyền T2–T16 đã duyệt (DB tmpfs mất và được seed lại fixture giả, không chạm DB vận hành, không đọc/sửa auth/session/credential). URL `https://presence-fake:8080/attendance?id={id}&date={date}` chỉ dùng trên bản thử `ui-audit`.

## Browser

Chỉ dùng Playwright MCP.

### Lát 1 (baseline vs migrated đầu)
- Public 21 cases (`default/reverse/compact × 269/270/271/480/559/560/561px`): không lệch metric; kiểm riêng settled sau 12 frames xác nhận `[hidden]`, `+N`, per-contact theme `#b91c1c`.
- Preview 18 cases (`default/reverse/compact × 269/270/271/559/560/561px`): visible rows, hidden `display: none`, contact dưới badge.

### Lát 2 (bổ sung đầy đủ ma trận & edge cases)
- **Preview 21 cases** (`t9-slice2-preview-check.json`, 10 frames): `default/reverse/compact × 269/270/271/480/559/560/561px` đều có `clipWarningVisible: true` khi `+N` xuất hiện, `allHiddenDisplayNone: true`, `contactBelowBadge: true`, `statusBelowIdentity` chuyển đúng tại biên `<=270px` vs `>=271px`, `identityDir` chuyển `row`/`row-reverse` tại `>=560px` và `compact` giữ `row` wrap.
- **Public 21 cases** (`t9-slice2-public-21cases.json`, 12 frames): 21/21 đạt `allHiddenDisplayNone: true`, `contactBelowBadge: true`, status icon `12.0938px`, `.presence-row-stale` `flex` / `gap: 4px` / `rgb(146, 64, 14)`.
- **Empty + fixed 1920×1080 + custom theme + `align: center` / `valign: center`** (`t9-empty-fixed.json` + ảnh đã xem): dashed box căn giữa, `"Chưa có nhân viên"`, custom icon/kicker color.
- **Reverse + `hideParts: ['id', 'contact']` + `valign: bottom` + `align: right` + custom `partStyles` + `fontScale: 125` + fixed 1920×1080** (`t9-reverse-hideparts-fixed.json` + ảnh đã xem): `headOrder: 2`, `statusLeft: 33.67 < identityLeft: 1045.27`, `idCount: 0`, `contactCount: 0`, custom colors/scales giữ nguyên.
- **Locale `en` + `align: center` + `valign: top` + stale từng dòng / response null** (`t9-en-reverse-fixed.json` + ảnh đã xem): `"Data may be outdated"` hiện đúng trên từng dòng thiếu/stale; nhân viên không có contact không tạo phần tử contact.
- **Locale `zh-CN` + reverse + stale banner** (`t9-zh-stale-banner.json` + ảnh đã xem): `"出勤状态"`, `"数据可能已过期"` (`order: 1`, trên head `order: 2`), `rowStaleCount: 0`.
- **Preview vừa khung (`fontScale: 110`, `letterSpacing: 2`)** (`t9-fitting-editor-check.json`): `visibleItems: 2`, `hiddenItems: 0`, `moreHidden: true`, `clipWarningVisible: false`.
- Console: 0 error sau khi đăng nhập / trên trang public (`401 /api/session` trước login là hành vi chuẩn).

## Artifact

- Lát 1:
  - Baseline public: `leedevkit-artifact://playwright-136759666/5cd7fe156896b28d134b24be10a994e3`
  - Migrated public: `leedevkit-artifact://playwright-136759666/7cc80c2e47a36338d3fa3c83ad46e678`
  - Settled hidden/theme: `leedevkit-artifact://playwright-136759666/2e07fd0cfc56857f63ddf18ef66772ad`
  - Ảnh public: `leedevkit-artifact://playwright-136759666/d73d1d6e456451427ce13b05af943943`
  - Preview matrix: `leedevkit-artifact://playwright-136759666/abb8198b3806195eb00e1ba731b25645`
- Lát 2 (`playwright-1933493621`):
  - Preview 21 cases: `leedevkit-artifact://playwright-1933493621/24a8f185af5c6c04013f3777e52f0eca`
  - Public 21 cases: `leedevkit-artifact://playwright-1933493621/28ad6e69772f4f065f34223899a31054`
  - Empty fixed theme: `leedevkit-artifact://playwright-1933493621/fef53521ff56255019a8aa502b26b30e` (`c14ade90c02ce31e09d033f16cd4141c` / `104300c54a0f0ff7fef2638a7e3feaf0`)
  - Reverse hideParts/theme fixed: `leedevkit-artifact://playwright-1933493621/988e6d2c4afae543d4985bd7e0012c4e` (`c14ade90c02ce31e09d033f16cd4141c`)
  - `en` reverse stale row/null contact: `leedevkit-artifact://playwright-1933493621/4626434e6b106c0fd986c9c3326cac75` (`045c7c3f79267187f2c031cfd0e0d6dc`)
  - `zh-CN` stale banner: `leedevkit-artifact://playwright-1933493621/f49ac02d01ed8068f62f48f9e1a9e3d6` (`e277b91172e18e2cd7becaf8451dcd61`)
  - Fitting preview check: `leedevkit-artifact://playwright-1933493621/09606b07e9bdeb84253482583abedc65`

## Giới hạn còn lại

- Chrome/WebView 121 thực tế trên kiosk vật lý vẫn chưa nghiệm thu (thuộc Checkpoint E).
- Checkpoint C (`T7`/`T8`) vẫn đang mở riêng, không bị đánh dấu hoàn tất nhầm.
