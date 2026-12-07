import assert from 'node:assert/strict';
import { displaySaveError, logoutFetch, logoutSucceeded, mutationRetryMessage, refreshOutcome, setCsrfToken, shouldReplayAfterRefresh, shouldRetryLogout, validateTokenLifetime } from './api.js';

for (const [status, reason, vi, en] of [
  [503, 'source credential storage unavailable\n', /Bearer token.*PRESENCE_TOKEN_KEY/, /Bearer token.*PRESENCE_TOKEN_KEY/],
  [400, 'replace or clear source credential when changing URL', /URL.*thay thế hoặc xóa Bearer token/, /URL.*replace or clear.*Bearer token/],
  [400, 'invalid room', /phòng.*hoạt động/, /active room/],
  [400, 'invalid request', /máy chủ từ chối cấu hình/i, /server rejected.*configuration/i],
  [401, 'unauthorized', /đăng nhập/i, /sign in/i],
  [403, 'forbidden', /quyền.*CSRF/, /permission.*CSRF/],
  [404, '404 page not found', /thiết bị.*thu hồi/i, /device.*revoked/i],
  [409, 'version conflict', /phiên bản.*tải lại/i, /version.*reload/i],
  [413, '', /32 KiB/, /32 KiB/],
  [500, 'internal error', /máy chủ.*HTTP 500/i, /server.*HTTP 500/i],
  [502, '<html>secret upstream diagnostics</html>', /HTTP 502/, /HTTP 502/],
  [0, '', /kết nối.*chưa xác nhận/i, /connection.*not confirmed/i],
]) {
  const messages = displaySaveError(status, reason);
  assert.match(messages[0], vi);
  assert.match(messages[1], en);
  assert.match(messages[0], /Bản chỉnh.*giữ/);
  assert.match(messages[1], /draft.*preserved/);
  assert.ok(messages.every(message => !message.includes('secret upstream diagnostics')));
}
assert.match(displaySaveError(503, 'unknown')[1], /HTTP 503/);
assert.doesNotMatch(displaySaveError(500, 'source credential storage unavailable')[1], /PRESENCE_TOKEN_KEY/);

assert.equal(validateTokenLifetime({ access_minutes: 15, refresh_hours: 12 }), true);
assert.equal(validateTokenLifetime({ access_minutes: 1, refresh_hours: 1 }), true);
assert.equal(validateTokenLifetime({ access_minutes: 60, refresh_hours: 1 }), false);
assert.equal(validateTokenLifetime({ access_minutes: 0, refresh_hours: 12 }), false);
assert.equal(validateTokenLifetime({ access_minutes: 10080, refresh_hours: 169 }), true);
assert.equal(validateTokenLifetime({ access_minutes: 10080, refresh_hours: 168 }), false);
assert.equal(validateTokenLifetime({ access_minutes: 10081, refresh_hours: 169 }), false);
assert.equal(validateTokenLifetime({ access_minutes: 15.5, refresh_hours: 12 }), false);
assert.equal(validateTokenLifetime({ access_minutes: 15, refresh_hours: 721 }), false);
assert.equal(validateTokenLifetime({ access_minutes: 15, refresh_hours: '12' }), false);

assert.equal(refreshOutcome(401), 'expired');
assert.equal(refreshOutcome(503), 'temporary');
assert.equal(refreshOutcome(200), 'refreshed');
assert.equal(shouldReplayAfterRefresh('GET', 'refreshed'), true);
assert.equal(shouldReplayAfterRefresh('POST', 'refreshed'), false);
assert.equal(shouldReplayAfterRefresh('GET', 'expired'), false);
assert.equal(logoutSucceeded(204), true);
assert.equal(logoutSucceeded(401), false);
assert.equal(shouldRetryLogout(401), true);
assert.equal(shouldRetryLogout(503), false);
assert.match(mutationRetryMessage(401), /Check current data before trying again/);
assert.equal(mutationRetryMessage(500), '');

setCsrfToken('active-csrf');
const logoutExpiredOnServer = await logoutFetch(async (url) => {
  if (url === '/api/logout') return new Response(null, { status: 401 });
  if (url === '/api/session') return new Response(null, { status: 401 });
  return new Response(null, { status: 401 });
});
assert.equal(logoutExpiredOnServer.ok, true);

const logoutTransientFailure = await logoutFetch(async () => new Response(null, { status: 503 }));
assert.equal(logoutTransientFailure.ok, false);
assert.equal(logoutTransientFailure.status, 503);
setCsrfToken('');
