export function guardBeforeUnload(event, dirty, saving) {
  if (!dirty && !saving) return;
  event.preventDefault();
  event.returnValue = '';
}
