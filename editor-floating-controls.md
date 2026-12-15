# Floating desktop canvas controls

Status: Implemented — automated gates pass; visual review found polish fixes needed

## Contract
- Desktop only: one compact toolbar anchored 16px from workspace bottom/right, outside artboard transform. Visible with panel open/collapsed and in Preview.
- Select/Hand icon buttons, −/editable %/+/Fit, Preview/Exit, native More disclosure for 100%, directional pan and help. Accessible names, titles, pressed states and 44px targets; Escape/outside click close More, Escape returns focus.
- Remove camera controls from panel footer and duplicate Fit/Preview rail actions; retain Save/Back/panel controls. Panel footer contains Save only.
- Stack widget contextual tools above navigation row when workspace is narrow; preserve camera/selection/draft, authorization lock and mobile/public behavior. No new dependency, no commit/push; preserve existing uncommitted wheel changes.

## Slices
- [x] Regression tests: toolbar placement/control contracts, More Escape/outside behavior, existing camera math/ownership.
- [x] Move controls, add small SVG icons/i18n; responsive collision styling, Save-only footer.
- [x] Focused tests and full configured suite; Playwright MCP runtime acceptance after new embedded build is available. Browser: desktop 1440×900/1024×768/1440×450, collapse panel, Preview/Exit, More keyboard/outside, zoom/edit %, pan, wheel isolation, mobile390×844, public display. Inspect screenshots and actual overlapping rectangles. Record unavailable checks honestly.

## Verification
Focused editor suite via `leedevkit exec go -- sh -c 'bun install --cwd web --frozen-lockfile && bun test web/src/editor-camera.test.js web/src/editor-camera-events.test.js web/src/display-canvas.test.js web/src/editor-workspace.test.js web/src/editor-access.test.js'`, then `leedevkit test all --json`. Browser: desktop 1440×900/1024×768/1440×450, collapse panel, Preview/Exit, More keyboard/outside, zoom/edit %, pan, wheel isolation, mobile390×844, public display. Inspect screenshots and actual overlapping rectangles. Record unavailable checks honestly.

## Browser evidence — 2026-12-14/15
- User authorized isolated `ui-audit` rebuild; its tmpfs test DB recreated. Main dev DB untouched. Built latest frontend, signed in as `admin`, confirmed `System admin`, created synthetic display `Toolbar Final Check`.
- Screenshots reviewed at 1440×900, 1024×768, 1440×450. Toolbar anchors bottom-right of workspace, stays put independently of artboard, visually distinct from stage, 44px controls. Selection controls remain bottom-left. At 1440×450, verified bounding boxes: toolbar (996,826)-(1424,884), selection (68,312)-(416,374), 452px vertical gap, no overlap. Earlier collision defect now fixed by short-height rule.
- Preview toggle keeps canvas navigation visible but removes `.selection-tools` and resize handles. Screenshot confirms clean board: no detached widget-action strip.
- More panel opens above toolbar; actual click-outside dismisses. Synthetic Escape dispatched to focused summary closes menu and retains focus. Plain native Escape after mouse-click-open did not dismiss when focus was not in disclosure: keyboard focus behavior is therefore **not fully accepted**. Visual menu panel location when open remains above toolbar.
- Toolbar pan button native click repeatedly timed out while selection inspector/docked popover was open; browser still rendered page, but no completed pan result. Selection click verified via Playwright element click; selection actions remain present in edit mode.
- Current browser route ended back at `http://ui-audit:8080/` after context navigation; did not recreate again. Mobile/public acceptance for this floating-toolbar version not completed.
- Full configured suite after latest visual fixes: `/tmp/editor-floating-polish-full.json`, passed/full_regression=true, Unit/Integration/Lint 3/3, 23:18:38–23:19:44 UTC. Focused suite/build/lint `/tmp/editor-floating-polish-focused.log`: 40 passed, build passed, 0 Svelte warnings. `git diff --check` passed.
- No commit/push. Residual: inspect More keyboard dismissal when opened by mouse, complete mobile/public runtime check if required. Hardware trackpad/native browser zoom untested.
