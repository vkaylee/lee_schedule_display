<script>
  import { apiFetch } from './api.js';
  import { onMount } from 'svelte';
  import Icon from './Icon.svelte';
  import Banner from './Banner.svelte';
  import ConfirmDialog from './ConfirmDialog.svelte';
  import Modal from './Modal.svelte';
  import { translate } from './i18n.js';
  import { PERMISSION_GROUPS, expandPermissionsClient } from './permissions.js';

  let { csrf, language = 'vi' } = $props();
  const t = (vi, en) => translate(vi, en, language);

  let confirmDialog = $state();
  let roles = $state([]);
  let audit = $state([]);
  let loading = $state(true);
  let busy = $state(false);
  let error = $state('');
  let notice = $state('');
  let modalOpen = $state(false);
  let modalError = $state('');
  let editing = $state(null);
  let roleName = $state('');
  let selectedPermissions = $state([]);
  let showAudit = $state(false);

  const effectivePreview = $derived(new Set(expandPermissionsClient(selectedPermissions)));

  async function load() {
    if (roles.length === 0) loading = true;
    error = '';
    try {
      const [rRes, aRes] = await Promise.all([
        apiFetch('/api/roles', { cache: 'no-store' }),
        apiFetch('/api/admin/rbac-audit', { cache: 'no-store' }),
      ]);
      if (!rRes.ok || !aRes.ok) throw new Error();
      roles = await rRes.json();
      audit = await aRes.json();
    } catch {
      error = ['Không thể tải danh sách vai trò.', 'Could not load roles.'];
    } finally {
      loading = false;
    }
  }

  function openCreate() {
    editing = null;
    roleName = '';
    selectedPermissions = [];
    modalError = '';
    notice = '';
    modalOpen = true;
  }

  function openEdit(role) {
    editing = role.id;
    roleName = role.name;
    selectedPermissions = [...(role.permissions || [])];
    modalError = '';
    notice = '';
    modalOpen = true;
  }

  function closeModal() {
    if (busy) return;
    modalOpen = false;
    modalError = '';
    editing = null;
  }

  function togglePermission(permId, checked) {
    if (checked) {
      selectedPermissions = [...new Set([...selectedPermissions, permId])];
    } else {
      selectedPermissions = selectedPermissions.filter(p => p !== permId);
    }
  }

  async function save(event) {
    event.preventDefault();
    const trimmed = roleName.trim();
    if (!trimmed || trimmed.length > 64) {
      modalError = ['Tên vai trò không hợp lệ (1–64 ký tự).', 'Role name must be 1–64 characters.'];
      return;
    }
    busy = true;
    modalError = '';
    notice = '';
    try {
      const url = editing ? `/api/roles/${editing}` : '/api/roles';
      const response = await apiFetch(url, {
        method: editing ? 'PUT' : 'POST',
        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
        body: JSON.stringify({ name: trimmed, permissions: selectedPermissions }),
      });
      if (response.status === 409) {
        modalError = ['Tên vai trò đã tồn tại hoặc không thể chỉnh sửa.', 'Role name already exists or cannot be modified.'];
        return;
      }
      if (!response.ok) throw new Error();
      modalOpen = false;
      editing = null;
      await load();
      window.dispatchEvent(new Event('roles-changed'));
      notice = ['Đã lưu vai trò.', 'Role saved.'];
    } catch {
      modalError = ['Không thể lưu vai trò. Vui lòng thử lại.', 'Could not save role. Please try again.'];
    } finally {
      busy = false;
    }
  }

  async function deleteRole(role) {
    if (!await confirmDialog.ask(t(`Xóa vai trò "${role.name}"?`, `Delete role "${role.name}"?`))) return;
    busy = true;
    error = '';
    notice = '';
    try {
      const response = await apiFetch(`/api/roles/${role.id}`, {
        method: 'DELETE',
        headers: { 'X-CSRF-Token': csrf },
      });
      if (response.status === 409) {
        error = ['Không thể xóa vai trò đang được gán cho tài khoản hoặc vai trò mặc định.', 'Cannot delete a role currently assigned to accounts or the default role.'];
        return;
      }
      if (!response.ok) throw new Error();
      await load();
      window.dispatchEvent(new Event('roles-changed'));
      notice = ['Đã xóa vai trò.', 'Role deleted.'];
    } catch {
      error = ['Không thể xóa vai trò. Vui lòng thử lại.', 'Could not delete role. Please try again.'];
    } finally {
      busy = false;
    }
  }

  function formatTimestamp(sec) {
    if (!sec) return '';
    return new Date(sec * 1000).toLocaleString();
  }

  function actionLabel(action) {
    switch (action) {
      case 'role.create': return t('Tạo vai trò', 'Created role');
      case 'role.update': return t('Sửa vai trò', 'Updated role');
      case 'role.delete': return t('Xóa vai trò', 'Deleted role');
      case 'user.role': return t('Gán vai trò', 'Assigned role');
      default: return action;
    }
  }

  onMount(() => {
    load();
    window.addEventListener('roles-changed', load);
    return () => window.removeEventListener('roles-changed', load);
  });
</script>

<ConfirmDialog bind:this={confirmDialog} {language} />

<section aria-labelledby="roles-heading">
  <div class="section-head">
    <div>
      <p class="section-kicker">{t('PHÂN QUYỀN HỆ THỐNG', 'ROLE-BASED ACCESS')}</p>
      <h2 id="roles-heading">{t('Vai trò & Quyền hạn', 'Roles & Permissions')}</h2>
      <p>{t('Quản lý vai trò tùy chỉnh cho tài khoản người dùng.', 'Manage custom permission roles for user accounts.')}</p>
    </div>
    <div class="section-actions">
      <button type="button" disabled={busy} onclick={openCreate}>
        <Icon name="plus" />
        <span>{t('Tạo vai trò', 'Create role')}</span>
      </button>
    </div>
  </div>

  {#if error}<Banner kind="error" text={t(...error)} />{/if}
  {#if notice}<Banner kind="success" text={t(...notice)} />{/if}

  <div class="ui-view-body">
    {#if loading}
      <p class="ui-loading" role="status">
        <span class="ui-spinner" aria-hidden="true"></span>
        <span>{t('Đang tải vai trò…', 'Loading roles…')}</span>
      </p>
    {:else}
      <ul class="ui-card-list">
        {#each roles as role (role.id)}
          <li class="ui-card role-card">
            <div class="role-main">
              <div class="role-title-row">
                <strong>{role.name}</strong>
                {#if role.is_default}
                  <span class="ui-pill ui-pill--neutral">{t('Mặc định', 'Default')}</span>
                {/if}
                <span class="ui-pill ui-pill--neutral">{role.user_count} {t('tài khoản', 'accounts')}</span>
              </div>
              <div class="role-perms">
                {#if role.permissions.length === 0}
                  <span class="role-empty-perms">{t('Không có quyền nào', 'No permissions')}</span>
                {:else}
                  {#each role.permissions as perm (perm)}
                    <span class="ui-pill ui-pill--accent mono">{perm}</span>
                  {/each}
                {/if}
              </div>
            </div>
            {#if !role.is_default}
              <div class="role-actions">
                <button class="secondary" type="button" disabled={busy} onclick={() => openEdit(role)}>
                  <Icon name="edit" />
                  <span>{t('Sửa', 'Edit')}</span>
                </button>
                <button class="danger" type="button" disabled={busy || role.user_count > 0} onclick={() => deleteRole(role)}>
                  {t('Xóa', 'Delete')}
                </button>
              </div>
            {/if}
          </li>
        {/each}
      </ul>

      <div class="audit-wrap">
        <button class="secondary" type="button" aria-expanded={showAudit} onclick={() => showAudit = !showAudit}>
          <Icon name="shield" />
          <span>{t('Nhật ký thay đổi quyền', 'RBAC audit log')} ({audit.length})</span>
        </button>
        {#if showAudit}
          {#if audit.length === 0}
            <p class="audit-empty">{t('Chưa có nhật ký thay đổi quyền.', 'No RBAC audit entries yet.')}</p>
          {:else}
            <ul class="audit-list">
              {#each audit as entry (entry.id)}
                <li class="audit-row">
                  <span class="ui-pill ui-pill--neutral">{actionLabel(entry.action)}</span>
                  <strong>{entry.actor}</strong>
                  <code class="audit-detail">{entry.detail}</code>
                  <span class="audit-time">{formatTimestamp(entry.created_at)}</span>
                </li>
              {/each}
            </ul>
          {/if}
        {/if}
      </div>
    {/if}
  </div>

  <Modal
    open={modalOpen}
    title={editing ? t('Sửa vai trò', 'Edit role') : t('Tạo vai trò', 'Create role')}
    {busy}
    closeLabel={t('Đóng', 'Close')}
    onclose={closeModal}
  >
    {#if modalError}<Banner kind="error" text={t(...modalError)} />{/if}
    <form onsubmit={save}>
      <label for="role-name">{t('Tên vai trò', 'Role name')}</label>
      <input id="role-name" bind:value={roleName} maxlength="64" required placeholder={t('Ví dụ: Điều phối lịch', 'e.g. Scheduler')} />

      <div class="perm-groups">
        {#each PERMISSION_GROUPS as group (group.id)}
          <fieldset class="perm-group">
            <legend>{t(group.vi, group.en)}</legend>
            {#each group.items as item (item.id)}
              {@const direct = selectedPermissions.includes(item.id)}
              {@const implied = !direct && effectivePreview.has(item.id)}
              <label class="perm-row">
                <input
                  type="checkbox"
                  checked={direct || implied}
                  disabled={implied || busy}
                  onchange={(e) => togglePermission(item.id, e.currentTarget.checked)}
                />
                <span>
                  <strong class="mono">{item.id}</strong>
                  <small>
                    {t(item.vi, item.en)}
                    {#if implied}
                      ({t('tự động bao gồm', 'implied')})
                    {/if}
                  </small>
                </span>
              </label>
            {/each}
          </fieldset>
        {/each}
      </div>

      <div class="ui-form-actions">
        <button type="submit" disabled={busy}>{t('Lưu vai trò', 'Save role')}</button>
        <button class="secondary" type="button" disabled={busy} onclick={closeModal}>{t('Hủy', 'Cancel')}</button>
      </div>
    </form>
  </Modal>
</section>

<style>
  .role-card {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    justify-content: space-between;
    gap: 0.9rem;
  }
  .role-main {
    min-width: 0;
    flex: 1 1 18rem;
  }
  .role-title-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
    margin-bottom: 0.55rem;
  }
  .role-perms {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
  }
  .role-empty-perms {
    font-size: 0.85rem;
    color: var(--ink-muted);
  }
  .role-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .perm-groups {
    display: grid;
    gap: 0.85rem;
    margin-block: 0.5rem;
  }
  .perm-group {
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    padding: 0.65rem 0.85rem;
    margin: 0;
    display: grid;
    gap: 0.45rem;
  }
  .perm-group legend {
    font-weight: 700;
    font-size: 0.86rem;
    padding-inline: 0.35rem;
    color: var(--ink-primary);
  }
  .perm-row {
    display: flex;
    align-items: flex-start;
    gap: 0.55rem;
    cursor: pointer;
    font-weight: 400;
  }
  .perm-row input[type='checkbox'] {
    margin-top: 0.22rem;
  }
  .perm-row span {
    display: grid;
    gap: 0.08rem;
  }
  .perm-row strong {
    font-size: 0.84rem;
  }
  .perm-row small {
    font-size: 0.8rem;
    color: var(--ink-muted);
  }
  .audit-wrap {
    margin-top: 1.5rem;
    display: grid;
    gap: 0.75rem;
  }
  .audit-list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: 0.45rem;
  }
  .audit-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.55rem;
    padding: 0.65rem 0.85rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    font-size: 0.86rem;
  }
  .audit-detail {
    color: var(--ink-secondary);
    word-break: break-word;
  }
  .audit-time,
  .audit-empty {
    font-size: 0.82rem;
    color: var(--ink-muted);
  }
  .audit-time {
    margin-left: auto;
  }
</style>
