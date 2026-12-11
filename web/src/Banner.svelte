<script>
  import Icon from './Icon.svelte';
  let { kind = 'info', text = '', role = undefined, class: extraClass = '' } = $props();
  const iconName = $derived(
    kind === 'success' ? 'check-circle' : kind === 'warning' ? 'warning' : kind === 'info' ? 'shield' : 'alert'
  );
  const resolvedRole = $derived(role ?? (kind === 'error' ? 'alert' : 'status'));
  const kindClasses = {
    error: 'tw:bg-banner-error-bg tw:border-banner-error-border tw:border-l-banner-error-accent tw:text-banner-error-ink',
    success: 'tw:bg-banner-success-bg tw:border-banner-success-border tw:border-l-banner-success-accent tw:text-banner-success-ink',
    warning: 'tw:bg-banner-warning-bg tw:border-banner-warning-border tw:border-l-banner-warning-accent tw:text-banner-warning-ink',
    info: 'tw:bg-banner-info-bg tw:border-banner-info-border tw:border-l-banner-info-accent tw:text-banner-info-ink',
  };
  const variantClasses = $derived(Object.hasOwn(kindClasses, kind) ? kindClasses[kind] : '');
</script>

<p class={`ui-banner ui-banner--${kind} tw:flex tw:items-start tw:gap-[0.65rem] tw:my-[0.75rem] tw:mx-0 tw:py-[0.85rem] tw:px-[1rem] tw:rounded-banner tw:border tw:border-solid tw:text-[0.92rem] tw:leading-[1.45] ${variantClasses || 'tw:border-transparent'} ${variantClasses ? 'tw:border-l-4' : ''} ${extraClass}`.trim()} role={resolvedRole}>
  <Icon name={iconName} />
  <span>{text}</span>
</p>
