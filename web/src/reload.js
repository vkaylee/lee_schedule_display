// ponytail: coalesce reloads within one page; use a shared coordinator if cross-tab traffic becomes excessive.
export function coalescedReload(reload) {
  let running = null, pending = false;
  return function requestReload() {
    pending = true;
    if (!running) {
      running = (async () => {
        while (pending) {
          pending = false;
          await reload();
        }
      })().finally(() => {
        running = null;
        if (pending) void requestReload().catch(() => {});
      });
    }
    return running;
  };
}
