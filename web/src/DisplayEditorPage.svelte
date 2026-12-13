<script>
  import { onMount, untrack } from 'svelte';
  import { apiFetch } from './api.js';
  import { translate } from './i18n.js';
  import { hasPermission } from './permissions.js';
  import { createEditorLoader } from './editor-access.js';
  import DisplayEditor from './DisplayEditor.svelte';
  let { id, session, canReadRooms, canManageDisplays, onguard, onback } = $props();
  let state = $state({ loading: false, device: null, error: null, rooms: [], roomsStatus: 'unavailable' });
  let loader = $state(null), started = $state(false), lockNotice = $state(null);
  const t = (vi, en) => translate(vi, en, session.language);
  const messages = {
    forbidden: ['Bạn không có quyền tải dữ liệu.', 'You do not have permission to load data.'],
    load: ['Không thể tải thiết bị.', 'Could not load devices.'],
    missing: ['Không tìm thấy thiết bị.', 'Device not found.'],
    revoked: ['Thiết bị đã bị thu hồi.', 'Device has been revoked.']
  };
  onMount(() => {
    const instance = createEditorLoader(id, apiFetch, next => { state = next; });
    loader = instance;
    return () => instance.destroy();
  });
  $effect(() => {
    const instance = loader, manage = canManageDisplays, read = canReadRooms;
    untrack(() => instance?.setAccess(manage, read));
  });
  $effect(() => {
    if (canManageDisplays && state.device) started = true;
  });
  $effect(() => {
    if (!canManageDisplays && lockNotice) lockNotice.focus({ preventScroll: true });
  });
</script>

<div class="editor-page">
  {#if !canManageDisplays}
    <div class="access-lock" role="alert" tabindex="-1" bind:this={lockNotice}>
      <p>{t('Quyền thiết kế đã bị thu hồi. Bản chỉnh được giữ trong phiên này; không thể chỉnh sửa hoặc lưu.', 'Design access is unavailable. Your draft stays in this session; editing and saving are locked.')}</p>
      <button type="button" onclick={onback}>{t('Quay lại thiết bị', 'Back to devices')}</button>
    </div>
  {/if}
  {#if started && state.device}
    <div style:visibility={!canManageDisplays ? 'hidden' : undefined} inert={!canManageDisplays}>
      <DisplayEditor device={state.device} rooms={state.rooms} roomsStatus={state.roomsStatus} canEdit={canManageDisplays} canReadPublicLink={hasPermission(session, 'devices.link.read')} onretryrooms={() => loader?.retryRooms()} csrf={session.csrf_token} language={session.language} isAdmin={session.is_admin} onclose={onback} {onguard} />
    </div>
  {:else if canManageDisplays}
    {#if state.error}
      <main class="editor-error">
        <p role="alert">{t(...messages[state.error])}</p>
        <button type="button" onclick={() => loader?.retryDevice()}>{t('Thử lại', 'Retry')}</button>
        <button type="button" onclick={onback}>{t('Quay lại thiết bị', 'Back to devices')}</button>
      </main>
    {:else}<p role="status">{t('Đang tải thiết bị…', 'Loading devices…')}</p>{/if}
  {/if}
</div>

<style>
  .editor-page { position: relative; }
  .access-lock { position: absolute; inset: 0; z-index: 100; background: var(--bg-surface); }
  .editor-error, .access-lock { padding: 2rem; }
  .access-lock:focus { outline: 2px solid var(--accent); outline-offset: -4px; }
</style>
