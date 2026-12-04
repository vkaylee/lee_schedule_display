<script>
  import { spacingEdges, spacingValue, setSpacing } from './display-layout.js';
  import { translate } from './i18n.js';

  let { target, language, onchange } = $props();
  const t = (vi, en) => translate(vi, en, language);
  const properties = [
    'padding',
    'margin',
  ];
  const sides = ['top', 'right', 'bottom', 'left'];
  const sideLabels = { top: ['Trên', 'Top'], right: ['Phải', 'Right'], bottom: ['Dưới', 'Bottom'], left: ['Trái', 'Left'] };
  function isLinked(value) {
    if (value == null || typeof value === 'number') return true;
    const edges = spacingEdges(value);
    return sides.every(side => edges[side] === edges.top);
  }
  let linked = $state(Object.fromEntries(properties.map(property => [property, isLinked(spacingValue(target, property))])));

  function toggle(property) {
    if (!linked[property]) {
      const value = spacingValue(target, property);
      if (value != null) onchange(setSpacing(target, property, spacingEdges(value).top));
    }
    linked[property] = !linked[property];
  }
  function update(property, side, input) {
    const current = spacingValue(target, property);
    if (input.value === '' && !input.validity.badInput && linked[property]) {
      onchange(setSpacing(target, property, undefined));
      return;
    }
    const value = input.valueAsNumber;
    if (input.value === '' || !Number.isInteger(value) || value < 0 || value > 128) {
      input.value = current == null ? '' : String(linked[property] ? spacingEdges(current).top : spacingEdges(current)[side]);
      return;
    }
    onchange(setSpacing(target, property, linked[property] ? value : { ...spacingEdges(current ?? 0), [side]: value }));
  }
</script>

<div class="spacing-control">
  {#each properties as property (property)}
    {@const value = spacingValue(target, property)}
    {@const edges = value == null ? null : spacingEdges(value)}
    {@const label = property === 'padding' ? t('Khoảng đệm (px)', 'Padding (px)') : t('Lề (px)', 'Margin (px)')}
    <fieldset>
      <legend>{label}</legend>
      <div class="spacing-actions">
        <button type="button" class="secondary link-toggle" aria-pressed={linked[property]} aria-label={`${t('Liên kết các cạnh', 'Link sides')}: ${label}`} onclick={() => toggle(property)}>{linked[property] ? t('Đã liên kết', 'Linked') : t('Từng cạnh', 'Individual sides')}</button>
        <button type="button" class="secondary" aria-label={`${t('Mặc định', 'Default')}: ${label}`} onclick={() => onchange(setSpacing(target, property, undefined))}>{t('Mặc định', 'Default')}</button>
      </div>
      <div class:edges={!linked[property]} class="spacing-inputs">
        {#each linked[property] ? ['top'] : sides as side (side)}
          <label>
            <span>{linked[property] ? t('Tất cả các cạnh', 'All sides') : t(...sideLabels[side])}</span>
            <input type="number" min="0" max="128" step="1" placeholder={linked[property] ? t('Mặc định', 'Default') : '—'} title={t('Mặc định', 'Default')} value={edges?.[side] ?? ''} onchange={(event) => update(property, side, event.currentTarget)} />
          </label>
        {/each}
      </div>
    </fieldset>
  {/each}
</div>

<style>
  .spacing-control { display: grid; gap: 0.75rem; }
  fieldset { min-width: 0; margin: 0; padding: 0.65rem; border: 1px solid var(--border-subtle, #cbd5e1); border-radius: 0.5rem; background: var(--bg-subtle, #f8fafc); }
  legend { font-size: 0.85rem; font-weight: 650; padding-inline: 0.25rem; }
  .spacing-actions { display: flex; justify-content: space-between; gap: 0.4rem; margin-bottom: 0.55rem; }
  .spacing-actions button { min-height: 2.5rem; padding: 0.3rem 0.6rem; font-size: 0.8rem; }
  .spacing-actions button[aria-pressed='true'] { background: var(--accent-soft, #eef2ff); border-color: var(--accent-border, #c7d2fe); color: var(--accent-ink, #3730a3); }
  .spacing-inputs { display: grid; gap: 0.45rem; }
  .spacing-inputs.edges { grid-template-columns: repeat(4, minmax(0, 1fr)); }
  label { display: grid; gap: 0.25rem; min-width: 0; font-size: 0.78rem; color: var(--ink-muted, #475569); }
  input { width: 100%; min-width: 0; min-height: 2.75rem; padding: 0.4rem; font-size: 1rem; color: var(--ink-primary, #0f172a); }
  .spacing-inputs:not(.edges) label { grid-template-columns: 1fr minmax(5rem, 7rem); align-items: center; }
  @media (max-width: 380px) { .spacing-inputs.edges { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
</style>
