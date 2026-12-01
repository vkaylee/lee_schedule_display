let csrfToken = '';
let refreshInFlight;
const refreshChannel = typeof window === 'undefined' || typeof BroadcastChannel === 'undefined' ? null : new BroadcastChannel('schedule-session-refresh');

refreshChannel?.addEventListener('message', ({ data }) => {
  if (typeof data === 'string') updateCsrfToken(data);
});

function updateCsrfToken(token) {
  setCsrfToken(token);
  if (typeof document !== 'undefined') document.dispatchEvent(new CustomEvent('session-csrf', { detail: token }));
}

export function setCsrfToken(token) {
  csrfToken = token || '';
}

export function getCsrfCookie() {
  if (typeof document === 'undefined' || typeof location === 'undefined') return '';
  const name = location.protocol === 'https:' ? '__Host-refresh-csrf' : 'dev-refresh-csrf';
  return document.cookie.split('; ').find((part) => part.startsWith(`${name}=`))?.slice(name.length + 1) || '';
}

function isSafeMethod(method) {
  return ['GET', 'HEAD', 'OPTIONS'].includes(method.toUpperCase());
}

export function shouldReplayAfterRefresh(method, result) {
  return (result === true || result === 'refreshed') && isSafeMethod(method);
}

export function shouldRetryLogout(status) {
  return status === 401;
}

export function refreshOutcome(status) {
  if (status === 401) return 'expired';
  return status >= 200 && status < 300 ? 'refreshed' : 'temporary';
}

export function logoutSucceeded(status) {
  return status >= 200 && status < 300;
}

export function mutationRetryMessage(status) {
  if (status !== 401) return '';
  return 'Authentication expired before the change was confirmed. Check current data before trying again.';
}

export async function logoutFetch(fetchImpl = fetch) {
  const sendLogout = () => fetchImpl('/api/logout', {
    method: 'POST',
    headers: { 'X-CSRF-Token': getCsrfCookie() || csrfToken },
  });
  const response = await sendLogout();
  if (!shouldRetryLogout(response.status)) return response;
  const refreshResult = await refreshSession(fetchImpl);
  if (refreshResult === 'expired' || refreshResult === 'unauthenticated') {
    return new Response(null, { status: 204 });
  }
  if (refreshResult !== true && refreshResult !== 'refreshed') return response;
  return sendLogout();
}

async function refreshSession(fetchImpl = fetch) {
  if (refreshInFlight) return refreshInFlight;
  refreshInFlight = (typeof navigator !== 'undefined' && navigator.locks?.request
    ? navigator.locks.request('schedule-session-refresh', async () => {
      if (await isSessionActive(fetchImpl)) return true;
      return refreshSessionUnlocked(fetchImpl);
    })
    : refreshSessionWithoutLocks(fetchImpl)).finally(() => { refreshInFlight = undefined; });
  return refreshInFlight;
}

async function isSessionActive(fetchImpl = fetch) {
  try {
    const response = await fetchImpl('/api/session', { cache: 'no-store' });
    if (!response.ok) return false;
    const result = await response.json();
    if (typeof result.csrf_token !== 'string' || !result.csrf_token) return false;
    updateCsrfToken(result.csrf_token);
    refreshChannel?.postMessage(result.csrf_token);
    return true;
  } catch {
    return false;
  }
}

async function refreshSessionWithoutLocks(fetchImpl = fetch) {
  if (await isSessionActive(fetchImpl)) return true;
  const result = await refreshSessionUnlocked(fetchImpl);
  if (result !== 'expired') return result;
  return await isSessionActive(fetchImpl) ? true : 'expired';
}

async function refreshSessionUnlocked(fetchImpl = fetch) {
  const csrf = getCsrfCookie();
  if (!csrf) return 'unauthenticated';
  let response;
  try {
    response = await fetchImpl('/api/session/refresh', {
      method: 'POST',
      headers: { 'X-CSRF-Token': csrf },
    });
  } catch {
    return 'temporary';
  }
  const outcome = refreshOutcome(response.status);
  if (outcome !== 'refreshed') return outcome;
  const result = await response.json();
  if (typeof result.csrf_token !== 'string' || !result.csrf_token) return 'temporary';
  updateCsrfToken(result.csrf_token);
  refreshChannel?.postMessage(result.csrf_token);
  return 'refreshed';
}

export async function apiFetch(input, init = {}) {
  const method = (init.method || (input instanceof Request ? input.method : 'GET')).toUpperCase();
  const headers = new Headers(init.headers || (input instanceof Request ? input.headers : undefined));
  if (csrfToken && headers.has('X-CSRF-Token')) headers.set('X-CSRF-Token', csrfToken);
  const request = () => fetch(input, { ...init, headers });
  const response = await request();
  if (response.status === 403 && csrfToken && typeof document !== 'undefined') {
    const target = String(input);
    if (!target.includes('/api/session') && !target.includes('/api/login')) {
      document.dispatchEvent(new CustomEvent('session-forbidden', { detail: target }));
    }
    return response;
  }
  if (response.status !== 401 || String(input).includes('/api/session/refresh')) return response;
  const hadSession = Boolean(csrfToken);
  try {
    const refreshResult = await refreshSession();
    if (refreshResult === 'expired' || (refreshResult === 'unauthenticated' && hadSession)) {
      if (typeof document !== 'undefined') document.dispatchEvent(new Event('session-expired'));
      return response;
    }
    if (refreshResult === 'unauthenticated') {
      return response;
    }
    if (refreshResult !== true && refreshResult !== 'refreshed') {
      if (typeof document !== 'undefined') document.dispatchEvent(new Event('session-refresh-error'));
      return response;
    }
    if (!shouldReplayAfterRefresh(method, refreshResult)) {
      if (!isSafeMethod(method) && typeof document !== 'undefined') {
        document.dispatchEvent(new CustomEvent('session-mutation-unauthorized', { detail: String(input) }));
      }
      return response;
    }
    if (csrfToken && headers.has('X-CSRF-Token')) headers.set('X-CSRF-Token', csrfToken);
    return await request();
  } catch {
    if (typeof document !== 'undefined') document.dispatchEvent(new Event('session-refresh-error'));
    return response;
  }
}

export function validateTokenLifetime(settings) {
  return Number.isInteger(settings.access_minutes)
    && settings.access_minutes >= 1
    && settings.access_minutes <= 10080
    && Number.isInteger(settings.refresh_hours)
    && settings.refresh_hours >= 1
    && settings.refresh_hours <= 720
    && settings.refresh_hours * 60 > settings.access_minutes;
}
