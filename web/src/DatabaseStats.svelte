<script>
  import { onMount } from 'svelte';
  import Banner from './Banner.svelte';
  import { createStatsStream, formatNanos, formatTimestamp } from './database-stats.js';
  import { translate } from './i18n.js';

  let { language = 'vi' } = $props();
  let t = $derived((vi, en) => translate(vi, en, language));

  let stats = $state(null);
  let streamState = $state('connecting');
  let updatedAt = $state(0);

  const poolNames = 'read,write'.split(',');
  const poolLabel = (pool) =>
    pool === 'read' ? t('Pool đọc', 'Read pool') : t('Pool ghi', 'Write pool');

  onMount(() => {
    const stream = createStatsStream({
      url: '/api/admin/database/events',
      onStats: (s) => {
        stats = s;
        updatedAt = Date.now();
      },
      onState: (s) => {
        streamState = s;
      },
    });
    return () => stream.close();
  });
</script>

<section class="db-stats tw:@container" aria-labelledby="db-stats-heading">
  <div class="db-stats-header tw:flex tw:flex-wrap tw:items-start tw:justify-between tw:gap-[1rem] tw:mb-[1.25rem]">
    <div>
      <p class="section-kicker">{t('GIÁM SÁT HỆ THỐNG', 'SYSTEM MONITORING')}</p>
      <h2 id="db-stats-heading">{t('Trạng thái pool cơ sở dữ liệu', 'Database pool status')}</h2>
      <p class="tw:mt-[0.3rem] tw:mb-0 tw:text-[0.9rem]">{t('Thống kê theo process hiện tại. Khởi động lại sẽ đặt lại bộ đếm chờ.', 'Per-process statistics. Restart resets wait counters.')}</p>
    </div>
    <div class="db-stats-status tw:shrink-0 tw:pt-[0.25rem]" aria-live="polite">
      {#if streamState === 'live' && updatedAt}
        <span class="db-stats-ts tw:text-[0.82rem] tw:text-[var(--ink-muted)]">
          {t('Cập nhật lúc', 'Updated at')} {formatTimestamp(updatedAt, language)}
        </span>
      {:else if streamState === 'connecting' || streamState === 'reconnecting'}
        <span class="ui-loading db-stats-ts tw:text-[0.82rem] tw:text-[var(--ink-muted)]" role="status">
          <span class="ui-spinner" aria-hidden="true"></span>
          <span>{streamState === 'connecting' ? t('Đang kết nối…', 'Connecting…') : t('Đang kết nối lại…', 'Reconnecting…')}</span>
        </span>
      {/if}
    </div>
  </div>

  {#if streamState === 'disconnected'}
    <Banner kind="error" text={t('Mất kết nối SSE. Đang thử lại sau 5 giây…', 'SSE connection lost. Retrying in 5 seconds…')} />
  {:else if streamState === 'stale' && stats}
    <Banner kind="warning" text={t('Dữ liệu có thể đã cũ — không nhận được cập nhật gần đây.', 'Data may be stale — no recent update received.')} />
  {:else if (streamState === 'connecting' || streamState === 'reconnecting') && !stats}
    <p class="ui-loading db-stats-loading tw:my-[1.25rem]" role="status">
      <span class="ui-spinner" aria-hidden="true"></span>
      <span>{t('Đang tải thống kê pool…', 'Loading pool statistics…')}</span>
    </p>
  {/if}

  {#if stats}
    <div class={`db-stats-grid tw:grid tw:grid-cols-2 tw:@max-[520px]:grid-cols-1 tw:gap-[1rem] tw:my-[0.75rem] tw:transition-opacity tw:duration-[var(--duration-fast)] tw:ease-[var(--ease-out)] ${streamState === 'stale' ? 'db-stats-stale tw:opacity-[0.72]' : ''}`}>
      {#each poolNames as pool (pool)}
        {@const p = stats[pool]}
        <article class="db-pool-card tw:py-[1.2rem] tw:px-[1.3rem] tw:bg-[var(--bg-subtle)] tw:border tw:border-solid tw:border-[var(--border-subtle)] tw:rounded-[var(--radius-md)]" aria-label={poolLabel(pool)}>
          <h3 class="db-pool-title tw:font-bold tw:uppercase">{poolLabel(pool)}</h3>
          <dl class="db-pool-rows tw:grid tw:gap-[0.45rem] tw:m-0">
            <div class="db-pool-row tw:flex tw:justify-between tw:items-baseline tw:gap-[0.5rem] tw:text-[0.9rem]">
              <dt class="tw:text-[var(--ink-muted)] tw:font-normal">{t('Giới hạn kết nối', 'Max open')}</dt>
              <dd class="tw:m-0 tw:font-[650] tw:tabular-nums tw:text-[var(--ink-primary)]">{p.max_open === 0 ? '∞' : p.max_open}</dd>
            </div>
            <div class="db-pool-row tw:flex tw:justify-between tw:items-baseline tw:gap-[0.5rem] tw:text-[0.9rem]">
              <dt class="tw:text-[var(--ink-muted)] tw:font-normal">{t('Đang mở', 'Open')}</dt>
              <dd class="tw:m-0 tw:font-[650] tw:tabular-nums tw:text-[var(--ink-primary)]">{p.open}</dd>
            </div>
            <div class="db-pool-row tw:flex tw:justify-between tw:items-baseline tw:gap-[0.5rem] tw:text-[0.9rem]">
              <dt class="tw:text-[var(--ink-muted)] tw:font-normal">{t('Đang dùng', 'In use')}</dt>
              <dd class="tw:m-0 tw:font-[650] tw:tabular-nums tw:text-[var(--ink-primary)]">{p.in_use}</dd>
            </div>
            <div class="db-pool-row tw:flex tw:justify-between tw:items-baseline tw:gap-[0.5rem] tw:text-[0.9rem]">
              <dt class="tw:text-[var(--ink-muted)] tw:font-normal">{t('Đang rảnh', 'Idle')}</dt>
              <dd class="tw:m-0 tw:font-[650] tw:tabular-nums tw:text-[var(--ink-primary)]">{p.idle}</dd>
            </div>
            <div class="db-pool-row tw:flex tw:justify-between tw:items-baseline tw:gap-[0.5rem] tw:text-[0.9rem]">
              <dt class="tw:text-[var(--ink-muted)] tw:font-normal">{t('Số lần chờ', 'Wait count')}</dt>
              <dd class="tw:m-0 tw:font-[650] tw:tabular-nums tw:text-[var(--ink-primary)]">{p.wait_count}</dd>
            </div>
            <div class="db-pool-row tw:flex tw:justify-between tw:items-baseline tw:gap-[0.5rem] tw:text-[0.9rem]">
              <dt class="tw:text-[var(--ink-muted)] tw:font-normal">{t('Tổng thời gian chờ', 'Wait duration')}</dt>
              <dd class="tw:m-0 tw:font-[650] tw:tabular-nums tw:text-[var(--ink-primary)]">{formatNanos(p.wait_duration_ns)}</dd>
            </div>
          </dl>
        </article>
      {/each}
    </div>
    <p class="db-stats-note tw:mt-[0.85rem] tw:mb-0 tw:text-[0.8rem]">
      {t('Env: DB_MAX_READ_CONNS (mặc định 3). Pool ghi cố định 1 kết nối. Khởi động lại để áp dụng thay đổi.', 'Env: DB_MAX_READ_CONNS (default 3). Write pool is fixed at 1. Restart to apply changes.')}
    </p>
  {/if}
</section>

<style>
  /* Unlayered .workspace-content h2/h3/p in styles.css win over @layer utilities until T16 */
  .db-stats-header h2 {
    margin: 0;
  }

  .db-stats-header p,
  .db-stats-note {
    color: var(--ink-muted);
  }

  .db-pool-title {
    margin: 0 0 0.9rem;
    font-size: 0.88rem;
    letter-spacing: 0.05em;
    color: var(--ink-secondary);
  }
</style>
