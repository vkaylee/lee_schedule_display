<script>
  import { apiFetch, logoutFetch, setCsrfToken, validateTokenLifetime } from './api.js';
  import { onMount } from 'svelte';
  import Icon from './Icon.svelte';
  import Banner from './Banner.svelte';
  import ConfirmDialog from './ConfirmDialog.svelte';
  import LanguageMenu from './LanguageMenu.svelte';
  import Modal from './Modal.svelte';
  let confirmDialog;
  import Rooms from './Rooms.svelte';
  import Bookings from './Bookings.svelte';
  import Devices from './Devices.svelte';
  import DisplayEditorPage from './DisplayEditorPage.svelte';
  import Roles from './Roles.svelte';
  import DatabaseStats from './DatabaseStats.svelte';
  import PublicDisplay from './PublicDisplay.svelte';
  import { loadInitialLanguage, normalizeLanguage, saveLanguagePreference, translate } from './i18n.js';
  import { countScheduleStatus } from './bookings-view.js';
  import { guardBeforeUnload } from './editor-navigation.js';
  import { editorDeviceId, hasPermission, resolveActiveView } from './permissions.js';
  const displayMatch = window.location.pathname.match(/^\/display\/([0-9a-f]{32})$/);

  let uiLanguage = loadInitialLanguage();
  let activeLanguage;
  let t;
  $: activeLanguage = session?.language || uiLanguage;
  // eslint-disable-next-line svelte/no-reactive-functions -- legacy Svelte invalidates template {t(...)} calls when activeLanguage changes
  $: t = (vi, en) => translate(vi, en, activeLanguage);
  $: if (typeof document !== 'undefined') document.documentElement.lang = activeLanguage;
  let username = '';
  let password = '';
  let showPassword = false;
  let needsSetup = false;
  let setupToken = '';
  let setupUsername = '';
  let setupPassword = '';
  let setupPasswordConfirm = '';
  let showSetupPassword = false;
  let setupNotice = '';
  let session = null;
  let loading = true;
  let busy = false;
  let error = '';
  let users = [];
  let usersLoading = false;
  let usersError = '';
  let roles = [];
  let ldap = { url: '', bind_dn: '', base_dn: '', bind_password: '' };
  let ldapConfigured = false;
  let ldapLoading = false;
  let ldapError = '';
  let ldapNotice = '';
  let tokenLifetime = { access_minutes: 15, refresh_hours: 12 };
  let tokenLifetimeLoading = false;
  let tokenLifetimeSaving = false;
  let tokenLifetimeError = '';
  let tokenLifetimeNotice = '';
  let ldapModalOpen = false;
  let notice = '';
  let createUserModalOpen = false;
  let createUserError = '';
  let newUsername = '';
  let newPassword = '';
  let showNewPassword = false;
  let resetUser = null;
  let resetPassword = '';
  let showResetPassword = false;
  let resetPasswordError = '';
  let activeView = 'bookings';
  let editorId = editorDeviceId(window.location.search);
  let editorGuard = false;
  let editorSaving = false;
  let overview = null;
  let overviewError = false;
  let overviewLoading = false;
  let overviewRequest = 0;

  $: canReadBookings = hasPermission(session, 'bookings.read');
  $: canManageBookings = hasPermission(session, 'bookings.manage');
  $: canReadRooms = hasPermission(session, 'rooms.read');
  $: canManageRooms = hasPermission(session, 'rooms.manage');
  $: canReadDevices = hasPermission(session, 'devices.read');
  $: canManageDevices = hasPermission(session, 'devices.manage');
  $: canManageDisplays = hasPermission(session, 'displays.manage');
  $: canReadAlerts = hasPermission(session, 'alerts.read');
  $: canAckAlerts = hasPermission(session, 'alerts.acknowledge');
  $: hasAnyWorkspaceRead = canReadBookings || canReadRooms || canReadDevices;
  $: if (session) {
    activeView = resolveActiveView(session, window.location.hash);
  }

  async function loadOverview() {
    if (!hasAnyWorkspaceRead) {
      overview = null;
      return;
    }
    const request = ++overviewRequest;
    overviewLoading = true;
    overviewError = false;
    try {
      const [rRes, bRes, sRes, dRes] = await Promise.all([
        canReadRooms ? apiFetch('/api/rooms', { cache: 'no-store' }) : Promise.resolve(null),
        canReadBookings ? apiFetch('/api/bookings', { cache: 'no-store' }) : Promise.resolve(null),
        canReadBookings ? apiFetch('/api/series', { cache: 'no-store' }) : Promise.resolve(null),
        canReadDevices ? apiFetch('/api/devices', { cache: 'no-store' }) : Promise.resolve(null),
      ]);
      const responses = [rRes, bRes, sRes, dRes].filter(Boolean);
      if (responses.some(response => response.status === 403)) {
        if (request === overviewRequest) overview = null;
        return;
      }
      if (responses.some(response => !response.ok)) throw new Error();
      const [rooms, bookings, series, devices] = await Promise.all([
        rRes ? rRes.json() : Promise.resolve(null),
        bRes ? bRes.json() : Promise.resolve(null),
        sRes ? sRes.json() : Promise.resolve(null),
        dRes ? dRes.json() : Promise.resolve(null),
      ]);
      if (request === overviewRequest) overview = { rooms, bookings, series, devices };
    } catch {
      if (request === overviewRequest) overviewError = true;
    } finally {
      if (request === overviewRequest) overviewLoading = false;
    }
  }

  $: if (session && activeView === 'overview' && hasAnyWorkspaceRead) loadOverview();
  $: if (session?.is_admin && activeView === 'token-lifetime') loadTokenLifetime();
  $: scheduleCounts = overview?.bookings && overview?.series ? countScheduleStatus(overview.bookings, overview.series, Math.floor(Date.now() / 1000)) : { live: 0, upcoming: 0 };

  onMount(() => {
    const syncView = () => {
      if (editorId === null) activeView = resolveActiveView(session, window.location.hash);
    };
    const beforeUnload = event => {
      if (editorId !== null) guardBeforeUnload(event, editorGuard, editorSaving);
    };
    window.addEventListener('beforeunload', beforeUnload);
    const syncRoles = () => {
      if (session?.is_admin) {
        loadRoles();
        loadUsers();
      }
    };
    window.addEventListener('hashchange', syncView);
    window.addEventListener('roles-changed', syncRoles);
    return () => {
      window.removeEventListener('hashchange', syncView);
      window.removeEventListener('beforeunload', beforeUnload);
      window.removeEventListener('roles-changed', syncRoles);
    };
  });

  onMount(() => {
    const updateCsrf = (event) => {
      setCsrfToken(event.detail);
      if (session) session = { ...session, csrf_token: event.detail };
    };
    const expireSession = () => {
      session = null;
      setCsrfToken('');
      users = [];
      roles = [];
      overview = null;
      usersError = '';
      error = ['Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại.', 'Your session expired. Please sign in again.'];
    };
    const failRefresh = () => {
      error = ['Không thể gia hạn phiên lúc này. Vui lòng thử lại.', 'Could not refresh your session right now. Please try again.'];
    };
    const rejectMutation = () => {
      notice = ['Phiên hết hạn trước khi xác nhận thay đổi. Kiểm tra dữ liệu hiện tại trước khi thử lại.', 'Session expired before the change was confirmed. Check current data before trying again.'];
    };
    let refreshingPermissions = false;
    const handleForbidden = async () => {
      if (!session || refreshingPermissions) return;
      refreshingPermissions = true;
      try {
        const response = await fetch('/api/session', { cache: 'no-store' });
        if (response.ok) {
          session = await response.json();
          setCsrfToken(session.csrf_token);
          const refreshedLang = normalizeLanguage(session.language);
          if (refreshedLang) {
            uiLanguage = refreshedLang;
            saveLanguagePreference(refreshedLang);
          }
          overview = null;
          if (!session.is_admin) {
            users = [];
            roles = [];
          }
          notice = ['Quyền truy cập đã thay đổi. Giao diện đã được cập nhật.', 'Your permissions changed. The workspace has been updated.'];
        }
      } finally {
        refreshingPermissions = false;
      }
    };
    document.addEventListener('session-csrf', updateCsrf);
    document.addEventListener('session-expired', expireSession);
    document.addEventListener('session-refresh-error', failRefresh);
    document.addEventListener('session-mutation-unauthorized', rejectMutation);
    document.addEventListener('session-forbidden', handleForbidden);
    return () => {
      document.removeEventListener('session-csrf', updateCsrf);
      document.removeEventListener('session-expired', expireSession);
      document.removeEventListener('session-refresh-error', failRefresh);
      document.removeEventListener('session-mutation-unauthorized', rejectMutation);
      document.removeEventListener('session-forbidden', handleForbidden);
    };
  });

  function openLDAPModal() {
    ldapNotice = '';
    ldapModalOpen = true;
    loadLDAP();
  }

  function closeLDAPModal() {
    if (busy) return;
    ldapModalOpen = false;
    ldap.bind_password = '';
  }

  async function loadTokenLifetime() {
    tokenLifetimeLoading = true;
    tokenLifetimeError = '';
    try {
      const response = await apiFetch('/api/admin/token-lifetime', { cache: 'no-store' });
      if (!response.ok) throw new Error();
      tokenLifetime = await response.json();
    } catch {
      tokenLifetimeError = ['Không thể tải thời hạn token.', 'Could not load token lifetime settings.'];
    } finally {
      tokenLifetimeLoading = false;
    }
  }

  async function saveTokenLifetime(event) {
    event.preventDefault();
    tokenLifetimeError = '';
    tokenLifetimeNotice = '';
    if (!validateTokenLifetime(tokenLifetime)) {
      tokenLifetimeError = ['Giá trị không hợp lệ. Refresh phải dài hơn access.', 'Invalid values. Refresh lifetime must exceed access lifetime.'];
      return;
    }
    tokenLifetimeSaving = true;
    try {
      const response = await apiFetch('/api/admin/token-lifetime', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': session.csrf_token },
        body: JSON.stringify(tokenLifetime),
      });
      if (!response.ok) throw new Error();
      tokenLifetimeNotice = ['Đã lưu thời hạn token.', 'Token lifetime settings saved.'];
    } catch {
      tokenLifetimeError = ['Không thể lưu thời hạn token. Vui lòng thử lại.', 'Could not save token lifetime settings. Please try again.'];
    } finally {
      tokenLifetimeSaving = false;
    }
  }

  async function loadLDAP() {
    ldapLoading = true;
    ldapError = '';
    try {
      const response = await apiFetch('/api/admin/ldap', { cache: 'no-store' });
      if (!response.ok) throw new Error();
      const result = await response.json();
      ldap = { url: result.url, bind_dn: result.bind_dn, base_dn: result.base_dn, bind_password: '' };
      ldapConfigured = result.configured;
    } catch {
      ldapError = ['Không thể tải cấu hình LDAP.', 'Could not load LDAP settings.'];
    } finally {
      ldapLoading = false;
    }
  }

  async function testLDAP() {
    busy = true;
    ldapError = '';
    ldapNotice = '';
    try {
      const response = await apiFetch('/api/admin/ldap/test', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': session.csrf_token }, body: JSON.stringify(ldap) });
      if (!response.ok) {
        const code = (await response.text()).trim();
        const messages = {
          dns_failed: ['Không phân giải được tên máy chủ LDAP. Kiểm tra DNS.', 'LDAP hostname could not be resolved. Check DNS.'],
          connection_failed: ['Không kết nối được máy chủ LDAP. Kiểm tra mạng và cổng.', 'Could not connect to LDAP. Check network and port.'],
          tls_failed: ['Kết nối TLS thất bại. Kiểm tra chứng chỉ và tên máy chủ.', 'TLS failed. Check the certificate and hostname.'],
          bind_failed: ['Xác thực tài khoản dịch vụ thất bại. Kiểm tra Bind DN và mật khẩu.', 'Service bind failed. Check Bind DN and password.'],
          search_failed: ['Không tìm kiếm được Base DN. Kiểm tra Base DN và quyền tài khoản.', 'Base DN search failed. Check the Base DN and service account permissions.'],
          invalid_settings: ['Cấu hình LDAP không hợp lệ hoặc thiếu thông tin.', 'LDAP settings are invalid or incomplete.'],
        };
        ldapError = messages[code] || ['Không thể kiểm tra kết nối LDAP.', 'Could not test LDAP connection.'];
      } else ldapNotice = ['Kết nối LDAP thành công.', 'LDAP connection successful.'];
    } catch {
      ldapError = ['Không thể liên hệ máy chủ ứng dụng.', 'Could not reach the application server.'];
    } finally { busy = false; }
  }

  async function saveLDAP(event) {
    event.preventDefault();
    busy = true;
    ldapError = '';
    ldapNotice = '';
    try {
      const response = await apiFetch('/api/admin/ldap', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': session.csrf_token },
        body: JSON.stringify(ldap),
      });
      if (!response.ok) throw new Error();
      ldap.bind_password = '';
      ldapConfigured = Boolean(ldap.url);
      ldapNotice = ['Đã lưu cấu hình LDAP.', 'LDAP settings saved.'];
    } catch {
      ldapError = ['Không thể lưu cấu hình LDAP. Kiểm tra URL LDAPS và các trường bắt buộc.', 'Could not save LDAP settings. Check the LDAPS URL and required fields.'];
    } finally {
      busy = false;
    }
  }

  async function loadRoles() {
    if (!session?.is_admin) {
      roles = [];
      return;
    }
    const currentSession = session;
    try {
      const response = await apiFetch('/api/roles', { cache: 'no-store' });
      if (!response.ok) return;
      const result = await response.json();
      if (session === currentSession) roles = result;
    } catch {
      // Role list is best-effort background metadata; keep existing state on failure.
    }
  }

  async function loadUsers() {
    if (!session?.is_admin) {
      users = [];
      usersLoading = false;
      return;
    }
    const currentSession = session;
    usersLoading = true;
    usersError = '';
    try {
      const response = await apiFetch('/api/users', { cache: 'no-store' });
      if (!response.ok) throw new Error();
      const result = await response.json();
      if (session === currentSession) users = result;
    } catch {
      if (session === currentSession) usersError = ['Không thể tải danh sách tài khoản. Vui lòng thử lại.', 'Could not load accounts. Please try again.'];
    } finally {
      if (session === currentSession) usersLoading = false;
    }
  }

  function clearCreateUser() {
    createUserModalOpen = false;
    createUserError = '';
    newUsername = '';
    newPassword = '';
    showNewPassword = false;
  }

  function openCreateUser() {
    clearCreateUser();
    notice = '';
    createUserModalOpen = true;
  }

  function closeCreateUserModal() {
    if (busy) return;
    clearCreateUser();
  }

  function clearReset() {
    resetUser = null;
    resetPassword = '';
    showResetPassword = false;
    resetPasswordError = '';
  }

  function openResetPassword(user) {
    clearReset();
    notice = '';
    resetUser = user;
  }

  function cancelReset() {
    if (busy) return;
    clearReset();
  }

  async function updateUser(path, body, onError = (msg) => usersError = msg) {
    busy = true;
    usersError = '';
    notice = '';
    try {
      const response = await apiFetch(path, {
        method: 'POST',
        headers: {
          'X-CSRF-Token': session.csrf_token,
          ...(body ? { 'Content-Type': 'application/json' } : {}),
        },
        ...(body ? { body: JSON.stringify(body) } : {}),
      });
      if (response.status === 409 && path.endsWith('/disable')) {
        onError(['Không thể vô hiệu hóa tài khoản hoạt động cuối cùng.', 'Cannot disable the last active account.']);
        return false;
      }
      if (response.status !== 201 && response.status !== 204) throw new Error();
      return true;
    } catch {
      onError(['Không thể thực hiện thao tác. Vui lòng thử lại.', 'Could not complete the operation. Please try again.']);
      return false;
    } finally {
      busy = false;
    }
  }

  async function createUser(event) {
    event.preventDefault();
    if (!newUsername.trim() || !newPassword) return;
    createUserError = '';
    if (await updateUser('/api/users', { username: newUsername.trim(), password: newPassword }, (msg) => createUserError = msg)) {
      clearCreateUser();
      notice = ['Đã tạo tài khoản.', 'Account created.'];
      await loadUsers();
    }
  }

  async function toggleLDAPAdmin(user) {
    if (await updateUser(`/api/users/${encodeURIComponent(user.id)}/admin`, { is_admin: !user.is_admin })) {
      notice = [user.is_admin ? 'Đã thu hồi quyền quản trị.' : 'Đã cấp quyền quản trị.', user.is_admin ? 'Administrator access revoked.' : 'Administrator access granted.'];
      await loadUsers();
    }
  }

  async function assignUserRole(user, roleId) {
    const nextRoleId = Number(roleId);
    if (!nextRoleId || nextRoleId === user.role_id) return;
    if (await updateUser(`/api/users/${encodeURIComponent(user.id)}/role`, { role_id: nextRoleId })) {
      notice = ['Đã cập nhật vai trò tài khoản.', 'Account role updated.'];
      await Promise.all([loadUsers(), loadRoles()]);
      window.dispatchEvent(new Event('roles-changed'));
    }
  }

  async function disableUser(user) {
    if (!await confirmDialog.ask(t(`Vô hiệu hóa tài khoản "${user.username}"? Tài khoản này sẽ không thể đăng nhập.`, `Disable account "${user.username}"? This account will no longer be able to sign in.`))) return;
    if (await updateUser(`/api/users/${encodeURIComponent(user.id)}/disable`)) {
      if (user.username === session.username) {
        await logout();
        return;
      }
      if (resetUser?.id === user.id) clearReset();
      notice = ['Đã vô hiệu hóa tài khoản.', 'Account disabled.'];
      await loadUsers();
    }
  }

  async function changePassword(event) {
    event.preventDefault();
    if (!resetUser || !resetPassword) return;
    resetPasswordError = '';
    if (await updateUser(`/api/users/${encodeURIComponent(resetUser.id)}/password`, { password: resetPassword }, (msg) => resetPasswordError = msg)) {
      if (resetUser.username === session.username) {
        await logout();
        return;
      }
      clearReset();
      notice = ['Đã đặt lại mật khẩu.', 'Password reset.'];
    }
  }

  async function loadSession() {
    loading = true;
    error = '';
    try {
      const response = await apiFetch('/api/session', { cache: 'no-store' });
      if (response.ok) {
        needsSetup = false;
        setupNotice = '';
        session = await response.json();
        setCsrfToken(session.csrf_token);
        const serverLang = normalizeLanguage(session.language);
        if (serverLang) {
          uiLanguage = serverLang;
          saveLanguagePreference(serverLang);
        }
        if (session.is_admin) await Promise.all([loadUsers(), loadRoles()]);
        else { users = []; roles = []; }
        if (window.location.pathname === '/setup') window.history.replaceState(null, '', '/');
      } else if (response.status === 401) {
        const setupResponse = await fetch('/api/setup/status', { cache: 'no-store' });
        if (setupResponse.ok) {
          const status = await setupResponse.json();
          needsSetup = Boolean(status.needs_setup);
          if (needsSetup && window.location.pathname !== '/setup') {
            window.history.replaceState(null, '', '/setup');
          } else if (!needsSetup && window.location.pathname === '/setup') {
            window.history.replaceState(null, '', '/');
          }
        } else {
          needsSetup = false;
          error = ['Không thể kiểm tra trạng thái khởi tạo. Vui lòng thử lại.', 'Could not check setup status. Please try again.'];
        }
      } else {
        error = ['Không thể kiểm tra phiên đăng nhập. Vui lòng thử lại.', 'Could not check your session. Please try again.'];
      }
    } catch {
      error = ['Không thể kết nối máy chủ. Vui lòng thử lại.', 'Could not connect to the server. Please try again.'];
    } finally {
      loading = false;
    }
  }

  async function submitSetup(event) {
    event.preventDefault();
    const token = setupToken.trim();
    const adminUsername = setupUsername.trim();
    if (!token || !adminUsername || !setupPassword) return;
    error = '';
    setupNotice = '';
    if (setupPassword !== setupPasswordConfirm) {
      error = ['Mật khẩu xác nhận không khớp.', 'Passwords do not match.'];
      return;
    }
    const passwordBytes = new TextEncoder().encode(setupPassword).length;
    if (passwordBytes < 12 || passwordBytes > 1024) {
      error = ['Mật khẩu phải dài 12–1024 byte.', 'Password must be 12–1024 bytes.'];
      return;
    }
    busy = true;
    try {
      const response = await fetch('/api/setup', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ token, username: adminUsername, password: setupPassword }),
      });
      if (response.status === 201) {
        needsSetup = false;
        username = adminUsername;
        setupToken = '';
        setupUsername = '';
        setupPassword = '';
        setupPasswordConfirm = '';
        showSetupPassword = false;
        setupNotice = ['Đã tạo tài khoản quản trị đầu tiên. Vui lòng đăng nhập.', 'First administrator account created. Please sign in.'];
        if (window.location.pathname === '/setup') window.history.replaceState(null, '', '/');
      } else if (response.status === 401) {
        error = ['Mã thiết lập không hợp lệ.', 'Invalid setup token.'];
      } else if (response.status === 400) {
        error = ['Tên đăng nhập hoặc mật khẩu không hợp lệ (mật khẩu 12–1024 byte).', 'Invalid username or password (password must be 12–1024 bytes).'];
      } else if (response.status === 409) {
        needsSetup = false;
        setupToken = '';
        setupPassword = '';
        setupPasswordConfirm = '';
        if (window.location.pathname === '/setup') window.history.replaceState(null, '', '/');
        error = ['Hệ thống đã được thiết lập trước đó. Vui lòng đăng nhập.', 'Setup has already been completed. Please sign in.'];
      } else if (response.status === 429) {
        error = ['Quá nhiều lần thử. Vui lòng thử lại sau.', 'Too many attempts. Please try again later.'];
      } else {
        error = ['Không thể hoàn tất thiết lập. Vui lòng thử lại.', 'Could not complete setup. Please try again.'];
      }
    } catch {
      error = ['Không thể kết nối máy chủ. Vui lòng thử lại.', 'Could not connect to the server. Please try again.'];
    } finally {
      busy = false;
    }
  }

  async function login(event) {
    event.preventDefault();
    busy = true;
    error = '';
    setupNotice = '';
    try {
      const response = await fetch('/api/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ username, password }),
      });
      if (response.ok) {
        let nextSession = await response.json();
        setCsrfToken(nextSession.csrf_token);
        if (uiLanguage && uiLanguage !== nextSession.language) {
          try {
            const langResponse = await apiFetch('/api/session/language', {
              method: 'PUT',
              headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': nextSession.csrf_token },
              body: JSON.stringify({ language: uiLanguage }),
            });
            if (langResponse.ok) {
              nextSession = { ...nextSession, language: uiLanguage };
            }
          } catch {
            // Keep server session language if syncing pre-auth choice fails.
          }
        }
        const resolvedLang = normalizeLanguage(nextSession.language);
        if (resolvedLang) {
          uiLanguage = resolvedLang;
          saveLanguagePreference(resolvedLang);
        }
        session = nextSession;
        password = '';
        showPassword = false;
        if (session.is_admin) await Promise.all([loadUsers(), loadRoles()]);
        else { users = []; roles = []; }
      } else if (response.status === 401) {
        error = ['Tên đăng nhập hoặc mật khẩu không đúng.', 'Invalid username or password.'];
      } else if (response.status === 429) {
        error = ['Quá nhiều lần đăng nhập. Vui lòng thử lại sau.', 'Too many login attempts. Please try again later.'];
      } else {
        error = ['Không thể đăng nhập. Vui lòng thử lại.', 'Could not log in. Please try again.'];
      }
    } catch {
      error = ['Không thể kết nối máy chủ. Vui lòng thử lại.', 'Could not connect to the server. Please try again.'];
    } finally {
      busy = false;
    }
  }

  async function changeLanguage(language) {
    const next = normalizeLanguage(language);
    if (!next) return;
    if (!session) {
      if (next === uiLanguage) return;
      uiLanguage = next;
      saveLanguagePreference(next);
      return;
    }
    if (next === session.language) return;
    busy = true;
    error = '';
    try {
      const response = await apiFetch('/api/session/language', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': session.csrf_token },
        body: JSON.stringify({ language: next }),
      });
      if (!response.ok) throw new Error();
      session = { ...session, language: next };
      uiLanguage = next;
      saveLanguagePreference(next);
    } catch {
      error = ['Không thể lưu ngôn ngữ. Vui lòng thử lại.', 'Could not save language. Please try again.'];
    } finally { busy = false; }
  }

  async function logout() {
    busy = true;
    error = '';
    try {
      const response = await logoutFetch();
      if (response.ok) {
        session = null;
        setCsrfToken('');
        users = [];
        roles = [];
        overview = null;
        usersError = '';
        notice = '';
        clearCreateUser();
        clearReset();
        username = '';
        password = '';
        showPassword = false;
      } else {
        error = ['Không thể đăng xuất. Vui lòng thử lại.', 'Could not log out. Please try again.'];
      }
    } catch {
      error = ['Không thể kết nối máy chủ. Vui lòng thử lại.', 'Could not connect to the server. Please try again.'];
    } finally {
      busy = false;
    }
  }

  if (!displayMatch) onMount(loadSession);
</script>

<ConfirmDialog bind:this={confirmDialog} language={activeLanguage} />

<svelte:head><title>{t('Quản lý lịch phòng họp', 'Meeting room schedule management')}</title></svelte:head>

{#if displayMatch}
  <PublicDisplay id={displayMatch[1]} />
{:else if !session}
  <main class="ui-auth-page tw:min-h-[100dvh] tw:grid tw:place-items-center tw:p-[1.5rem] tw:[background:radial-gradient(circle_at_16%_14%,rgba(79,70,229,0.09),transparent_46%),radial-gradient(circle_at_86%_86%,rgba(14,165,233,0.08),transparent_45%),var(--bg-canvas)]">
    <div class="ui-auth-card tw:w-[min(100%,27.5rem)] tw:border tw:border-solid tw:border-[var(--border-subtle)] tw:rounded-[var(--radius-lg)] tw:bg-[var(--bg-surface)] tw:shadow-[var(--shadow-md)]">
      <div class="ui-auth-top tw:flex tw:items-center tw:justify-between tw:gap-[0.75rem] tw:py-[0.65rem] tw:pr-[1.25rem] tw:pl-[1.75rem] tw:rounded-t-[calc(var(--radius-lg)-1px)] tw:rounded-b-none tw:bg-[var(--bg-header)] tw:text-[var(--ink-on-header)] tw:text-[0.85rem]">
        <span class="ui-auth-brand tw:inline-flex tw:items-center tw:gap-[0.65rem] tw:min-w-0 tw:text-[0.75rem] tw:font-bold tw:tracking-[0.12em]">
          <Icon name="brand" class="brand-mark tw:w-[1.25rem] tw:h-[1.25rem] tw:text-[var(--bg-header-accent,#818cf8)]" />
          <span>SCHEDULE DISPLAY</span>
        </span>
        <LanguageMenu
          id="auth-language"
          value={uiLanguage}
          label={t('Ngôn ngữ', 'Language')}
          align="right"
          disabled={busy}
          onchange={changeLanguage}
        />
      </div>
      <div class="ui-auth-body tw:pt-[1.75rem] tw:px-[1.75rem] tw:pb-[2rem]">
        {#if loading}
          <h1 class="tw:mt-0 tw:mr-0 tw:mb-[0.4rem] tw:ml-0 tw:text-[1.6rem] tw:tracking-[-0.025em] tw:text-[var(--ink-primary)] tw:leading-[1.2]">{t('Quản lý lịch phòng họp', 'Meeting room schedule management')}</h1>
          <p class="ui-loading" role="status">
            <span class="ui-spinner" aria-hidden="true"></span>
            <span>{t('Đang kiểm tra phiên đăng nhập…', 'Checking session…')}</span>
          </p>
        {:else if needsSetup}
          <h1 class="tw:mt-0 tw:mr-0 tw:mb-[0.4rem] tw:ml-0 tw:text-[1.6rem] tw:tracking-[-0.025em] tw:text-[var(--ink-primary)] tw:leading-[1.2]">{t('Thiết lập quản trị ban đầu', 'Initial administrator setup')}</h1>
          <p class="ui-auth-subtitle tw:mt-0 tw:mr-0 tw:mb-[1.25rem] tw:ml-0 tw:text-[var(--ink-muted)] tw:text-[0.95rem]">{t('Nhập mã thiết lập một lần từ log máy chủ để tạo tài khoản quản trị đầu tiên.', 'Enter the one-time setup token from server logs to create the first administrator account.')}</p>
          {#if error}<Banner kind="error" text={t(...error)} />{/if}
          <form class="tw:grid tw:gap-[0.55rem] tw:mt-[1rem]" onsubmit={submitSetup}>
            <label class="tw:text-[0.9rem] tw:font-semibold tw:text-[var(--ink-secondary)]" for="setup-token">{t('Mã thiết lập', 'Setup token')}</label>
            <input class="tw:w-full tw:min-h-[2.75rem] tw:py-[0.65rem] tw:px-[0.85rem] tw:border tw:border-solid tw:border-[var(--border-strong)] tw:rounded-[var(--radius-sm)] tw:bg-[var(--bg-surface)] tw:text-[var(--ink-primary)] tw:[font-family:inherit] tw:text-[length:inherit] tw:leading-[inherit] tw:mb-[0.45rem] tw:transition-[border-color] tw:duration-[var(--duration-fast)] tw:ease-[var(--ease-out)] tw:focus:border-[var(--accent)]" id="setup-token" name="token" autocomplete="off" bind:value={setupToken} required maxlength="128" />
            <label class="tw:text-[0.9rem] tw:font-semibold tw:text-[var(--ink-secondary)]" for="setup-username">{t('Tên đăng nhập', 'Username')}</label>
            <input class="tw:w-full tw:min-h-[2.75rem] tw:py-[0.65rem] tw:px-[0.85rem] tw:border tw:border-solid tw:border-[var(--border-strong)] tw:rounded-[var(--radius-sm)] tw:bg-[var(--bg-surface)] tw:text-[var(--ink-primary)] tw:[font-family:inherit] tw:text-[length:inherit] tw:leading-[inherit] tw:mb-[0.45rem] tw:transition-[border-color] tw:duration-[var(--duration-fast)] tw:ease-[var(--ease-out)] tw:focus:border-[var(--accent)]" id="setup-username" name="username" autocomplete="username" bind:value={setupUsername} required maxlength="128" />
            <label class="tw:text-[0.9rem] tw:font-semibold tw:text-[var(--ink-secondary)]" for="setup-password">{t('Mật khẩu', 'Password')}</label>
            <div class="ui-pw-wrap tw:relative tw:flex tw:items-center">
              <input class="tw:w-full tw:min-h-[2.75rem] tw:py-[0.65rem] tw:px-[0.85rem] tw:border tw:border-solid tw:border-[var(--border-strong)] tw:rounded-[var(--radius-sm)] tw:bg-[var(--bg-surface)] tw:text-[var(--ink-primary)] tw:[font-family:inherit] tw:text-[length:inherit] tw:leading-[inherit] tw:mb-[0.45rem] tw:transition-[border-color] tw:duration-[var(--duration-fast)] tw:ease-[var(--ease-out)] tw:focus:border-[var(--accent)]" id="setup-password" name="password" type={showSetupPassword ? 'text' : 'password'} autocomplete="new-password" bind:value={setupPassword} required minlength="12" maxlength="1024" />
              <button type="button" class="ui-pw-toggle tw:absolute tw:right-[0.35rem] tw:inline-flex tw:items-center tw:justify-center tw:rounded-[var(--radius-sm)] tw:cursor-pointer" aria-label={showSetupPassword ? t('Ẩn mật khẩu', 'Hide password') : t('Hiện mật khẩu', 'Show password')} aria-pressed={showSetupPassword} onclick={() => showSetupPassword = !showSetupPassword}>
                <Icon name={showSetupPassword ? 'eye-off' : 'eye'} />
              </button>
            </div>
            <label class="tw:text-[0.9rem] tw:font-semibold tw:text-[var(--ink-secondary)]" for="setup-password-confirm">{t('Xác nhận mật khẩu', 'Confirm password')}</label>
            <input class="tw:w-full tw:min-h-[2.75rem] tw:py-[0.65rem] tw:px-[0.85rem] tw:border tw:border-solid tw:border-[var(--border-strong)] tw:rounded-[var(--radius-sm)] tw:bg-[var(--bg-surface)] tw:text-[var(--ink-primary)] tw:[font-family:inherit] tw:text-[length:inherit] tw:leading-[inherit] tw:mb-[0.45rem] tw:transition-[border-color] tw:duration-[var(--duration-fast)] tw:ease-[var(--ease-out)] tw:focus:border-[var(--accent)]" id="setup-password-confirm" name="password_confirm" type={showSetupPassword ? 'text' : 'password'} autocomplete="new-password" bind:value={setupPasswordConfirm} required minlength="12" maxlength="1024" />
            <button class="tw:w-full tw:min-h-[2.85rem] tw:py-[0.7rem] tw:px-[1rem] tw:rounded-[var(--radius-sm)] tw:[font-family:inherit] tw:text-[length:inherit] tw:leading-[inherit] tw:font-[650] tw:cursor-pointer tw:transition-[background,border-color] tw:duration-[var(--duration-fast)] tw:ease-[var(--ease-out)] tw:mt-[0.45rem] tw:border tw:border-solid tw:border-[var(--accent)] tw:bg-[var(--accent)] tw:text-[var(--ink-on-accent)] tw:hover:not-disabled:bg-[var(--accent-hover)]" type="submit" disabled={busy}>{busy ? t('Đang tạo quản trị viên…', 'Creating administrator…') : t('Tạo quản trị viên', 'Create administrator')}</button>
          </form>
        {:else}
          <h1 class="tw:mt-0 tw:mr-0 tw:mb-[0.4rem] tw:ml-0 tw:text-[1.6rem] tw:tracking-[-0.025em] tw:text-[var(--ink-primary)] tw:leading-[1.2]">{t('Đăng nhập quản trị', 'Administrator login')}</h1>
          <p class="ui-auth-subtitle tw:mt-0 tw:mr-0 tw:mb-[1.25rem] tw:ml-0 tw:text-[var(--ink-muted)] tw:text-[0.95rem]">{t('Đăng nhập để quản lý lịch phòng họp.', 'Sign in to manage room schedules.')}</p>
          {#if setupNotice}<Banner kind="success" text={t(...setupNotice)} />{/if}
          {#if error}<Banner kind="error" text={t(...error)} />{/if}
          <form class="tw:grid tw:gap-[0.55rem] tw:mt-[1rem]" onsubmit={login}>
            <label class="tw:text-[0.9rem] tw:font-semibold tw:text-[var(--ink-secondary)]" for="username">{t('Tên đăng nhập', 'Username')}</label>
            <input class="tw:w-full tw:min-h-[2.75rem] tw:py-[0.65rem] tw:px-[0.85rem] tw:border tw:border-solid tw:border-[var(--border-strong)] tw:rounded-[var(--radius-sm)] tw:bg-[var(--bg-surface)] tw:text-[var(--ink-primary)] tw:[font-family:inherit] tw:text-[length:inherit] tw:leading-[inherit] tw:mb-[0.45rem] tw:transition-[border-color] tw:duration-[var(--duration-fast)] tw:ease-[var(--ease-out)] tw:focus:border-[var(--accent)]" id="username" name="username" autocomplete="username" bind:value={username} required maxlength="128" />
            <label class="tw:text-[0.9rem] tw:font-semibold tw:text-[var(--ink-secondary)]" for="password">{t('Mật khẩu', 'Password')}</label>
            <div class="ui-pw-wrap tw:relative tw:flex tw:items-center">
              <input class="tw:w-full tw:min-h-[2.75rem] tw:py-[0.65rem] tw:px-[0.85rem] tw:border tw:border-solid tw:border-[var(--border-strong)] tw:rounded-[var(--radius-sm)] tw:bg-[var(--bg-surface)] tw:text-[var(--ink-primary)] tw:[font-family:inherit] tw:text-[length:inherit] tw:leading-[inherit] tw:mb-[0.45rem] tw:transition-[border-color] tw:duration-[var(--duration-fast)] tw:ease-[var(--ease-out)] tw:focus:border-[var(--accent)]" id="password" name="password" type={showPassword ? 'text' : 'password'} autocomplete="current-password" bind:value={password} required maxlength="1024" />
              <button type="button" class="ui-pw-toggle tw:absolute tw:right-[0.35rem] tw:inline-flex tw:items-center tw:justify-center tw:rounded-[var(--radius-sm)] tw:cursor-pointer" aria-label={showPassword ? t('Ẩn mật khẩu', 'Hide password') : t('Hiện mật khẩu', 'Show password')} aria-pressed={showPassword} onclick={() => showPassword = !showPassword}>
                <Icon name={showPassword ? 'eye-off' : 'eye'} />
              </button>
            </div>
            <button class="tw:w-full tw:min-h-[2.85rem] tw:py-[0.7rem] tw:px-[1rem] tw:rounded-[var(--radius-sm)] tw:[font-family:inherit] tw:text-[length:inherit] tw:leading-[inherit] tw:font-[650] tw:cursor-pointer tw:transition-[background,border-color] tw:duration-[var(--duration-fast)] tw:ease-[var(--ease-out)] tw:mt-[0.45rem] tw:border tw:border-solid tw:border-[var(--accent)] tw:bg-[var(--accent)] tw:text-[var(--ink-on-accent)] tw:hover:not-disabled:bg-[var(--accent-hover)]" type="submit" disabled={busy}>{busy ? t('Đang đăng nhập…', 'Signing in…') : t('Đăng nhập', 'Sign in')}</button>
          </form>
          {#if error}
            <button class="ui-auth-retry tw:w-full tw:min-h-[2.85rem] tw:py-[0.7rem] tw:px-[1rem] tw:rounded-[var(--radius-sm)] tw:[font-family:inherit] tw:text-[length:inherit] tw:leading-[inherit] tw:font-[650] tw:cursor-pointer tw:transition-[background,border-color] tw:duration-[var(--duration-fast)] tw:ease-[var(--ease-out)] tw:mt-[0.75rem] tw:border tw:border-solid tw:border-[var(--border-strong)] tw:bg-transparent tw:text-[var(--accent)] tw:hover:not-disabled:bg-[var(--bg-subtle)]" type="button" onclick={loadSession}>{t('Kiểm tra kết nối', 'Check connection')}</button>
          {/if}
        {/if}
      </div>
    </div>
  </main>
{:else if editorId !== null}
  {#key `${editorId}:${session.username}`}
    <DisplayEditorPage id={editorId} {session} {canReadRooms} {canManageDisplays} onguard={(dirty, saving) => { editorGuard = dirty; editorSaving = saving; }} onback={() => { if (!editorSaving) window.location.assign('/#devices'); }} />
  {/key}
{:else}
  <main class="dashboard tw:w-full tw:min-h-[100dvh] tw:bg-[var(--bg-canvas)]">
    <div class="topbar tw:bg-[var(--bg-header)] tw:text-[var(--ink-on-header)] tw:border-0 tw:border-b tw:border-solid tw:border-[rgba(255,255,255,0.08)]">
      <div class="topbar-inner tw:w-[min(100%-1.5rem,78rem)] tw:min-[761px]:w-[min(100%-3rem,78rem)] tw:mx-auto tw:min-h-[3.75rem] tw:py-[0.5rem] tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-[0.85rem]">
        <p class="eyebrow tw:m-0 tw:flex tw:items-center tw:gap-[0.65rem] tw:text-[0.75rem] tw:font-bold tw:tracking-[0.12em] tw:text-[var(--ink-on-header)]">
          <Icon name="brand" class="brand-mark tw:w-[1.25rem] tw:h-[1.25rem] tw:text-[var(--bg-header-accent,#818cf8)]" />
          <span>SCHEDULE DISPLAY</span>
          <span class="eyebrow-line tw:w-[1.25rem] tw:h-px tw:bg-[rgba(241,245,249,0.3)]" aria-hidden="true"></span>
          <span class="eyebrow-sub tw:text-[rgba(241,245,249,0.78)]">{t('KHÔNG GIAN LÀM VIỆC', 'WORKSPACE')}</span>
        </p>
        <div class="account-bar tw:flex tw:flex-wrap tw:items-center tw:gap-[0.6rem] tw:text-[0.85rem]">
          <span class="account-chip tw:inline-flex tw:items-center tw:gap-[0.45rem] tw:py-[0.35rem] tw:px-[0.75rem] tw:rounded-[var(--radius-pill)] tw:bg-[rgba(255,255,255,0.1)] tw:text-[var(--ink-on-header)] tw:font-semibold">
            <Icon name="user" />
            {#if session.display_name}
              <span class="account-name">{session.display_name}</span>
              <span class="account-username tw:font-normal tw:opacity-80">({session.username})</span>
            {:else}
              <span class="account-name">{session.username}</span>
            {/if}
          </span>
          <LanguageMenu
            id="account-language"
            value={session.language}
            label={t('Ngôn ngữ', 'Language')}
            disabled={busy}
            onchange={changeLanguage}
          />
          <button class="topbar-logout tw:inline-flex tw:items-center tw:gap-[0.4rem] tw:min-h-[2.35rem] tw:py-[0.35rem] tw:px-[0.8rem] tw:border tw:border-solid tw:border-[rgba(255,255,255,0.26)] tw:rounded-[var(--radius-sm)] tw:bg-transparent tw:text-[var(--ink-on-header)] tw:text-[length:inherit] tw:leading-[inherit] tw:[font-family:inherit] tw:font-semibold tw:cursor-pointer tw:transition-[background] tw:duration-[var(--duration-fast)] tw:ease-[var(--ease-out)] tw:hover:not-disabled:bg-[var(--bg-header-hover)]" type="button" onclick={logout} disabled={busy}>
            <Icon name="logout" />
            <span>{t('Đăng xuất', 'Log out')}</span>
          </button>
        </div>
      </div>
    </div>

    <h1 class="sr-only">{t('Lịch phòng họp', 'Meeting rooms')}</h1>

    <nav class="workspace-nav tw:w-[min(100%-1.5rem,78rem)] tw:min-[761px]:w-[min(100%-3rem,78rem)] tw:mx-auto tw:flex tw:gap-[0.35rem] tw:overflow-x-auto tw:pt-[0.25rem] tw:border-0 tw:border-b tw:border-solid tw:border-[var(--border-subtle)]" aria-label={t('Điều hướng quản trị', 'Workspace navigation')}>
      {#if canReadBookings}<a href="#bookings" aria-current={activeView === 'bookings' ? 'page' : undefined}><Icon name="calendar" /><span>{t('Lịch phòng', 'Bookings')}</span></a>{/if}
      {#if canReadRooms}<a href="#rooms" aria-current={activeView === 'rooms' ? 'page' : undefined}><Icon name="rooms" /><span>{t('Phòng', 'Rooms')}</span></a>{/if}
      {#if canReadDevices}<a href="#devices" aria-current={activeView === 'devices' ? 'page' : undefined}><Icon name="monitor" /><span>{t('Thiết bị', 'Devices')}</span></a>{/if}
      {#if hasAnyWorkspaceRead}<a href="#overview" aria-current={activeView === 'overview' ? 'page' : undefined}><Icon name="overview" /><span>{t('Tổng quan', 'Overview')}</span></a>{/if}
      {#if session.is_admin}<a href="#users" aria-current={activeView === 'users' ? 'page' : undefined}><Icon name="users" /><span>{t('Tài khoản', 'Accounts')}</span></a>{/if}
      {#if session.is_admin}<a href="#roles" aria-current={activeView === 'roles' ? 'page' : undefined}><Icon name="shield" /><span>{t('Vai trò', 'Roles')}</span></a>{/if}
      {#if session.is_admin}<a href="#token-lifetime" aria-current={activeView === 'token-lifetime' ? 'page' : undefined}><Icon name="clock" /><span>{t('Thời hạn token', 'Token lifetime')}</span></a>{/if}
      {#if session.is_admin}<a href="#database-pool" aria-current={activeView === 'database-pool' ? 'page' : undefined}><Icon name="database" /><span>{t('Pool cơ sở dữ liệu', 'Database pool')}</span></a>{/if}
    </nav>

    {#if error}
      <div class="workspace-alert tw:w-[min(100%-1.5rem,78rem)] tw:min-[761px]:w-[min(100%-3rem,78rem)] tw:mx-auto tw:pt-[0.75rem]">
        <Banner kind="error" class="header-alert tw:m-0!" text={t(...error)} />
      </div>
    {/if}

    <div class="workspace-content tw:w-[min(100%-1.5rem,78rem)] tw:min-[761px]:w-[min(100%-3rem,78rem)] tw:mx-auto tw:pt-[1.15rem] tw:pb-[4rem]">
      {#if !activeView}
        <div class="ui-empty">
          <strong>{t('Tài khoản chưa được cấp quyền xem mục nào.', 'Your account does not have permission to view any sections.')}</strong>
          <p>{t('Liên hệ quản trị viên hệ thống để được cấp vai trò phù hợp.', 'Contact a system administrator to assign an appropriate role.')}</p>
        </div>
      {/if}

      {#if hasAnyWorkspaceRead && activeView === 'overview'}
        <section class="overview" aria-labelledby="overview-heading">
          <div class="section-head">
            <div>
              <p class="section-kicker">{t('KHÔNG GIAN CỦA BẠN', 'YOUR WORKSPACE')}</p>
              <h2 id="overview-heading">{t('Tổng quan', 'Overview')}</h2>
              <p>{t('Theo dõi phòng, lịch và thiết bị từ một nơi.', 'Keep track of rooms, bookings, and devices in one place.')}</p>
            </div>
            <button class="secondary" type="button" onclick={loadOverview} disabled={overviewLoading}>
              <Icon name="refresh" class={overviewLoading ? 'spin' : ''} />
              <span>{t('Làm mới', 'Refresh')}</span>
            </button>
          </div>

          {#if overviewLoading && !overview}
            <p role="status" class="ui-loading overview-status tw:mt-[1.25rem]">
              <span class="ui-spinner" aria-hidden="true"></span>
              <span>{t('Đang tải tổng quan…', 'Loading overview…')}</span>
            </p>
            <div class="overview-grid tw:grid tw:grid-cols-1 tw:min-[901px]:grid-cols-3 tw:gap-[1rem] tw:my-[1.5rem] tw:mx-0" aria-hidden="true">
              <div class="skeleton-card tw:h-[11.5rem] tw:rounded-[var(--radius-md)]"></div>
              <div class="skeleton-card tw:h-[11.5rem] tw:rounded-[var(--radius-md)]"></div>
              <div class="skeleton-card tw:h-[11.5rem] tw:rounded-[var(--radius-md)]"></div>
            </div>
          {:else if overviewLoading}
            <p role="status" class="sr-only">{t('Đang tải tổng quan…', 'Loading overview…')}</p>
          {/if}

          {#if overviewError}
            <Banner kind="error" text={t('Không thể tải tổng quan. Vui lòng thử lại.', 'Could not load the overview. Please try again.')} />
          {/if}

          {#if overview && !overviewError}
            <div class="overview-grid tw:grid tw:grid-cols-1 tw:min-[901px]:grid-cols-3 tw:gap-[1rem] tw:my-[1.5rem] tw:mx-0">
              {#if canReadRooms && overview.rooms}
                <article class="kpi-card tw:flex tw:flex-col tw:py-[1.35rem] tw:px-[1.4rem] tw:bg-[var(--bg-subtle)] tw:border tw:border-solid tw:border-[var(--border-subtle)] tw:rounded-[var(--radius-md)] tw:transition-[transform,box-shadow,border-color] tw:duration-[var(--duration-fast)] tw:ease-[var(--ease-out)] tw:hover:-translate-y-[2px] tw:hover:shadow-[var(--shadow-sm)] tw:hover:border-[var(--accent-border)]">
                  <div class="kpi-top tw:flex tw:items-center tw:justify-between tw:gap-[0.5rem]">
                    <p class="overview-label tw:m-0 tw:text-[0.72rem] tw:font-bold tw:tracking-[0.1em]">{t('PHÒNG HOẠT ĐỘNG', 'ACTIVE ROOMS')}</p>
                    <span class="kpi-icon tw:inline-flex tw:items-center tw:justify-center tw:w-[2.1rem] tw:h-[2.1rem] tw:rounded-[var(--radius-sm)] tw:bg-[var(--accent-soft)] tw:text-[var(--accent)]" aria-hidden="true"><Icon name="rooms" /></span>
                  </div>
                  <strong class="tw:block tw:mt-[0.75rem] tw:text-[2.6rem] tw:font-[750] tw:leading-[1.05] tw:tracking-[-0.03em] tw:text-[var(--ink-primary)] tw:[font-variant-numeric:tabular-nums]">{overview.rooms.filter(room => room.active).length}</strong>
                  <p class="tw:mt-[0.45rem] tw:mr-0 tw:mb-[1.15rem] tw:ml-0 tw:text-[0.9rem]">{t('Phòng sẵn sàng quản lý', 'Rooms available to manage')}</p>
                  <a class="tw:mt-auto tw:inline-flex tw:items-center tw:gap-[0.35rem] tw:text-[var(--accent)] tw:text-[0.92rem] tw:font-bold tw:no-underline tw:hover:underline" href="#rooms">{t('Quản lý phòng', 'Manage rooms')} <span aria-hidden="true">→</span></a>
                </article>
              {/if}

              {#if canReadBookings && overview.bookings && overview.series}
                <article class="kpi-card tw:flex tw:flex-col tw:py-[1.35rem] tw:px-[1.4rem] tw:bg-[var(--bg-subtle)] tw:border tw:border-solid tw:border-[var(--border-subtle)] tw:rounded-[var(--radius-md)] tw:transition-[transform,box-shadow,border-color] tw:duration-[var(--duration-fast)] tw:ease-[var(--ease-out)] tw:hover:-translate-y-[2px] tw:hover:shadow-[var(--shadow-sm)] tw:hover:border-[var(--accent-border)]">
                  <div class="kpi-top tw:flex tw:items-center tw:justify-between tw:gap-[0.5rem]">
                    <p class="overview-label tw:m-0 tw:text-[0.72rem] tw:font-bold tw:tracking-[0.1em]">{t('LỊCH SẮP TỚI', 'UPCOMING BOOKINGS')}</p>
                    <span class="kpi-icon tw:inline-flex tw:items-center tw:justify-center tw:w-[2.1rem] tw:h-[2.1rem] tw:rounded-[var(--radius-sm)] tw:bg-[var(--accent-soft)] tw:text-[var(--accent)]" aria-hidden="true"><Icon name="calendar" /></span>
                  </div>
                  <strong class="tw:block tw:mt-[0.75rem] tw:text-[2.6rem] tw:font-[750] tw:leading-[1.05] tw:tracking-[-0.03em] tw:text-[var(--ink-primary)] tw:[font-variant-numeric:tabular-nums]">{scheduleCounts.upcoming}</strong>
                  <p class="tw:mt-[0.45rem] tw:mr-0 tw:mb-[1.15rem] tw:ml-0 tw:text-[0.9rem]">
                    {#if scheduleCounts.live > 0}
                      {scheduleCounts.live} {t('đang diễn ra', 'happening now')} · {t('Lịch chưa bắt đầu', 'Bookings yet to start')}
                    {:else}
                      {t('Lịch chưa bắt đầu', 'Bookings yet to start')}
                    {/if}
                  </p>
                  <a class="tw:mt-auto tw:inline-flex tw:items-center tw:gap-[0.35rem] tw:text-[var(--accent)] tw:text-[0.92rem] tw:font-bold tw:no-underline tw:hover:underline" href="#bookings">{t('Xem lịch phòng', 'View bookings')} <span aria-hidden="true">→</span></a>
                </article>
              {/if}

              {#if canReadDevices && overview.devices}
                <article class="kpi-card tw:flex tw:flex-col tw:py-[1.35rem] tw:px-[1.4rem] tw:bg-[var(--bg-subtle)] tw:border tw:border-solid tw:border-[var(--border-subtle)] tw:rounded-[var(--radius-md)] tw:transition-[transform,box-shadow,border-color] tw:duration-[var(--duration-fast)] tw:ease-[var(--ease-out)] tw:hover:-translate-y-[2px] tw:hover:shadow-[var(--shadow-sm)] tw:hover:border-[var(--accent-border)]">
                  <div class="kpi-top tw:flex tw:items-center tw:justify-between tw:gap-[0.5rem]">
                    <p class="overview-label tw:m-0 tw:text-[0.72rem] tw:font-bold tw:tracking-[0.1em]">{t('THIẾT BỊ HOẠT ĐỘNG', 'ACTIVE DEVICES')}</p>
                    <span class="kpi-icon tw:inline-flex tw:items-center tw:justify-center tw:w-[2.1rem] tw:h-[2.1rem] tw:rounded-[var(--radius-sm)] tw:bg-[var(--accent-soft)] tw:text-[var(--accent)]" aria-hidden="true"><Icon name="monitor" /></span>
                  </div>
                  <strong class="tw:block tw:mt-[0.75rem] tw:text-[2.6rem] tw:font-[750] tw:leading-[1.05] tw:tracking-[-0.03em] tw:text-[var(--ink-primary)] tw:[font-variant-numeric:tabular-nums]">{overview.devices.filter(device => !device.revoked).length}</strong>
                  <p class="tw:mt-[0.45rem] tw:mr-0 tw:mb-[1.15rem] tw:ml-0 tw:text-[0.9rem]">{t('Thiết bị chưa bị thu hồi', 'Devices not revoked')}</p>
                  <a class="tw:mt-auto tw:inline-flex tw:items-center tw:gap-[0.35rem] tw:text-[var(--accent)] tw:text-[0.92rem] tw:font-bold tw:no-underline tw:hover:underline" href="#devices">{t('Quản lý thiết bị', 'Manage devices')} <span aria-hidden="true">→</span></a>
                </article>
              {/if}
            </div>

            {#if canManageBookings || canManageRooms}
              {@const hasActiveRooms = overview.rooms ? overview.rooms.some(room => room.active) : true}
              <div class="overview-next tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-[1rem] tw:py-[1.35rem] tw:px-[1.5rem] tw:border tw:border-solid tw:border-[var(--accent-border)] tw:bg-[var(--accent-soft)] tw:rounded-[var(--radius-md)]">
                <div>
                  <h3 class="tw:m-0">{t('Bắt đầu từ đâu?', 'Where to start?')}</h3>
                  <p class="tw:mt-[0.25rem] tw:mr-0 tw:mb-0 tw:ml-0">{hasActiveRooms ? t('Tạo lịch cho phòng hoặc thiết lập màn hình hiển thị.', 'Create a booking or set up a room display.') : t('Tạo phòng đầu tiên, sau đó thêm lịch và thiết bị hiển thị.', 'Create your first room, then add bookings and displays.')}</p>
                </div>
                {#if canManageBookings && hasActiveRooms}
                  <a class="overview-action tw:inline-flex tw:items-center tw:gap-[0.45rem] tw:min-h-[2.75rem] tw:py-[0.6rem] tw:px-[1.15rem] tw:rounded-[var(--radius-sm)] tw:bg-[var(--accent)] tw:text-[var(--ink-on-accent)] tw:font-[650] tw:no-underline tw:transition-[background] tw:duration-[var(--duration-fast)] tw:ease-[var(--ease-out)] tw:hover:bg-[var(--accent-hover)]" href="#bookings/new">
                    <span>{t('Tạo lịch', 'Create booking')}</span>
                    <span aria-hidden="true">→</span>
                  </a>
                {:else if canManageRooms}
                  <a class="overview-action tw:inline-flex tw:items-center tw:gap-[0.45rem] tw:min-h-[2.75rem] tw:py-[0.6rem] tw:px-[1.15rem] tw:rounded-[var(--radius-sm)] tw:bg-[var(--accent)] tw:text-[var(--ink-on-accent)] tw:font-[650] tw:no-underline tw:transition-[background] tw:duration-[var(--duration-fast)] tw:ease-[var(--ease-out)] tw:hover:bg-[var(--accent-hover)]" href="#rooms">
                    <span>{t('Tạo phòng', 'Create room')}</span>
                    <span aria-hidden="true">→</span>
                  </a>
                {/if}
              </div>
            {/if}
          {/if}
        </section>
      {/if}

      {#if canReadRooms}
        <div class="view" hidden={activeView !== 'rooms'}><Rooms csrf={session.csrf_token} language={session.language} canManage={canManageRooms} /></div>
      {/if}
      {#if canReadBookings}
        <div class="view" hidden={activeView !== 'bookings'}><Bookings csrf={session.csrf_token} language={session.language} defaultOrganizer={session.display_name || session.username} canReadRooms={canReadRooms} canManage={canManageBookings} canReadAlerts={canReadAlerts} canAckAlerts={canAckAlerts} /></div>
      {/if}
      {#if canReadDevices}
        <div class="view" hidden={activeView !== 'devices'}><Devices csrf={session.csrf_token} language={session.language} isAdmin={session.is_admin} canReadRooms={canReadRooms} canManageDevices={canManageDevices} canManageDisplays={canManageDisplays} /></div>
      {/if}

      {#if session.is_admin && activeView === 'roles'}
        <Roles csrf={session.csrf_token} language={session.language} />
      {/if}

      {#if session.is_admin && activeView === 'database-pool'}
        <DatabaseStats language={session.language} />
      {/if}

      {#if session.is_admin && activeView === 'token-lifetime'}
        <section class="token-lifetime" aria-labelledby="token-lifetime-heading">
          <div class="section-head">
            <div>
              <p class="section-kicker">{t('BẢO MẬT PHIÊN', 'SESSION SECURITY')}</p>
              <h2 id="token-lifetime-heading">{t('Thời hạn token', 'Token lifetime')}</h2>
              <p>{t('Thay đổi chỉ áp dụng cho token được cấp mới.', 'Changes apply only to newly issued tokens.')}</p>
            </div>
          </div>
          {#if tokenLifetimeError}<Banner kind="error" text={t(...tokenLifetimeError)} />{/if}
          {#if tokenLifetimeNotice}<Banner kind="success" text={t(...tokenLifetimeNotice)} />{/if}
          {#if tokenLifetimeLoading}
            <p role="status" class="ui-loading">
              <span class="ui-spinner" aria-hidden="true"></span>
              <span>{t('Đang tải cấu hình…', 'Loading settings…')}</span>
            </p>
          {:else}
            <div class="ui-view-body">
              <form class="ui-card token-lifetime-form" onsubmit={saveTokenLifetime}>
                <label for="access-minutes">{t('Access token', 'Access token')} ({t('phút', 'minutes')}) <small>{t('Từ 1 đến 10080 phút.', 'Range: 1–10080 minutes.')}</small></label>
                <input id="access-minutes" type="number" min="1" max="10080" step="1" required bind:value={tokenLifetime.access_minutes} />
                <label for="refresh-hours">{t('Refresh token', 'Refresh token')} ({t('giờ', 'hours')}) <small>{t('Từ 1 đến 720 giờ và phải dài hơn access token.', 'Range: 1–720 hours, longer than access token.')}</small></label>
                <input id="refresh-hours" type="number" min="1" max="720" step="1" required bind:value={tokenLifetime.refresh_hours} />
                <div class="ui-form-actions">
                  <button type="submit" disabled={tokenLifetimeSaving}>{tokenLifetimeSaving ? t('Đang lưu…', 'Saving…') : t('Lưu cấu hình', 'Save settings')}</button>
                </div>
              </form>
            </div>
          {/if}
        </section>
      {/if}

      {#if session.is_admin}
        <Modal open={ldapModalOpen} title={t('Cấu hình LDAP', 'LDAP settings')} {busy} closeLabel={t('Đóng', 'Close')} onclose={closeLDAPModal}>
          <p>{t('Cấu hình đăng nhập Active Directory qua LDAP hoặc LDAPS.', 'Configure Active Directory sign-in over LDAP or LDAPS.')}</p>
          {#if ldapError}<Banner kind="error" text={t(...ldapError)} />{/if}
          {#if ldapNotice}<Banner kind="success" text={t(...ldapNotice)} />{/if}
          {#if ldapLoading}<p role="status">{t('Đang tải cấu hình LDAP…', 'Loading LDAP settings…')}</p>{:else}
            <form class="ui-form" onsubmit={saveLDAP}>
              <label>{t('URL LDAPS', 'LDAPS URL')}<input type="url" bind:value={ldap.url} placeholder="ldaps://directory.example:636" required /></label>
              <label>{t('Bind DN', 'Bind DN')}<input bind:value={ldap.bind_dn} required /></label>
              <label>{t('Base DN', 'Base DN')}<input bind:value={ldap.base_dn} required /></label>
              <label>{t('Mật khẩu tài khoản dịch vụ', 'Directory service password')}<input type="password" bind:value={ldap.bind_password} autocomplete="new-password" placeholder={ldapConfigured ? t('Để trống để giữ mật khẩu hiện tại', 'Leave blank to keep current password') : ''} required={!ldapConfigured} /></label>
              <p>{ldapConfigured ? t('Đã cấu hình. Mật khẩu không được hiển thị.', 'Configured. Password is never displayed.') : t('Chưa cấu hình LDAP.', 'LDAP is not configured.')}</p>
              {#if ldap.url.toLowerCase().startsWith('ldap://')}<p role="alert">{t('Cảnh báo: LDAP không mã hóa. Mật khẩu dịch vụ và người dùng có thể bị lộ trên mạng.', 'Warning: LDAP is unencrypted. Service and user passwords may be exposed on the network.')}</p>{/if}
              <button type="button" disabled={busy} onclick={testLDAP}>{t('Kiểm tra kết nối', 'Test connection')}</button>
              <button type="submit" disabled={busy}>{t('Lưu cấu hình', 'Save settings')}</button>
            </form>
          {/if}
        </Modal>
      {/if}

      {#if session.is_admin}
      <section hidden={activeView !== 'users'} aria-labelledby="users-heading">
        <div class="section-head">
          <div>
            <p class="section-kicker">{t('TRUY CẬP HỆ THỐNG', 'ACCESS CONTROL')}</p>
            <h2 id="users-heading">{t('Quản lý tài khoản', 'Account management')}</h2>
            <p>{t('Quản lý quyền truy cập và mật khẩu đăng nhập.', 'Manage access and login passwords.')}</p>
          </div>
          <div class="section-actions">
            <button class="secondary" type="button" disabled={busy} onclick={openLDAPModal}>{t('Cấu hình LDAP', 'LDAP settings')}</button>
            <button type="button" disabled={busy} onclick={openCreateUser}>
              <Icon name="plus" />
              <span>{t('Tạo tài khoản', 'Create account')}</span>
            </button>
          </div>
        </div>

        {#if usersError}<Banner kind="error" text={t(...usersError)} />{/if}
        {#if notice}<Banner kind="success" text={t(...notice)} />{/if}

        <div class="ui-view-body">
          <h3>{t('Danh sách tài khoản', 'Accounts')}</h3>
          {#if usersLoading}
            <p role="status" class="ui-loading">
              <span class="ui-spinner" aria-hidden="true"></span>
              <span>{t('Đang tải danh sách tài khoản…', 'Loading accounts…')}</span>
            </p>
          {:else if usersError && users.length === 0}
            <button class="secondary" type="button" onclick={loadUsers}>{t('Thử tải lại', 'Retry')}</button>
          {:else if users.length === 0}
            <div class="ui-empty"><p>{t('Chưa có tài khoản nào.', 'No accounts yet.')}</p></div>
          {:else}
            <ul class="ui-card-list">
              {#each users as user (user.id)}
                <li class="ui-card user-card tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-[0.85rem]" class:is-editing={resetUser?.id === user.id}>
                  <div class="user-identity tw:flex tw:items-center tw:gap-[0.85rem] tw:min-w-0">
                    <span class="user-avatar tw:w-[2.5rem] tw:h-[2.5rem] tw:rounded-full tw:grid tw:place-items-center tw:bg-[var(--accent-soft)] tw:text-[var(--accent)] tw:font-[750] tw:text-[1rem] tw:shrink-0" aria-hidden="true">{(user.display_name || user.username).slice(0, 1).toUpperCase()}</span>
                    <div>
                      <div class="user-name-row tw:flex tw:flex-wrap tw:items-center tw:gap-[0.45rem] tw:mb-[0.25rem]">
                        {#if user.display_name}
                          <strong>{user.display_name}</strong>
                          <span class="user-username tw:text-[0.9em] tw:text-[var(--ink-secondary)]">({user.username})</span>
                        {:else}
                          <strong>{user.username}</strong>
                        {/if}
                        {#if user.username === session.username}
                          <span class="ui-pill ui-pill--neutral">{t('Bạn', 'You')}</span>
                        {/if}
                        {#if user.is_admin}
                          <span class="ui-pill ui-pill--accent">{t('Quản trị hệ thống', 'System admin')}</span>
                        {:else}
                          <span class="ui-pill ui-pill--neutral">{user.role_name || 'Viewer'}</span>
                        {/if}
                      </div>
                      <span class={user.active ? 'ui-pill ui-pill--success' : 'ui-pill ui-pill--neutral'}>
                        {user.active ? t('Đang hoạt động', 'Active') : t('Đã vô hiệu hóa', 'Disabled')}
                      </span>
                    </div>
                  </div>
                  {#if !user.is_admin && roles.length > 0}
                    <label class="user-role-control tw:inline-flex tw:items-center tw:gap-[0.45rem]">
                      <span>{t('Vai trò', 'Role')}</span>
                      <select
                        class="tw:border tw:border-solid tw:border-[var(--border-strong)] tw:rounded-[var(--radius-sm)] tw:bg-[var(--bg-surface)] tw:text-[var(--ink-primary)] tw:[font-family:inherit] tw:text-[length:inherit] tw:leading-[inherit]"
                        aria-label={`${t('Vai trò cho', 'Role for')} ${user.username}`}
                        value={user.role_id}
                        disabled={busy}
                        onchange={(e) => assignUserRole(user, e.currentTarget.value)}
                      >
                        {#each roles as role (role.id)}
                          <option value={role.id}>{role.name}</option>
                        {/each}
                      </select>
                    </label>
                  {/if}
                  {#if user.ldap}
                    <span class="ui-pill ui-pill--neutral">LDAP</span>
                    <button class="secondary" type="button" disabled={busy} onclick={() => toggleLDAPAdmin(user)}>{user.is_admin ? t('Thu hồi quyền quản trị', 'Revoke admin') : t('Cấp quyền quản trị', 'Grant admin')}</button>
                  {/if}
                  {#if user.active && !user.ldap}
                    <div class="actions tw:flex tw:flex-wrap tw:gap-[0.5rem]">
                      <button class="secondary" type="button" disabled={busy} aria-label={`${t('Đặt lại mật khẩu cho', 'Reset password for')} ${user.username}`} onclick={() => openResetPassword(user)}>{t('Đặt lại mật khẩu', 'Reset password')}</button>
                      <button class="danger" type="button" disabled={busy} aria-label={`${t('Vô hiệu hóa', 'Disable')} ${user.username}`} onclick={() => disableUser(user)}>{t('Vô hiệu hóa', 'Disable')}</button>
                    </div>
                  {/if}
                </li>
              {/each}
            </ul>
          {/if}
        </div>

        <Modal
          open={createUserModalOpen}
          title={t('Tạo tài khoản', 'Create account')}
          {busy}
          closeLabel={t('Đóng', 'Close')}
          onclose={closeCreateUserModal}
        >
          {#if createUserError}<Banner kind="error" text={t(...createUserError)} />{/if}
          <form onsubmit={createUser}>
            <label for="new-username">{t('Tên đăng nhập', 'Username')}</label>
            <input id="new-username" name="new-username" autocomplete="off" bind:value={newUsername} required maxlength="128" />
            <label for="new-password">{t('Mật khẩu', 'Password')}</label>
            <div class="ui-pw-wrap tw:relative tw:flex tw:items-center">
              <input id="new-password" name="new-password" type={showNewPassword ? 'text' : 'password'} autocomplete="new-password" bind:value={newPassword} required maxlength="1024" />
              <button type="button" class="ui-pw-toggle tw:absolute tw:right-[0.35rem] tw:inline-flex tw:items-center tw:justify-center tw:rounded-[var(--radius-sm)] tw:cursor-pointer" aria-label={showNewPassword ? t('Ẩn mật khẩu', 'Hide password') : t('Hiện mật khẩu', 'Show password')} aria-pressed={showNewPassword} onclick={() => showNewPassword = !showNewPassword}>
                <Icon name={showNewPassword ? 'eye-off' : 'eye'} />
              </button>
            </div>
            <div class="ui-form-actions">
              <button type="submit" disabled={busy}>{t('Tạo tài khoản', 'Create account')}</button>
              <button class="secondary" type="button" disabled={busy} onclick={closeCreateUserModal}>{t('Hủy', 'Cancel')}</button>
            </div>
          </form>
        </Modal>

        <Modal
          open={resetUser !== null}
          title={resetUser ? `${t('Đặt lại mật khẩu cho', 'Reset password for')} ${resetUser.username}` : ''}
          {busy}
          closeLabel={t('Đóng', 'Close')}
          onclose={cancelReset}
        >
          {#if resetPasswordError}<Banner kind="error" text={t(...resetPasswordError)} />{/if}
          <form onsubmit={changePassword}>
            <label for="reset-password">{t('Mật khẩu mới', 'New password')}</label>
            <div class="ui-pw-wrap tw:relative tw:flex tw:items-center">
              <input id="reset-password" name="new-password" type={showResetPassword ? 'text' : 'password'} autocomplete="new-password" bind:value={resetPassword} required maxlength="1024" />
              <button type="button" class="ui-pw-toggle tw:absolute tw:right-[0.35rem] tw:inline-flex tw:items-center tw:justify-center tw:rounded-[var(--radius-sm)] tw:cursor-pointer" aria-label={showResetPassword ? t('Ẩn mật khẩu', 'Hide password') : t('Hiện mật khẩu', 'Show password')} aria-pressed={showResetPassword} onclick={() => showResetPassword = !showResetPassword}>
                <Icon name={showResetPassword ? 'eye-off' : 'eye'} />
              </button>
            </div>
            <div class="ui-form-actions">
              <button type="submit" disabled={busy}>{t('Lưu mật khẩu', 'Save password')}</button>
              <button class="secondary" type="button" disabled={busy} onclick={cancelReset}>{t('Hủy', 'Cancel')}</button>
            </div>
          </form>
        </Modal>
      </section>
      {/if}
    </div>
  </main>
{/if}

<style>
  .workspace-nav a {
    display: inline-flex;
    align-items: center;
    gap: 0.5rem;
    color: var(--ink-muted);
    text-decoration: none;
    white-space: nowrap;
    padding: 0.85rem 1.1rem;
    min-height: 2.75rem;
    font-size: 0.94rem;
    font-weight: 650;
    border-bottom: 3px solid transparent;
    border-radius: var(--radius-sm) var(--radius-sm) 0 0;
    transition: color var(--duration-fast) var(--ease-out), background var(--duration-fast) var(--ease-out), border-color var(--duration-fast) var(--ease-out);
  }

  .workspace-nav a:hover {
    color: var(--ink-primary);
    background: color-mix(in srgb, var(--accent) 6%, transparent);
  }

  .workspace-nav a[aria-current='page'] {
    color: var(--accent);
    border-bottom-color: var(--accent);
    background: var(--bg-surface);
  }

  .view[hidden],
  .workspace-content > section[hidden] {
    display: none;
  }

  /* Unlayered .workspace-content p in styles.css wins over @layer utilities until T16 */
  .overview-label,
  .kpi-card p:not(.overview-label) {
    color: var(--ink-muted);
  }

  .skeleton-card {
    background: linear-gradient(90deg, var(--bg-subtle) 25%, var(--bg-muted) 50%, var(--bg-subtle) 75%);
    background-size: 200% 100%;
    animation: shimmer 1.4s ease-in-out infinite;
  }

  @keyframes shimmer {
    0% { background-position: 200% 0; }
    100% { background-position: -200% 0; }
  }

  /* Overrides unlayered .workspace-content label/select in styles.css until T16 */
  .user-role-control {
    font-size: 0.85rem;
  }

  .user-role-control select {
    min-height: 2.35rem;
    padding: 0.35rem 0.65rem;
  }

  @media (max-width: 760px) {
    .workspace-nav a {
      padding: 0.7rem 0.85rem;
      font-size: 0.88rem;
    }
  }
</style>
