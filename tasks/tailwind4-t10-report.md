# T10 — Widget đơn giản (`Clock`, `Branding`, `Room`, `Footer`), 2026-12-10

## Mã và ranh giới

- `web/src/widgets/ClockWidget.svelte`: chuyển layout/typography/clipping tĩnh của `.clock-head`, `.clock`, `.clock-zone`, `.clock-date` sang Tailwind utility `tw:` (`-25` dòng ròng). Giữ scoped CSS cho `:global(.block.widget-clock)`, `font-size`/`letter-spacing` gắn `--w-font-scale`/`--w-ls`/`--p-*`, theme/border/color, `.canvas.fixed`, `.has-custom-fg`, `.has-custom-align`, `sublayout-reverse`/`compact` và `@container (max-width: 240px)`.
- `web/src/widgets/BrandingWidget.svelte`: chuyển `.branding-copy`, `.widget-eyebrow`, `.branding-name`, `.branding-logo-frame`, `img`, `.branding-mark` sang `tw:` (`-29` dòng ròng). Giữ scoped CSS cho `:global(.block.widget-branding)`, dynamic `font-size`/`letter-spacing`/`width`/`height`/`max-height`, theme colors, `has-custom-accent`/`has-custom-align` và `sublayout-reverse`/`compact`.
- `web/src/widgets/RoomWidget.svelte`: chuyển `.room-eyebrow`, icon size, `.room-name` typography & `tw:line-clamp-2` sang `tw:` (`-15` dòng ròng). Giữ `::before` accent bar, `:global(.block.widget-room*)`, icon state colors, dynamic `font-size`/`letter-spacing`, standard `line-clamp: 2` và `.canvas.fixed`.
- `web/src/widgets/FooterWidget.svelte`: chuyển `.footer-bar`, `.footer-row`, `.footer-dot`, `.footer-meta`, `.footer-badge`, `.footer-zone` layout/typography/spacing/opacity sang `tw:` (`-32` dòng ròng). Giữ gradient nền footer, dot glow `box-shadow`, dynamic `font-size`/`letter-spacing`, `has-custom-*`, `sublayout-*` và `@container (max-width: 300px)`.
- Giữ nguyên toàn bộ DOM hooks phục vụ clipping detector (`.clock-zone`, `.clock-date`, `.branding-name`, `.room-name`) và các selector invariant trong `web/src/display-layout.test.js`.

## Gate

- Focused (`leedevkit test go --unit-only --json`, `leedevkit test go --lint-only --json`, `git diff --check`): passed 2026-12-10 15:52–15:53 UTC (integration skipped có chủ đích).
- **Full `leedevkit test all --json && git diff --check`:** **passed** 2026-12-10 15:59:02–16:00:04 UTC; unit/integration/lint 3/3, failed/blocked/skipped 0, exit 0.

## Fixture và build

Đã recreate riêng `ui-audit` (DB tmpfs mất và seed lại thiết bị giả `Tailwind T10 fixture` qua UI + phòng/lịch/display_config giả trong tmpfs DB, không sửa dữ liệu vận hành hay auth/credential).

## Browser (Playwright MCP)

- **Baseline vs Migrated (public, fixed 1920×1080, `vi`, 24×14 không chồng lấn, fontScale/letterSpacing/partStyles/reverse/custom theme):** so sánh JSON 21 nhóm thuộc tính (`clockHead`, `clockStrong`, `clockZone`, `clockDate`, `branding`, `brandingCopy`, `eyebrow`, `brandingName`, `brandingMark`, `roomA*`, `roomB*`, `footer*`) khớp hoàn toàn (`DIFFS: []` sau chuẩn hóa `9999px`/`50%` → `3.35544e+07px`). Đã xem ảnh trước/sau.
- **Fluid + edge cases (public, `en`, `compact`/`reverse`, `align: center`/`right`, `hideParts: ['accentBar']`, `roomId: 999` unavailable, logo frame, custom colors/accent/partStyles):**
  - Clock `@container (max-width: 240px)` tại `240px` vs `241px`: `clockHeadWrap` chuyển `wrap` ↔ `nowrap`, `clockZoneMaxW` chuyển `100%` ↔ `48%`.
  - Footer `@container (max-width: 300px)` tại `300px` vs `301px`: `footerBarWrap`/`footerMetaWrap` chuyển `wrap` ↔ `nowrap`, `footerMetaShrink` chuyển `1` ↔ `0`, `footerZoneWrap: anywhere`.
  - Room `no-accent-bar` (`::before` `display: none`, `paddingLeft: 20.48px`); Room `999` hiện `"Room unavailable"`; Branding logo frame `object-fit: contain`, `max-height: 45.76px`.
  - Ghi nhận hiện tượng pre-existing ở `.branding-copy`: khi bật đồng thời `align: center` + `subLayout: compact` và tên tổ chức quá dài, `.branding-copy` dùng `display: flex; flex-wrap: wrap` không có `max-width: 100%` nên vượt nhẹ chiều rộng container căn giữa — hành vi giống CSS gốc trước migration, không đổi ngoài phạm vi T10.
- **Preview (`#devices` → `Design display`):** 5/5 block render đúng, `clipWarning: true` kích hoạt trên `branding` (tên tổ chức dài) và `room_a` (tên phòng dài), chứng minh clipping detector tiếp tục nhận đúng DOM hooks.
- Console: 0 error mới trên các trang đã kiểm sau đăng nhập.

## Artifact (`playwright-1933493621`)

- Baseline public: `leedevkit-artifact://playwright-1933493621/01eac88f26243818e037b86504edade2`, ảnh `b9c99b781158a2e655da7d737defcc09`
- Migrated public: `leedevkit-artifact://playwright-1933493621/4d6392c7739f935d80d8686ea663a5b7`, ảnh `db2f36f706db5cbfb4a88d91459acc31`
- Fluid edge cases & container breakpoints: `leedevkit-artifact://playwright-1933493621/ba79b64b48c5f175aec822d2aae4d598`, ảnh `c29f3e5a5a733534896584ed1a46bed4`
- Preview clipping check: `leedevkit-artifact://playwright-1933493621/d778cbc91efe3dd2abb54e3e23e7b323`
- Branding check: `leedevkit-artifact://playwright-1933493621/14b538f3ebab8cc946716b9d9bac7245`

## Giới hạn còn lại

- Chưa kiểm trên Chrome/WebView 121 vật lý (Checkpoint E).
