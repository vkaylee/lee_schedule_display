# Employee presence widget

Status: Approved

## Goal
Add an employee presence widget to the existing display editor. This application displays external attendance data; it does not record attendance or calculate working time.

## Contract and boundaries
- Configure employee rows `{ id: string, name: string }`, a source URL containing `{id}` and `{date}`, and a refresh interval (default 60 seconds, minimum 30 seconds). Preserve leading zeros in IDs. Employee IDs belong to the source; do not require matching application user IDs.
- Backend performs `GET` with URL-encoded substitutions. `{date}` is `YYYY-MM-DD` in the existing application timezone (`APP_TIMEZONE`), not the browser timezone.
- Source responds `200 application/json` with `{ "times": ["2026-12-05T08:00:00+07:00"] }` or `{ "times": [] }`. Require an array of valid RFC 3339 timestamps belonging to the requested date in the application timezone. A nonempty valid array means present; an empty array means not yet present. HTTP errors, invalid JSON, null/missing arrays, and invalid timestamps are failures, not absence.
- Show ID, name, and text status. Retain last successful same-day result after refresh errors, with a visible stale warning. With no successful result, show unavailable/loading, never false absence. Discard yesterday's status at the day boundary.
- Reuse existing display configuration storage, permissions, and public-display delivery; no new attendance write API, history table, migration, dependency, or user-management feature.
- Source configuration requires an administrator; ordinary display editors cannot change source settings. Do not expose source URLs or integration details in public display JSON.
- Prevent SSRF: HTTPS sources, no URL credentials, no redirects or environment proxies, reject loopback/private/link-local/metadata/reserved destinations, and validate resolved addresses at connection time. Private-network sources are deliberately excluded from v1; any later support requires an explicit deployment allowlist, not disabling protection.
- Bound employee count, input/body sizes, request timeout, cache size, and concurrent outbound calls. No source credentials in URL, logs, or public responses; authenticated source integrations remain out of scope for v1.

## Tasks
- [x] Extend `display.go` configuration and validation; preserve legacy widgets, nested containers, RBAC, and existing save limits. Verify valid/invalid configuration and denied source-setting changes.
- [x] Add a focused Go presence fetch/cache module. Share results across viewers, deduplicate concurrent refreshes, and refresh when an active display requests stale data without blocking room/calendar delivery. Verify URL escaping, SSRF defenses, response validation, retries on the next interval, and day rollover with deterministic tests.
- [x] Integrate results into `GET /api/display/{id}` after the database read transaction completes; strip source-only configuration from public output. Verify cache reuse, redaction, and inactive/revoked-device behavior.
- [x] Extend `web/src/display-layout.js`, `web/src/widgets/registry.js`, `WidgetNode.svelte`, and `DisplayEditor.svelte`; add a presence widget component with an accessible employee editor, URL/interval controls, preview, and translated empty/error/stale states. Preserve editor round trips and clipping feedback.
- [x] Verification last: run configured `leedevkit test all --json`, inspect diff for regressions/security, and verify editor/public display in the development browser using documented test accounts. Report actual results and any unavailable checks. Do not commit or push unless asked.

## Verification evidence
- Final `leedevkit test all --json` passed all three configured gates: unit, integration, and lint; `full_regression: true`, no skips.- Focused `leedevkit exec go -- sh -c 'bun install --cwd web --frozen-lockfile && bun run --cwd web build && bun web/src/i18n.test.js && bun web/src/display-layout.test.js && bun run --cwd web lint && go test -race ./... -run TestPresence -count=1'` passed; Svelte check reports zero errors/warnings.
- Independent backend security review identified brace-containing employee-ID handling and cache-capacity starvation; both fixed with regression tests.
- Browser verification completed on 2026-12-06 after explicit approval to recreate the disposable Playwright stack. Verified `admin` / `is_admin: true`; created a test device through UI, added two roster rows (IDs `001`/`002`), configured HTTPS URL and 30-second interval, saved successfully, and verified authenticated API round-trip. Preview showed both Vietnamese presence states. Resized through Layout controls and inspected screenshots at narrow and full width.
- Fresh unauthenticated browser context loaded the public display. Verified source URL absent from public JSON; unreachable `.invalid` source produced null/stale statuses and visible unavailable warnings rather than absence. Artifacts: `leedevkit-artifact://playwright-2834209109/a387e0eea6ddf54a7540ffaba8f608a1` (preview), `leedevkit-artifact://playwright-2834209109/67cfe542ed17eaf40691bb9b258267b7` (public failure state).
- No real attendance source exists yet. Non-admin write denials are covered by backend tests; the documented browser account is admin only.
- Fake-source integration verified on 2026-12-06 after separate approval to recreate the test app: `.compose/fake-presence.py` self-test and Go presence tests with the test-only overlay passed. Live browser/public API verified IDs `001` present, `002` absent, `003` HTTP 503 unknown/stale, and `004` invalid payload unknown/stale. No source URL leaked. Screenshot: `leedevkit-artifact://playwright-2857937190/e7e4e8fad1339f6ba488dada905f5494`. Production code retains HTTPS and connection-time SSRF checks; only the Playwright overlay maps the fixed synthetic host to internal HTTP.
- Refreshes are demand-driven by active public displays; frontend display polling can add up to one polling cycle of visible latency. No attendance-source requests run without an active viewer.

## Done when
An administrator can configure and save the widget; public displays show correct same-day presence without learning source URLs, and failed fetches never mark employees absent. Existing display layouts and room widgets remain compatible.

## Risk note
Employee names/status become visible to anyone holding a display's existing public link. Only explicitly configured rows are published, never source timestamps or raw responses. Deployment owner controls the roster and link sharing. Source availability remains an external dependency; stale warnings and bounded requests contain that failure.
