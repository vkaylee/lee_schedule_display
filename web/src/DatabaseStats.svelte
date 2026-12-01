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

<section class="db-stats" aria-labelledby="db-stats-heading">
  <div class="db-stats-header">
    <div>
      <p class="section-kicker">{t('GIÁM SÁT HỆ THỐNG', 'SYSTEM MONITORING')}</p>
      <h2 id="db-stats-heading">{t('Trạng thái pool cơ sở dữ liệu', 'Database pool status')}</h2>
      <p>{t('Thống kê theo process hiện tại. Khởi động lại sẽ đặt lại bộ đếm chờ.', 'Per-process statistics. Restart resets wait counters.')}</p>
    </div>
    <div class="db-stats-status" aria-live="polite">
      {#if streamState === 'live' && updatedAt}
        <span class="db-stats-ts">
          {t('Cập nhật lúc', 'Updated at')} {formatTimestamp(updatedAt, language)}
        </span>
      {:else if streamState === 'connecting' || streamState === 'reconnecting'}
        <span class="ui-loading db-stats-ts" role="status">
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
    <p class="ui-loading db-stats-loading" role="status">
      <span class="ui-spinner" aria-hidden="true"></span>
      <span>{t('Đang tải thống kê pool…', 'Loading pool statistics…')}</span>
    </p>
  {/if}

  {#if stats}
    <div class="db-stats-grid" class:db-stats-stale={streamState === 'stale'}>
      {#each poolNames as pool (pool)}
        {@const p = stats[pool]}
        <article class="db-pool-card" aria-label={poolLabel(pool)}>
          <h3 class="db-pool-title">{poolLabel(pool)}</h3>
          <dl class="db-pool-rows">
            <div class="db-pool-row">
              <dt>{t('Giới hạn kết nối', 'Max open')}</dt>
              <dd>{p.max_open === 0 ? '∞' : p.max_open}</dd>
            </div>
            <div class="db-pool-row">
              <dt>{t('Đang mở', 'Open')}</dt>
              <dd>{p.open}</dd>
            </div>
            <div class="db-pool-row">
              <dt>{t('Đang dùng', 'In use')}</dt>
              <dd>{p.in_use}</dd>
            </div>
            <div class="db-pool-row">
              <dt>{t('Đang rảnh', 'Idle')}</dt>
              <dd>{p.idle}</dd>
            </div>
            <div class="db-pool-row">
              <dt>{t('Số lần chờ', 'Wait count')}</dt>
              <dd>{p.wait_count}</dd>
            </div>
            <div class="db-pool-row">
              <dt>{t('Tổng thời gian chờ', 'Wait duration')}</dt>
              <dd>{formatNanos(p.wait_duration_ns)}</dd>
            </div>
          </dl>
        </article>
      {/each}
    </div>
    <p class="db-stats-note">
      {t('Env: DB_MAX_READ_CONNS (mặc định 3). Pool ghi cố định 1 kết nối. Khởi động lại để áp dụng thay đổi.', 'Env: DB_MAX_READ_CONNS (default 3). Write pool is fixed at 1. Restart to apply changes.')}
    </p>
  {/if}
</section>

<style>
  .db-stats {
    container-type: inline-size;
  }

  .db-stats-header {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    justify-content: space-between;
    gap: 1rem;
    margin-bottom: 1.25rem;
  }

  .db-stats-header h2 {
    margin: 0;
  }

  .db-stats-header p {
    margin: 0.3rem 0 0;
    font-size: 0.9rem;
    color: var(--ink-muted);
  }

  .db-stats-status {
    flex-shrink: 0;
    padding-top: 0.25rem;
  }

  .db-stats-ts {
    font-size: 0.82rem;
    color: var(--ink-muted);
  }

  .db-stats-loading {
    margin: 1.25rem 0;
  }

  .db-stats-grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 1rem;
    margin-block: 0.75rem;
    transition: opacity var(--duration-fast) var(--ease-out);
  }

  .db-stats-stale {
    opacity: 0.72;
  }

  @container (max-width: 520px) {
    .db-stats-grid {
      grid-template-columns: 1fr;
    }
  }

  .db-pool-card {
    padding: 1.2rem 1.3rem;
    background: var(--bg-subtle);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
  }

  .db-pool-title {
    margin: 0 0 0.9rem;
    font-size: 0.88rem;
    font-weight: 700;
    letter-spacing: 0.05em;
    text-transform: uppercase;
    color: var(--ink-secondary);
  }

  .db-pool-rows {
    display: grid;
    gap: 0.45rem;
    margin: 0;
  }

  .db-pool-row {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    gap: 0.5rem;
    font-size: 0.9rem;
  }

  .db-pool-row dt {
    color: var(--ink-muted);
    font-weight: 400;
  }

  .db-pool-row dd {
    margin: 0;
    font-weight: 650;
    font-variant-numeric: tabular-nums;
    color: var(--ink-primary);
  }

  .db-stats-note {
    margin: 0.85rem 0 0;
    font-size: 0.8rem;
    color: var(--ink-muted);
  }
</style>
