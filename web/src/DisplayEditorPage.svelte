<script>
  import { onMount } from 'svelte';
  import { apiFetch } from './api.js';
  import { translate } from './i18n.js';
  import DisplayEditor from './DisplayEditor.svelte';
  let { id, session, canReadRooms, canManageDisplays, onguard, onback } = $props();
  let loading = $state(true), device = $state(null), rooms = $state([]), error = $state(null);
  const t = (vi, en) => translate(vi, en, session.language);
  onMount(() => {
    let alive = true;
    async function load() {
      if (!canManageDisplays) { error = ['Bạn không có quyền thiết kế màn hình.', 'You do not have permission to design displays.']; loading = false; return; }
      try {
        const [d, r] = await Promise.all([
          apiFetch('/api/devices', { cache: 'no-store' }),
          canReadRooms ? apiFetch('/api/rooms', { cache: 'no-store' }) : Promise.resolve(null),
        ]);
        if (d.status === 403 || r?.status === 403) throw new Error('forbidden');
        if (!d.ok || (r && !r.ok)) throw new Error('load');
        const [devices, loadedRooms] = await Promise.all([d.json(), r ? r.json() : Promise.resolve([])]);
        if (!alive) return;
        device = devices.find(item => String(item.id) === id);
        rooms = loadedRooms;
        if (!device) error = ['Không tìm thấy thiết bị.', 'Device not found.'];
        else if (device.revoked) { device = null; error = ['Thiết bị đã bị thu hồi.', 'Device has been revoked.']; }
      } catch (e) {
        if (alive) error = e.message === 'forbidden' ? ['Bạn không có quyền tải dữ liệu.', 'You do not have permission to load data.'] : ['Không thể tải dữ liệu thiết bị hoặc phòng.', 'Could not load devices or rooms.'];
      } finally { if (alive) loading = false; }
    }
    load();
    return () => { alive = false; };
  });
</script>

{#if loading}
  <p role="status">{t('Đang tải thiết bị…', 'Loading devices…')}</p>
{:else if error}
  <main class="editor-error">
    <p role="alert">{t(...error)}</p>
    <button type="button" onclick={onback}>{t('Quay lại thiết bị', 'Back to devices')}</button>
  </main>
{:else if device}
  <div class="editor-page">
    <DisplayEditor {device} {rooms} csrf={session.csrf_token} language={session.language} isAdmin={session.is_admin} onclose={onback} {onguard} />
  </div>
{/if}

<style>
  .editor-error { padding: 2rem; }
</style>
