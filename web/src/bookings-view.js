import { localTime, addMinutesLocal } from './timezone.js';

export function normalizeBookings(bookings = [], series = []) {
  const items = [];
  for (const b of bookings) {
    items.push({
      kind: 'single',
      key: `booking:${b.id}`,
      id: b.id,
      room_id: b.room_id,
      title: b.title,
      organizer: b.organizer,
      private: Boolean(b.private),
      starts: b.starts,
      ends: b.ends,
      canceled: Boolean(b.canceled),
      skipped: false,
      rescheduled: false,
      seriesId: null,
      originalStarts: null,
      booking: b,
      series: null,
      occurrence: null,
    });
  }
  for (const s of series) {
    for (const o of s.occurrences ?? []) {
      const canceled = Boolean(s.canceled || o.canceled);
      items.push({
        kind: 'occurrence',
        key: `series:${s.id}:${o.original_starts}`,
        id: s.id,
        room_id: o.room_id,
        title: o.title,
        organizer: o.organizer,
        private: Boolean(o.private),
        starts: o.starts,
        ends: o.ends,
        canceled,
        skipped: Boolean(o.skipped),
        rescheduled: !canceled && (o.room_id !== s.room_id || o.starts !== o.original_starts),
        seriesId: s.id,
        originalStarts: o.original_starts,
        booking: null,
        series: s,
        occurrence: o,
      });
    }
  }
  return items;
}

export function classifyBookingStatus(item, nowSec) {
  if (item.canceled || item.skipped) return 'inactive';
  if (item.starts <= nowSec && nowSec < item.ends) return 'live';
  if (item.starts > nowSec) return 'upcoming';
  return 'past';
}

export function filterAndPartitionBookings(
  items,
  { nowSec, roomId = '', query = '', roomNamesById = null, activeAlertKeys = null }
) {
  const roomFilter = roomId ? String(roomId) : '';
  const needle = query.trim().toLowerCase();
  const live = [];
  const canceledLive = [];
  const upcoming = [];
  const past = [];
  const inactive = [];

  for (const item of items) {
    if (roomFilter && String(item.room_id) !== roomFilter) continue;
    if (needle) {
      const roomName = roomNamesById?.get(item.room_id) ?? '';
      const haystack = `${item.title ?? ''}\n${item.organizer ?? ''}\n${roomName}`.toLowerCase();
      if (!haystack.includes(needle)) continue;
    }
    const status = classifyBookingStatus(item, nowSec);
    const conflicting =
      item.kind === 'occurrence' &&
      !item.canceled &&
      Boolean(activeAlertKeys?.has(`${item.seriesId}:${item.originalStarts}`));
    const enriched = { ...item, status, conflicting };
    if (status === 'live') live.push(enriched);
    else if (status === 'upcoming') upcoming.push(enriched);
    else if (status === 'past') past.push(enriched);
    else {
      inactive.push(enriched);
      if (item.starts <= nowSec && nowSec < item.ends) canceledLive.push(enriched);
    }
  }

  live.sort((a, b) => a.ends - b.ends || a.starts - b.starts || a.key.localeCompare(b.key));
  canceledLive.sort((a, b) => a.ends - b.ends || a.starts - b.starts || a.key.localeCompare(b.key));
  upcoming.sort((a, b) => a.starts - b.starts || a.ends - b.ends || a.key.localeCompare(b.key));
  past.sort((a, b) => b.ends - a.ends || b.starts - a.starts || a.key.localeCompare(b.key));
  inactive.sort((a, b) => b.starts - a.starts || a.key.localeCompare(b.key));

  return { live, canceledLive, upcoming, past, inactive };
}

export function groupByLocalDate(items, zone, localTimeFn = localTime) {
  if (!zone) return items.length ? [{ date: '', items }] : [];
  const groups = [];
  const byDate = new Map();
  for (const item of items) {
    const date = localTimeFn(item.starts, zone).slice(0, 10);
    let group = byDate.get(date);
    if (!group) {
      group = { date, items: [] };
      byDate.set(date, group);
      groups.push(group);
    }
    group.items.push(item);
  }
  return groups;
}

export function relativeDateAnchors(nowSec, zone, localTimeFn = localTime) {
  if (!zone) return { today: '', tomorrow: '', yesterday: '' };
  const today = localTimeFn(nowSec, zone).slice(0, 10);
  const tomorrow = addMinutesLocal(today, '00:00', 1440)?.date ?? '';
  const yesterday = addMinutesLocal(today, '00:00', -1440)?.date ?? '';
  return { today, tomorrow, yesterday };
}

export function formatDateHeading(dateStr, anchors, language = 'vi') {
  if (!dateStr) return { label: '', date: '' };
  const locale = language === 'en' ? 'en-US' : language === 'zh-CN' ? 'zh-CN' : 'vi-VN';
  const [y, m, d] = dateStr.split('-').map(Number);
  const formatted = Number.isFinite(y) && Number.isFinite(m) && Number.isFinite(d)
    ? new Intl.DateTimeFormat(locale, {
        timeZone: 'UTC',
        weekday: 'short',
        year: 'numeric',
        month: '2-digit',
        day: '2-digit',
      }).format(new Date(Date.UTC(y, m - 1, d)))
    : dateStr;

  if (dateStr === anchors.today) {
    return {
      label: language === 'en' ? 'Today' : language === 'zh-CN' ? '今天' : 'Hôm nay',
      date: formatted,
    };
  }
  if (dateStr === anchors.tomorrow) {
    return {
      label: language === 'en' ? 'Tomorrow' : language === 'zh-CN' ? '明天' : 'Ngày mai',
      date: formatted,
    };
  }
  if (dateStr === anchors.yesterday) {
    return {
      label: language === 'en' ? 'Yesterday' : language === 'zh-CN' ? '昨天' : 'Hôm qua',
      date: formatted,
    };
  }
  return { label: formatted, date: '' };
}

export function countScheduleStatus(bookings = [], series = [], nowSec = Math.floor(Date.now() / 1000)) {
  let live = 0;
  let upcoming = 0;
  for (const item of normalizeBookings(bookings, series)) {
    const status = classifyBookingStatus(item, nowSec);
    if (status === 'live') live += 1;
    else if (status === 'upcoming') upcoming += 1;
  }
  return { live, upcoming };
}

export function nextSeriesOccurrence(s, nowSec) {
  let best = null;
  if (s.canceled) return null;
  for (const o of s.occurrences ?? []) {
    if (o.canceled || o.skipped || o.ends <= nowSec) continue;
    if (!best || o.starts < best.starts) best = o;
  }
  return best;
}

const WEEKDAY_SHORT = {
  vi: ['CN', 'T2', 'T3', 'T4', 'T5', 'T6', 'T7'],
  en: ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'],
  'zh-CN': ['周日', '周一', '周二', '周三', '周四', '周五', '周六'],
};

export function formatRecurrenceSummary(
  {
    frequency = 1,
    interval = 1,
    weekdays = [],
    monthMode = 'day',
    monthDay = 1,
    nth = 1,
    nthWeekday = 1,
    endMode = 'count',
    count = 1,
    until = '',
  },
  language = 'vi'
) {
  const lang = language === 'en' ? 'en' : language === 'zh-CN' ? 'zh-CN' : 'vi';
  const freq = Number(frequency);
  const iv = Math.max(1, Number(interval) || 1);
  const days = WEEKDAY_SHORT[lang];

  let base = '';
  if (freq === 1) {
    base = iv === 1
      ? (lang === 'en' ? 'Daily' : lang === 'zh-CN' ? '每天' : 'Hàng ngày')
      : (lang === 'en' ? `Every ${iv} days` : lang === 'zh-CN' ? `每 ${iv} 天` : `Mỗi ${iv} ngày`);
  } else if (freq === 2) {
    const sorted = [...new Set((weekdays ?? []).map(Number).filter(n => n >= 0 && n <= 6))].sort((a, b) => a - b);
    const dayText = sorted.length ? sorted.map(d => days[d]).join(', ') : (lang === 'en' ? 'no weekday selected' : lang === 'zh-CN' ? '未选星期' : 'chưa chọn thứ');
    const prefix = iv === 1
      ? (lang === 'en' ? 'Weekly' : lang === 'zh-CN' ? '每周' : 'Hàng tuần')
      : (lang === 'en' ? `Every ${iv} weeks` : lang === 'zh-CN' ? `每 ${iv} 周` : `Mỗi ${iv} tuần`);
    base = `${prefix} (${dayText})`;
  } else {
    const prefix = iv === 1
      ? (lang === 'en' ? 'Monthly' : lang === 'zh-CN' ? '每月' : 'Hàng tháng')
      : (lang === 'en' ? `Every ${iv} months` : lang === 'zh-CN' ? `每 ${iv} 月` : `Mỗi ${iv} tháng`);
    if (monthMode === 'nth') {
      const nthLabel = Number(nth) === -1
        ? (lang === 'en' ? 'last' : lang === 'zh-CN' ? '最后一个' : 'cuối')
        : (lang === 'en' ? `#${nth}` : lang === 'zh-CN' ? `第 ${nth} 个` : `thứ tự ${nth}`);
      const wd = days[Number(nthWeekday)] ?? days[1];
      base = `${prefix} (${nthLabel} ${wd})`;
    } else {
      const d = Math.max(1, Math.min(31, Number(monthDay) || 1));
      base = lang === 'en' ? `${prefix} (day ${d})` : lang === 'zh-CN' ? `${prefix}（${d} 日）` : `${prefix} (ngày ${d})`;
    }
  }

  let tail = '';
  if (endMode === 'count') {
    const c = Math.max(1, Number(count) || 1);
    tail = lang === 'en' ? `${c} occurrences` : lang === 'zh-CN' ? `共 ${c} 场` : `${c} buổi`;
  } else if (endMode === 'until') {
    tail = until
      ? (lang === 'en' ? `through ${until}` : lang === 'zh-CN' ? `至 ${until}` : `đến ${until}`)
      : (lang === 'en' ? 'until date' : lang === 'zh-CN' ? '按结束日期' : 'chọn ngày cuối');
  } else {
    tail = lang === 'en' ? 'no end date' : lang === 'zh-CN' ? '无结束日期' : 'không giới hạn';
  }

  return `${base} · ${tail}`;
}
