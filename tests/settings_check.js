// Стенд для dirty-guard настроек: исполняет app.js в VM с минимальным DOM.
const fs = require('fs');
const path = require('path');
const vm = require('vm');

const script = fs.readFileSync(path.join(__dirname, '..', 'src', 'frontend', 'dist', 'app.js'), 'utf8');

function makeEl(tag) {
  const el = {
    tag,
    children: [],
    style: {},
    className: '',
    textContent: '',
    title: '',
    value: '',
    checked: false,
    hidden: false,
    disabled: false,
    type: '',
    id: '',
    open: false,
    _cls: new Set(),
    _attrs: {},
    _listeners: {},
    classList: {
      add: (c) => el._cls.add(c),
      remove: (c) => el._cls.delete(c),
      contains: (c) => el._cls.has(c),
    },
    appendChild(c) { el.children.push(c); c.parent = el; return c; },
    remove() {
      if (el.parent) el.parent.children = el.parent.children.filter((x) => x !== el);
    },
    addEventListener(type, fn) { (el._listeners[type] = el._listeners[type] || []).push(fn); },
    removeEventListener(type, fn) {
      el._listeners[type] = (el._listeners[type] || []).filter((x) => x !== fn);
    },
    setAttribute(name, value) { el._attrs[name] = String(value); },
    getAttribute(name) { return el._attrs[name]; },
    removeAttribute(name) { delete el._attrs[name]; },
    focus() { document.activeElement = (el.id && registry[el.id]) || el; },
    blur() { if (document.activeElement === el) document.activeElement = null; },
    querySelectorAll() { return []; },
    get innerHTML() { return ''; },
    set innerHTML(v) { el.children = []; },
  };
  return new Proxy(el, {
    get(t, p) {
      if (p in t) return t[p];
      if (typeof p === 'string' && /^\d+$/.test(p)) return t.children[Number(p)];
      return undefined;
    },
    set(t, p, v) { t[p] = v; return true; },
  });
}

const registry = {};
const document = {
  activeElement: null,
  body: makeEl('body'),
  getElementById(id) {
    if (!registry[id]) {
      registry[id] = makeEl('div');
      registry[id].id = id;
    }
    return registry[id];
  },
  createElement(tag) { return makeEl(tag); },
  addEventListener() {},
  removeEventListener() {},
};

const eventHandlers = {};
const window = {
  runtime: { EventsOn(name, fn) { (eventHandlers[name] = eventHandlers[name] || []).push(fn); } },
  go: { ui: { App: {} } },
  addEventListener() {},
};
const ctx = {
  document,
  window,
  requestAnimationFrame: (fn) => fn(),
  setTimeout: (fn) => { fn(); return 0; },
  clearTimeout() {},
  console,
  Number,
  Math,
  Map,
  Set,
  String,
  Array,
  Object,
  JSON,
};
vm.createContext(ctx);
vm.runInContext(script, ctx);

const api = window.__yamdl;
function emitEvent(name, ...args) { (eventHandlers[name] || []).forEach((fn) => fn(...args)); }
let failures = 0;
function check(name, cond, extra) {
  if (cond) console.log('  ok - ' + name);
  else {
    failures++;
    console.log('  FAIL - ' + name + (extra ? ' | ' + extra : ''));
  }
}
const tick = () => new Promise((r) => setImmediate(r));

const settings = {
  Token: 'old-token',
  LibraryDir: 'C:/Music',
  OutputDir: 'C:/Music',
  Workers: 3,
  ConvertM4A: true,
  EmbedCover: true,
  EmbedLyrics: true,
  SaveLRC: false,
  Subdirs: true,
  SubdirTemplate: '%artist%/%album%',
  ExportM3U: false,
  FlacMonitor: true,
  QualityText: 'FLAC: проверок не было',
  QualityChecking: false,
  QualityIgnored: [{
    path: 'C:/Music/Artist - Old.mp3',
    fileName: 'Artist - Old.mp3',
    localLabel: 'Artist - Old',
    trackId: '42',
    matchedArtist: 'Artist',
    matchedTitle: 'Song (Remix)',
    album: 'Album',
    year: '2020',
    confidence: 100,
    durationMs: 190000,
    ignoredAtText: '03.11.2026 18:00',
  }],
};

(async () => {
  console.log('scenario: open settings and snapshot');
  window.go.ui.App.GetSettings = async () => settings;
  await api.openSettings();
  await tick();
  check('настройки открыты', registry['settingsOverlay'].classList.contains('open'));
  check('фокус в первом поле', document.activeElement === registry['sToken'],
    document.activeElement && document.activeElement.id);
  check('снимок чистый', api.isDirty() === false);
  check('бейдж на главном экране: fallback без сборки',
    registry['appVersionBadge'].textContent === 'сборка без версии',
    registry['appVersionBadge'].textContent);

  console.log('scenario: version from the running build');
  window.go.ui.App.AppVersion = async () => '1.0.0';
  api.refreshAppVersion();
  await tick();
  await api.openSettings();
  await tick();
  check('версия сборки показана', registry['appVersion'].textContent === '1.0.0',
    registry['appVersion'].textContent);
  check('версия не портит снимок', api.isDirty() === false);
  check('бейдж на главном экране показывает версию',
    registry['appVersionBadge'].textContent === 'v1.0.0',
    registry['appVersionBadge'].textContent);

  console.log('scenario: version fallback without binding');
  delete window.go.ui.App.AppVersion;
  api.refreshAppVersion();
  await tick();
  await api.openSettings();
  await tick();
  check('без биндинга показан fallback', registry['appVersion'].textContent === 'сборка без версии',
    registry['appVersion'].textContent);
  check('бейдж без биндинга тоже fallback',
    registry['appVersionBadge'].textContent === 'сборка без версии',
    registry['appVersionBadge'].textContent);
  window.go.ui.App.AppVersion = async () => '';
  api.refreshAppVersion();
  await tick();
  await api.openSettings();
  await tick();
  check('пустая версия тоже fallback', registry['appVersion'].textContent === 'сборка без версии',
    registry['appVersion'].textContent);
  check('бейдж при пустой версии тоже fallback',
    registry['appVersionBadge'].textContent === 'сборка без версии',
    registry['appVersionBadge'].textContent);

  console.log('scenario: ignored matches list and undo');
  const ignoredList = registry['sIgnoredList'];
  const ignoredEmpty = registry['sIgnoredEmpty'];
  const ignoredRow = ignoredList.children[0];
  check('список игнорируемых показан', ignoredList.hidden === false);
  check('пустое состояние скрыто', ignoredEmpty.hidden === true);
  check('локальный файл в строке', ignoredRow.children[0].children[0].textContent === 'Artist - Old');
  check('найденный трек в строке', ignoredRow.children[0].children[1].textContent.includes('Song (Remix)'));
  check('дата игнорирования в строке', ignoredRow.children[0].children[2].textContent === '03.11.2026 18:00');
  const undoBtn = ignoredRow.children[1];
  check('кнопка Вернуть есть', undoBtn.textContent === 'Вернуть');
  window.go.ui.App.UndoIgnore = async (p, id) => {
    check('UndoIgnore получил путь', p === 'C:/Music/Artist - Old.mp3');
    check('UndoIgnore получил ID', id === '42');
    return [{
      key: 'C:/Music/Artist - Old.mp3', path: 'C:/Music/Artist - Old.mp3',
      fileName: 'Artist - Old.mp3', label: 'Artist - Old',
      matchSource: 'search', trackId: '42', selected: true,
    }];
  };
  await undoBtn.onclick();
  await tick();
  check('запись исчезла', ignoredList.children.length === 0 && ignoredList.hidden === true);
  check('пустое состояние показано', ignoredEmpty.hidden === false);
  check('бейдж обновился', registry['settingsBadge'].textContent === '1');
  check('форма не стала грязной', api.isDirty() === false);

  console.log('scenario: undo is disabled while checking');
  settings.QualityChecking = true;
  await api.openSettings();
  await tick();
  const checkingUndo = registry['sIgnoredList'].children[0].children[1];
  check('кнопка Вернуть disabled во время проверки', checkingUndo.disabled === true);
  settings.QualityChecking = false;

  console.log('scenario: dirty guard on backdrop/Escape');
  registry['sToken'].value = 'new-token';
  check('изменение замечено', api.isDirty() === true);
  api.closeSettings(false);
  check('появился confirm', registry['confirmOverlay'].classList.contains('open'));
  check('настройки не закрылись', registry['settingsOverlay'].classList.contains('open'));
  api.closeConfirm();
  check('после отказа настройки открыты', registry['settingsOverlay'].classList.contains('open'));
  check('после отказа confirm закрыт', !registry['confirmOverlay'].classList.contains('open'));

  console.log('scenario: clean close');
  registry['sToken'].value = settings.Token;
  check('изменения отменены', api.isDirty() === false);
  api.closeSettings(false);
  check('настройки закрылись без вопроса', !registry['settingsOverlay'].classList.contains('open'));
  check('confirm не показывался', !registry['confirmOverlay'].classList.contains('open'));

  console.log('scenario: explicit cancel');
  await api.openSettings();
  await tick();
  registry['sToken'].value = 'another-token';
  check('есть изменения', api.isDirty() === true);
  api.closeSettings(true);
  check('Отмена закрыла без вопроса', !registry['settingsOverlay'].classList.contains('open'));
  check('confirm не показывался', !registry['confirmOverlay'].classList.contains('open'));

  console.log('scenario: update section starts idle');
  let updateCalls = 0;
  let cancelCalls = 0;
  const updState = (phase, extra) => Object.assign(
    { phase, available: false, version: '', notes: '', message: '', error: '', done: 0, total: -1 },
    extra || {});
  let updateStateReply = updState('idle');
  window.go.ui.App.GetUpdateState = async () => updateStateReply;
  window.go.ui.App.GetQueue = async () => ({
    tasks: [], sources: [], total: 0, active: 0, waiting: 0, review: 0,
  });
  window.go.ui.App.CancelUpdate = async () => { cancelCalls++; };
  const updCheck = document.getElementById('updateCheck');
  const updStatus = document.getElementById('updateStatus');
  const updBlock = document.getElementById('updateBlock');
  const updVersion = document.getElementById('updateVersion');
  const updNotes = document.getElementById('updateNotes');
  const updDownload = document.getElementById('updateDownload');
  const updProgress = document.getElementById('updateProgress');
  const updPhaseText = document.getElementById('updatePhaseText');
  const updReady = document.getElementById('updateReady');
  const updPill = document.getElementById('updatePill');
  const updStrip = document.getElementById('updateReadyStrip');
  const setUpdState = (st) => { updateStateReply = st; emitEvent('update-state', st); };
  await api.openSettings();
  await tick();
  check('открытие настроек не запускает проверку', updateCalls === 0, String(updateCalls));
  check('кнопка «Проверить версию» видна', updCheck.hidden === false);
  check('блок обновления скрыт', updBlock.hidden === true);
  check('пилюля скрыта', updPill.hidden === true);

  console.log('scenario: newer release is offered as text');
  window.go.ui.App.CheckUpdate = async () => {
    updateCalls++;
    setUpdState(updState('offered', {
      available: true, version: '1.2.0', notes: '**Добавлено** <b>пункт</b>',
      message: 'Доступна версия 1.2.0',
    }));
    return { available: true, version: '1.2.0', notes: '**Добавлено** <b>пункт</b>', message: 'Доступна версия 1.2.0' };
  };
  updCheck.onclick();
  await tick();
  await tick();
  check('проверка вызвана один раз', updateCalls === 1, String(updateCalls));
  check('статус проверки', updStatus.textContent === 'Доступна версия 1.2.0', updStatus.textContent);
  check('номер новой версии', updVersion.textContent === '1.2.0', updVersion.textContent);
  check('заметки вставлены как текст', updNotes.textContent === '**Добавлено** <b>пункт</b>', updNotes.textContent);
  check('блок обновления показан', updBlock.hidden === false);
  check('пилюля скрыта при предложении', updPill.hidden === true);
  check('проверка не пачкает форму', api.isDirty() === false);

  console.log('scenario: same version hides the update button');
  window.go.ui.App.CheckUpdate = async () => {
    setUpdState(updState('idle'));
    return { available: false, version: '', notes: '', message: 'У вас последняя версия' };
  };
  updCheck.onclick();
  await tick();
  await tick();
  check('текст последней версии', updStatus.textContent === 'У вас последняя версия', updStatus.textContent);
  check('блок обновления скрыт', updBlock.hidden === true);

  console.log('scenario: repeat click while the check runs');
  let pendingReply = null;
  let pendingCalls = 0;
  window.go.ui.App.CheckUpdate = () => {
    pendingCalls++;
    setUpdState(updState('checking'));
    return new Promise((resolve) => { pendingReply = resolve; });
  };
  updCheck.onclick();
  await tick();
  check('статус «Проверка…»', updStatus.textContent === 'Проверка…', updStatus.textContent);
  check('кнопка заблокирована', updCheck.disabled === true);
  updCheck.onclick();
  await tick();
  check('вторая проверка не начата', pendingCalls === 1, String(pendingCalls));
  setUpdState(updState('idle'));
  pendingReply({ available: false, message: 'У вас последняя версия' });
  await tick();
  await tick();
  check('кнопка снова активна', updCheck.disabled === false);

  console.log('scenario: closing settings cancels the check');
  window.go.ui.App.CheckUpdate = () => { pendingCalls++; return new Promise(() => {}); };
  api.closeSettings(true);
  await api.openSettings();
  await tick();
  updCheck.onclick();
  await tick();
  api.closeSettings(true);
  await tick();
  check('CancelUpdate вызван при закрытии', cancelCalls === 1, String(cancelCalls));
  setUpdState(updState('idle'));

  console.log('scenario: update confirm has its own labels');
  let confirmRuns = 0;
  api.openConfirm('Обновить приложение?', 'Незаконченное пропадёт.', () => { confirmRuns++; }, 'settings', {
    cancel: 'Отмена', ok: 'Перезапустить и обновить', danger: false,
  });
  check('своя подпись отмены', registry['confirmCancel'].textContent === 'Отмена',
    registry['confirmCancel'].textContent);
  check('своя подпись согласия', registry['confirmOk'].textContent === 'Перезапустить и обновить',
    registry['confirmOk'].textContent);
  check('согласие не красное', !registry['confirmOk'].classList.contains('btn-danger'));
  api.closeConfirm();
  check('подписи вернулись', registry['confirmCancel'].textContent === 'Остаться' &&
    registry['confirmOk'].textContent === 'Закрыть без сохранения',
    registry['confirmCancel'].textContent + '/' + registry['confirmOk'].textContent);
  check('кнопка снова красная', registry['confirmOk'].classList.contains('btn-danger'));

  console.log('scenario: download starts without a dialog, progress and pill follow');
  let startDlCalls = 0;
  let installCalls = 0;
  let cancelDlCalls = 0;
  window.go.ui.App.StartUpdateDownload = async () => {
    startDlCalls++;
    setUpdState(updState('downloading', { available: true, version: '1.2.0', done: 1, total: 10 }));
  };
  window.go.ui.App.InstallUpdate = async () => { installCalls++; };
  window.go.ui.App.CancelUpdateDownload = async () => {
    cancelDlCalls++;
    setUpdState(updState('offered', {
      available: true, version: '1.2.0', notes: 'заметки', message: 'Доступна версия 1.2.0',
    }));
  };
  window.go.ui.App.GetQueue = async () => ({
    tasks: [], sources: [], total: 2, active: 1, waiting: 1, review: 0,
  });
  await api.openSettings();
  await tick();
  setUpdState(updState('offered', {
    available: true, version: '1.2.0', notes: 'заметки', message: 'Доступна версия 1.2.0',
  }));
  await tick();
  updDownload.onclick();
  await tick();
  await tick();
  check('скачивание началось без диалога',
    startDlCalls === 1 && !registry['confirmOverlay'].classList.contains('open'), String(startDlCalls));
  check('полоса прогресса видна', updProgress.hidden === false);
  check('фаза показывает процент', updPhaseText.textContent.includes('(10%)'), updPhaseText.textContent);
  check('пилюля показывает процент', updPill.hidden === false && updPill.textContent === '↓ 10%', updPill.textContent);
  check('кнопка настроек упоминает скачивание',
    registry['settingsBtn'].title.includes('обновление 1.2.0: скачивание 10%'), registry['settingsBtn'].title);
  emitEvent('update-progress', 5, 10);
  await tick();
  check('пилюля следует за прогрессом', updPill.textContent === '↓ 50%', updPill.textContent);
  check('фаза показывает 50%', updPhaseText.textContent.includes('(50%)'), updPhaseText.textContent);

  console.log('scenario: ready strip, later, restart confirm');
  setUpdState(updState('ready', { available: true, version: '1.2.0', done: 10, total: 10 }));
  await tick();
  check('блок готовности в настройках показан', updReady.hidden === false);
  check('полоса готовности в главном окне видна', updStrip.hidden === false);
  check('пилюля показывает готовность', updPill.textContent === '↑ готово', updPill.textContent);
  check('кнопка проверки скрыта при готовности', updCheck.hidden === true);
  registry['stripLater'].onclick();
  await tick();
  check('«Позже» прячет полосу', updStrip.hidden === true);
  check('пилюля остаётся после «Позже»', updPill.hidden === false);
  setUpdState(updState('downloading', { available: true, version: '1.2.0', done: 10, total: 10 }));
  setUpdState(updState('ready', { available: true, version: '1.2.0', done: 10, total: 10 }));
  await tick();
  check('полоса возвращается при новой готовности', updStrip.hidden === false);

  registry['updateRestart'].onclick();
  await tick();
  await tick();
  check('заголовок вопроса', registry['confirmTitle'].textContent === 'Обновить приложение?',
    registry['confirmTitle'].textContent);
  check('в вопросе сказано про пропажу', registry['confirmText'].textContent.includes('пропад'),
    registry['confirmText'].textContent);
  check('до согласия установка не началась', installCalls === 0, String(installCalls));
  registry['confirmCancel'].onclick();
  await tick();
  check('отказ не начинает установку', installCalls === 0, String(installCalls));
  check('настройки остались открыты', registry['settingsOverlay'].classList.contains('open'));
  registry['updateRestart'].onclick();
  await tick();
  await tick();
  registry['confirmOk'].onclick();
  await tick();
  await tick();
  check('после согласия вызван InstallUpdate', installCalls === 1, String(installCalls));

  console.log('scenario: late answer of a cancelled check is ignored');
  const pendingChecks = [];
  setUpdState(updState('idle')); // a real install would have quit the app here
  window.go.ui.App.CheckUpdate = () => new Promise((resolve) => { pendingChecks.push(resolve); });
  await api.openSettings();
  await tick();
  updCheck.onclick();
  await tick();
  api.closeSettings(true);
  setUpdState(updState('idle'));
  await api.openSettings();
  await tick();
  updCheck.onclick();
  await tick();
  check('ожидаются два запроса', pendingChecks.length === 2, String(pendingChecks.length));
  // Поздний ответ отменённого запроса приходит, пока идёт новый.
  pendingChecks[0]({
    available: true, version: '9.9.9', notes: 'поздний ответ',
    message: 'Доступна версия 9.9.9',
  });
  await tick();
  await tick();
  check('поздний ответ не перерисовал секцию', updStatus.textContent === 'Проверка…', updStatus.textContent);
  check('поздний ответ не показал блок обновления', updBlock.hidden === true);
  check('новый запрос всё ещё блокирует кнопку', updCheck.disabled === true);
  setUpdState(updState('idle'));
  pendingChecks[1]({ available: false, version: '', notes: '', message: 'У вас последняя версия' });
  await tick();
  await tick();
  check('новый ответ показан', updStatus.textContent === 'У вас последняя версия', updStatus.textContent);
  check('после ответа кнопка активна', updCheck.disabled === false);

  console.log('scenario: closing settings does not cancel a download');
  setUpdState(updState('offered', {
    available: true, version: '1.2.0', notes: 'заметки', message: 'Доступна версия 1.2.0',
  }));
  await tick();
  const dlBefore = startDlCalls;
  updDownload.onclick();
  await tick();
  await tick();
  check('скачивание началось', startDlCalls === dlBefore + 1, String(startDlCalls));
  const cancelsBefore = cancelCalls;
  const cancelDlBefore = cancelDlCalls;
  api.closeSettings(true);
  await tick();
  check('CancelUpdateDownload не вызван при закрытии', cancelDlCalls === cancelDlBefore, String(cancelDlCalls));
  check('CancelUpdate не вызван при закрытии во время скачивания',
    cancelCalls === cancelsBefore, String(cancelCalls));
  setUpdState(updState('ready', { available: true, version: '1.2.0', done: 10, total: 10 }));
  await tick();
  check('готовность видна в главном окне при закрытых настройках',
    updStrip.hidden === false && updPill.textContent === '↑ готово', updPill.textContent);
  await api.openSettings();
  await tick();
  check('при переоткрытии видна готовность', updReady.hidden === false);
  registry['updateCancelStaged'].onclick();
  await tick();
  await tick();
  check('явная отмена загрузки работает', cancelDlCalls === cancelDlBefore + 1, String(cancelDlCalls));
  check('после отмены снова предложение', updBlock.hidden === false && updReady.hidden === true);

  console.log('scenario: save writes only settings');
  let saved = null;
  const checksBeforeSave = updateCalls;
  window.go.ui.App.SaveSettings = async (s) => { saved = s; return ''; };
  await api.openSettings();
  await tick();
  registry['sSave'].onclick();
  await tick();
  await tick();
  check('Save получил настройки', saved && typeof saved === 'object');
  check('в сохранении нет версии', !!saved && !('Version' in saved) && !('Update' in saved));
  check('сохранение не запускает проверку', updateCalls === checksBeforeSave, String(updateCalls));

  process.exit(failures ? 1 : 0);
})();
