<script>
  import { onDestroy, tick } from 'svelte';
  import { translate } from './i18n.js';

  export let language = 'vi';
  let dialog;
  let cancelButton;
  let message = '';
  let resolvePending;

  export function ask(text) {
    if (resolvePending) return Promise.resolve(false);
    message = text;
    return new Promise((resolve) => {
      resolvePending = resolve;
      tick().then(() => {
        if (!resolvePending) return;
        try {
          dialog.returnValue = '';
          dialog.showModal();
        } catch (error) {
          resolvePending = null;
          resolve(false);
          console.error(error);
          return;
        }
        cancelButton.focus();
      });
    });
  }

  function finish() {
    const resolve = resolvePending;
    resolvePending = null;
    resolve?.(dialog.returnValue === 'confirm');
  }

  onDestroy(() => {
    resolvePending?.(false);
    resolvePending = null;
  });
</script>

<dialog
  bind:this={dialog}
  on:close={finish}
  aria-label={message}
  class="tw:max-w-[min(30rem,calc(100%-2rem))] tw:border tw:border-solid tw:border-[var(--border-subtle)] tw:rounded-[var(--radius-md)] tw:p-[1.5rem] tw:text-[var(--ink-primary)] tw:bg-[var(--bg-surface)] tw:shadow-[var(--shadow-md)]"
>
  <form method="dialog">
    <p class="tw:mt-0 tw:mr-0 tw:mb-[1.5rem] tw:ml-0 tw:whitespace-pre-wrap">{message}</p>
    <div class="actions tw:flex tw:justify-end tw:gap-[0.75rem]">
      <button bind:this={cancelButton} class="secondary" value="cancel">{translate('Hủy', 'Cancel', language)}</button>
      <button value="confirm">{translate('Xác nhận', 'Confirm', language)}</button>
    </div>
  </form>
</dialog>

<style>
  dialog::backdrop { background: rgba(15, 23, 42, 0.5); backdrop-filter: blur(4px); }
</style>
