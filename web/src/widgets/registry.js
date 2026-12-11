export const WIDGET_DEFS = {
  presence: {
    label: ['Hiện diện', 'Presence'],
    icon: 'users',
    roomBound: false,
    parts: [
      { id: 'heading', hideable: true, label: ['Tiêu đề mục', 'Section heading'] },
      { id: 'count', hideable: true, label: ['Số người có mặt', 'Present count'] },
      { id: 'id', hideable: true, label: ['Mã nhân viên', 'Employee ID'] },
      { id: 'name', hideable: false, label: ['Tên nhân viên', 'Employee name'] },
      { id: 'contact', hideable: true, label: ['Liên hệ', 'Contact'] },
      { id: 'status', hideable: false, label: ['Trạng thái', 'Status text'] }
    ]
  },
  container: { label: ['Khung chứa', 'Container'], icon: 'grid', roomBound: false, parts: [] },
  text: { label: ['Chữ', 'Text'], icon: 'text', roomBound: false, parts: [] },
  rectangle: { label: ['Hình chữ nhật', 'Rectangle'], icon: 'square', roomBound: false, parts: [] },
  clock: {
    label: ['Giờ và ngày', 'Clock & date'],
    icon: 'clock',
    roomBound: false,
    parts: [
      { id: 'time', hideable: false, label: ['Giờ', 'Time'] },
      { id: 'zone', hideable: true, label: ['Múi giờ', 'Timezone'] },
      { id: 'date', hideable: true, label: ['Ngày tháng', 'Date'] }
    ]
  },
  branding: {
    label: ['Tổ chức', 'Organization'],
    icon: 'brand',
    roomBound: false,
    parts: [
      { id: 'eyebrow', hideable: true, label: ['Nhãn phụ', 'Eyebrow label'] },
      { id: 'name', hideable: false, label: ['Tên tổ chức', 'Organization name'] },
      { id: 'logo', hideable: true, visual: true, label: ['Logo / biểu tượng', 'Logo / mark'] }
    ]
  },
  room: {
    label: ['Tên phòng', 'Room name'],
    icon: 'rooms',
    roomBound: true,
    parts: [
      { id: 'eyebrow', hideable: true, label: ['Nhãn phụ', 'Eyebrow label'] },
      { id: 'name', hideable: false, label: ['Tên phòng', 'Room name'] },
      { id: 'accentBar', hideable: true, visual: true, label: ['Thanh màu bên', 'Accent bar'] }
    ]
  },
  roomName: {
    label: ['Tên phòng tĩnh', 'Static room name'],
    icon: 'rooms',
    roomBound: false,
    parts: [
      { id: 'eyebrow', hideable: true, label: ['Nhãn phụ', 'Eyebrow label'] },
      { id: 'name', hideable: false, label: ['Tên phòng', 'Room name'] },
      { id: 'accentBar', hideable: true, visual: true, label: ['Thanh màu bên', 'Accent bar'] }
    ]
  },
  status: {
    label: ['Trạng thái', 'Status'],
    icon: 'check-circle',
    roomBound: true,
    parts: [
      { id: 'pill', hideable: true, label: ['Nhãn HIỆN TẠI', 'CURRENT pill'] },
      { id: 'icon', hideable: true, visual: true, label: ['Biểu tượng', 'Status icon'] },
      { id: 'state', hideable: false, label: ['Trạng thái', 'Status text'] },
      { id: 'kicker', hideable: true, label: ['Nhãn Sắp tới', 'Up next label'] },
      { id: 'title', hideable: true, label: ['Tiêu đề cuộc họp', 'Meeting title'] },
      { id: 'organizer', hideable: true, label: ['Người tổ chức', 'Organizer'] },
      { id: 'until', hideable: true, label: ['Giờ kết thúc / tiếp theo', 'End / next time'] },
      { id: 'remaining', hideable: true, label: ['Thời gian còn lại', 'Remaining time'] },
      { id: 'progress', hideable: true, visual: true, label: ['Thanh tiến độ', 'Progress bar'] }
    ]
  },
  upcoming: {
    label: ['Lịch tiếp theo', 'Upcoming'],
    icon: 'calendar',
    roomBound: true,
    parts: [
      { id: 'heading', hideable: false, label: ['Tiêu đề mục', 'Section heading'] },
      { id: 'count', hideable: true, label: ['Số lượng lịch', 'Item count'] },
      { id: 'time', hideable: false, label: ['Khung giờ', 'Time range'] },
      { id: 'title', hideable: true, label: ['Tiêu đề cuộc họp', 'Meeting title'] },
      { id: 'organizer', hideable: true, label: ['Người tổ chức', 'Organizer'] },
      { id: 'relative', hideable: true, label: ['Nhãn Kế tiếp · Sau…', 'Next countdown'] },
      { id: 'duration', hideable: true, label: ['Thời lượng họp', 'Slot duration'] }
    ]
  },
  footer: {
    label: ['Kết nối', 'Connection'],
    icon: 'monitor',
    roomBound: false,
    parts: [
      { id: 'status', hideable: false, label: ['Trạng thái kết nối', 'Connection status'] },
      { id: 'badge', hideable: true, label: ['Trực tuyến / Ngoại tuyến', 'Live / Offline badge'] },
      { id: 'zone', hideable: true, label: ['Múi giờ', 'Timezone'] }
    ]
  }
};

// ponytail: state overrides apply only to status; extend metadata when another widget needs them.
export const statusScenarios = {
  busy: ['pill', 'icon', 'state', 'title', 'organizer', 'until', 'remaining', 'progress'],
  available: ['pill', 'icon', 'state', 'kicker', 'title', 'organizer', 'until', 'remaining'],
  empty: ['pill', 'icon', 'state', 'emptyMessage'],
  unknown: ['pill', 'icon', 'state', 'unknownMessage']
};
export const statusStateParts = {
  busy: statusScenarios.busy,
  available: [...new Set([...statusScenarios.available, ...statusScenarios.empty])],
  unknown: statusScenarios.unknown
};
WIDGET_DEFS.status.parts.push(
  { id: 'emptyMessage', hideable: true, stateOnly: true, label: ['Thông báo không có lịch', 'No meetings message'] },
  { id: 'unknownMessage', hideable: true, stateOnly: true, label: ['Thông báo chờ xác minh', 'Verification message'] }
);

export const widgetStyleParts = Object.fromEntries(
  Object.entries(WIDGET_DEFS).map(([type, def]) => [type, def.parts.filter(p => !p.stateOnly).map(p => p.id)])
);

export const widgetHideParts = Object.fromEntries(
  Object.entries(WIDGET_DEFS).map(([type, def]) => [type, def.parts.filter(p => p.hideable && !p.stateOnly).map(p => p.id)])
);
