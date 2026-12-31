import { expect, test } from '@playwright/test';
import { stylesheets } from './fixtures.mjs';

function buildStudio() {
  const panel = document.querySelector('.panel');
  const add = (parent, className, box) => {
    const node = document.createElement('div');
    node.className = className;
    if (box) {
      const [x, y, width, height] = box;
      Object.assign(node.style, {
        left: `${(x / 22.08) * 100}%`,
        top: `${(y / 2.24) * 100}%`,
        width: `${(width / 22.08) * 100}%`,
        height: `${(height / 2.24) * 100}%`,
      });
    }
    parent.append(node);
    return node;
  };
  for (let i = 0; i < 32; i++) add(panel, 'key', [(i % 16) * 1.24 + 1.24, Math.floor(i / 16) * 1.24, 1, 1]);
  for (const x of [0.1, 21.18]) add(add(panel, 'dial-target', [x, 0.72, 0.8, 0.8]), 'dial');
}

function measure() {
  const root = document.documentElement;
  const device = document.querySelector('.device');
  const panel = document.querySelector('.panel');
  const style = getComputedStyle(device);
  const center = (node) => {
    const r = node.getBoundingClientRect();
    return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
  };
  return {
    panelWidth: panel.getBoundingClientRect().width,
    contentWidth: device.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight),
    device: center(device),
    panel: center(panel),
    scroll: { width: root.scrollWidth, height: root.scrollHeight },
    client: { width: root.clientWidth, height: root.clientHeight },
  };
}

for (const viewport of [
  { width: 1480, height: 320 },
  { width: 640, height: 1480 },
]) {
  test(`kiosk panels fit a ${viewport.width}x${viewport.height} viewport and empty notices take no space`, async ({ page }) => {
    await page.setViewportSize(viewport);
    await page.setContent(`${await stylesheets()}
      <body class="kiosk"><main class="device"><h1 class="title">Stream Deck Emulator</h1><p class="notice"></p>
      <div class="panel" style="--layout-width:22.08;--layout-height:2.24" data-model="studio"></div></main>`);
    await page.evaluate(buildStudio);
    const device = page.locator('.device');
    const notice = page.locator('.notice');

    const studio = await page.evaluate(measure);
    // The device may reserve a little right padding; panels fill the rest of the width.
    expect(studio.contentWidth).toBeGreaterThan(viewport.width - 16);
    expect(Math.abs(studio.panelWidth - studio.contentWidth)).toBeLessThan(1);
    expect(studio.scroll.width).toBe(viewport.width);
    for (const side of ['padding-top', 'padding-bottom', 'padding-left']) await expect(device).toHaveCSS(side, '0px');
    expect(Math.abs(studio.device.x - viewport.width / 2)).toBeLessThan(1);
    expect(Math.abs(studio.device.y - viewport.height / 2)).toBeLessThan(1);
    expect(Math.abs(studio.panel.y - viewport.height / 2)).toBeLessThan(1);
    expect(await notice.evaluate((node) => node.getBoundingClientRect().height)).toBe(0);
    await expect(notice).toHaveCSS('margin', '0px');

    for (const dial of await page.locator('.dial').all()) {
      for (const angle of [0, 12, 24, 36, 45, 90]) {
        await dial.evaluate((node, deg) => (node.style.rotate = `${deg}deg`), angle);
        const { scroll, client } = await page.evaluate(measure);
        expect(scroll, `dial rotated ${angle}deg`).toEqual(client);
      }
    }

    await notice.evaluate((node) => (node.textContent = 'Connection error'));
    expect(await notice.evaluate((node) => node.getBoundingClientRect().height)).toBeGreaterThan(0);

    await notice.evaluate((node) => (node.style.height = '2000px'));
    const overflow = await page.evaluate(measure);
    expect(overflow.scroll.height).toBeGreaterThan(overflow.client.height);
    expect(overflow.scroll.width).toBe(overflow.client.width);
    expect(Math.abs(overflow.panelWidth - overflow.contentWidth)).toBeLessThan(1);
    await notice.evaluate((node) => (node.style.height = ''));

    await page.locator('.panel').evaluate((panel) => {
      panel.replaceChildren();
      panel.dataset.model = 'plus';
      panel.style.setProperty('--layout-width', 5.2);
      panel.style.setProperty('--layout-height', 4.05);
    });
    const plus = await page.evaluate(measure);
    expect(Math.abs(plus.panelWidth - plus.contentWidth)).toBeLessThan(1);

    await page.locator('body').evaluate((body) => (body.className = ''));
    await expect(notice).not.toHaveCSS('min-height', '0px');
  });
}
