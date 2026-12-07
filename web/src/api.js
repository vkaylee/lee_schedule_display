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

export function displaySaveError(status, reason = '') {
  const errors = {
    '503:source credential storage unavailable': ['Máy chủ không thể mã hóa Bearer token. Nhờ quản trị viên kiểm tra PRESENCE_TOKEN_KEY (khóa base64, 32 byte) trên máy chủ.', 'Server could not encrypt the Bearer token. Ask an administrator to check PRESENCE_TOKEN_KEY (a base64-encoded 32-byte key) on the server.'],
    '400:replace or clear source credential when changing URL': ['URL nguồn đã đổi. Hãy thay thế hoặc xóa Bearer token trước khi lưu.', 'Source URL changed; replace or clear the Bearer token before saving.'],
    '400:invalid room': ['Phòng được chọn không còn hoạt động hoặc đã bị xóa. Chọn phòng đang hoạt động hoặc bỏ gán phòng.', 'Selected room is inactive or deleted. Select an active room or clear the room assignment.'],
    '409:version conflict': ['Phiên bản bố cục không còn tương thích. Sao chép nội dung cần giữ rồi tải lại trình sửa bố cục.', 'Layout version is no longer compatible; copy any changes you need to keep, then reload the layout editor.'],
  };
  const statuses = {
    400: ['Máy chủ từ chối cấu hình (HTTP 400: invalid request). Kiểm tra kích thước, cây widget và cấu hình nguồn nhân viên; nếu vẫn lỗi, gửi mã lỗi này cho quản trị viên.', 'Server rejected the configuration (HTTP 400: invalid request). Check dimensions, widget tree and presence source settings; if it persists, send this error code to an administrator.'],
    401: ['Máy chủ chưa xác nhận lưu vì yêu cầu chưa được xác thực (HTTP 401). Kiểm tra phiên đăng nhập và dữ liệu hiện tại trước khi lưu lại.', 'Save was not confirmed because the request was unauthenticated (HTTP 401). Check your sign in session and current data before saving again.'],
    403: ['Máy chủ từ chối lưu (HTTP 403). Nhờ quản trị viên kiểm tra quyền sửa màn hình; đổi nguồn, token hoặc danh sách nhân viên cần quyền quản trị. Nếu đủ quyền, kiểm tra phiên đăng nhập và CSRF.', 'Server refused the save (HTTP 403). Ask an administrator to check display-edit permission; changing the source, token or employees requires admin access. If permission is correct, check the sign-in session and CSRF.'],
    404: ['Thiết bị không còn tồn tại hoặc đã bị thu hồi (HTTP 404). Kiểm tra lại thiết bị trong danh sách.', 'Device no longer exists or was revoked (HTTP 404). Check the device list.'],
    413: ['Cấu hình vượt giới hạn yêu cầu (HTTP 413). Giảm tùy chỉnh để cấu hình nhỏ hơn 32 KiB.', 'Configuration exceeds the request limit (HTTP 413). Reduce overrides to keep it below 32 KiB.'],
  };
  const message = errors[`${status}:${reason.trim()}`] || statuses[status] || (status
    ? [`Máy chủ không lưu được bố cục (HTTP ${status}). Gửi mã lỗi này cho quản trị viên để kiểm tra nhật ký máy chủ.`, `Server could not save the layout (HTTP ${status}). Send this error code to an administrator to check server logs.`]
    : ['Mất kết nối hoặc không đọc được phản hồi máy chủ; chưa xác nhận lưu. Kiểm tra kết nối và dữ liệu hiện tại trước khi thử lại.', 'Connection failed or the server response could not be read; save was not confirmed. Check your connection and current data before trying again.']);
  return [`${message[0]} Bản chỉnh vẫn được giữ trong trình sửa đang mở.`, `${message[1]} Your draft is preserved in the open editor.`];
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
