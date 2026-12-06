<script>
  import { onMount } from 'svelte';
  import { translate } from '../i18n.js';
  let { block, presence, clock = new Date(), zone = 'UTC', language = 'vi', stale = false } = $props();
  const t = (vi, en) => translate(vi, en, language);
  let elapsed = $state(0);
  $effect(() => { clock; elapsed = 0; });
  onMount(() => {
    const timer = setInterval(() => { elapsed += 1000; }, 1000);
    return () => clearInterval(timer);
  });
  let today = $derived(new Intl.DateTimeFormat('en-CA', { timeZone: zone, year: 'numeric', month: '2-digit', day: '2-digit' }).format(new Date(clock.getTime() + elapsed)));
</script>
<div class="presence">
  <strong class="heading">{t('Hiện diện', 'Presence')}</strong>
  {#if !block.presence?.employees?.length}
    <p>{t('Chưa có nhân viên', 'No employees configured')}</p>
  {:else}
    <table>
      <thead><tr><th scope="col">ID</th><th scope="col">{t('Tên', 'Name')}</th><th scope="col">{t('Trạng thái', 'Status')}</th></tr></thead>
      <tbody>
        {#each block.presence.employees as employee, index (index)}
          {@const status = presence?.date === today ? presence.employees?.[employee.id.trim()] : null}
          <tr>
            <td>{employee.id}</td>
            <th scope="row">{employee.name}</th>
            <td class="state">{status?.present === true ? t('Có mặt', 'Present') : status?.present === false ? t('Chưa có mặt', 'Not yet present') : t('Không khả dụng', 'Unavailable')}{#if status?.stale || stale}<small>{t('Dữ liệu có thể đã cũ', 'Data may be outdated')}</small>{/if}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  {/if}
</div>
<style>
  .presence { width: 100%; min-height: 0; color: var(--w-fg, #0f172a); font-size: calc(1rem * var(--w-font-scale, 1)); }
  .heading { display: block; margin-bottom: .6em; }
  table { width: 100%; table-layout: fixed; border-collapse: collapse; }
  th, td { padding: .4em; text-align: left; overflow-wrap: anywhere; border-bottom: 1px solid currentColor; }
  th:first-child, td:first-child { width: 20%; }
  th:last-child, td:last-child { width: 38%; text-align: right; }
  tbody th { font-weight: 600; }
  small { display: block; font-size: .8em; }
</style>
