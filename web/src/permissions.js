export const IMPLIED_PERMISSIONS = {
  'alerts.acknowledge': ['alerts.read'],
  'bookings.manage': ['bookings.private.read', 'bookings.read'],
  'bookings.private.read': ['bookings.read'],
  'devices.link.read': ['devices.read'],
  'devices.manage': ['devices.link.read', 'devices.read'],
  'displays.manage': ['devices.read'],
  'rooms.manage': ['rooms.read'],
};

export const PERMISSION_GROUPS = [
  {
    id: 'rooms',
    vi: 'Phòng họp',
    en: 'Rooms',
    items: [
      { id: 'rooms.read', vi: 'Xem phòng và trạng thái', en: 'View rooms and status' },
      { id: 'rooms.manage', vi: 'Tạo, sửa và cấu hình hiển thị phòng', en: 'Create, edit, and configure room display flags' },
    ],
  },
  {
    id: 'bookings',
    vi: 'Lịch phòng',
    en: 'Bookings',
    items: [
      { id: 'bookings.read', vi: 'Xem lịch và preview (ẩn lịch riêng tư)', en: 'View bookings and previews (private details hidden)' },
      { id: 'bookings.private.read', vi: 'Xem chi tiết lịch riêng tư', en: 'View private booking details' },
      { id: 'bookings.manage', vi: 'Tạo, sửa và hủy lịch / chuỗi lịch lặp', en: 'Create, edit, and cancel bookings and series' },
    ],
  },
  {
    id: 'alerts',
    vi: 'Cảnh báo xung đột',
    en: 'Conflict alerts',
    items: [
      { id: 'alerts.read', vi: 'Xem cảnh báo xung đột và trạng thái quét', en: 'View conflict alerts and scan status' },
      { id: 'alerts.acknowledge', vi: 'Xác nhận cảnh báo xung đột', en: 'Acknowledge conflict alerts' },
    ],
  },
  {
    id: 'devices',
    vi: 'Thiết bị & Màn hình',
    en: 'Devices & Displays',
    items: [
      { id: 'devices.read', vi: 'Xem thiết bị và cấu hình (ẩn URL công khai)', en: 'View devices and configs (public URL hidden)' },
      { id: 'devices.link.read', vi: 'Xem URL màn hình công khai', en: 'View public display URLs' },
      { id: 'devices.manage', vi: 'Đăng ký, đổi tên, nhân bản, thu hồi thiết bị', en: 'Register, rename, clone, and revoke devices' },
      { id: 'displays.manage', vi: 'Thiết kế và lưu bố cục màn hình', en: 'Design and save display layouts' },
    ],
  },
];

export function hasPermission(session, permission) {
  if (!session) return false;
  if (session.is_admin) return true;
  return Array.isArray(session.permissions) && session.permissions.includes(permission);
}

export function allowedWorkspaceViews(session) {
  if (!session) return [];
  const views = [];
  if (hasPermission(session, 'bookings.read')) views.push('bookings');
  if (hasPermission(session, 'rooms.read')) views.push('rooms');
  if (hasPermission(session, 'devices.read')) views.push('devices');
  if (hasPermission(session, 'rooms.read') || hasPermission(session, 'bookings.read') || hasPermission(session, 'devices.read')) {
    views.push('overview');
  }
  if (session.is_admin) {
    views.push('users', 'roles', 'token-lifetime', 'database-pool');
  }
  return views;
}

export function editorDeviceId(search = '') {
  const params = new URLSearchParams(search);
  return params.has('editor') ? params.get('editor') : null;
}

export function resolveActiveView(session, hash = '') {
  const allowed = allowedWorkspaceViews(session);
  if (allowed.length === 0) return '';
  const candidate = String(hash || '').replace(/^#/, '').split('/')[0];
  return allowed.includes(candidate) ? candidate : allowed[0];
}

export function expandPermissionsClient(selected) {
  const set = new Set();
  for (const p of selected || []) {
    set.add(p);
    for (const implied of IMPLIED_PERMISSIONS[p] || []) {
      set.add(implied);
    }
  }
  return [...set].sort();
}
