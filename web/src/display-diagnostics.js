// ponytail: local, on-demand diagnostics; add telemetry only with an explicit privacy contract.
export function displayDiagnostics(doc, win) {
  const supports = (property, value) => Boolean(win.CSS && win.CSS.supports && win.CSS.supports(property, value));
  return {
    userAgent: win.navigator.userAgent,
    viewport: `${win.innerWidth}x${win.innerHeight}, DPR ${win.devicePixelRatio}`,
    css: Array.from(doc.querySelectorAll('link[rel="stylesheet"]')).map(link => link.href.split(/[?#]/)[0].split('/').pop()),
    support: {
      grid: supports('display', 'grid'),
      subgrid: supports('grid-template-columns', 'subgrid'),
      tracks: supports('grid-template-columns', 'minmax(0, 3fr) minmax(0, 2fr)'),
      container: supports('container-type', 'inline-size'),
      cqi: supports('width', '1cqi'),
      cqh: supports('height', '1cqh'),
    },
    rows: Array.from(doc.querySelectorAll('.presence-item')).filter(row => !row.hidden).slice(0, 12).map((row, index) => {
      const rect = row.getBoundingClientRect();
      const status = row.querySelector('.presence-status-wrap');
      const box = status && status.getBoundingClientRect();
      const style = win.getComputedStyle(row);
      return {
        row: index + 1,
        width: Math.round(rect.width),
        display: style.display,
        columns: style.gridTemplateColumns,
        statusOffset: box ? Math.round(box.left - rect.left) : null,
        statusWidth: box ? Math.round(box.width) : null,
      };
    }),
  };
}
