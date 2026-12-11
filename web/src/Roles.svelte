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
          <li class="ui-card role-card tw:flex tw:flex-wrap tw:items-start tw:justify-between tw:gap-[0.9rem]">
            <div class="role-main tw:min-w-0 tw:flex-[1_1_18rem]">
              <div class="role-title-row tw:flex tw:flex-wrap tw:items-center tw:gap-[0.5rem] tw:mb-[0.55rem]">
                <strong>{role.name}</strong>
                {#if role.is_default}
                  <span class="ui-pill ui-pill--neutral">{t('Mặc định', 'Default')}</span>
                {/if}
                <span class="ui-pill ui-pill--neutral">{role.user_count} {t('tài khoản', 'accounts')}</span>
              </div>
              <div class="role-perms tw:flex tw:flex-wrap tw:gap-[0.4rem]">
                {#if role.permissions.length === 0}
                  <span class="role-empty-perms tw:text-[0.85rem] tw:text-[var(--ink-muted)]">{t('Không có quyền nào', 'No permissions')}</span>
                {:else}
                  {#each role.permissions as perm (perm)}
                    <span class="ui-pill ui-pill--accent mono">{perm}</span>
                  {/each}
                {/if}
              </div>
            </div>
            {#if !role.is_default}
              <div class="role-actions tw:flex tw:flex-wrap tw:gap-[0.5rem]">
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

      <div class="audit-wrap tw:mt-[1.5rem] tw:grid tw:gap-[0.75rem]">
        <button class="secondary" type="button" aria-expanded={showAudit} onclick={() => showAudit = !showAudit}>
          <Icon name="shield" />
          <span>{t('Nhật ký thay đổi quyền', 'RBAC audit log')} ({audit.length})</span>
        </button>
        {#if showAudit}
          {#if audit.length === 0}
            <p class="audit-empty tw:text-[0.82rem]">{t('Chưa có nhật ký thay đổi quyền.', 'No RBAC audit entries yet.')}</p>
          {:else}
            <ul class="audit-list tw:list-none tw:m-0 tw:p-0 tw:grid tw:gap-[0.45rem]">
              {#each audit as entry (entry.id)}
                <li class="audit-row tw:flex tw:flex-wrap tw:items-center tw:gap-[0.55rem] tw:py-[0.65rem] tw:px-[0.85rem] tw:border tw:border-solid tw:border-[var(--border-subtle)] tw:rounded-[var(--radius-sm)] tw:bg-[var(--bg-surface)] tw:text-[0.86rem]">
                  <span class="ui-pill ui-pill--neutral">{actionLabel(entry.action)}</span>
                  <strong>{entry.actor}</strong>
                  <code class="audit-detail tw:text-[var(--ink-secondary)] tw:[word-break:break-word]">{entry.detail}</code>
                  <span class="audit-time tw:ml-auto tw:text-[0.82rem] tw:text-[var(--ink-muted)]">{formatTimestamp(entry.created_at)}</span>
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

      <div class="perm-groups tw:grid tw:gap-[0.85rem] tw:my-[0.5rem]">
        {#each PERMISSION_GROUPS as group (group.id)}
          <fieldset class="perm-group tw:grid tw:gap-[0.45rem] tw:m-0 tw:py-[0.65rem] tw:px-[0.85rem] tw:border tw:border-solid tw:border-[var(--border-subtle)] tw:rounded-[var(--radius-sm)]">
            <legend class="tw:px-[0.35rem] tw:text-[0.86rem] tw:font-bold tw:text-[var(--ink-primary)]">{t(group.vi, group.en)}</legend>
            {#each group.items as item (item.id)}
              {@const direct = selectedPermissions.includes(item.id)}
              {@const implied = !direct && effectivePreview.has(item.id)}
              <label class="perm-row tw:flex tw:items-start tw:gap-[0.55rem] tw:cursor-pointer">
                <input
                  class="tw:mt-[0.22rem]"
                  type="checkbox"
                  checked={direct || implied}
                  disabled={implied || busy}
                  onchange={(e) => togglePermission(item.id, e.currentTarget.checked)}
                />
                <span class="tw:grid tw:gap-[0.08rem]">
                  <strong class="tw:[font-family:var(--font-mono)] tw:[font-variant-numeric:tabular-nums] tw:text-[0.84rem]">{item.id}</strong>
                  <small class="tw:text-[0.8rem] tw:text-[var(--ink-muted)]">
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
  /* Unlayered .workspace-content label/p in styles.css win over @layer utilities until T16 */
  .perm-row {
    font-weight: 400;
  }

  .audit-empty {
    color: var(--ink-muted);
  }
</style>
