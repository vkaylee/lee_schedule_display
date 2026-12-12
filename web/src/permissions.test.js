import { strict as assert } from 'node:assert';
import {
  allowedWorkspaceViews,
  editorDeviceId,
  expandPermissionsClient,
  hasPermission,
  resolveActiveView,
} from './permissions.js';

const viewer = {
  is_admin: false,
  permissions: ['alerts.read', 'bookings.read', 'devices.read', 'rooms.read'],
};

assert.equal(hasPermission(viewer, 'rooms.read'), true);
assert.equal(hasPermission(viewer, 'rooms.manage'), false);
assert.equal(hasPermission({ is_admin: true, permissions: [] }, 'rooms.manage'), true);
assert.equal(hasPermission(null, 'rooms.read'), false);

assert.deepEqual(allowedWorkspaceViews(viewer), ['bookings', 'rooms', 'devices', 'overview']);
assert.deepEqual(allowedWorkspaceViews({ is_admin: true, permissions: [] }), [
  'bookings',
  'rooms',
  'devices',
  'overview',
  'users',
  'roles',
  'token-lifetime',
  'database-pool',
]);
assert.deepEqual(allowedWorkspaceViews({ is_admin: false, permissions: ['devices.read'] }), ['devices', 'overview']);
assert.deepEqual(allowedWorkspaceViews({ is_admin: false, permissions: [] }), []);

assert.equal(editorDeviceId('?editor=123'), '123');
assert.equal(editorDeviceId('?other=123'), null);
assert.equal(editorDeviceId('?editor='), '');
assert.equal(resolveActiveView(viewer, '#users'), 'bookings');
assert.equal(resolveActiveView(viewer, '#devices'), 'devices');
assert.equal(resolveActiveView({ is_admin: false, permissions: ['devices.read'] }, '#bookings'), 'devices');
assert.equal(resolveActiveView({ is_admin: false, permissions: [] }, '#bookings'), '');
assert.equal(resolveActiveView({ is_admin: true, permissions: [] }, '#roles'), 'roles');

assert.deepEqual(expandPermissionsClient(['bookings.manage', 'devices.link.read']), [
  'bookings.manage',
  'bookings.private.read',
  'bookings.read',
  'devices.link.read',
  'devices.read',
]);
