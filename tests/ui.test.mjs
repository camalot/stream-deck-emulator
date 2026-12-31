import assert from 'node:assert/strict';
import test from 'node:test';
import { createDeck } from '../internal/ui/static/js/deck.js';
import { info, layout } from './ui-data.mjs';

class Node {
  children = [];
  dataset = {};
  listeners = new Map();
  attributes = new Map();
  classes = new Set();
  style = {
    setProperty(name, value) {
      this[name] = value;
    },
    removeProperty(name) {
      delete this[name];
    },
  };
  classList = {
    add: (name) => this.classes.add(name),
    toggle: (name, value) => (value ? this.classes.add(name) : this.classes.delete(name)),
  };
  constructor(tag = 'div', className = '') {
    this.tagName = tag;
    this.className = className;
  }
  append(...nodes) {
    this.children.push(...nodes);
  }
  add(node) {
    this.append(node);
  }
  replaceChildren(...nodes) {
    this.children = nodes;
  }
  setAttribute(name, value) {
    this.attributes.set(name, value);
  }
  removeAttribute(name) {
    this.attributes.delete(name);
  }
  addEventListener(name, listener) {
    this.listeners.set(name, listener);
  }
  emit(name, event = {}) {
    return this.listeners.get(name)?.(event);
  }
  setPointerCapture() {}
  getBoundingClientRect() {
    return { left: 10, top: 20, width: 600, height: 50 };
  }
}

function documentFixture() {
  const ids = new Map(['device', 'picker', 'status', 'toggle', 'notice', 'stage', 'hints'].map((id) => [id, new Node()]));
  globalThis.document = {
    createElement: (tag) => new Node(tag),
    getElementById: (id) => ids.get(id),
    querySelectorAll: () => [],
    documentElement: {},
    body: new Node(),
  };
  return ids;
}

test('layout geometry preserves source indices, images and input coordinates', () => {
  documentFixture();
  const inputs = [];
  // Deliberately change DOM order to prove it is not the HID/image order.
  const shuffled = { ...layout, elements: [...layout.elements].reverse() };
  const deck = createDeck(info, shuffled, (body) => inputs.push(body));
  assert.equal(deck.panel.dataset.layout, 'custom');
  const key = deck.panel.children.find((n) => n.className === 'key' && n.dataset.index === 35);
  assert.equal(key.style.top, `${(1.44 / layout.height) * 100}%`);
  key.emit('pointerdown');
  key.emit('pointerup');
  assert.deepEqual(inputs.splice(0), [
    { type: 'key', index: 35, down: true },
    { type: 'key', index: 35, down: false },
  ]);
  deck.refreshKey(35);
  assert.match(key.children[0].src, /^\/api\/devices\/plus-xl\/key\/35\?/);
  assert.equal(key.children[0].className, 'face quarter-turn');

  const dial = deck.panel.children.find((n) => n.className === 'dial-target' && n.dataset.index === 5);
  dial.emit('wheel', { deltaY: -1, preventDefault() {} });
  dial.emit('pointerdown', { pointerId: 1, clientX: 0, clientY: 0 });
  dial.emit('pointerup');
  assert.deepEqual(inputs.splice(0), [
    { type: 'dialRotate', index: 5, ticks: 1 },
    { type: 'dialPress', index: 5, down: true },
    { type: 'dialPress', index: 5, down: false },
  ]);
  dial.emit('pointerdown', { pointerId: 2, clientX: 0, clientY: 0 });
  dial.emit('pointermove', { pointerId: 2, clientX: 32, clientY: 0 });
  dial.emit('pointerup');
  assert.deepEqual(inputs.splice(0), [{ type: 'dialRotate', index: 5, ticks: 2 }]);

  const strip = deck.panel.children.find((n) => n.className === 'strip');
  strip.emit('pointerdown', { pointerId: 3, clientX: 310, clientY: 45 });
  strip.emit('pointerup', { clientX: 310, clientY: 45 });
  assert.deepEqual(inputs.splice(0), [{ type: 'touch', kind: 1, x: 600, y: 50 }]);
  strip.emit('pointerdown', { pointerId: 4, clientX: 10, clientY: 20 });
  strip.emit('pointerup', { clientX: 610, clientY: 70 });
  assert.deepEqual(inputs.splice(0), [{ type: 'touch', kind: 3, x: 0, y: 0, x2: 1199, y2: 99 }]);
  deck.setBrightness(0);
  assert.equal(deck.panel.style['--brightness'], 0.25);
  deck.refreshAll();
  assert.match(strip.src, /^\/api\/devices\/plus-xl\/strip\?/);
});

test('Neo screen and touch keys retain their distinct source behavior', () => {
  documentFixture();
  const inputs = [];
  const neo = { id: 'neo', rows: 2, cols: 4, touchKeys: 2, rotated: true, screen: { w: 248, h: 58 } };
  const deck = createDeck(
    neo,
    {
      id: 'neo-custom',
      width: 4,
      height: 1,
      elements: [
        { type: 'screen', index: 0, x: 1, y: 0, width: 2, height: 1 },
        { type: 'touchKey', index: 1, x: 3, y: 0, width: 1, height: 1 },
        { type: 'touchKey', index: 0, x: 0, y: 0, width: 1, height: 1 },
      ],
    },
    (body) => inputs.push(body),
  );
  const right = deck.panel.children[1];
  right.emit('pointerdown');
  right.emit('pointerleave');
  assert.deepEqual(inputs, [
    { type: 'key', index: 9, down: true },
    { type: 'key', index: 9, down: false },
  ]);
  deck.setTouchColor(1, 0xabcdef);
  assert.equal(right.style['--color'], '#abcdef');
  deck.setTouchColor(1, 0);
  assert.equal(right.style['--color'], undefined);
  deck.refreshScreen();
  assert.match(deck.panel.children[0].children[0].src, /^\/api\/devices\/neo\/screen\?/);
  assert.equal(deck.panel.children[0].children[0].className, 'face rotated');
});

async function startPage(pathname, availableLayouts) {
  const ids = documentFixture();
  globalThis.location = { pathname };
  Object.defineProperty(globalThis, 'navigator', { configurable: true, value: { languages: ['en'] } });
  globalThis.localStorage = { getItem: () => null, setItem() {} };
  globalThis.Option = class extends Node {
    constructor(text, value) {
      super('option');
      this.textContent = text;
      this.value = value;
    }
  };
  const requests = [];
  let events;
  globalThis.EventSource = class {
    constructor() {
      events = this;
    }
  };
  globalThis.fetch = async (url, options) => {
    requests.push({ url, options });
    const data = url === '/api/devices' ? [info] : url === '/api/layouts' ? availableLayouts : {};
    return { ok: true, json: async () => data };
  };
  await import(`../internal/ui/static/js/main.js?page=${encodeURIComponent(pathname)}&n=${Math.random()}`);
  for (let i = 0; i < 20 && !events; i++) await new Promise((resolve) => setImmediate(resolve));
  assert.ok(events, 'page finished initialization');
  const message = (data) => events.onmessage({ data: JSON.stringify(data) });
  return { ids, requests, events, message };
}

test('dropdown views share source connection, display and brightness events', async () => {
  const page = await startPage('/', [{ ...layout, id: 'plus-xl', name: 'Stock XL' }, layout]);
  const picker = page.ids.get('picker');
  assert.deepEqual(
    picker.children.map((n) => n.value),
    ['plus-xl', 'custom'],
  );
  assert.equal(picker.children[1].textContent, 'Custom XL');
  picker.value = 'custom';
  picker.emit('change');
  const panels = page.ids.get('stage').children;
  assert.equal(panels[0].hidden, true);
  assert.equal(panels[1].hidden, false);
  await page.ids.get('toggle').emit('click');
  assert.equal(page.requests.at(-1).url, '/api/devices/plus-xl/connect');
  page.message({ kind: 'link', device: 'plus-xl', link: { state: 'connected' } });
  assert.ok(picker.children.every((n) => n.textContent.includes('status.connected')));
  assert.equal(page.ids.get('device').classes.has('off'), false);
  page.message({ kind: 'brightness', device: 'plus-xl', value: 50 });
  page.message({ kind: 'key', device: 'plus-xl', index: 35 });
  for (const panel of panels) {
    assert.equal(panel.style['--brightness'], 0.625);
    const key = panel.children.find((n) => n.className === 'key' && n.dataset.index === 35);
    assert.match(key.children[0].src, /^\/api\/devices\/plus-xl\/key\/35\?/);
  }
});

test('kiosk selects a layout ID but auto-connects only its source device', async () => {
  const page = await startPage('/kiosk/custom', [{ ...layout, id: 'plus-xl' }, layout]);
  assert.equal(document.body.classes.has('kiosk'), true);
  assert.equal(page.ids.get('stage').children.length, 1);
  assert.equal(page.ids.get('stage').children[0].dataset.layout, 'custom');
  assert.equal(page.requests.at(-1).url, '/api/devices/plus-xl/connect');
});
