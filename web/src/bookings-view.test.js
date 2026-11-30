import { strict as assert } from 'node:assert';
import {
  normalizeBookings,
  classifyBookingStatus,
  filterAndPartitionBookings,
  groupByLocalDate,
  relativeDateAnchors,
  formatDateHeading,
  countScheduleStatus,
  nextSeriesOccurrence,
} from './bookings-view.js';

const now = 1796000000; // fixed epoch seconds

const bookings = [
  { id: 1, room_id: 10, title: 'Past Single', organizer: 'An', private: false, starts: now - 3600, ends: now - 1800, canceled: false, version: 1 },
  { id: 2, room_id: 10, title: 'Live Single', organizer: 'Binh', private: false, starts: now - 600, ends: now + 1200, canceled: false, version: 1 },
  { id: 3, room_id: 20, title: 'Future Single', organizer: 'Chi', private: true, starts: now + 7200, ends: now + 10800, canceled: false, version: 1 },
  { id: 4, room_id: 10, title: 'Canceled Single', organizer: 'Dung', private: false, starts: now + 3600, ends: now + 5400, canceled: true, version: 2 },
];

const series = [
  {
    id: 100,
    room_id: 10,
    title: 'Weekly Sync',
    organizer: 'Team',
    private: false,
    canceled: false,
    occurrences: [
      { original_starts: now - 7200, starts: now - 7200, ends: now - 5400, room_id: 10, title: 'Weekly Sync', organizer: 'Team', private: false, canceled: false, skipped: false, version: 1 },
      { original_starts: now - 300, starts: now - 300, ends: now + 900, room_id: 10, title: 'Weekly Sync', organizer: 'Team', private: false, canceled: false, skipped: false, version: 1 },
      { original_starts: now + 1800, starts: now + 1800, ends: now + 3600, room_id: 20, title: 'Weekly Sync', organizer: 'Team', private: false, canceled: false, skipped: false, version: 1 },
      { original_starts: now + 86400, starts: now + 86400, ends: now + 90000, room_id: 10, title: 'Weekly Sync', organizer: 'Team', private: false, canceled: true, skipped: true, version: 1 },
    ],
  },
  {
    id: 101,
    room_id: 20,
    title: 'Canceled Series',
    organizer: 'Lead',
    private: false,
    canceled: true,
    occurrences: [
      { original_starts: now + 4000, starts: now + 4000, ends: now + 5000, room_id: 20, title: 'Canceled Series', organizer: 'Lead', private: false, canceled: false, skipped: false, version: 1 },
    ],
  },
];

const items = normalizeBookings(bookings, series);
assert.equal(items.length, 9);

const rescheduledOcc = items.find(i => i.key === 'series:100:' + (now + 1800));
assert.equal(rescheduledOcc.rescheduled, true);

const canceledSeriesOcc = items.find(i => i.key === 'series:101:' + (now + 4000));
assert.equal(classifyBookingStatus(canceledSeriesOcc, now), 'inactive');

const partitioned = filterAndPartitionBookings(items, {
  nowSec: now,
  activeAlertKeys: new Set([`100:${now + 1800}`]),
});

// Live sorted by ends ascending: series occ (now+900) before single (now+1200)
assert.deepEqual(partitioned.live.map(i => i.key), [`series:100:${now - 300}`, 'booking:2']);
// Upcoming sorted by starts ascending: series occ (now+1800) before single (now+7200)
assert.deepEqual(partitioned.upcoming.map(i => i.key), [`series:100:${now + 1800}`, 'booking:3']);
assert.equal(partitioned.upcoming[0].conflicting, true);
assert.equal(partitioned.upcoming[1].conflicting, false);
// Past sorted by ends descending: single (now-1800) before series occ (now-5400)
assert.deepEqual(partitioned.past.map(i => i.key), ['booking:1', `series:100:${now - 7200}`]);
// Inactive contains canceled single, skipped occ, and occ under canceled series
assert.equal(partitioned.inactive.length, 3);

// Room filter + search query
const room20Filtered = filterAndPartitionBookings(items, {
  nowSec: now,
  roomId: '20',
  query: 'weekly',
});
assert.deepEqual(room20Filtered.upcoming.map(i => i.key), [`series:100:${now + 1800}`]);
assert.equal(room20Filtered.live.length, 0);

// Search by room name
const roomNames = new Map([[10, 'Boardroom Alpha'], [20, 'Huddle Beta']]);
const byRoomName = filterAndPartitionBookings(items, {
  nowSec: now,
  query: 'alpha',
  roomNamesById: roomNames,
});
assert.equal(byRoomName.live.length, 2);
assert.equal(byRoomName.upcoming.length, 0);

// Date grouping & anchors
const zone = 'Asia/Ho_Chi_Minh';
const anchors = relativeDateAnchors(now, zone);
assert.ok(/^\d{4}-\d{2}-\d{2}$/.test(anchors.today));
assert.notEqual(anchors.today, anchors.tomorrow);
assert.notEqual(anchors.today, anchors.yesterday);

const grouped = groupByLocalDate(partitioned.upcoming, zone);
assert.equal(grouped.length, 1);
assert.equal(grouped[0].items.length, 2);

const todayLabel = formatDateHeading(anchors.today, anchors, 'vi');
assert.equal(todayLabel.label, 'Hôm nay');
const tomorrowLabel = formatDateHeading(anchors.tomorrow, anchors, 'en');
assert.equal(tomorrowLabel.label, 'Tomorrow');

// Overview status counts include both single bookings and occurrences
const counts = countScheduleStatus(bookings, series, now);
assert.deepEqual(counts, { live: 2, upcoming: 2 });

// Next occurrence skips past & canceled occurrences
const nextOcc = nextSeriesOccurrence(series[0], now);
assert.equal(nextOcc.original_starts, now - 300); // ends > now so includes ongoing or upcoming
assert.equal(nextSeriesOccurrence(series[1], now), null);
