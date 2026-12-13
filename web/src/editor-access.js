export function publicDisplayUrl(device, allowed) {
  return allowed && /^[a-f0-9]{32}$/.test(device?.public_id || '') ? `/display/${device.public_id}` : null;
}

export function createEditorLoader(id, fetchData, publish) {
  let state = { loading: false, device: null, error: null, rooms: [], roomsStatus: 'unavailable' };
  let alive = true, manage = false, readRooms = false, deviceGeneration = 0, roomGeneration = 0;
  const update = values => { if (alive) { state = { ...state, ...values }; publish(state); } };
  async function loadDevice() {
    if (!alive || !manage || state.loading || state.device) return;
    const generation = ++deviceGeneration;
    update({ loading: true, error: null });
    try {
      const response = await fetchData('/api/devices', { cache: 'no-store' });
      if (!response.ok) throw new Error(response.status === 403 ? 'forbidden' : 'load');
      const devices = await response.json();
      if (!alive || !manage || generation !== deviceGeneration) return;
      const device = devices.find(item => String(item.id) === id);
      update({ device: device && !device.revoked ? device : null, error: !device ? 'missing' : device.revoked ? 'revoked' : null });
    } catch (error) {
      if (alive && manage && generation === deviceGeneration) update({ error: error.message === 'forbidden' ? 'forbidden' : 'load' });
    } finally { if (alive && generation === deviceGeneration) update({ loading: false }); }
  }
  async function retryRooms() {
    if (!alive || !manage || !readRooms) return;
    const generation = ++roomGeneration;
    update({ rooms: [], roomsStatus: 'loading' });
    try {
      const response = await fetchData('/api/rooms', { cache: 'no-store' });
      if (!response.ok) throw new Error(response.status === 403 ? 'forbidden' : 'error');
      const rooms = await response.json();
      if (!Array.isArray(rooms)) throw new Error('error');
      if (alive && manage && readRooms && generation === roomGeneration) update({ rooms, roomsStatus: 'ready' });
    } catch (error) {
      if (alive && manage && readRooms && generation === roomGeneration) update({ rooms: [], roomsStatus: error.message === 'forbidden' ? 'forbidden' : 'error' });
    }
  }
  publish(state);
  return {
    setAccess(nextManage, nextReadRooms) {
      if (!alive) return;
      const changed = manage !== nextManage || readRooms !== nextReadRooms;
      manage = nextManage; readRooms = nextReadRooms;
      if (!manage) { deviceGeneration++; update({ loading: false }); }
      if (changed) {
        roomGeneration++;
        update({ rooms: [], roomsStatus: 'unavailable' });
        if (manage && readRooms) void retryRooms();
      }
      if (manage && !state.device && !state.loading) void loadDevice();
    },
    retryRooms,
    retryDevice: loadDevice,
    destroy() { alive = false; deviceGeneration++; roomGeneration++; }
  };
}
