// Стенд для кнопки «Игнорировать» и строк длительности в окне найденного FLAC.
const fs = require('fs');
const path = require('path');
const vm = require('vm');

const script = fs.readFileSync(path.join(__dirname, '..', 'src', 'frontend', 'dist', 'app.js'), 'utf8');

function makeEl(tag) {
  let proxy;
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
    dataset: {},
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
    focus() { document.activeElement = (el.id && registry[el.id]) || proxy || el; },
    blur() { if (document.activeElement === el) document.activeElement = null; },
    querySelectorAll() { return []; },
    get innerHTML() { return ''; },
    set innerHTML(v) { el.children = []; },
  };
  proxy = new Proxy(el, {
    get(t, p) {
      if (p in t) return t[p];
      if (typeof p === 'string' && /^\d+$/.test(p)) return t.children[Number(p)];
      return undefined;
    },
    set(t, p, v) { t[p] = v; return true; },
  });
  return proxy;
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

const window = {
  runtime: { EventsOn() {} },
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
let failures = 0;
function check(name, cond, extra) {
  if (cond) console.log('  ok - ' + name);
  else {
    failures++;
    console.log('  FAIL - ' + name + (extra ? ' | ' + extra : ''));
  }
}
const tick = () => new Promise((r) => setImmediate(r));
const mainTexts = (row) => row.children[0].children[1].children.map((c) => c.textContent);

const searchItem = {
  key: 'C:/Music/a.mp3', path: 'C:/Music/a.mp3', fileName: 'a.mp3',
  label: 'Artist - Song', matchSource: 'search', trackId: '42',
  matchedArtist: 'Artist', matchedTitle: 'Song (Remix)', selected: false,
};
const durationItem = {
  key: 'C:/Music/d.mp3', path: 'C:/Music/d.mp3', fileName: 'd.mp3',
  label: 'SLAVA SKRIPKA - Бобр', matchSource: 'search', trackId: '130341040',
  matchedArtist: 'SLAVA SKRIPKA', matchedTitle: 'Бобр', album: 'Бобр', year: '2024',
  confidence: 100, selected: false, localDurationMs: 164000, matchedDurationMs: 250000,
};
const closeDurationItem = {
  key: 'C:/Music/e.mp3', path: 'C:/Music/e.mp3', fileName: 'e.mp3',
  label: 'Artist - Close', matchSource: 'search', trackId: '44',
  matchedArtist: 'Artist', matchedTitle: 'Close', confidence: 100,
  selected: true, localDurationMs: 164000, matchedDurationMs: 165000,
};
const idItem = {
  key: 'C:/Music/b.mp3', path: 'C:/Music/b.mp3', fileName: 'b.mp3',
  label: 'Artist - Original', matchSource: 'id', trackId: '7', selected: true,
};
const alreadyFlacItem = {
  key: 'C:/Music/c.mp3', path: 'C:/Music/c.mp3', fileName: 'c.mp3',
  label: 'Artist - Has FLAC', matchSource: 'search', trackId: '8',
  alreadyFlac: 'C:/Music/c.flac', selected: true,
};

(async () => {
  console.log('scenario: ignore action visibility');
  api.renderQuality([searchItem, idItem, alreadyFlacItem]);
  api.openQuality();
  const rows = registry['qualityList'].children;
  check('три строки отрисованы', rows.length === 3, String(rows.length));
  check('поисковая строка имеет кнопку', rows[0].children.length === 2 &&
    rows[0].children[1].textContent === 'Игнорировать');
  check('ID-строка без кнопки', rows[1].children.length === 1);
  check('alreadyFlac-строка без кнопки', rows[2].children.length === 1);

  console.log('scenario: duration lines');
  api.renderQuality([durationItem, closeDurationItem]);
  api.openQuality();
  const durRows = registry['qualityList'].children;
  const mismatchLines = mainTexts(durRows[0]);
  check('несовпадение длины показано', mismatchLines.some((t) =>
    t === 'Длина не совпадает: 2:44 → 4:10'), mismatchLines.join(' | '));
  const durLine = durRows[0].children[0].children[1].children.find((c) =>
    c.className.includes('qmismatch'));
  check('строка несовпадения подсвечена', !!durLine);
  const closeLines = mainTexts(durRows[1]);
  check('совпадающие длины показаны', closeLines.some((t) => t === 'Длина: 2:44 → 2:45'),
    closeLines.join(' | '));

  api.renderQuality([{
    key: 'h', path: 'h', fileName: 'h.mp3', label: 'Long', matchSource: 'search',
    trackId: '45', selected: false, localDurationMs: 3723000, matchedDurationMs: 3723000,
  }]);
  api.openQuality();
  check('формат с часами', mainTexts(registry['qualityList'].children[0])
    .some((t) => t === 'Длина: 1:02:03 → 1:02:03'));

  console.log('scenario: ignore removes the row');
  api.renderQuality([searchItem, idItem, alreadyFlacItem]);
  api.openQuality();
  const calls = [];
  window.go.ui.App.IgnoreFound = async (item) => {
    calls.push(item);
    return [idItem];
  };
  window.go.ui.App.GetSettings = async () => ({
    QualityIgnored: [{
      path: 'C:/Music/a.mp3', fileName: 'a.mp3', localLabel: 'Artist - Song',
      trackId: '42', matchedArtist: 'Artist', matchedTitle: 'Song (Remix)',
      durationMs: 190000, ignoredAtText: '04.11.2026 00:00',
    }],
  });
  await registry['qualityList'].children[0].children[1].onclick({ preventDefault() {}, stopPropagation() {} });
  await tick();
  check('IgnoreFound вызван с кандидатом', calls.length === 1 && calls[0].trackId === '42');
  check('список игнорируемых обновился', registry['sIgnoredList'].children.length === 1);
  check('в списке остался только ID', api.getQualityItems().length === 1 &&
    api.getQualityItems()[0].trackId === '7');
  check('бейдж обновился', registry['settingsBadge'].textContent === '1' &&
    registry['settingsBadge'].hidden === false);
  check('окно осталось открытым', registry['qualityOverlay'].classList.contains('open'));
  const remainingRow = registry['qualityList'].children[0];
  check('фокус перешёл на оставшуюся строку', document.activeElement === remainingRow.children[0].children[0]);

  console.log('scenario: last ignore closes the modal');
  window.go.ui.App.IgnoreFound = async () => [];
  api.renderQuality([searchItem]);
  api.openQuality();
  const lastRow = registry['qualityList'].children[0];
  await lastRow.children[1].onclick({ preventDefault() {}, stopPropagation() {} });
  await tick();
  check('список пуст', api.getQualityItems().length === 0);
  check('окно закрыто', !registry['qualityOverlay'].classList.contains('open'));
  check('бейдж скрыт', registry['settingsBadge'].hidden === true);

  console.log('scenario: backend error stays visible');
  window.go.ui.App.IgnoreFound = async () => { throw new Error('boom'); };
  api.renderQuality([searchItem]);
  api.openQuality();
  await registry['qualityList'].children[0].children[1].onclick({
    preventDefault() {}, stopPropagation() {},
  });
  await tick();
  check('ошибка показана', registry['qualityError'].textContent.includes('boom'));
  check('строка не исчезла', api.getQualityItems().length === 1);

  process.exit(failures ? 1 : 0);
})();
