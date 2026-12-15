<script>
  import { apiFetch, displaySaveError } from './api.js';
  import { onMount, tick, untrack } from 'svelte';
  import Icon from './Icon.svelte';
  import Banner from './Banner.svelte';
  import ConfirmDialog from './ConfirmDialog.svelte';
  let confirmDialog = $state();
  import { publicDisplayUrl } from './editor-access.js';
  import DisplayCanvas from './DisplayCanvas.svelte';
  import SpacingControl from './SpacingControl.svelte';
  import { setSpacing } from './display-layout.js';
  import { translate } from './i18n.js';
  import { blockKey, clampPopoverPos, contrastRatio, defaultDisplayLayout, defaultLayoutForGrid, displayBlocks, fitBlocksToGrid, gridForConfig, gridForResolution, hasInvalidRoomAssignment, roomBlocks, resolveStatusBlock, validPresenceBlocks, validDisplayLayout, validDisplayConfig, flattenBlocks, findBlock, updateBlock, removeBlock, reorderBlock, reparentBlock, previewScenarios as scenarioLabels, loadPreviewScenarios, savePreviewScenarios } from './display-layout.js';
  const resolutionPresets = [
    { width: 1920, height: 1080 },
    { width: 1280, height: 800 },
    { width: 1024, height: 768 },
    { width: 3840, height: 2160 },
    { width: 1080, height: 1920 },
    { width: 800, height: 1280 }
  ];
  import { statusScenarios, WIDGET_DEFS } from './widgets/registry.js';
  const widgetIcons = {
    ...Object.fromEntries(Object.entries(WIDGET_DEFS).map(([k, v]) => [k, v.icon])),
    text: 'edit',
    rectangle: 'grid'
  };
  const colorPresets = [
    { id: 'default', vi: 'Mặc định', en: 'Default', bgColor: '', textColor: '', accentColor: '' },
    { id: 'dark', vi: 'Đêm sâu', en: 'Midnight', bgColor: '#0f172a', textColor: '#f8fafc', accentColor: '#818cf8' },
    { id: 'slate', vi: 'Xanh đêm', en: 'Cobalt', bgColor: '#1e293b', textColor: '#f8fafc', accentColor: '#38bdf8' },
    { id: 'indigo', vi: 'Chàm sáng', en: 'Indigo', bgColor: '#eef2ff', textColor: '#1e1b4b', accentColor: '#4f46e5' },
    { id: 'emerald', vi: 'Ngọc bích', en: 'Emerald', bgColor: '#ecfdf5', textColor: '#064e3b', accentColor: '#059669' },
    { id: 'warm', vi: 'Vàng ấm', en: 'Warm', bgColor: '#fffbeb', textColor: '#451a03', accentColor: '#d97706' },
    { id: 'crimson', vi: 'Đỏ hoa hồng', en: 'Rose', bgColor: '#fff1f2', textColor: '#4c0519', accentColor: '#e11d48' }
  ];
  let { canEdit = true, canReadPublicLink = false, roomsStatus = 'ready', onretryrooms = () => {}, isAdmin = false, device, rooms = [], csrf, language = 'vi', onclose, onguard = () => {} } = $props();
  const publicUrl = $derived(publicDisplayUrl(device, canReadPublicLink));
  const t = (vi, en) => translate(vi, en, language);
  let config = $state(null), selected = $state('room'), message = $state(null), busy = $state(false), saved = $state('');
  let width = $state(''), height = $state('');
  let layoutGeneration = 0;
  let resolutionPopover = $state(null), resolutionTrigger = $state(null), resolutionOpen = $state(false);
  let resolutionPos = $state({ x: 12, y: 12 });
  let zone = $state(''), zoneFailed = $state(false);
  let cameraTool = $state('select'), cameraScale = $state(1), cameraCommand = $state(null);
  let cameraMore = $state(null);
  function cameraMenuKeys(event) {
    if (event.key !== 'Escape') return;
    event.preventDefault(); event.stopPropagation();
    cameraMore.open = false;
    cameraMore.querySelector('summary')?.focus();
  }
  function commandCamera(type, values = {}) {
    cameraCommand = { id: (cameraCommand?.id || 0) + 1, type, ...values };
  }
  function cameraPercent(event) {
    const input = event.currentTarget, value = Number(input.value);
    if (input.value.trim() && Number.isFinite(value) && value >= 10 && value <= 400) commandCamera('zoom', { scale: value / 100 });
    else input.value = String(Math.round(cameraScale * 100));
  }
  let zoomMode = $state('fit'), zoom = $state(1);
  let panelOpen = $state(true), panelTab = $state('layers'), libraryOpen = $state(false), previewOnly = $state(false);
  let narrow = $state(typeof window === 'undefined' || window.innerWidth < 1024), panelEl = $state(null), panelButton = $state(null), panelTrigger = null;
  const sheetOpen = $derived(narrow && panelOpen && !previewOnly);
  async function showPanel(tab, trigger = document.activeElement) {
    if (trigger && !panelEl?.contains(trigger)) panelTrigger = trigger;
    panelTab = tab; panelOpen = true; previewOnly = false;
    await tick();
    if (narrow) panelEl?.querySelector('button')?.focus();
  }
  async function hidePanel() {
    panelOpen = false;
    await tick();
    const target = panelTrigger?.isConnected ? panelTrigger : panelButton;
    target?.focus({ preventScroll: true });
  }
  function panelKeys(event) {
    if (!sheetOpen || event.key !== 'Tab' || resolutionOpen || previewOpen || document.querySelector('dialog[open]')) return;
    const items = [...panelEl.querySelectorAll('button:not(:disabled), input:not(:disabled), select:not(:disabled), textarea:not(:disabled), a[href], [tabindex="0"]')].filter(el => el.getClientRects().length);
    if (!items.length) return;
    const first = items[0], last = items.at(-1);
    if (event.shiftKey && (document.activeElement === first || !panelEl.contains(document.activeElement))) { event.preventDefault(); last.focus(); }
    else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus(); }
  }
  function togglePreview() {
    const trigger = document.activeElement;
    previewOnly = !previewOnly;
    closePreview(); closeResolution(); closePopover(); libraryOpen = false;
    if (previewOnly) cameraMore && (cameraMore.open = false);
    tick().then(() => { if (trigger?.isConnected) trigger.focus({ preventScroll: true }); });
  }
  let previewScenarios = $state({});
  let previewOpen = $state(false), previewEl = $state(null), previewTrigger = null;
  let previewPos = $state({ x: 12, y: 12 });
  let previewRemembered = $state(true);
  async function openPreview(target, trigger) {
    if (previewOpen && selected === target) { closePreview(); return; }
    closePopover();
    selectLayer(target);
    previewTrigger = trigger;
    previewOpen = true;
    await tick();
    if (!previewOpen || !previewEl || !trigger.isConnected) return;
    const anchor = trigger.getBoundingClientRect();
    previewPos = clampPopoverPos({ x: anchor.left, y: anchor.bottom + 8 }, previewEl.getBoundingClientRect(), { width: window.innerWidth, height: window.innerHeight });
    previewEl.querySelector('button[aria-pressed="true"]')?.focus({ preventScroll: true });
  }
  function closePreview(restoreFocus = false) {
    previewOpen = false;
    if (restoreFocus) previewTrigger?.focus({ preventScroll: true });
  }
  function choosePreview(scenario) {
    if (!Object.hasOwn(scenarioLabels, scenario)) return;
    previewScenarios = { ...previewScenarios, [selected]: scenario };
    previewRemembered = savePreviewScenarios(device.id, previewScenarios);
    closePreview(true);
  }
  let previewScenario = $derived(Object.hasOwn(previewScenarios, selected) ? previewScenarios[selected] : 'busy');
  let popoverTab = $state('style');
  let expandedPart = $state('');
  let editState = $derived(previewScenario === 'empty' ? 'available' : previewScenario);
  let stateEditing = $derived(block?.type === 'status');
  let effectivePartBlock = $derived(block ? resolveStatusBlock(block, previewStatus) : null);
  let inspectorParts = $derived((WIDGET_DEFS[block?.type]?.parts || []).filter(part =>
    stateEditing ? statusScenarios[previewScenario].includes(part.id) : !part.stateOnly));
  let popoverEl = $state(null), stageEl = $state(null);
  let lastTrigger = null;
  let labels = $derived(Object.fromEntries(Object.entries(WIDGET_DEFS).map(([key, def]) => [key, t(...def.label)])));
  const key = blockKey;
  let grid = $derived(gridForConfig(config));
  let previewGrid = $derived(Number.isInteger(Number(width)) && Number.isInteger(Number(height)) && width >= 1 && height >= 1 && width <= 8192 && height <= 8192 ? gridForResolution(Number(width), Number(height)) : grid);
  let collapsed = $state({});
  let tree = $derived(config ? flattenBlocks(config.blocks) : []);
  let selectedNode = $derived(config ? findBlock(config.blocks, selected) : null);
  let block = $derived(selectedNode?.block);
  let testBusy = $state(false), testResult = $state(null), testId = 0;
  let testDraft = $derived(JSON.stringify(block?.presence));
  $effect(() => {
    if (!canEdit) {
      layoutGeneration++;
      testId++; testBusy = false; testResult = null;
      previewOpen = false; resolutionOpen = false;
      if (cameraMore) cameraMore.open = false;
    }
  });
  $effect(() => {
    selected; testDraft; device.id;
    testId++;
    testBusy = false;
    testResult = null;
  });

  async function testPresence() {
    if (!canEdit) return;
    if (!isAdmin || testBusy || !block?.presence?.employees?.length || !validPresenceBlocks([block])) return;
    const id = ++testId, target = selected, draft = testDraft, deviceId = device.id;
    testBusy = true;
    testResult = null;
    try {
      const response = await apiFetch(`/api/devices/${deviceId}/presence/test`, {
        method: 'POST', headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf }, body: draft
      });
      const data = response.ok ? await response.json() : null;
      if (id !== testId || target !== selected || draft !== testDraft || deviceId !== device.id) return;
      const employeeId = JSON.parse(draft).employees[0].id.trim();
      if (data?.ok === true && data.employeeId === employeeId && /^\d{4}-\d{2}-\d{2}$/.test(data.date) && typeof data.present === 'boolean') {
        testResult = { employeeId, date: data.date, present: data.present };
      } else {
        testResult = { error: typeof data?.error === 'string' ? data.error : 'generic' };
      }
    } catch {
      if (id === testId && target === selected && draft === testDraft && deviceId === device.id) testResult = { error: 'generic' };
    } finally {
      if (id === testId) testBusy = false;
    }
  }

  function presenceTestError(code) {
    const messages = {
      source_private: ['Nguồn trỏ đến địa chỉ riêng tư hoặc bị chặn.', 'Source points to a private or blocked address.'],
      source_dns: ['Không phân giải được tên máy chủ nguồn.', 'Could not resolve the source host.'],
      source_timeout: ['Nguồn phản hồi quá thời gian.', 'Source request timed out.'],
      source_connection: ['Không thể kết nối đến nguồn.', 'Could not connect to the source.'],
      source_size: ['Dữ liệu nguồn vượt quá giới hạn kích thước.', 'Source response exceeds the size limit.'],
      source_times: ['Dữ liệu thời gian từ nguồn không hợp lệ.', 'Source time data is invalid.'],
      source_timestamp: ['Dấu thời gian từ nguồn không hợp lệ.', 'Source timestamp is invalid.'],
      source_url: ['URL nguồn không hợp lệ hoặc không được phép.', 'Source URL is invalid or not allowed.'],
      credential_unavailable: ['Không thể dùng token đã lưu. Kiểm tra PRESENCE_TOKEN_KEY trên server hoặc nhập lại token.', 'Saved token is unavailable. Check server PRESENCE_TOKEN_KEY or enter the token again.'],
      credential_url_changed: ['URL đã đổi. Hãy thay thế hoặc xóa token đã lưu.', 'Source URL changed. Replace or clear the saved token.'],
      generic: ['Không thể kiểm tra nguồn. Hãy thử lại.', 'Could not test the source. Try again.']
    };
    const http = /^source_http_([1-5]\d\d)$/.exec(code);
    return http ? `${t('Nguồn trả về mã HTTP', 'Source returned HTTP status')} ${http[1]}.` : t(...(Object.hasOwn(messages, code) ? messages[code] : messages.generic));
  }
  let parentGrid = $derived(selectedNode?.parent || { cols: grid.cols, rows: config?.width ? grid.rows : 24 });
  let parentOptions = $derived(tree.filter(({ block: b, depth }) => b.type === 'container' && depth < 4 && key(b) !== selected && !(block?.type === 'container' && findBlock(block.children, key(b)))));
  function visibleLayers(blocks, depth = 0) {
    return [...blocks].reverse().flatMap(b => [{ block: b, depth }, ...(b.type === 'container' && !collapsed[key(b)] ? visibleLayers(b.children, depth + 1) : [])]);
  }
  function selectLayer(target) {
    if (selected !== target) { closePreview(); expandedPart = ''; }
    selected = target;
    const parents = tree.filter(({ block: b }) => b.type === 'container' && findBlock(b.children, target));
    collapsed = { ...collapsed, ...Object.fromEntries(parents.map(({ block: b }) => [key(b), false])) };
  }
  let contrastWarning = $derived(block && block.bgColor && block.textColor ? (contrastRatio(block.bgColor, block.textColor) ?? 21) < 4.5 : false);
  let resolutionPending = $derived(config && (String(width || '') !== String(config.width || '') || String(height || '') !== String(config.height || '')));
  let dirty = $derived(config && (resolutionPending || JSON.stringify(config) !== saved));
  let previewLanguage = $derived(device.language || language);
  let previewNow = $derived(Math.floor(Date.now() / 1000));
  let previewEntries = $derived(previewLanguage === 'zh-CN'
    ? [
        { starts: previewNow - 900, ends: previewNow + 1800, title: '每周产品例会', organizer: '张伟' },
        { starts: previewNow + 3600, ends: previewNow + 5400, title: '第四季度设计评审', organizer: '李娜' },
        { starts: previewNow + 7200, ends: previewNow + 9000, private: true }
      ]
    : previewLanguage === 'en'
    ? [
        { starts: previewNow - 900, ends: previewNow + 1800, title: 'Weekly Product Sync', organizer: 'Minh Nguyen' },
        { starts: previewNow + 3600, ends: previewNow + 5400, title: 'Design Review Q4', organizer: 'Lan Tran' },
        { starts: previewNow + 7200, ends: previewNow + 9000, private: true }
      ]
    : [
        { starts: previewNow - 900, ends: previewNow + 1800, title: 'Họp giao ban tuần', organizer: 'Nguyễn Minh' },
        { starts: previewNow + 3600, ends: previewNow + 5400, title: 'Đánh giá thiết kế Q4', organizer: 'Trần Lan' },
        { starts: previewNow + 7200, ends: previewNow + 9000, private: true }
      ]);
  let scenarioEntries = $derived(previewScenario === 'busy' ? previewEntries : previewScenario === 'available' ? previewEntries.slice(1) : []);
  let previewStatus = $derived(previewScenario === 'busy' ? 'Đang họp' : previewScenario === 'unknown' ? 'Không xác định' : 'Trống');
  let previewData = $derived({
    presence: {
      date: new Intl.DateTimeFormat('en-CA', { timeZone: zone || 'UTC', year: 'numeric', month: '2-digit', day: '2-digit' }).format(new Date(previewNow * 1000)),
      employees: Object.fromEntries(tree.filter(({ block: b }) => b.type === 'presence').flatMap(({ block: b }) => (b.presence?.employees || []).filter(employee => employee.id.trim()).map((employee, index) => [employee.id.trim(), { present: index % 2 === 0, stale: false }])))
    },
    rooms: Object.fromEntries(rooms.map(room => [room.id, {
      room: room.name,
      entries: room.active ? previewEntries : [],
      unavailable: !room.active
    }]))
  });
  let previewStatuses = $derived(Object.fromEntries(rooms.map(room => [room.id, room.active ? 'Đang họp' : 'Không xác định'])));
  let statusPreview = $derived(block?.type === 'status' && rooms.some(room => room.id === block.roomId && room.active)
    ? { key: selected, status: previewStatus, entries: scenarioEntries } : null);
  const setMessage = (vi, en = '', kind = 'error') => { message = vi ? { text: [vi, en || vi], kind } : null; };
  function cleanBlock(b, updates) {
    const next = { ...b, ...updates };
    for (const k of ['bgColor', 'textColor', 'accentColor', 'align', 'valign', 'subLayout']) if (!next[k]) delete next[k];
    if (!next.fontScale || next.fontScale === 100) delete next.fontScale;
    if (!next.letterSpacing) delete next.letterSpacing;
    if (!next.hideParts?.length) delete next.hideParts;
    if (next.partStyles) {
      const cleaned = {};
      for (const [part, s] of Object.entries(next.partStyles)) {
        if (!s) continue;
        const entry = {};
        if (s.textColor) entry.textColor = s.textColor;
        if (Number.isInteger(s.fontScale) && s.fontScale !== 100) entry.fontScale = s.fontScale;
        if (entry.textColor || entry.fontScale) cleaned[part] = entry;
      }
      if (Object.keys(cleaned).length) next.partStyles = cleaned;
      else delete next.partStyles;
    }
    if (next.stateParts) {
      const states = {};
      for (const [state, overrides] of Object.entries(next.stateParts)) {
        const visibility = Object.fromEntries(Object.entries(overrides.visibility || {}).filter(([, value]) => typeof value === 'boolean'));
        const partStyles = {};
        for (const [part, style] of Object.entries(overrides.partStyles || {})) {
          const entry = {};
          if (style.textColor) entry.textColor = style.textColor;
          if (Number.isInteger(style.fontScale) && style.fontScale >= 60) entry.fontScale = style.fontScale;
          if (Object.keys(entry).length) partStyles[part] = entry;
        }
        const entry = {};
        if (Object.keys(visibility).length) entry.visibility = visibility;
        if (Object.keys(partStyles).length) entry.partStyles = partStyles;
        if (Object.keys(entry).length) states[state] = entry;
      }
      if (Object.keys(states).length) next.stateParts = states; else delete next.stateParts;
    }
    return next;
  }
  function replace(type, updates) {
    if (!canEdit || ('roomId' in updates && roomsStatus !== 'ready')) return;
    const blocks = updateBlock(config.blocks, type, b => cleanBlock(b, updates));
    const maxRows = config.width ? grid.rows : 24;
    if (validDisplayLayout(blocks, grid.cols, maxRows)) { config = { ...config, blocks }; setMessage(''); } else setMessage('Vị trí hoặc kích thước không hợp lệ.', 'Invalid position or size.');
  }
  function togglePart(part, visible) {
    if (!block) return;
    if (block.type === 'status') {
      const stateParts = { ...block.stateParts };
      const overrides = { ...stateParts[editState] };
      const visibility = { ...overrides.visibility };
      if (visible === undefined) delete visibility[part]; else visibility[part] = visible;
      stateParts[editState] = { ...overrides, visibility };
      replace(selected, { stateParts });
      return;
    }
    const current = block.hideParts || [];
    const hideParts = visible ? current.filter(p => p !== part) : [...new Set([...current, part])];
    replace(selected, { hideParts });
  }
  function setPartStyle(part, updates) {
    if (!block) return;
    if (block.type === 'status') {
      const overrides = block.stateParts?.[editState] || {};
      const partStyles = { ...overrides.partStyles, [part]: { ...overrides.partStyles?.[part], ...updates } };
      replace(selected, { stateParts: { ...block.stateParts, [editState]: { ...overrides, partStyles } } });
      return;
    }
    const prev = block.partStyles?.[part] || {};
    replace(selected, { partStyles: { ...(block.partStyles || {}), [part]: { ...prev, ...updates } } });
  }
  function resetPartStyle(part, property) {
    if (!block) return;
    const scoped = block.type === 'status';
    const overrides = block.stateParts?.[editState] || {};
    const partStyles = { ...(scoped ? overrides.partStyles : block.partStyles) };
    if (property) {
      partStyles[part] = { ...partStyles[part] };
      delete partStyles[part][property];
    } else delete partStyles[part];
    replace(selected, scoped
      ? { stateParts: { ...block.stateParts, [editState]: { ...overrides, partStyles } } }
      : { partStyles });
  }
  function resetStateParts() {
    if (!block) return;
    const stateParts = { ...block.stateParts };
    delete stateParts[editState];
    replace(selected, { stateParts });
  }
  function add(type) {
    if (!canEdit) return;
    if (type === 'presence' && !isAdmin) return;
    if (tree.length >= 32) { setMessage('Đã đạt giới hạn 32 lớp.', 'Maximum of 32 layers reached.'); return; }
    const id = `layer_${Array.from(crypto.getRandomValues(new Uint8Array(12)), byte => byte.toString(16).padStart(2, '0')).join('')}`;
    const template = type === 'presence' ? { type, x: 0, y: 0, w: 4, h: 3, presence: { employees: [], url: '', intervalSeconds: 10 } } : type === 'roomName' ? { type, id, roomName: t('Tên phòng', 'Room name'), x: 0, y: 0, w: 12, h: 1 } : defaultDisplayLayout.find(b => b.type === type);
    if (template && !roomBlocks.includes(type) && type !== 'roomName' && tree.some(({ block: b }) => b.type === type)) { setMessage('Widget này đã có trong bố cục.', 'This widget is already in the layout.'); return; }
    const target = block?.type === 'container' ? block : selectedNode?.parent;
    const targetGrid = target || grid;
    const scaled = template ? fitBlocksToGrid([template], 12, 7, targetGrid.cols, targetGrid.rows)[0] : null;
    const layer = scaled
      ? { ...scaled, ...(roomBlocks.includes(type) || type === 'roomName' ? { id } : {}), y: 0 }
      : { id, type, x: 0, y: 0, w: Math.min(4, targetGrid.cols), h: Math.min(2, targetGrid.rows),
        ...(type === 'text' ? { text: t('Văn bản', 'Text') } : type === 'container' ? { cols: 4, rows: 3, children: [], padding: 4 } : { color: '#e2e8f0' }) };
    const blocks = target ? updateBlock(config.blocks, key(target), b => ({ ...b, children: [...b.children, layer] })) : [...config.blocks, layer];
    if (!validDisplayLayout(blocks, grid.cols, config.width ? grid.rows : 24)) { setMessage('Cây widget tối đa 4 cấp; chọn khung cha khác.', 'Widget tree supports at most 4 levels; select another parent.'); return; }
    config = { ...config, ...(type === 'container' ? { version: 2 } : {}), blocks };
    selectLayer(key(layer)); popoverTab = type === 'presence' ? 'details' : 'style'; setMessage('');
  }
  function reorder(delta) {
    if (!canEdit) return;
    config = { ...config, blocks: reorderBlock(config.blocks, selected, delta) };
  }
  function changeParent(parentKey) {
    if (!canEdit) return;
    const blocks = reparentBlock(config.blocks, selected, parentKey, grid.cols, config.width ? grid.rows : 24);
    if (blocks === config.blocks) { setMessage('Không thể chuyển widget: kiểm tra giới hạn 4 cấp và khung cha.', 'Cannot move widget: check the 4-level limit and parent container.'); return; }
    config = { ...config, blocks }; selectLayer(selected); setMessage('');
  }
  async function removeSelectedLayer() {
    if (!canEdit) return;
    if (!block) return;
    const target = selected;
    const parentKey = selectedNode?.parent ? key(selectedNode.parent) : '';
    if (!await confirmDialog.ask(block.type === 'container' ? t('Xóa khung chứa và tất cả widget con?', 'Delete container and all child widgets?') : t('Xóa lớp này?', 'Delete this layer?')) || !canEdit) return;
    config = { ...config, blocks: removeBlock(config.blocks, target) };
    selected = parentKey || (config.blocks.length ? key(config.blocks[0]) : '');
  }
  async function openPopover(targetKey, _point = null, triggerEl = null) {
    closePreview();
    if (selected !== targetKey) expandedPart = '';
    selectLayer(targetKey);
    const targetBlock = config ? findBlock(config.blocks, targetKey)?.block : null;
    if (!targetBlock) return;
    if (targetBlock.type === 'text' && popoverTab === 'details') popoverTab = 'style';
    lastTrigger = triggerEl || document.activeElement;
    await showPanel('properties', lastTrigger);
    if (!narrow) popoverEl?.focus({ preventScroll: true });
  }
  async function closePopover(restoreFocus = false) {
    panelTab = 'layers';
    if (!restoreFocus) return;
    await tick();
    if (lastTrigger?.isConnected && !lastTrigger.closest('[inert]')) lastTrigger.focus({ preventScroll: true });
    else panelEl?.querySelector('.panel-tabs button')?.focus({ preventScroll: true });
  }
  async function openResolution() {
    if (resolutionOpen) { closeResolution(); return; }
    resolutionOpen = true;
    await tick();
    if (!canEdit || !resolutionOpen || !resolutionTrigger || !resolutionPopover) return;
    const trigger = resolutionTrigger.getBoundingClientRect();
    const panel = resolutionPopover.getBoundingClientRect();
    resolutionPos = clampPopoverPos({ x: trigger.left, y: trigger.bottom + 8 }, panel, { width: window.innerWidth, height: window.innerHeight });
    resolutionPopover.focus({ preventScroll: true });
  }
  function closeResolution(restoreFocus = false) {
    resolutionOpen = false;
    width = config.width || ''; height = config.height || '';
    if (restoreFocus) resolutionTrigger?.focus();
  }
  function handleWindowPointerDown(event) {
    if (cameraMore?.open && !cameraMore.contains(event.target)) cameraMore.open = false;
    if (resolutionOpen && !resolutionPopover?.contains(event.target) && !resolutionTrigger?.contains(event.target)) closeResolution();
  }
  function handleWindowKeyDown(event) {
    if (!canEdit) return;
    if (event.defaultPrevented) return;
    panelKeys(event);
    if (event.key === 'Escape' && sheetOpen && !document.querySelector('dialog[open]') && !resolutionOpen && !previewOpen) { event.preventDefault(); hidePanel(); return; }
    if (event.key === 'Escape' && previewOpen) {
      event.preventDefault();
      closePreview(true);
      return;
    }
    if (event.key === 'Escape' && resolutionOpen && !document.querySelector('dialog[open]')) {
      event.preventDefault();
      closeResolution(true);
      return;
    }
    if (event.key === 'Escape' && previewOnly && !document.querySelector('dialog[open]')) { event.preventDefault(); previewOnly = false; return; }
    if (event.key === 'Escape' && panelOpen && panelTab === 'properties' && !document.querySelector('dialog[open]')) {
      event.preventDefault();
      closePopover(true);
    }
  }
  function move(type, x, y) { selected = type; replace(type, { x:Math.max(0,x), y:Math.max(0,y) }); }
  function applyResolution(nextW = width, nextH = height) {
    if (!canEdit) return;
    const w = Number(nextW), h = Number(nextH);
    if (!Number.isInteger(w) || !Number.isInteger(h) || w < 1 || h < 1 || w > 8192 || h > 8192) { setMessage('Nhập chiều rộng và chiều cao từ 1 đến 8192 pixel.', 'Enter width and height between 1 and 8192 pixels.'); return; }
    width = w; height = h;
    const prevGrid = gridForConfig(config);
    const nextGrid = gridForResolution(w, h);
    const blocks = fitBlocksToGrid(config.blocks, prevGrid.cols, prevGrid.rows, nextGrid.cols, nextGrid.rows);
    config = { ...config, width: w, height: h, cols: nextGrid.cols, rows: nextGrid.rows, blocks };
    setMessage('');
    closeResolution(true);
  }
  async function save() {
    if (!canEdit) return;
    if (resolutionPending) { setMessage('Áp dụng độ phân giải trước khi lưu.', 'Apply resolution before saving.', 'warning'); return; }
    if (!validDisplayConfig(config)) { setMessage('Cây widget không hợp lệ; kiểm tra kích thước, số lớp và độ sâu.', 'Invalid widget tree; check dimensions, node count and depth.'); return; }
    if (!validPresenceBlocks(config.blocks)) { setMessage('Kiểm tra danh sách nhân viên, URL HTTP/HTTPS và chu kỳ cập nhật.', 'Check employees, HTTP/HTTPS URL and refresh interval.'); return; }
    const savedBlocks = JSON.parse(saved).blocks;
    if (hasInvalidRoomAssignment(config.blocks, roomsStatus === 'ready' ? rooms : [], savedBlocks)) { setMessage('Chọn phòng đang hoạt động hoặc bỏ chọn phòng không khả dụng.', 'Select an active room or clear the unavailable room.', 'warning'); return; }
    for (const { block: current } of flattenBlocks(config.blocks).filter(({ block: b }) => b.type === 'presence')) {
      const presence = current.presence;
      const previous = findBlock(savedBlocks, key(current))?.block.presence;
      if (presence.bearerToken !== undefined && (typeof presence.bearerToken !== 'string' || presence.bearerToken.length > 4096 || (presence.bearerToken && !/^[A-Za-z0-9._~+/-]+=*$/.test(presence.bearerToken)))) {
        setMessage('Bearer token không hợp lệ.', 'Invalid Bearer token.'); return;
      }
      if (previous?.hasBearerToken && previous.url !== presence.url && presence.bearerToken === undefined) {
        setMessage('URL đã đổi. Hãy thay thế hoặc xóa Bearer token.', 'Source URL changed. Replace or clear the Bearer token.'); return;
      }
    }
    busy = true; setMessage('');
    try {
      const submitted = JSON.stringify(config);
      if (new TextEncoder().encode(submitted).length > 32 * 1024) {
        setMessage('Cấu hình vượt 32 KiB. Giảm tùy chỉnh trước khi lưu; bản chỉnh vẫn được giữ.', 'Configuration exceeds 32 KiB. Reduce overrides before saving; your draft is preserved.');
        return;
      }
      const response = await apiFetch(`/api/devices/${device.id}/display`, { method:'POST', headers:{ 'Content-Type':'application/json', 'X-CSRF-Token':csrf }, body:submitted });
      if (!response.ok) {
        const reason = await response.text().catch(() => '');
        setMessage(...displaySaveError(response.status, reason));
        return;
      }
      const baseline = JSON.parse(submitted);
      for (const { block: sent } of flattenBlocks(baseline.blocks).filter(({ block: b }) => b.type === 'presence' && b.presence?.bearerToken !== undefined)) {
        const token = sent.presence.bearerToken;
        delete sent.presence.bearerToken;
        sent.presence.hasBearerToken = Boolean(token);
        config = { ...config, blocks: updateBlock(config.blocks, key(sent), current => {
          const presence = { ...current.presence, hasBearerToken: Boolean(token) };
          if (presence.bearerToken === token) delete presence.bearerToken;
          return { ...current, presence };
        }) };
      }
      saved = JSON.stringify(baseline);
      if (JSON.stringify(config) === saved) setMessage('Đã lưu bố cục.', 'Layout saved.', 'success');
      else setMessage('Đã lưu phiên bản trước; còn thay đổi chưa lưu.', 'Saved earlier revision; unsaved changes remain.', 'warning');
    } catch { setMessage(...displaySaveError(0)); } finally { busy = false; }
  }
  async function close() { onclose(); }
  $effect(() => {
    if (canEdit) untrack(() => { if (!config) loadLayout(); });
  });
  $effect(() => { onguard(Boolean(dirty), busy); });
  async function loadLayout() {
    if (!canEdit) return;
    const generation = ++layoutGeneration;
    setMessage('');
    try {
      const response = await apiFetch(`/api/devices/${device.id}/display`, { cache: 'no-store' });
      if (!response.ok) throw new Error();
      const loaded = await response.json();
      if (!validDisplayConfig(loaded)) throw new Error();
      if (!canEdit || generation !== layoutGeneration || config) return;
      config = loaded; width = config.width || ''; height = config.height || ''; saved = JSON.stringify(config);
    } catch { if (canEdit && generation === layoutGeneration) setMessage('Không thể tải bố cục.', 'Could not load layout.'); }
  }
  onMount(() => {
    const dismissPreview = event => {
      if (previewOpen && !previewEl?.contains(event.target) && !previewTrigger?.contains(event.target)) closePreview();
    };
    const media = window.matchMedia('(max-width: 1023px)');
    const syncNarrow = () => {
      const restoreFocus = panelEl?.contains(document.activeElement) || document.activeElement?.closest?.('.editor-header,.editor-toolbar,.desktop-rail');
      const changed = narrow !== media.matches;
      narrow = media.matches;
      if (narrow) panelOpen = false;
      if (changed && restoreFocus) tick().then(() => panelButton?.focus({ preventScroll: true }));
    };
    syncNarrow(); media.addEventListener('change', syncNarrow);
    window.addEventListener('pointerdown', dismissPreview, true);
    previewScenarios = loadPreviewScenarios(device.id);
    fetch('/api/timezone').then(async r => {
      if (!r.ok) throw new Error();
      const value = await r.json();
      if (typeof value.timezone !== 'string' || !value.timezone) throw new Error();
      new Intl.DateTimeFormat('en', { timeZone: value.timezone });
      zone = value.timezone;
    }).catch(() => { zoneFailed = true; });
    return () => { layoutGeneration++; window.removeEventListener('pointerdown', dismissPreview, true); media.removeEventListener('change', syncNarrow); };
  });
</script>

{#if canEdit}<ConfirmDialog bind:this={confirmDialog} {language} />{/if}

<svelte:window onpointerdown={handleWindowPointerDown} onkeydown={handleWindowKeyDown} />

<section class="editor" class:desktop={!narrow} class:panel-open={panelOpen && (!previewOnly || !narrow)} class:preview-mode={previewOnly} aria-label={`${t('Thiết kế:', 'Design:')} ${device.name}`}>
  {#snippet identity()}
    <div class="panel-identity">
      <h1>{device.name}</h1>
      <span role="status">{busy ? t('Đang lưu…', 'Saving…') : dirty ? t('Chưa lưu thay đổi', 'Unsaved changes') : t('Đã đồng bộ', 'Synced')}</span>
      <button type="button" disabled={busy} onclick={close}>{t('Quay lại', 'Back')}</button>
    </div>
  {/snippet}
  {#snippet cameraControls()}
    <div class="camera-tools editor-controls" role="group" aria-label={t('Điều hướng thiết kế', 'Canvas navigation')}>
      <div class="camera-group">
        <button type="button" aria-label={t('Chọn', 'Select')} title={t('Chọn', 'Select')} aria-pressed={cameraTool === 'select'} onclick={() => cameraTool = 'select'}><Icon name="cursor" /></button>
        <button type="button" aria-label={t('Bàn tay', 'Hand')} title={t('Bàn tay', 'Hand')} aria-pressed={cameraTool === 'hand'} onclick={() => cameraTool = 'hand'}><Icon name="hand" /></button>
      </div>
      <div class="camera-group">
        <button type="button" aria-label={t('Thu nhỏ', 'Zoom out')} disabled={cameraScale <= 0.1} onclick={() => commandCamera('zoom', { scale: cameraScale / 1.25 })}>−</button>
        <label class="zoom-input"><span class="sr-only">{t('Mức thu phóng', 'Zoom level')}</span><input aria-label={t('Mức thu phóng', 'Zoom level')} type="number" min="10" max="400" step="1" value={Math.round(cameraScale * 100)} onchange={cameraPercent} />%</label>
        <button type="button" aria-label={t('Phóng to', 'Zoom in')} disabled={cameraScale >= 4} onclick={() => commandCamera('zoom', { scale: cameraScale * 1.25 })}>+</button>
        <button type="button" title={t('Vừa màn hình', 'Fit screen')} onclick={() => commandCamera('fit')}>Fit</button>
      </div>
      <div class="camera-group">
        <button type="button" aria-label={previewOnly ? t('Thoát xem trước', 'Exit preview') : t('Xem trước', 'Preview')} title={previewOnly ? t('Thoát xem trước', 'Exit preview') : t('Xem trước', 'Preview')} aria-pressed={previewOnly} onclick={togglePreview}><Icon name={previewOnly ? 'close' : 'eye'} /></button>
        <!-- svelte-ignore a11y_no_noninteractive_element_interactions (Escape and focusout dismiss this native disclosure without trapping focus.) -->
        <details class="camera-more" bind:this={cameraMore} onkeydown={cameraMenuKeys} onfocusout={(event) => { if (!event.currentTarget.contains(event.relatedTarget)) event.currentTarget.open = false; }}>
          <summary aria-label={t('Thêm điều khiển', 'More controls')} title={t('Thêm điều khiển', 'More controls')}><Icon name="more" /></summary>
          <div class="camera-options">
            <button type="button" onclick={() => commandCamera('zoom', { scale: 1 })}>100%</button>
            <div class="tool-group" role="group" aria-label={t('Di chuyển vùng nhìn', 'Pan view')}>
              {#each [{ label: t('Sang trái', 'Pan left'), text: '←', dx: 80, dy: 0 }, { label: t('Lên trên', 'Pan up'), text: '↑', dx: 0, dy: 80 }, { label: t('Xuống dưới', 'Pan down'), text: '↓', dx: 0, dy: -80 }, { label: t('Sang phải', 'Pan right'), text: '→', dx: -80, dy: 0 }] as direction (direction.label)}
                <button type="button" aria-label={direction.label} onclick={() => commandCamera('pan', direction)}>{direction.text}</button>
              {/each}
            </div>
      <p>{t('Cuộn: thu phóng · Space + kéo: di chuyển', 'Scroll: zoom · Space + drag: pan')}</p>
          </div>
        </details>
      </div>
    </div>
  {/snippet}
  {#if narrow}
  <header class="editor-header editor-controls" inert={sheetOpen}>
    <div>
      <div class="editor-title-row tw:flex tw:flex-wrap tw:items-center tw:gap-[0.6rem]">
        <h1 id="editor-title">{t('Thiết kế:', 'Design:')} {device.name}</h1>
        {#if config}
          <span class={dirty ? 'ui-pill ui-pill--warning' : 'ui-pill ui-pill--success'}>
            {dirty ? t('Chưa lưu thay đổi', 'Unsaved changes') : t('Đã đồng bộ', 'Synced')}
          </span>
        {/if}
      </div>
      <p>{t('Thiết kế màn hình · Dữ liệu minh họa', 'Display designer · Sample data')}</p>
    </div>
    <div class="editor-actions">
      <button class="secondary" type="button" disabled={busy} onclick={close}>{t('Quay lại', 'Back')}</button>
      {#if config}<button class="save-button" type="button" disabled={busy} onclick={save}>{busy ? t('Đang lưu…', 'Saving…') : t('Lưu thiết kế', 'Save layout')}</button>{/if}
    </div>
  </header>
  {/if}

  {#if !narrow}
    <nav class="desktop-rail editor-controls" aria-label={t('Công cụ thiết kế', 'Design tools')}>
      <button bind:this={panelButton} type="button" aria-label={t('Panel', 'Panel')} aria-expanded={panelOpen} onclick={(event) => { panelTrigger = event.currentTarget; if (panelOpen) hidePanel(); else showPanel(panelTab, event.currentTarget); }}>☰</button>
      <button type="button" disabled={busy} aria-label={t('Quay lại', 'Back')} onclick={close}>←</button>
      <button type="button" disabled={busy || !config} onclick={save}>{t('Lưu', 'Save')}</button>
    </nav>
    {#if !config && panelOpen}<aside class="empty-panel editor-controls">{@render identity()}</aside>{/if}
  {/if}

  <div class="editor-notices" inert={sheetOpen}>
  {#if roomsStatus !== 'ready'}
    <div class="rooms-notice editor-controls" role="status">
      <span>{t('Danh sách phòng chưa khả dụng. Liên kết hiện có được giữ; tạm khóa thay đổi phòng.', 'Room list unavailable. Existing links are preserved; room assignment is locked.')}</span>
      {#if roomsStatus === 'error' || roomsStatus === 'forbidden'}<button type="button" onclick={onretryrooms}>{t('Thử lại', 'Retry')}</button>{/if}
    </div>
  {/if}
  {#if message}<Banner kind={message.kind} text={t(...message.text)} />{/if}
  </div>

  {#if !config && !message}
    <p class="ui-loading" role="status">
      <span class="ui-spinner" aria-hidden="true"></span>
      <span>{t('Đang tải bố cục…', 'Loading layout…')}</span>
    </p>
  {:else if !config && message}
    <div class="editor-controls"><button class="secondary" type="button" onclick={loadLayout}>{t('Thử lại', 'Retry')}</button></div>
  {:else if config}
    {#if narrow}
    <nav class="editor-toolbar editor-controls" aria-label={t('Công cụ thiết kế', 'Design tools')} inert={sheetOpen}>
      <div class="tool-group">
        <button class="secondary" type="button" aria-expanded={libraryOpen} onclick={(event) => { libraryOpen = !libraryOpen; showPanel('layers', event.currentTarget); }}><Icon name="plus" />{t('Thêm widget', 'Add widget')}</button>
        <button bind:this={panelButton} class="secondary" type="button" aria-expanded={panelOpen && !previewOnly} onclick={(event) => { panelTrigger = event.currentTarget; if (panelOpen && !previewOnly) hidePanel(); else showPanel(panelTab, event.currentTarget); }}>{t('Panel', 'Panel')}</button>
        <button bind:this={resolutionTrigger} class="secondary resolution-trigger" type="button" aria-haspopup="dialog" aria-expanded={resolutionOpen} onclick={openResolution}>{config.width ? `${config.width} × ${config.height}` : t('Kích thước xem trước: 16:9', 'Preview size: 16:9')}</button>
      </div>
      <div class="tool-group" role="group" aria-label={t('Thu phóng khung thiết kế', 'Canvas zoom')}>
        <button class="secondary" type="button" aria-pressed={zoomMode === 'fit' && zoom === 1} onclick={() => { zoomMode = 'fit'; zoom = 1; }}>{t('Vừa màn hình', 'Fit screen')}</button>
        <button class="secondary" type="button" aria-pressed={zoomMode === 'width' && zoom === 1} onclick={() => { zoomMode = 'width'; zoom = 1; }}>{t('Vừa chiều ngang', 'Fit width')}</button>
        <button class="secondary" type="button" aria-label={t('Thu nhỏ', 'Zoom out')} disabled={zoom <= 0.5} onclick={() => zoom = Math.max(0.5, zoom - 0.25)}>−</button>
        <output class="mono" aria-label={t('Mức thu phóng', 'Zoom level')}>{Math.round(zoom * 100)}%</output>
        <button class="secondary" type="button" aria-label={t('Phóng to', 'Zoom in')} disabled={zoom >= 2} onclick={() => zoom = Math.min(2, zoom + 0.25)}>+</button>
        <button class="secondary" type="button" aria-pressed={previewOnly} onclick={togglePreview}>{previewOnly ? t('Thoát xem trước', 'Exit preview') : t('Xem trước', 'Preview')}</button>
      </div>
    </nav>
    {/if}
    <div class="workspace">
      <div class="stage" bind:this={stageEl} inert={sheetOpen}>
        {#if zone}
          <DisplayCanvas {config} {zone} bounded interactionsEnabled={canEdit} cameraEnabled={!narrow} {cameraTool} {cameraCommand} oncamerachange={(view) => cameraScale = view.scale} {previewOnly} {zoomMode} {zoom} {selected} language={previewLanguage} data={previewData} statuses={previewStatuses} {statusPreview} {previewScenario} {previewOpen} onpreview={openPreview} scheduleNow={previewNow} editing onmove={move} onresize={(type,updates) => replace(type,updates)} oncancelresize={(type, updates) => { config = { ...config, blocks: updateBlock(config.blocks, type, current => ({ ...current, ...updates })) }; }} onselect={selectLayer} oninspect={(type, point) => openPopover(type, point)} />
        {:else if zoneFailed}
          <p role="alert">{t('Không thể tải múi giờ; không thể hiển thị bản xem trước.', 'Could not load timezone; preview is unavailable.')}</p>
        {:else}
          <p role="status">{t('Đang tải múi giờ…', 'Loading timezone…')}</p>
        {/if}
        {#if !narrow}{@render cameraControls()}{/if}
      </div>

      <aside bind:this={panelEl} class="inspector editor-controls" hidden={!panelOpen || (narrow && previewOnly)} role={sheetOpen ? 'dialog' : 'complementary'} aria-modal={sheetOpen ? 'true' : undefined} aria-label={t('Công cụ thiết kế', 'Design tools')} tabindex="-1">
        {#if !narrow}
          {@render identity()}
          <div class="tool-group panel-add">
            <button type="button" disabled={previewOnly} onclick={() => { libraryOpen = !libraryOpen; panelTab = 'layers'; }}>{t('Thêm widget', 'Add widget')}</button>
            <button bind:this={resolutionTrigger} type="button" aria-haspopup="dialog" aria-expanded={resolutionOpen} onclick={openResolution}>{config.width ? `${config.width} × ${config.height}` : '1280 × 720'}</button>
          </div>
        {/if}
        <div class="panel-scroll" hidden={!narrow && previewOnly}>
        <div class="panel-heading">
          <div class="panel-tabs" role="group" aria-label={t('Panel', 'Panel')}>
            <button class="secondary" type="button" aria-pressed={panelTab === 'layers'} onclick={() => panelTab = 'layers'}>{t('Lớp', 'Layers')}</button>
            <button class="secondary" type="button" aria-pressed={panelTab === 'properties'} onclick={() => { panelTab = 'properties'; }}>{t('Thuộc tính', 'Properties')}</button>
          </div>
          <button class="secondary" type="button" aria-label={t('Đóng panel', 'Close panel')} onclick={hidePanel}>×</button>
        </div>
        {#if panelTab === 'layers'}
        <details class="widget-library" bind:open={libraryOpen}>
          <summary>{t('Thêm widget', 'Add widget')}</summary>
        <fieldset class="block-toggles">
          <legend>{t('Widget hiển thị', 'Display widgets')}</legend>
          <div class="toggle-grid">
            {#each displayBlocks as type (type)}
              <button class="secondary" type="button" disabled={tree.length >= 32} onclick={() => add(type)}>
                <Icon name={widgetIcons[type]} />
                <span>+ {labels[type]}</span>
              </button>
            {/each}
          </div>
          <div class="grid-2">
            <button class="secondary" type="button" onclick={() => add('text')}>{t('+ Thêm chữ', '+ Add text')}</button>
            <button class="secondary" type="button" onclick={() => add('rectangle')}>{t('+ Hình chữ nhật', '+ Rectangle')}</button>
          </div>
          <button class="secondary" type="button" disabled={tree.length >= 32} onclick={() => add('container')}>{t('+ Khung chứa', '+ Container')}</button>
          <p class="stage-hint">{t('Thêm widget vào khung đang chọn hoặc cùng cấp với widget đang chọn.', 'Widgets are added inside the selected container or beside the selected widget.')}</p>
        </fieldset>
        </details>

        <fieldset class="layer-panel">
          <legend>{t('Lớp (trên cùng hiển thị trước)', 'Layers (top shown first)')}</legend>
          <ul class="layer-list" aria-label={t('Danh sách lớp', 'Layer stack')}>
            {#each visibleLayers(config.blocks) as { block: b, depth } (key(b))}
              {@const k = key(b)}
              <li class="layer-row" class:has-children={b.type === 'container'} class:is-selected={selected === k} style={`margin-left:${depth * 16}px`}>
                {#if b.type === 'container'}
                  <button type="button" class="layer-inspect-btn" aria-expanded={!collapsed[k]} aria-label={`${t('Thu gọn / mở rộng', 'Collapse / expand')}: ${labels[b.type]}`} onclick={() => collapsed = { ...collapsed, [k]: !collapsed[k] }}>{collapsed[k] ? '▸' : '▾'}</button>
                {/if}
                <button
                  type="button"
                  class="layer-select-btn"
                  aria-pressed={selected === k}
                  onclick={() => selectLayer(k)}
                  ondblclick={(e) => openPopover(k, { x: e.clientX - 380, y: e.clientY }, e.currentTarget)}
                >
                  <Icon name={widgetIcons[b.type]} />
                  <span class="layer-name">{labels[b.type]}{b.id ? ` (${b.id.slice(-4)})` : ''}</span>
                  {#if b.bgColor || b.textColor || b.accentColor || b.hideParts?.length || b.subLayout || b.fontScale || b.partStyles}
                    <span class="layer-dot" title={t('Đã tùy chỉnh', 'Customized')}></span>
                  {/if}
                </button>
                <button
                  type="button"
                  class="layer-inspect-btn"
                  aria-label={`${t('Thuộc tính', 'Properties')}: ${labels[b.type]}`}
                  title={t('Chỉnh thuộc tính', 'Edit properties')}
                  onclick={(e) => { const r = e.currentTarget.getBoundingClientRect(); openPopover(k, { x: r.left - 392, y: r.top }, e.currentTarget); }}
                >⚙</button>
              </li>
            {/each}
          </ul>
          <div class="layer-bar">
            <button class="secondary" type="button" disabled={!block} onclick={() => reorder(1)}>{t('Lên trước', 'Forward')}</button>
            <button class="secondary" type="button" disabled={!block} onclick={() => reorder(-1)}>{t('Ra sau', 'Backward')}</button>
            <button class="danger" type="button" disabled={!block} onclick={removeSelectedLayer}>{t('Xóa', 'Delete')}</button>
          </div>
        </fieldset>

        <div class="inspector-actions">
          <button class="secondary" type="button" onclick={async () => { if (await confirmDialog.ask(t('Thay bố cục hiện tại bằng mẫu mặc định? Các lựa chọn phòng sẽ bị xóa và cần chọn lại.', 'Replace current layout with default template? Room selections will be cleared and must be selected again.')) && canEdit) { config = { ...config, blocks: defaultLayoutForGrid(grid.cols, grid.rows) }; selected = 'room'; setMessage(''); } }}>{t('Dùng mẫu mặc định', 'Use default layout')}</button>
          {#if publicUrl}<a class="public-link" href={publicUrl} target="_blank" rel="noreferrer">{t('Mở màn hình công khai', 'Open public display')} ↗</a>{/if}
        </div>
        {:else}
  {#if block}
    <div
      bind:this={popoverEl}
      class="props-popover docked-properties"

      aria-label={`${t('Thuộc tính:', 'Properties:')} ${labels[block.type]}`}
      tabindex="-1"

    >
      <header
        class="popover-head"
        title={t('Kéo để di chuyển', 'Drag to move')}
      >
        <div class="popover-title">

          <Icon name={widgetIcons[block.type]} />
          <strong>{labels[block.type]}</strong>
          {#if block.id}<span class="mono popover-id">#{block.id.slice(-4)}</span>{/if}
        </div>
        <div class="popover-head-actions">
          <button type="button" class="icon-mini-btn" title={t('Đưa lên trước', 'Bring forward')} aria-label={t('Đưa lên trước', 'Bring forward')} onclick={() => reorder(1)}>↑</button>
          <button type="button" class="icon-mini-btn" title={t('Đưa ra sau', 'Send backward')} aria-label={t('Đưa ra sau', 'Send backward')} onclick={() => reorder(-1)}>↓</button>
          <button type="button" class="icon-mini-btn is-danger" title={t('Xóa lớp', 'Delete layer')} aria-label={t('Xóa lớp', 'Delete layer')} onclick={removeSelectedLayer}>×</button>
          <button type="button" class="icon-mini-btn" aria-label={t('Đóng thuộc tính', 'Close properties')} onclick={() => closePopover(true)}>×</button>
        </div>
      </header>

      {#if displayBlocks.includes(block.type) || block.type === 'text'}
        <div class="popover-tabs" role="tablist">
          <button type="button" role="tab" aria-selected={popoverTab === 'style'} class:is-active={popoverTab === 'style'} onclick={() => popoverTab = 'style'}>
            {block.type === 'text' ? t('Nội dung & Kiểu', 'Text & Style') : t('Kiểu dáng', 'Style')}
          </button>
          {#if displayBlocks.includes(block.type)}
            <button type="button" role="tab" aria-selected={popoverTab === 'details'} class:is-active={popoverTab === 'details'} onclick={() => popoverTab = 'details'}>
              {t('Chi tiết', 'Details')}
            </button>
          {/if}
          <button type="button" role="tab" aria-selected={popoverTab === 'layout'} class:is-active={popoverTab === 'layout'} onclick={() => popoverTab = 'layout'}>
            {t('Vị trí', 'Layout')}
          </button>
        </div>
      {/if}

      <div class="popover-body">
        {#key selected}
          <SpacingControl target={block} {language} onchange={(next) => { config = { ...config, blocks: updateBlock(config.blocks, selected, () => next) }; }} />
        {/key}
        <label>{t('Khung cha', 'Parent container')}
          <select value={selectedNode?.parent ? key(selectedNode.parent) : ''} onchange={(e) => changeParent(e.currentTarget.value)}>
            <option value="">{t('Màn hình (gốc)', 'Display (root)')}</option>
            {#each parentOptions as { block: parent, depth } (key(parent))}
              <option value={key(parent)}>{'· '.repeat(depth)}{labels.container} ({key(parent).slice(-4)})</option>
            {/each}
          </select>
        </label>
        {#if block.type === 'container'}
          <div class="grid-2">
            <label>{t('Số cột trong khung', 'Container columns')} <input type="number" min="1" max="32" value={block.cols} onchange={(e) => { replace(selected, { cols: Number(e.currentTarget.value) }); e.currentTarget.value = String(block.cols); }} /></label>
            <label>{t('Số hàng trong khung', 'Container rows')} <input type="number" min="1" max="32" value={block.rows} onchange={(e) => { replace(selected, { rows: Number(e.currentTarget.value) }); e.currentTarget.value = String(block.rows); }} /></label>
            <label>{t('Màu nền', 'Background')} <input type="color" value={block.bgColor || '#ffffff'} oninput={(e) => replace(selected, { bgColor: e.currentTarget.value })} /></label>
          </div>
          {#if block.bgColor}<button class="secondary" type="button" onclick={() => replace(selected, { bgColor: '' })}>{t('Xóa màu nền', 'Clear background')}</button>{/if}
          <p class="stage-hint">{t('Widget con dùng lưới riêng của khung; đổi độ phân giải không đổi lưới này.', 'Child widgets use the container grid; screen resolution does not change this grid.')}</p>
          <div class="coordinates">
            {#each ['x','y','w','h'] as field (field)}
              <label>{({ x:t('Cột','Col'), y:t('Hàng','Row'), w:t('Rộng','Width'), h:t('Cao','Height') })[field]}
                <input type="number" min={field === 'x' || field === 'y' ? 0 : 1} max={field === 'x' || field === 'w' ? parentGrid.cols : parentGrid.rows} value={block[field]} onchange={(e) => { replace(selected, { [field]: Number(e.currentTarget.value) }); e.currentTarget.value = String(block[field]); }} />
              </label>
            {/each}
          </div>
        {:else if displayBlocks.includes(block.type)}
          {#if block.type === 'roomName'}
            <label>{t('Tên phòng hiển thị', 'Displayed room name')}
              <textarea rows="2" maxlength="128" required value={block.roomName || ''} oninput={(event) => replace(selected, { roomName: event.currentTarget.value })}></textarea>
            </label>
            <label>{t('Nhãn phía trên', 'Eyebrow label')}
              <input type="text" maxlength="128" value={block.eyebrowLabel ?? t('PHÒNG HỌP', 'MEETING ROOM')} oninput={(event) => replace(selected, { eyebrowLabel: event.currentTarget.value })} />
            </label>
          {/if}
          {#if roomBlocks.includes(block.type)}
            <label>{t('Phòng của widget', 'Widget room')}
              <select disabled={roomsStatus !== 'ready'} value={String(block.roomId || '')} onchange={(e) => replace(selected, { roomId: e.currentTarget.value ? Number(e.currentTarget.value) : undefined })}>
                <option value="">{t('Chọn phòng', 'Select room')}</option>
                {#if block.roomId && !rooms.some(room => room.id === block.roomId && room.active)}
                  <option value={String(block.roomId)} disabled>{rooms.find(room => room.id === block.roomId)?.name || `#${block.roomId}`} — {t('Không khả dụng', 'Unavailable')}</option>
                {/if}
                {#each rooms.filter(room => room.active) as room (room.id)}
                  <option value={String(room.id)}>{room.name}</option>
                {/each}
              </select>
            </label>
          {/if}
          {#if popoverTab === 'style'}
            <div class="prop-group">
              <span class="prop-label">{t('Bảng màu nhanh', 'Color presets')}</span>
              <div class="preset-row" role="group" aria-label={t('Bảng màu nhanh', 'Color presets')}>
                {#each colorPresets as p (p.en)}
                  <button
                    type="button"
                    class="preset-chip"
                    class:is-active={(block.bgColor || '') === p.bgColor && (block.textColor || '') === p.textColor && (block.accentColor || '') === p.accentColor}
                    onclick={() => replace(selected, { bgColor: p.bgColor, textColor: p.textColor, accentColor: p.accentColor })}
                  >
                    <span class="preset-swatch" style={`background:${p.bgColor || '#ffffff'};border-color:${p.accentColor || '#c7d2fe'};color:${p.textColor || '#0f172a'}`}>Aa</span>
                    <span>{t(p.vi, p.en)}</span>
                  </button>
                {/each}
              </div>
            </div>

            <div class="grid-3">
              <label class="color-field">
                <span>{t('Màu nền', 'Background')}</span>
                <span class="color-ctrl">
                  <input type="color" value={block.bgColor || '#ffffff'} oninput={(e) => replace(selected, { bgColor: e.currentTarget.value })} />
                  {#if block.bgColor}<button type="button" class="clear-btn" aria-label={t('Xóa màu nền', 'Clear background')} onclick={() => replace(selected, { bgColor: '' })}>×</button>{/if}
                </span>
              </label>
              <label class="color-field">
                <span>{t('Màu chữ', 'Text color')}</span>
                <span class="color-ctrl">
                  <input type="color" value={block.textColor || '#0f172a'} oninput={(e) => replace(selected, { textColor: e.currentTarget.value })} />
                  {#if block.textColor}<button type="button" class="clear-btn" aria-label={t('Xóa màu chữ', 'Clear text color')} onclick={() => replace(selected, { textColor: '' })}>×</button>{/if}
                </span>
              </label>
              <label class="color-field">
                <span>{t('Màu nhấn', 'Accent')}</span>
                <span class="color-ctrl">
                  <input type="color" value={block.accentColor || '#4f46e5'} oninput={(e) => replace(selected, { accentColor: e.currentTarget.value })} />
                  {#if block.accentColor}<button type="button" class="clear-btn" aria-label={t('Xóa màu nhấn', 'Clear accent')} onclick={() => replace(selected, { accentColor: '' })}>×</button>{/if}
                </span>
              </label>
            </div>

            {#if contrastWarning}
              <p class="contrast-warn" role="status">{t('Độ tương phản chữ và nền hơi thấp — có thể khó đọc từ xa.', 'Low text/background contrast — may be hard to read at a distance.')}</p>
            {/if}

            <div class="grid-2">
              <label>{t('Cỡ chữ (%)', 'Font scale (%)')}
                <input type="number" min="60" max="250" step="5" value={block.fontScale || 100} onchange={(e) => replace(selected, { fontScale: Number(e.currentTarget.value) })} />
              </label>
              <label>{t('Dãn chữ', 'Letter spacing')}
                <input type="number" min="-4" max="20" step="1" value={block.letterSpacing ?? 0} onchange={(e) => replace(selected, { letterSpacing: Number(e.currentTarget.value) })} />
              </label>
            </div>
          {:else if popoverTab === 'details'}
            {#if block.type === 'presence'}
              {#if isAdmin}
                <div class="presence-section">
                  <span class="prop-label">{t('Thiết lập nguồn', 'Source settings')}</span>
                  <label>{t('URL nguồn HTTP/HTTPS', 'HTTP/HTTPS source URL')} <input type="url" value={block.presence?.url || ''} placeholder={'https://example.com/?id={id}&date={date}'} oninput={(e) => replace(selected, { presence: { ...block.presence, url: e.currentTarget.value } })} /></label>
                  <p class="stage-hint">{t('URL phải chứa {id} và {date}. Không đưa thông tin bí mật vào URL.', 'URL must contain {id} and {date}. Do not put secrets in the URL.')}</p>
                  <label>{t('Bearer token mới', 'New Bearer token')} <input type="password" autocomplete="off" maxlength="4096" value={block.presence?.bearerToken || ''} oninput={(e) => { const presence = { ...block.presence }; if (e.currentTarget.value) presence.bearerToken = e.currentTarget.value; else delete presence.bearerToken; replace(selected, { presence }); }} /></label>
                  <div class="presence-token-row">
                    <span class="presence-token-state" class:is-set={block.presence?.hasBearerToken && block.presence?.bearerToken !== ''} class:is-clearing={block.presence?.bearerToken === ''} role="status">{block.presence?.bearerToken === '' ? t('Token sẽ bị xóa khi lưu.', 'Token will be cleared on save.') : block.presence?.hasBearerToken ? t('Đã cấu hình token.', 'Token configured.') : t('Chưa cấu hình token.', 'No token configured.')}</span>
                    <button type="button" class="secondary presence-clear-btn" disabled={block.presence?.bearerToken === '' || (!block.presence?.hasBearerToken && !block.presence?.bearerToken)} onclick={() => replace(selected, { presence: { ...block.presence, bearerToken: '' } })}>{t('Xóa Bearer token', 'Clear Bearer token')}</button>
                  </div>
                  <p class="stage-hint">{t('Đổi URL yêu cầu thay thế hoặc xóa token đã lưu.', 'Changing the URL requires replacing or clearing the saved token.')}</p>
                  {#if block.presence?.url?.toLowerCase().startsWith('http:')}
                    <p class="contrast-warn" role="status">{t('HTTP không mã hóa ID nhân viên hoặc dữ liệu trả về. Ưu tiên HTTPS.', 'HTTP does not encrypt employee IDs or responses. Prefer HTTPS.')}</p>
                    {#if block.presence?.bearerToken ? true : block.presence?.bearerToken === undefined && block.presence?.hasBearerToken}
                      <p class="contrast-warn" role="status">{t('Bearer token được truyền không mã hóa qua HTTP và có thể bị chặn. Ưu tiên HTTPS.', 'Bearer token is transmitted unencrypted over HTTP and may be intercepted. Prefer HTTPS.')}</p>
                    {/if}
                  {/if}
                  <label>{t('Chu kỳ cập nhật (giây)', 'Refresh interval (seconds)')} <input type="number" min="10" max="3600" step="1" value={block.presence?.intervalSeconds ?? 10} oninput={(e) => replace(selected, { presence: { ...block.presence, intervalSeconds: Number(e.currentTarget.value) } })} /></label>
                </div>
              {:else}
                <p class="stage-hint">{t('Chỉ quản trị viên được thay đổi nguồn.', 'Only administrators can change the source.')}</p>
              {/if}
              <fieldset class="presence-roster" disabled={!isAdmin}><legend>{t('Nhân viên', 'Employees')} ({block.presence?.employees?.length || 0}/100)</legend>
                {#each block.presence?.employees || [] as employee, index (index)}
                  <div class="presence-emp-row">
                    <div class="presence-emp-fields">
                      <label>{t('Mã nhân viên', 'Employee ID')} <input class="mono" value={employee.id} oninput={(e) => replace(selected, { presence: { ...block.presence, employees: block.presence.employees.map((row, i) => i === index ? { ...row, id: e.currentTarget.value } : row) } })} /></label>
                      <label>{t('Liên hệ', 'Contact')} <input type="text" placeholder={t('SĐT, máy nhánh…', 'Phone, ext…')} value={employee.contact || ''} oninput={(e) => replace(selected, { presence: { ...block.presence, employees: block.presence.employees.map((row, i) => i === index ? { ...row, contact: e.currentTarget.value } : row) } })} /></label>
                      <label class="presence-emp-name">{t('Tên', 'Name')} <textarea rows="2" value={employee.name} oninput={(e) => replace(selected, { presence: { ...block.presence, employees: block.presence.employees.map((row, i) => i === index ? { ...row, name: e.currentTarget.value } : row) } })}></textarea></label>
                    </div>
                    <button type="button" class="icon-mini-btn is-danger" aria-label={`${t('Xóa nhân viên', 'Remove employee')} ${index + 1}`} title={`${t('Xóa nhân viên', 'Remove employee')} ${index + 1}`} onclick={() => replace(selected, { presence: { ...block.presence, employees: block.presence.employees.filter((_, i) => i !== index) } })}>×</button>
                  </div>
                {/each}
                <button type="button" class="secondary presence-add-btn" disabled={(block.presence?.employees?.length || 0) >= 100} onclick={() => replace(selected, { presence: { ...block.presence, employees: [...(block.presence?.employees || []), { id: '', name: '', contact: '' }] } })}><Icon name="plus" /><span>{t('Thêm nhân viên', 'Add employee')}</span></button>
              </fieldset>
              {#if isAdmin}
                <div class="presence-test-bar">
                  <button type="button" class="secondary" disabled={testBusy || !block.presence?.employees?.length || !validPresenceBlocks([block])} onclick={testPresence}>{testBusy ? t('Đang kiểm tra…', 'Testing…') : t('Kiểm tra nguồn', 'Test source')}</button>
                  <p class="presence-test-status" class:is-ok={testResult && !testResult.error} class:is-err={Boolean(testResult?.error)} role="status">{#if testBusy}{t('Đang kiểm tra nguồn bằng nhân viên đầu tiên.', 'Testing source with the first employee.')}{:else if testResult?.error}{presenceTestError(testResult.error)}{:else if testResult}{testResult.employeeId} · {testResult.date} · {testResult.present ? t('Đã có mặt', 'Present') : t('Chưa có mặt', 'Not yet present')}{/if}</p>
                </div>
              {/if}
            {/if}
            {#if block.type === 'branding'}
              <label>{t('Tên tổ chức', 'Organization name')} <input maxlength="128" value={block.organization || ''} oninput={(event) => replace(selected, { organization: event.currentTarget.value })} /></label>
              <label>{t('Đường dẫn logo nội bộ', 'Internal logo path')} <input maxlength="256" placeholder="/logo.png" value={block.logo || ''} oninput={(event) => replace(selected, { logo: event.currentTarget.value })} /></label>
            {/if}
            <label>{t('Sắp xếp chi tiết', 'Detail layout')}
              <select value={block.subLayout || ''} onchange={(e) => replace(selected, { subLayout: e.currentTarget.value })}>
                <option value="">{t('Mặc định', 'Default')}</option>
                <option value="reverse">{t('Đảo vị trí', 'Reversed')}</option>
                <option value="compact">{t('Thu gọn', 'Compact')}</option>
              </select>
            </label>

            {#if block.type === 'status'}
              <p class="stage-hint">{t('Trạng thái đang xem', 'Preview state')}: <strong>{t(...scenarioLabels[previewScenario])}</strong></p>
              <p class="stage-hint">{t('Kế thừa từ Chung; thông báo kế thừa Giờ kết thúc / tiếp theo ở Chung. Hiện không vượt qua điều kiện dữ liệu hoặc riêng tư.', 'Inherits Common; messages inherit Common End / next time. Show still respects data and privacy.')}</p>
              {#if stateEditing && block.stateParts?.[editState]}
                <button type="button" class="secondary" onclick={resetStateParts}>{t('Xóa tùy chỉnh trạng thái này', 'Clear this state’s overrides')}</button>
              {/if}
            {/if}
            {#if inspectorParts.length}
              <div class="prop-group">
                <span class="prop-label">{t('Thành phần hiển thị', 'Elements')}</span>
                <div class="part-list">
                  {#each inspectorParts as part (part.id)}
                    {@const partLabel = t(...part.label)}
                    {@const partStyle = stateEditing ? block.stateParts?.[editState]?.partStyles?.[part.id] : block.partStyles?.[part.id]}
                    {@const effectiveStyle = stateEditing ? effectivePartBlock.partStyles?.[part.id] : partStyle}
                    {@const visibilityOverride = stateEditing ? block.stateParts?.[editState]?.visibility?.[part.id] : undefined}
                    {@const inheritedVisible = !block.hideParts?.includes(part.stateOnly ? 'until' : part.id)}
                    {@const hasPartStyle = Boolean(partStyle?.textColor || partStyle?.fontScale)}
                    {@const isExpanded = expandedPart === part.id}
                    {@const visible = !part.hideable || !(stateEditing ? effectivePartBlock : block).hideParts?.includes(part.id)}
                    <div class="part-item" class:is-expanded={isExpanded} class:is-hidden={!visible}>
                      <div class="part-item-head">
                        {#if part.hideable && stateEditing}
                          <label class="part-toggle">
                            <span>{partLabel}</span>
                            <select value={visibilityOverride === undefined ? 'inherit' : String(visibilityOverride)} onchange={(e) => togglePart(part.id, e.currentTarget.value === 'inherit' ? undefined : e.currentTarget.value === 'true')}>
                              <option value="inherit">{t('Kế thừa', 'Inherit')} — {inheritedVisible ? t('Hiện', 'Show') : t('Ẩn', 'Hide')}</option>
                              <option value="true">{t('Hiện', 'Show')}</option>
                              <option value="false">{t('Ẩn', 'Hide')}</option>
                            </select>
                          </label>
                        {:else if part.hideable}
                          <label class="part-toggle">
                            <input type="checkbox" checked={visible} onchange={(e) => togglePart(part.id, e.currentTarget.checked)} />
                            <span>{partLabel}</span>
                          </label>
                        {:else}
                          <div class="part-fixed">
                            <span class="part-fixed-name">{partLabel}</span>
                            <span class="part-fixed-tag">{t('Luôn hiện', 'Always shown')}</span>
                          </div>
                        {/if}
                        <div class="part-item-actions">
                          {#if hasPartStyle}
                            <span
                              class="part-style-dot"
                              style={partStyle?.textColor ? `background:${partStyle.textColor}` : ''}
                              title={t('Có kiểu riêng', 'Custom style')}
                            ></span>
                          {/if}
                          <button
                            type="button"
                            class="part-expand-btn"
                            aria-expanded={isExpanded}
                            aria-controls={isExpanded ? `part-panel-${part.id}` : undefined}
                            aria-label={`${t('Tùy chỉnh', 'Customize')} ${partLabel}`}
                            onclick={() => expandedPart = isExpanded ? '' : part.id}
                          >
                            {isExpanded ? '▾' : '▸'}
                          </button>
                        </div>
                      </div>
                      {#if isExpanded}
                        <div class="part-panel" id={`part-panel-${part.id}`}>
                          <div class="grid-2 part-controls">
                            <label class="color-field">
                              <span>{part.visual ? t('Màu sắc', 'Color') : t('Màu chữ', 'Text color')}</span>
                              <span class="color-ctrl">
                                <input
                                  type="color"
                                  value={effectiveStyle?.textColor || (part.visual ? block.accentColor : '') || block.textColor || '#0f172a'}
                                  oninput={(e) => setPartStyle(part.id, { textColor: e.currentTarget.value })}
                                />
                                {#if partStyle?.textColor}
                                  <button type="button" class="clear-btn" aria-label={part.visual ? t('Đặt lại màu', 'Reset color') : t('Đặt lại màu chữ', 'Reset text color')} onclick={() => resetPartStyle(part.id, 'textColor')}>×</button>
                                {/if}
                              </span>
                              {#if stateEditing}<small>{partStyle?.textColor ? t('Ghi đè', 'Override') : t('Kế thừa', 'Inherit')}</small>{/if}
                            </label>
                            <label>
                              <span>{part.visual ? t('Tỷ lệ (%)', 'Scale (%)') : t('Cỡ chữ (%)', 'Font scale (%)')}</span>
                              <input
                                type="number"
                                min="60"
                                max="250"
                                step="5"
                                value={effectiveStyle?.fontScale || 100}
                                onchange={(e) => {
                                  const input = e.currentTarget;
                                  const val = Math.round(Number(input.value));
                                  if (Number.isInteger(val) && val >= 60 && val <= 250) setPartStyle(part.id, { fontScale: val });
                                  else input.value = String(effectiveStyle?.fontScale || 100);
                                }}
                              />
                              {#if stateEditing}<small>{partStyle?.fontScale ? t('Ghi đè', 'Override') : t('Kế thừa', 'Inherit')}</small>{/if}
                            </label>
                            {#if partStyle?.fontScale}
                              <button type="button" class="secondary" onclick={() => resetPartStyle(part.id, 'fontScale')}>{t('Kế thừa lại cỡ / tỷ lệ', 'Inherit scale again')}</button>
                            {/if}
                          </div>
                          {#if hasPartStyle}
                            <button type="button" class="secondary part-reset-btn" onclick={() => resetPartStyle(part.id)}>
                              {stateEditing ? t('Kế thừa lại kiểu', 'Inherit style again') : t('Đặt lại mặc định', 'Reset to default')}
                            </button>
                          {/if}
                        </div>
                      {/if}
                    </div>
                  {/each}
                </div>
              </div>
            {/if}

            <button type="button" class="secondary reset-widget-btn" onclick={() => { expandedPart = ''; const cleared = setSpacing(setSpacing(block, 'padding', undefined), 'margin', undefined); config = { ...config, blocks: updateBlock(config.blocks, selected, () => cleanBlock(cleared, { bgColor: '', textColor: '', accentColor: '', fontScale: 100, letterSpacing: 0, align: '', valign: '', subLayout: '', hideParts: [], partStyles: {}, stateParts: undefined })) }; }}>
              {t('Đặt lại kiểu mặc định cho widget này', 'Reset style for this widget')}
            </button>
          {:else}
            <div class="grid-3">
              <label>{t('Căn ngang', 'Align')}
                <select value={block.align || ''} onchange={(e) => replace(selected, { align: e.currentTarget.value })}>
                  <option value="">{t('Mặc định', 'Default')}</option>
                  <option value="left">{t('Trái', 'Left')}</option>
                  <option value="center">{t('Giữa', 'Center')}</option>
                  <option value="right">{t('Phải', 'Right')}</option>
                </select>
              </label>
              <label>{t('Căn dọc', 'Vertical')}
                <select value={block.valign || ''} onchange={(e) => replace(selected, { valign: e.currentTarget.value })}>
                  <option value="">{t('Mặc định', 'Default')}</option>
                  <option value="top">{t('Trên', 'Top')}</option>
                  <option value="center">{t('Giữa', 'Center')}</option>
                  <option value="bottom">{t('Dưới', 'Bottom')}</option>
                </select>
              </label>
            </div>
            <div class="coordinates">
              {#each ['x','y','w','h'] as field (field)}
                <label>{({ x:t('Cột','Col'), y:t('Hàng','Row'), w:t('Rộng','Width'), h:t('Cao','Height') })[field]}
                  <input type="number" min={field === 'x' || field === 'y' ? 0 : 1} max={field === 'x' || field === 'w' ? parentGrid.cols : parentGrid.rows} value={block[field]} onchange={(e) => { const input = e.currentTarget; replace(selected, { [field]:Number(input.value) }); input.value = String(findBlock(config.blocks, selected).block[field]); }} />
                </label>
              {/each}
            </div>
          {/if}
        {:else if block.type === 'text'}
          {#if popoverTab === 'style'}
            <label>{t('Nội dung (tối đa 512 byte UTF-8)', 'Content (max 512 UTF-8 bytes)')}
              <textarea rows="3" value={block.text || ''} oninput={(e) => { const input = e.currentTarget; if (new TextEncoder().encode(input.value).length <= 512) replace(selected, { text:input.value }); else { input.value = block.text || ''; setMessage('Nội dung vượt quá 512 byte.', 'Content exceeds 512 bytes.'); } }}></textarea>
            </label>
            <div class="grid-2">
              <label class="color-field">
                <span>{t('Màu chữ', 'Text color')}</span>
                <span class="color-ctrl">
                  <input type="color" value={block.textColor || '#0f172a'} oninput={(e) => replace(selected, { textColor: e.currentTarget.value })} />
                  {#if block.textColor}<button type="button" class="clear-btn" aria-label={t('Xóa màu chữ', 'Clear text color')} onclick={() => replace(selected, { textColor: '' })}>×</button>{/if}
                </span>
              </label>
              <label class="color-field">
                <span>{t('Màu nền', 'Background')}</span>
                <span class="color-ctrl">
                  <input type="color" value={block.bgColor || '#ffffff'} oninput={(e) => replace(selected, { bgColor: e.currentTarget.value })} />
                  {#if block.bgColor}<button type="button" class="clear-btn" aria-label={t('Xóa màu nền', 'Clear background')} onclick={() => replace(selected, { bgColor: '' })}>×</button>{/if}
                </span>
              </label>
            </div>
            <div class="grid-2">
              <label>{t('Cỡ chữ (px)', 'Font size (px)')} <input type="number" min="8" max="256" value={block.fontSize ?? 24} onchange={(e) => replace(selected, { fontSize:Number(e.currentTarget.value) })} /></label>
              <label>{t('Dãn chữ', 'Letter spacing')} <input type="number" min="-4" max="20" step="1" value={block.letterSpacing ?? 0} onchange={(e) => replace(selected, { letterSpacing:Number(e.currentTarget.value) })} /></label>
            </div>
          {:else}
            <div class="grid-2">
              <label>{t('Căn ngang', 'Horizontal align')}
                <select value={block.align || 'left'} onchange={(e) => replace(selected, { align:e.currentTarget.value })}>
                  <option value="left">{t('Trái', 'Left')}</option><option value="center">{t('Giữa', 'Center')}</option><option value="right">{t('Phải', 'Right')}</option>
                </select>
              </label>
              <label>{t('Căn dọc', 'Vertical align')}
                <select value={block.valign || 'center'} onchange={(e) => replace(selected, { valign:e.currentTarget.value })}>
                  <option value="top">{t('Trên', 'Top')}</option><option value="center">{t('Giữa', 'Center')}</option><option value="bottom">{t('Dưới', 'Bottom')}</option>
                </select>
              </label>
            </div>
            <div class="coordinates">
              {#each ['x','y','w','h'] as field (field)}
                <label>{({ x:t('Cột','Col'), y:t('Hàng','Row'), w:t('Rộng','Width'), h:t('Cao','Height') })[field]}
                  <input type="number" min={field === 'x' || field === 'y' ? 0 : 1} max={field === 'x' || field === 'w' ? parentGrid.cols : parentGrid.rows} value={block[field]} onchange={(e) => { const input = e.currentTarget; replace(selected, { [field]:Number(input.value) }); input.value = String(findBlock(config.blocks, selected).block[field]); }} />
                </label>
              {/each}
            </div>
          {/if}
        {:else if block.type === 'rectangle'}
          <label class="color-row">{t('Màu nền', 'Fill color')} <input type="color" value={block.color || '#e2e8f0'} oninput={(e) => replace(selected, { color:e.currentTarget.value })} /></label>
          <div class="coordinates">
            {#each ['x','y','w','h'] as field (field)}
              <label>{({ x:t('Cột','Col'), y:t('Hàng','Row'), w:t('Rộng','Width'), h:t('Cao','Height') })[field]}
                <input type="number" min={field === 'x' || field === 'y' ? 0 : 1} max={field === 'x' || field === 'w' ? parentGrid.cols : parentGrid.rows} value={block[field]} onchange={(e) => { const input = e.currentTarget; replace(selected, { [field]:Number(input.value) }); input.value = String(findBlock(config.blocks, selected).block[field]); }} />
              </label>
            {/each}
          </div>
        {/if}
      </div>
    </div>
  {/if}
          {#if !block}<p class="stage-hint">{t('Chọn widget trên canvas hoặc trong danh sách lớp để chỉnh thuộc tính.', 'Select a widget on the canvas or in Layers to edit its properties.')}</p>{/if}
        {/if}
        </div>
        {#if !narrow}<footer class="panel-footer"><button class="save-button" type="button" disabled={busy || !config} onclick={save}>{busy ? t('Đang lưu…', 'Saving…') : t('Lưu thiết kế', 'Save layout')}</button></footer>{/if}
      </aside>
    </div>
  {/if}

  {#if resolutionOpen && config}
    <div bind:this={resolutionPopover} class="resolution-popover editor-controls" role="dialog" aria-label={t('Độ phân giải màn hình', 'Screen resolution')} tabindex="-1" style={`left:${resolutionPos.x}px;top:${resolutionPos.y}px`}>
      <div class="resolution-head">
        <strong>{t('Độ phân giải màn hình', 'Screen resolution')}</strong>
        <button type="button" class="icon-mini-btn" aria-label={t('Đóng', 'Close')} onclick={() => closeResolution(true)}>×</button>
      </div>
      <div class="details-body">
        <div class="preset-row" role="group" aria-label={t('Độ phân giải phổ biến', 'Common resolutions')}>
          {#each resolutionPresets as preset (`${preset.width}x${preset.height}`)}
            <button type="button" class="preset-chip mono" class:is-active={width === preset.width && height === preset.height} aria-pressed={width === preset.width && height === preset.height} onclick={() => { width = preset.width; height = preset.height; }}>{preset.width}×{preset.height}</button>
          {/each}
        </div>
        <div class="grid-2">
          <label>{t('Chiều rộng', 'Width')} <input type="number" min="1" max="8192" step="1" bind:value={width} /></label>
          <label>{t('Chiều cao', 'Height')} <input type="number" min="1" max="8192" step="1" bind:value={height} /></label>
        </div>
        <button class="secondary" type="button" onclick={() => applyResolution()}>{t('Áp dụng độ phân giải', 'Apply resolution')}</button>
        <p class="grid-readonly">{t('Lưới tự động:', 'Auto grid:')} <span class="mono">{previewGrid.cols} × {previewGrid.rows}</span></p>
        <SpacingControl target={config} {language} onchange={(next) => config = next} />
      </div>
    </div>
  {/if}

  {#if previewOpen && block?.type === 'status'}
    <div bind:this={previewEl} class="preview-popover editor-controls" role="dialog" aria-label={t('Trạng thái xem trước', 'Preview state')} tabindex="-1" style={`left:${previewPos.x}px;top:${previewPos.y}px`}>
      <strong>{t('Trạng thái xem trước', 'Preview state')}</strong>
      <div class="preview-options" role="group" aria-label={t('Trạng thái xem trước', 'Preview state')}>
        {#each Object.entries(scenarioLabels) as [scenario, label] (scenario)}
          <button type="button" class="secondary" aria-pressed={previewScenario === scenario} onclick={() => choosePreview(scenario)}>{t(...label)}</button>
        {/each}
      </div>
      <p class="stage-hint">{t('Chỉ xem trước widget trạng thái đang chọn. Không thay đổi widget khác, dữ liệu thật hoặc bố cục đã lưu.', 'Previews only the selected status widget. Does not change other widgets, live data or the saved layout.')}</p>
      <p class="stage-hint" role="status">{previewRemembered ? t('Tự nhớ trên trình duyệt này, riêng từng widget.', 'Remembered in this browser for each widget.') : t('Trình duyệt không cho lưu lựa chọn; chỉ giữ trong phiên này.', 'Browser storage unavailable; remembered only for this session.')}</p>
    </div>
  {/if}


</section>

<style>
  .editor-actions { display: flex; gap: 0.5rem; flex-wrap: wrap; }
  .editor {
    margin-block: 1.5rem;
    padding: 1.4rem;
    border: 1px solid var(--accent-border);
    border-radius: var(--radius-lg);
    background: var(--bg-subtle);
    box-shadow: var(--shadow-sm);
  }

  .editor-header {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    justify-content: space-between;
    gap: 1rem;
    margin-bottom: 1rem;
    padding-bottom: 1rem;
    border-bottom: 1px solid var(--border-subtle);
  }


  .editor-header p {
    margin: 0.35rem 0 0;
    font-size: 0.9rem;
    color: var(--ink-muted);
  }

  .workspace {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 19rem;
    gap: 1.35rem;
    align-items: start;
  }

  .stage { min-width: 0; grid-column: 1; grid-row: 1 / span 2; }

  .stage-hint {
    margin: 0.2rem 0 0;
    color: var(--ink-muted);
    font-size: 0.85rem;
  }

  .stage-hint {
    margin-bottom: 0.65rem;
  }

  .resolution-trigger {
    display: block;
    min-height: 2rem;
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--ink-muted);
    font-size: 0.85rem;
    text-align: left;
    cursor: pointer;
  }

  .resolution-trigger:hover { color: var(--accent-ink); }

  .preview-popover {
    position: fixed;
    z-index: 1100;
    width: min(320px, calc(100vw - 24px));
    max-height: calc(100dvh - 24px);
    overflow: auto;
    padding: 1rem;
    border: 1px solid var(--border);
    border-radius: 0.8rem;
    background: var(--surface, #fff);
    color: var(--ink-primary, #0f172a);
    box-shadow: 0 12px 32px rgba(15, 23, 42, 0.18);
  }
  .preview-options { display: grid; gap: 0.5rem; margin-block: 0.75rem; }
  .preview-options button { min-height: 44px; text-align: left; }
  .preview-options button[aria-pressed='true'] { outline: 2px solid var(--focus-ring, #2563eb); outline-offset: 1px; }

  .resolution-popover {
    position: fixed;
    z-index: 60;
    width: min(32rem, calc(100vw - 24px));
    max-height: calc(100vh - 24px);
    overflow-y: auto;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    box-shadow: 0 12px 32px rgb(0 0 0 / 0.16);
  }

  .resolution-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    padding: 0.72rem 0.95rem;
  }





  .inspector {
    grid-column: 2;
    display: grid;
    gap: 0.75rem;
    min-width: 0;
  }

  .widget-library { border: 1px solid var(--border-subtle); border-radius: var(--radius-sm); background: var(--bg-surface); }
  .widget-library summary { padding: 0.7rem; font-weight: 650; cursor: pointer; font-size: 0.9rem; }
  .widget-library fieldset { border: 0; margin: 0; padding: 0 0.7rem 0.7rem; }
  .widget-library legend { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
  .layer-list {
    margin: 0;
    padding: 0;
    list-style: none;
    display: grid;
    gap: 0.3rem;
    max-height: 17rem;
    overflow-y: auto;
  }

  .layer-row {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: 0.3rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-subtle);
    padding: 0.18rem;
  }

  .layer-row.has-children { grid-template-columns: 2rem minmax(0, 1fr) 2rem; }
  .layer-select-btn :global(svg), .toggle-grid :global(svg) { flex-shrink: 0; }
  .toggle-grid button { min-width: 0; justify-content: flex-start; padding: 0.5rem; font-size: 0.8rem; }
  .toggle-grid button span { min-width: 0; }
  .toggle-grid { grid-template-columns: 1fr; }
  .toggle-grid button { justify-content: flex-start; text-align: left; }
  .layer-row.is-selected {
    border-color: var(--focus-ring, #2563eb);
    background: var(--accent-soft, #eef2ff);
  }

  .layer-select-btn {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    min-height: 2rem !important;
    padding: 0.25rem 0.45rem !important;
    border: 0 !important;
    background: transparent !important;
    color: var(--ink-primary) !important;
    font-size: 0.84rem !important;
    font-weight: 600 !important;
    text-align: left;
    cursor: pointer;
    min-width: 0;
    border-radius: var(--radius-sm);
    transition: background var(--duration-fast) var(--ease-out), color var(--duration-fast) var(--ease-out);
  }

  .layer-select-btn:hover:not(:disabled) {
    background: var(--bg-surface) !important;
    color: var(--accent-ink) !important;
  }

  .layer-row.is-selected .layer-select-btn:hover:not(:disabled) {
    background: var(--accent-soft-hover) !important;
    color: var(--accent-ink) !important;
  }

  .layer-name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .layer-dot {
    width: 0.45rem;
    height: 0.45rem;
    border-radius: 9999px;
    background: var(--accent, #4f46e5);
    flex-shrink: 0;
  }

  .layer-inspect-btn {
    min-width: 2rem !important;
    min-height: 2rem !important;
    padding: 0 !important;
    border: 1px solid var(--border-subtle) !important;
    border-radius: var(--radius-sm) !important;
    background: var(--bg-surface) !important;
    color: var(--ink-secondary) !important;
    font-size: 0.85rem !important;
    cursor: pointer;
  }

  .layer-inspect-btn:hover:not(:disabled) {
    background: var(--accent-soft) !important;
    border-color: var(--accent) !important;
    color: var(--accent-ink) !important;
  }

  .layer-bar {
    display: flex;
    gap: 0.4rem;
  }

  .layer-bar button {
    flex: 1;
    min-height: 2.15rem;
    padding: 0.3rem 0.55rem;
    font-size: 0.82rem;
  }

  .details-body {
    padding: 0 0.95rem 0.9rem;
    display: grid;
    gap: 0.65rem;
    border-top: 1px solid var(--border-subtle);
    padding-top: 0.75rem;
  }

  .grid-readonly {
    margin: 0;
    font-size: 0.82rem;
    color: var(--ink-muted);
  }

  .props-popover {
    position: fixed;
    z-index: 60;
    width: min(380px, calc(100vw - 24px));
    max-height: min(80vh, 540px);
    display: flex;
    flex-direction: column;
    border: 1px solid var(--border-strong, #cbd5e1);
    border-radius: var(--radius-lg, 0.95rem);
    background: var(--bg-surface, #ffffff);
    box-shadow:
      0 18px 42px -12px rgba(15, 23, 42, 0.25),
      0 4px 12px -2px rgba(15, 23, 42, 0.1);
    overflow: hidden;
    outline: none;
  }


  .popover-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    padding: 0.7rem 0.85rem;
    border-bottom: 1px solid var(--border-subtle);
    background: var(--bg-subtle);
    cursor: grab;
    user-select: none;
    touch-action: none;
  }


  .popover-title {
    display: inline-flex;
    align-items: center;
    gap: 0.45rem;
    min-width: 0;
    font-size: 0.92rem;
    color: var(--ink-primary);
  }


  .popover-id {
    font-size: 0.74rem;
    color: var(--ink-muted);
  }

  .popover-head-actions {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
  }

  .icon-mini-btn {
    min-width: 1.95rem !important;
    min-height: 1.95rem !important;
    padding: 0 !important;
    border: 1px solid var(--border-subtle) !important;
    border-radius: var(--radius-sm) !important;
    background: var(--bg-surface) !important;
    color: var(--ink-secondary) !important;
    font-size: 0.88rem !important;
    line-height: 1;
    cursor: pointer;
  }

  .icon-mini-btn:hover:not(:disabled) {
    background: var(--accent-soft) !important;
    border-color: var(--accent) !important;
    color: var(--accent-ink) !important;
  }

  .icon-mini-btn.is-danger:hover:not(:disabled) {
    background: var(--danger-soft) !important;
    border-color: var(--danger, #e11d48) !important;
    color: var(--danger-ink, #9f1239) !important;
  }

  .popover-tabs {
    display: grid;
    grid-auto-flow: column;
    grid-auto-columns: 1fr;
    gap: 0.25rem;
    padding: 0.4rem 0.65rem;
    border-bottom: 1px solid var(--border-subtle);
    background: var(--bg-surface);
  }

  .popover-tabs button {
    min-height: 2rem;
    padding: 0.28rem 0.5rem;
    border: 1px solid transparent;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--ink-secondary);
    font-size: 0.82rem;
    font-weight: 650;
    cursor: pointer;
  }

  .popover-tabs button:hover:not(:disabled) {
    background: var(--bg-subtle) !important;
    border-color: var(--border-subtle) !important;
    color: var(--ink-primary) !important;
  }

  .popover-tabs button.is-active,
  .popover-tabs button.is-active:hover:not(:disabled) {
    background: var(--accent-soft) !important;
    border-color: var(--accent-border) !important;
    color: var(--accent-ink) !important;
  }

  .popover-tabs button.is-active:hover:not(:disabled) {
    background: var(--accent-soft-hover) !important;
  }

  .popover-body {
    padding: 0.85rem;
    display: grid;
    gap: 0.7rem;
    overflow-y: auto;
  }

  fieldset {
    margin: 0;
    padding: 0.95rem 1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    display: grid;
    gap: 0.65rem;
    min-width: 0;
  }

  fieldset legend {
    padding-inline: 0.35rem;
    font-size: 0.82rem;
    font-weight: 700;
    letter-spacing: 0.03em;
    color: var(--ink-secondary);
  }

  label {
    display: grid;
    gap: 0.25rem;
    min-width: 0;
  }

  .grid-2 > label,
  .grid-3 > label {
    grid-template-rows: 1fr auto;
    align-items: end;
  }

  .grid-2 {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0.5rem;
  }

  .grid-3 {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 0.5rem;
  }

  .toggle-grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0.45rem;
  }

  .part-list {
    display: grid;
    gap: 0.4rem;
  }

  .part-item {
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-subtle);
    overflow: hidden;
  }

  .part-item.is-expanded {
    border-color: var(--accent-border);
    background: var(--bg-surface);
  }

  .part-item.is-hidden .part-toggle span {
    opacity: 0.65;
  }

  .part-item-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.4rem;
    padding: 0.35rem 0.45rem 0.35rem 0.6rem;
  }

  .part-toggle {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    flex: 1;
    min-width: 0;
    font-size: 0.85rem;
    font-weight: 500;
    color: var(--ink-primary);
    cursor: pointer;
  }

  .part-toggle:has(select) {
    flex-direction: column;
    align-items: stretch;
  }
  .part-toggle select {
    width: 100%;
    min-width: 0;
  }

  .part-fixed {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.4rem;
    flex: 1;
    min-width: 0;
  }

  .part-fixed-name {
    font-size: 0.85rem;
    font-weight: 600;
    color: var(--ink-primary);
  }

  .part-fixed-tag {
    font-size: 0.7rem;
    font-weight: 600;
    padding: 0.1rem 0.4rem;
    border-radius: 9999px;
    background: var(--bg-surface);
    border: 1px solid var(--border-subtle);
    color: var(--ink-muted);
    white-space: nowrap;
  }

  .part-item-actions {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    flex-shrink: 0;
  }

  .part-style-dot {
    width: 0.5rem;
    height: 0.5rem;
    border-radius: 9999px;
    background: var(--accent);
    border: 1px solid rgba(15, 23, 42, 0.2);
  }

  .part-expand-btn {
    min-width: 1.85rem;
    min-height: 1.85rem;
    padding: 0;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    color: var(--ink-secondary);
    font-size: 0.85rem;
    line-height: 1;
    cursor: pointer;
  }

  .part-expand-btn:hover:not(:disabled) {
    background: var(--accent-soft);
    border-color: var(--accent-border);
    color: var(--accent-ink);
  }

  .part-panel {
    display: grid;
    gap: 0.5rem;
    padding: 0.55rem 0.6rem 0.6rem;
    border-top: 1px solid var(--border-subtle);
    background: var(--bg-subtle);
  }

  .part-reset-btn {
    min-height: 2rem;
    padding: 0.25rem 0.6rem;
    font-size: 0.8rem;
  }

  .color-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }

  .color-row input[type='color'],
  .color-ctrl input[type='color'] {
    width: 3.5rem;
    height: 2.35rem;
    padding: 0.15rem;
    border: 1px solid var(--border-strong);
    border-radius: var(--radius-sm);
    background: #ffffff;
    cursor: pointer;
  }

  .prop-group {
    display: grid;
    gap: 0.4rem;
  }

  .prop-label {
    font-size: 0.84rem;
    font-weight: 600;
    color: var(--ink-secondary);
  }

  .preset-row {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
  }

  .preset-chip {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    min-height: 2.15rem;
    padding: 0.28rem 0.55rem;
    border: 1px solid var(--border-subtle);
    border-radius: 9999px;
    background: var(--bg-subtle);
    color: var(--ink-primary);
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;
  }

  .preset-chip:hover:not(:disabled) {
    background: var(--bg-muted) !important;
    border-color: var(--border-strong) !important;
    color: var(--ink-primary) !important;
  }

  .preset-chip.is-active,
  .preset-chip.is-active:hover:not(:disabled) {
    border-color: var(--accent) !important;
    background: var(--accent-soft) !important;
    color: var(--accent-ink) !important;
  }

  .preset-chip.is-active:hover:not(:disabled) {
    background: var(--accent-soft-hover) !important;
  }

  .preset-swatch {
    display: inline-grid;
    place-items: center;
    width: 1.35rem;
    height: 1.35rem;
    border-radius: 9999px;
    border: 2px solid;
    font-size: 0.65rem;
    font-weight: 800;
  }

  .color-field {
    gap: 0.3rem;
  }

  .color-ctrl {
    display: flex;
    align-items: center;
    gap: 0.3rem;
  }

  .color-ctrl input[type='color'] {
    width: 100%;
    min-width: 2.6rem;
    height: 2.2rem;
  }

  .clear-btn {
    min-width: 2rem;
    min-height: 2.2rem;
    padding: 0;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-subtle);
    color: var(--ink-secondary);
    font-size: 1rem;
    line-height: 1;
    cursor: pointer;
  }

  .clear-btn:hover:not(:disabled) {
    background: var(--danger-soft) !important;
    border-color: var(--danger-border) !important;
    color: var(--danger-ink) !important;
  }

  .contrast-warn {
    margin: 0;
    padding: 0.45rem 0.65rem;
    border: 1px solid var(--warning-border);
    border-radius: var(--radius-sm);
    background: var(--warning-soft);
    color: var(--warning-ink);
    font-size: 0.82rem;
    font-weight: 500;
  }

  .reset-widget-btn {
    width: 100%;
    font-size: 0.84rem;
  }

  .presence-section {
    display: grid;
    gap: 0.55rem;
    padding: 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-subtle);
    min-width: 0;
  }

  .presence-section .stage-hint {
    margin: 0;
    font-size: 0.78rem;
  }

  .presence-token-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.45rem;
  }

  .presence-token-state {
    font-size: 0.8rem;
    font-weight: 600;
    color: var(--ink-muted);
  }

  .presence-token-state.is-set {
    color: var(--success-ink, #065f46);
  }

  .presence-token-state.is-clearing {
    color: var(--warning-ink, #92400e);
  }

  .presence-clear-btn {
    min-height: 2rem !important;
    padding: 0.28rem 0.65rem !important;
    font-size: 0.8rem !important;
  }

  .presence-roster {
    padding: 0.7rem;
    gap: 0.5rem;
    background: var(--bg-subtle);
  }

  .presence-emp-row {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: start;
    gap: 0.45rem;
    padding: 0.5rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
  }

  .presence-emp-fields {
    display: grid;
    grid-template-columns: minmax(5.5rem, 0.85fr) minmax(0, 1.15fr);
    gap: 0.4rem;
    min-width: 0;
  }

  .presence-emp-name {
    grid-column: 1 / -1;
  }

  .presence-emp-row label {
    font-size: 0.76rem;
    gap: 0.2rem;
  }

  .presence-emp-row input,
  .presence-emp-row textarea {
    min-height: 2.15rem !important;
    padding: 0.35rem 0.5rem !important;
    font-size: 0.84rem !important;
  }

  .presence-emp-row input.mono {
    font-size: 0.82rem !important;
  }

  .presence-emp-row textarea {
    line-height: 1.3;
    resize: vertical;
  }

  .presence-emp-row .icon-mini-btn {
    min-width: 2.15rem !important;
    min-height: 2.15rem !important;
    margin-top: 1.3rem;
  }

  .presence-add-btn {
    min-height: 2.25rem !important;
    padding: 0.38rem 0.75rem !important;
    font-size: 0.84rem !important;
  }

  .presence-test-bar {
    display: grid;
    gap: 0.45rem;
  }

  .presence-test-status {
    margin: 0;
    padding: 0.5rem 0.65rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border-subtle);
    background: var(--bg-subtle);
    color: var(--ink-secondary);
    font-size: 0.82rem;
    font-weight: 500;
  }

  .presence-test-status:empty {
    display: none;
  }

  .presence-test-status.is-ok {
    background: var(--success-soft);
    border-color: var(--success-border);
    color: var(--success-ink);
  }

  .presence-test-status.is-err {
    background: var(--danger-soft);
    border-color: var(--danger-border);
    color: var(--danger-ink);
  }

  .coordinates {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 0.45rem;
  }

  .inspector-actions {
    grid-column: 2;
    display: grid;
    gap: 0.55rem;
  }

  .public-link {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-height: 2.75rem;
    padding: 0.55rem 1rem;
    border: 1px solid var(--border-strong);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    color: var(--accent);
    font-weight: 650;
    font-size: 0.9rem;
    text-decoration: none;
  }

  .public-link:hover {
    background: var(--bg-subtle);
    border-color: var(--accent);
  }


  /* Workspace chrome stays independent from dashboard and canvas widget styles. */
  .editor {
    height: 100dvh; min-height: 24rem; margin: 0; padding: 0; border: 0;
    border-radius: 0; box-shadow: none; background: var(--bg-canvas);
    display: flex; flex-direction: column; overflow: hidden;
  }
  .editor-header { flex: none; align-items: center; margin: 0; padding: 0.75rem 1.25rem; background: var(--bg-surface); gap: 0.75rem; }
  .editor-header h1 { margin: 0; font-size: 1.1rem; line-height: 1.4; overflow-wrap: anywhere; }
  .editor-header p { margin: 0.2rem 0 0; font-size: 0.8rem; }
  .editor-toolbar { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0.5rem; flex: none; padding: 0.5rem 1.25rem; background: var(--bg-surface); border-bottom: 1px solid var(--border-subtle); }
  .tool-group { display: flex; flex-wrap: wrap; align-items: center; gap: 0.4rem; }
  .tool-group output { min-width: 3rem; text-align: center; font-size: 0.8rem; }
  .workspace { flex: 1; min-height: 0; display: grid; grid-template-columns: minmax(0, 1fr); gap: 0; align-items: stretch; overflow: hidden; }
  .panel-open .workspace { grid-template-columns: minmax(0, 1fr) 20rem; }
  .stage { min-height: 0; min-width: 0; grid-column: 1; grid-row: 1; display: flex; flex-direction: column; overflow: hidden; padding: 1rem; }
  .inspector { min-width: 0; min-height: 0; overflow-y: auto; display: block; padding: 0.75rem; background: var(--bg-surface); border-left: 1px solid var(--border-subtle); }
  .inspector[hidden] { display: none; }
  .panel-heading { display: flex; justify-content: space-between; align-items: center; gap: 0.5rem; margin-bottom: 0.75rem; }
  .panel-tabs { display: flex; gap: 0.35rem; }
  .editor-controls :global(button) { display: inline-flex; align-items: center; justify-content: center; gap: 0.4rem; min-height: 2.75rem; padding: 0.5rem 0.7rem; border: 1px solid var(--border-strong); border-radius: var(--radius-sm); background: var(--bg-surface); color: var(--ink-secondary); font: inherit; font-size: 0.85rem; font-weight: 600; cursor: pointer; }
  .editor-controls :global(button:hover:not(:disabled)) { background: var(--bg-subtle); border-color: var(--accent); }
  .editor-controls :global(button:disabled) { opacity: 0.5; cursor: not-allowed; }
  .editor-controls :global(button[aria-pressed='true']) { background: var(--accent-soft); border-color: var(--accent); color: var(--accent-ink); }
  .editor-controls :global(button.danger), .editor-controls :global(button.is-danger) { color: var(--danger); border-color: var(--danger-border); }
  .editor-header .save-button { background: var(--accent); color: var(--ink-on-accent); border-color: var(--accent); }
  .editor-header .save-button:hover:not(:disabled) { background: var(--accent-hover); }
  .editor-controls :global(input:not([type='checkbox']):not([type='radio']):not([type='color'])), .editor-controls :global(select), .editor-controls :global(textarea) { width: 100%; min-height: 2.75rem; padding: 0.5rem 0.65rem; border: 1px solid var(--border-strong); border-radius: var(--radius-sm); background: var(--bg-surface); color: var(--ink-primary); font: inherit; font-size: 1rem; }
  .editor-controls :global(label) { color: var(--ink-secondary); font-size: 0.85rem; line-height: 1.5; }
  .resolution-trigger { display: inline-flex; }
  .layer-list { max-height: none; padding: 0; list-style: none; }
  .layer-panel { min-width: 0; margin: 0; }
  .layer-bar { display: flex; flex-wrap: wrap; }
  .layer-bar button { flex: 1; }
  .inspector-actions { display: grid; gap: 0.5rem; margin-top: 1rem; }
  .props-popover.docked-properties { position: static; width: 100%; max-height: none; border: 0; border-radius: 0; box-shadow: none; overflow: visible; }
  .docked-properties .popover-head { cursor: default; touch-action: auto; flex-wrap: wrap; padding: 0.5rem 0; }
  .docked-properties .popover-head-actions { flex-wrap: wrap; }
  .docked-properties .popover-body { overflow: visible; max-height: none; padding: 0.75rem 0; }
  .widget-library { margin-bottom: 0.75rem; }
  .editor > :global(.ui-banner) { margin: 0; flex: none; }
  @media (max-width: 1023px) {
    .panel-open .workspace { grid-template-columns: minmax(0, 1fr); }
    .inspector { position: fixed; z-index: 50; inset: 0 0 0 auto; width: min(24rem, 100%); padding: 1rem; box-shadow: -12px 0 60px rgba(15,23,42,0.25); }
    .editor-header, .editor-toolbar { padding: 0.65rem 0.75rem; }
    .stage { padding: 0.5rem; }
    .editor-header h1 { font-size: 1rem; }
    .editor-header p { display: none; }
    .tool-group { gap: 0.3rem; }
    .editor-controls :global(button) { font-size: 0.8rem; }
  }
  .desktop { position: relative; display: grid; grid-template-columns: 56px minmax(0, 1fr); grid-template-rows: auto minmax(0, 1fr); min-height: 0; }
  .desktop.panel-open { grid-template-columns: 320px minmax(0, 1fr); }
  .desktop .workspace { display: contents; }
  .desktop .stage { position: relative; container-type: inline-size; grid-column: 2; grid-row: 2; padding: 0; }
  .rooms-notice { padding: 0.65rem; background: var(--bg-surface); display: flex; align-items: center; gap: 0.5rem; }
  .editor-notices { flex: none; min-width: 0; }
  .desktop > .editor-notices { grid-column: 2; grid-row: 1; z-index: 5; }
  .desktop > .ui-loading, .desktop > .editor-controls { grid-column: 2; }
  .desktop .inspector, .desktop .empty-panel { grid-column: 1; grid-row: 1 / -1; border-left: 0; border-right: 1px solid var(--border-subtle); padding: 0; display: flex; flex-direction: column; overflow: hidden; }
  .desktop .inspector[hidden] { display: none; }
  .desktop-rail { grid-column: 1; grid-row: 1 / -1; display: flex; flex-direction: column; align-items: stretch; padding: 4px; gap: 8px; background: var(--bg-surface); border-right: 1px solid var(--border-subtle); overflow-y: auto; }
  .desktop > .desktop-rail { grid-column: 1; }
  .desktop.panel-open .desktop-rail { position: absolute; top: 8px; left: 268px; width: 44px; padding: 0; border: 0; z-index: 6; overflow: visible; }
  .desktop.panel-open .desktop-rail button:not(:first-child) { display: none; }
  .desktop-rail button { padding: 0.25rem; font-size: 0.75rem; min-width: 44px; }
  .panel-identity { padding: 16px 56px 12px 16px; display: flex; flex-direction: column; align-items: start; gap: 8px; }
  .panel-identity h1 { margin: 0; font-size: 1rem; overflow-wrap: anywhere; }
  .panel-identity span { font-size: 0.8rem; }
  .panel-add { padding: 0 12px 12px; }
  .desktop .panel-scroll { flex: 1; min-height: 0; overflow: auto; padding: 12px; border-block: 1px solid var(--border-subtle); }
  .desktop .panel-scroll[hidden] { display: none; }
  .panel-footer { margin-top: auto; padding: 12px; box-sizing: border-box; flex-shrink: 0; display: flex; flex-direction: column; }
  .panel-footer > .save-button { flex: none; }
  @media (min-width: 1024px) and (max-height: 600px) {
    .panel-identity { padding-block: 8px; gap: 4px; }
    .panel-identity h1 { font-size: 0.85rem; }
    .panel-identity span { font-size: 0.7rem; }
    .panel-add { padding-bottom: 8px; }
  }
  .camera-tools { position: absolute; right: 16px; bottom: 16px; z-index: 9; display: flex; align-items: center; gap: 4px; padding: 6px; box-sizing: border-box; max-width: calc(100% - 32px); border: 1px solid var(--border-subtle); border-radius: var(--radius-md, 12px); background: var(--bg-surface); box-shadow: 0 4px 18px rgb(15 23 42 / 12%); }
  .camera-group { display: flex; align-items: center; gap: 2px; }
  .camera-group + .camera-group { border-left: 1px solid var(--border-subtle); padding-left: 4px; }
  .camera-tools.editor-controls button { min-width: 44px; width: 44px; padding: 6px; border-color: transparent; font-weight: 500; }
  .camera-tools.editor-controls button[aria-pressed='true'] { border-color: var(--accent); }
  .camera-tools .zoom-input { display: flex; align-items: center; width: 78px; flex: none; }
  .camera-tools.editor-controls .zoom-input input { width: 60px; min-width: 0; padding-inline: 2px; border-color: transparent; text-align: right; font-size: 0.85rem; }
  .camera-more { position: relative; }
  .camera-more summary { display: flex; align-items: center; justify-content: center; width: 44px; min-height: 44px; box-sizing: border-box; border-radius: var(--radius-sm); list-style: none; cursor: pointer; color: var(--ink-secondary); }
  .camera-more summary::-webkit-details-marker { display: none; }
  .camera-more summary:hover, .camera-more[open] summary { background: var(--bg-subtle); }
  .camera-more summary:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .camera-more:focus-within .camera-options { display: grid; }
  .camera-options { position: absolute; right: 0; bottom: calc(100% + 14px); width: 240px; max-height: min(300px, calc(100dvh - 110px)); overflow: auto; padding: 12px; box-sizing: border-box; border: 1px solid var(--border-subtle); border-radius: var(--radius-md, 12px); background: var(--bg-surface); box-shadow: 0 4px 18px rgb(15 23 42 / 12%); display: grid; gap: 8px; }
  .camera-options p { margin: 0; font-size: 0.75rem; color: var(--ink-secondary); line-height: 1.5; }
  @container (max-width: 960px) {
    .stage :global(.camera-mode > .selection-tools) { bottom: 88px; max-width: calc(100% - 24px); }
  }
  .editor-controls :global(.save-button) { background: var(--accent); color: var(--ink-on-accent); }
  .sr-only { position: absolute; width: 1px; height: 1px; padding: 0; margin: -1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
  @media (max-height: 480px) and (max-width: 1023px) { .editor { height: auto; min-height: 100dvh; overflow: visible; } .workspace { flex: none; height: 24rem; } }

</style>
