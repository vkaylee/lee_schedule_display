<script>
  import Icon from './Icon.svelte';

  let {
    open = false,
    title = '',
    badge = '',
    busy = false,
    size = 'md',
    closeLabel = 'Close',
    onclose,
    children,
  } = $props();

  let dialogEl = $state(null);
  let pointerDownOnBackdrop = false;
  const titleId = `modal-title-${Math.random().toString(36).slice(2, 9)}`;

  $effect(() => {
    if (!dialogEl) return;
    if (open) {
      if (!dialogEl.open) {
        dialogEl.showModal();
        const firstField = dialogEl.querySelector('.ui-modal-body input:not([type="hidden"]):not([disabled]), .ui-modal-body select:not([disabled]), .ui-modal-body textarea:not([disabled])');
        if (firstField) firstField.focus({ preventScroll: true });
      }
    } else if (dialogEl.open) {
      dialogEl.close();
    }
  });

  function requestClose() {
    if (busy) return;
    onclose?.();
  }

  function handleCancel(event) {
    event.preventDefault();
    requestClose();
  }

  function handlePointerDown(event) {
    pointerDownOnBackdrop = event.target === dialogEl;
  }

  function handleClick(event) {
    if (pointerDownOnBackdrop && event.target === dialogEl) requestClose();
    pointerDownOnBackdrop = false;
  }
</script>

<dialog
  bind:this={dialogEl}
  class={`ui-modal tw:m-auto tw:p-0 tw:max-h-[calc(100dvh-2rem)] tw:border tw:border-solid tw:border-[var(--border-subtle)] tw:rounded-[var(--radius-lg)] tw:bg-[var(--bg-surface)] tw:text-[var(--ink-primary)] tw:shadow-[var(--shadow-md)] tw:overflow-hidden ${size === 'lg' ? 'ui-modal--lg tw:w-[min(calc(100vw-2rem),38rem)]' : 'tw:w-[min(calc(100vw-2rem),32rem)]'}`.trim()}
  aria-labelledby={titleId}
  oncancel={handleCancel}
  onpointerdown={handlePointerDown}
  onclick={handleClick}
>
  {#if open}
    <div class="ui-modal-surface tw:flex tw:flex-col tw:max-h-[calc(100dvh-2rem)]">
      <header class="ui-modal-head tw:flex tw:items-center tw:justify-between tw:gap-[0.75rem] tw:py-[0.9rem] tw:px-[1.1rem] tw:min-[761px]:py-[1.05rem] tw:min-[761px]:px-[1.35rem] tw:border-0 tw:border-b tw:border-solid tw:border-[var(--border-subtle)] tw:bg-[var(--bg-subtle)]">
        <div class="ui-modal-title-row tw:flex tw:flex-wrap tw:items-center tw:gap-[0.5rem] tw:min-w-0">
          <h3 id={titleId}>{title}</h3>
          {#if badge}<span class="ui-pill ui-pill--warning">{badge}</span>{/if}
        </div>
        <button
          type="button"
          class="ui-modal-close"
          aria-label={closeLabel}
          disabled={busy}
          onclick={requestClose}
        >
          <Icon name="close" />
        </button>
      </header>
      <div class="ui-modal-body tw:pt-[1rem] tw:px-[1.1rem] tw:pb-[1.15rem] tw:min-[761px]:pt-[1.25rem] tw:min-[761px]:px-[1.35rem] tw:min-[761px]:pb-[1.35rem] tw:overflow-y-auto">
        {@render children?.()}
      </div>
    </div>
  {/if}
</dialog>
