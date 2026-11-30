import assert from 'node:assert/strict';
import { logoutFetch, logoutSucceeded, mutationRetryMessage, refreshOutcome, setCsrfToken, shouldReplayAfterRefresh, shouldRetryLogout, validateTokenLifetime } from './api.js';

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
