<script>
  import { tick } from 'svelte';
  import Icon from './Icon.svelte';

  const LANGUAGES = [
    { code: 'vi', label: 'Tiếng Việt', tag: 'VI' },
    { code: 'en', label: 'English', tag: 'EN' },
    { code: 'zh-CN', label: '简体中文', tag: '中文' },
  ];

  let {
    id = 'account-language',
    value = 'vi',
    label = 'Language',
    surface = 'header',
    align = '',
    disabled = false,
    onchange,
  } = $props();

  let open = $state(false);
  let activeIndex = $state(0);
  let rootEl = $state(null);
  let triggerEl = $state(null);
  let listboxEl = $state(null);

  let listboxId = $derived(`${id}-listbox`);
  const optionId = (index) => `${id}-option-${index}`;
  let current = $derived(LANGUAGES.find((item) => item.code === value) || LANGUAGES[0]);

  $effect(() => {
    if (disabled && open) open = false;
  });

  async function openMenu(focusIndex) {
    if (disabled) return;
    const selectedIndex = Math.max(0, LANGUAGES.findIndex((item) => item.code === value));
    activeIndex = typeof focusIndex === 'number' ? focusIndex : selectedIndex;
    open = true;
    await tick();
    listboxEl?.focus({ preventScroll: true });
  }

  function closeMenu(restoreFocus = false) {
    open = false;
    if (restoreFocus) triggerEl?.focus({ preventScroll: true });
  }

  function toggleMenu() {
    if (open) closeMenu(false);
    else openMenu();
  }

  function selectOption(code) {
    closeMenu(true);
    if (code !== value) onchange?.(code);
  }

  function handleTriggerKeydown(event) {
    if (disabled) return;
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault();
      openMenu();
    }
  }

  function handleListboxKeydown(event) {
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      activeIndex = (activeIndex + 1) % LANGUAGES.length;
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      activeIndex = (activeIndex - 1 + LANGUAGES.length) % LANGUAGES.length;
    } else if (event.key === 'Home') {
      event.preventDefault();
      activeIndex = 0;
    } else if (event.key === 'End') {
      event.preventDefault();
      activeIndex = LANGUAGES.length - 1;
    } else if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      selectOption(LANGUAGES[activeIndex].code);
    } else if (event.key === 'Escape') {
      event.preventDefault();
      closeMenu(true);
    } else if (event.key === 'Tab') {
      open = false;
    }
  }

  function handleWindowPointerDown(event) {
    if (open && rootEl && !rootEl.contains(event.target)) {
      open = false;
    }
  }
</script>

<svelte:window onpointerdown={handleWindowPointerDown} />

<div class="lang-menu" class:is-light={surface === 'light'} class:is-right={align === 'right'} bind:this={rootEl}>
  <button
    bind:this={triggerEl}
    {id}
    type="button"
    class="lang-trigger"
    aria-haspopup="listbox"
    aria-expanded={open}
    aria-controls={listboxId}
    aria-label={`${label}: ${current.label}`}
    {disabled}
    onclick={toggleMenu}
    onkeydown={handleTriggerKeydown}
  >
    <Icon name="globe" class="lang-globe" />
    <span class="lang-current">{current.label}</span>
    <Icon name="chevron-down" class={`lang-chevron ${open ? 'is-open' : ''}`.trim()} />
  </button>

  {#if open}
    <div
      bind:this={listboxEl}
      id={listboxId}
      class="lang-listbox"
      role="listbox"
      tabindex="-1"
      aria-label={label}
      aria-activedescendant={optionId(activeIndex)}
      onkeydown={handleListboxKeydown}
    >
      {#each LANGUAGES as lang, index (lang.code)}
        {@const selected = lang.code === value}
        <button
          id={optionId(index)}
          type="button"
          role="option"
          tabindex="-1"
          class="lang-option"
          class:is-selected={selected}
          class:is-active={index === activeIndex}
          aria-selected={selected}
          onmouseenter={() => (activeIndex = index)}
          onclick={() => selectOption(lang.code)}
        >
          <span class="lang-option-main">
            <span class="lang-tag" aria-hidden="true">{lang.tag}</span>
            <span class="lang-option-label">{lang.label}</span>
          </span>
          <span class="lang-check-slot" aria-hidden="true">
            {#if selected}
              <Icon name="check" class="lang-check" />
            {/if}
          </span>
        </button>
      {/each}
    </div>
  {/if}
</div>

<style>
  .lang-menu {
    position: relative;
    display: inline-block;
  }

  .lang-menu .lang-trigger {
    display: inline-flex;
    align-items: center;
    gap: 0.45rem;
    min-height: 2.35rem;
    padding: 0.35rem 0.65rem 0.35rem 0.7rem;
    border: 1px solid rgba(255, 255, 255, 0.24);
    border-radius: var(--radius-sm);
    background: rgba(255, 255, 255, 0.08);
    color: var(--ink-on-header);
    font: inherit;
    font-weight: 550;
    cursor: pointer;
    transition:
      background var(--duration-fast) var(--ease-out),
      border-color var(--duration-fast) var(--ease-out);
  }

  .lang-menu .lang-trigger:hover:not(:disabled) {
    background: var(--bg-header-hover);
    border-color: rgba(255, 255, 255, 0.42);
    color: #ffffff;
  }

  .lang-menu .lang-trigger[aria-expanded='true'] {
    background: var(--bg-header-hover);
    border-color: color-mix(in srgb, var(--bg-header-accent, #818cf8) 75%, transparent);
  }

  .lang-menu .lang-trigger:focus-visible {
    outline: 2px solid var(--bg-header-accent, #818cf8);
    outline-offset: 2px;
  }

  .lang-menu .lang-trigger:disabled {
    opacity: 0.55;
    cursor: not-allowed;
  }

  .lang-menu.is-light .lang-trigger {
    min-height: 2.75rem;
    padding: 0.55rem 0.75rem 0.55rem 0.85rem;
    border-color: var(--border-strong);
    background: #ffffff;
    color: var(--ink-primary);
    font-size: 0.9rem;
    font-weight: 600;
  }

  .lang-menu.is-light .lang-trigger:hover:not(:disabled),
  .lang-menu.is-light .lang-trigger[aria-expanded='true'] {
    background: var(--bg-subtle);
    border-color: var(--accent);
    color: var(--ink-primary);
  }

  .lang-menu.is-light .lang-trigger:focus-visible {
    outline: 3px solid var(--focus-ring);
    outline-offset: 2px;
  }

  :global(.lang-globe) {
    width: 1rem;
    height: 1rem;
    color: var(--bg-header-accent, #818cf8);
  }

  .lang-menu.is-light :global(.lang-globe) {
    color: var(--accent);
  }

  .lang-current {
    white-space: nowrap;
  }

  :global(.lang-chevron) {
    width: 0.95rem;
    height: 0.95rem;
    opacity: 0.8;
    transition: transform var(--duration-fast) var(--ease-out);
  }

  :global(.lang-chevron.is-open) {
    transform: rotate(180deg);
  }

  .lang-listbox {
    position: absolute;
    top: calc(100% + 0.4rem);
    right: 0;
    z-index: 40;
    min-width: max(100%, 12rem);
    display: grid;
    gap: 0.2rem;
    padding: 0.35rem;
    background: var(--bg-surface);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    box-shadow: var(--shadow-md);
    transform-origin: top right;
    animation: lang-pop var(--duration-fast) var(--ease-out);
  }

  .lang-menu.is-light .lang-listbox {
    left: 0;
    right: auto;
    transform-origin: top left;
  }

  .lang-listbox:focus {
    outline: none;
  }

  .lang-listbox:focus-visible .lang-option.is-active {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
  }

  .lang-menu .lang-option {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
    width: 100%;
    min-height: 2.35rem;
    padding: 0.45rem 0.6rem;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--ink-primary);
    font: inherit;
    font-size: 0.875rem;
    font-weight: 500;
    text-align: left;
    cursor: pointer;
    transition: background var(--duration-fast) var(--ease-out), color var(--duration-fast) var(--ease-out);
  }

  .lang-menu .lang-option.is-active,
  .lang-menu .lang-option:hover:not(:disabled) {
    background: var(--bg-subtle);
    border-color: transparent;
    color: var(--ink-primary);
  }

  .lang-menu .lang-option.is-selected,
  .lang-menu .lang-option.is-selected:hover:not(:disabled) {
    background: var(--accent-soft);
    color: var(--accent-ink);
    font-weight: 650;
  }

  .lang-menu .lang-option.is-selected.is-active {
    background: var(--accent-soft-hover);
    color: var(--accent-ink);
  }

  .lang-option-main {
    display: inline-flex;
    align-items: center;
    gap: 0.55rem;
    min-width: 0;
  }

  .lang-tag {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-width: 2rem;
    padding: 0.12rem 0.35rem;
    border-radius: 0.3rem;
    background: var(--bg-muted);
    color: var(--ink-secondary);
    font-family: var(--font-mono);
    font-size: 0.7rem;
    font-weight: 700;
    letter-spacing: 0.03em;
    flex-shrink: 0;
  }

  .lang-option.is-selected .lang-tag {
    background: var(--accent-glow);
    color: var(--accent-ink);
  }

  .lang-option-label {
    white-space: nowrap;
  }

  .lang-check-slot {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 1rem;
    height: 1rem;
    flex-shrink: 0;
  }

  :global(.lang-check) {
    width: 1rem;
    height: 1rem;
    color: var(--accent);
  }

  @keyframes lang-pop {
    from {
      opacity: 0;
      transform: translateY(-4px) scale(0.98);
    }
    to {
      opacity: 1;
      transform: translateY(0) scale(1);
    }
  }

  @media (max-width: 480px) {
    .lang-menu:not(.is-right) .lang-listbox {
      left: 0;
      right: auto;
      transform-origin: top left;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .lang-trigger,
    :global(.lang-chevron),
    .lang-option {
      transition: none;
    }

    .lang-listbox {
      animation: none;
    }
  }
</style>
