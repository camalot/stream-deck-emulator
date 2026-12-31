import { fileURLToPath } from 'node:url';
import { expect, test } from '@playwright/test';
import { info, layout } from '../ui-data.mjs';
import { uiFile } from './fixtures.mjs';

const origin = 'http://emulator.test';
const types = { js: 'text/javascript', css: 'text/css', json: 'application/json' };

// Serves the real page and static files, with the API stubbed.
async function serveUI(page) {
  const requests = [];
  await page.route(`${origin}/**`, async (route) => {
    const path = new URL(route.request().url()).pathname;
    requests.push(path);
    if (path === '/api/devices') return route.fulfill({ json: [{ ...info, link: { state: 'connected' } }] });
    if (path === '/api/layouts') return route.fulfill({ json: [{ ...layout, id: 'plus-xl', name: 'Stock XL' }, layout] });
    if (path === '/api/events') return route.fulfill({ contentType: 'text/event-stream', body: 'data: {"kind":"brightness","device":"plus-xl","value":100}\n\n' });
    if (path.startsWith('/api/devices/')) return route.fulfill({ status: 204 });
    if (path === '/' || path === '/kiosk/custom') return route.fulfill({ contentType: 'text/html', path: fileURLToPath(uiFile('static/index.html')) });
    const asset = /^\/(static\/(?:js|css)\/[a-z0-9]+\.(js|css)|locales\/en\.(json))$/.exec(path);
    if (!asset) return route.fulfill({ status: 404 });
    return route.fulfill({ contentType: types[asset[2] ?? asset[3]], path: fileURLToPath(uiFile(asset[1])) });
  });
  return requests;
}

for (const path of ['/', '/kiosk/custom']) {
  test(`custom layout renders both key rows, strip and side dials at ${path}`, async ({ page }) => {
    await page.setViewportSize({ width: 1480, height: 600 });
    const requests = await serveUI(page);
    await page.goto(origin + path);
    const picker = page.locator('#picker');
    if (path === '/') await picker.selectOption('custom');
    await expect(picker.locator('option:checked')).toContainText('Custom XL');

    const panel = page.locator('.panel:visible');
    await expect(panel).toHaveCount(1);
    await expect(panel).toHaveAttribute('data-layout', 'custom');
    await expect(panel.locator('.key')).toHaveCount(36);
    await expect(panel.locator('.dial-target')).toHaveCount(6);

    const boxes = async (selector) => Promise.all((await panel.locator(selector).all()).map((node) => node.boundingBox()));
    const keys = await boxes('.key');
    const dials = await boxes('.dial-target');
    const strip = await panel.locator('.strip').boundingBox();
    const bounds = await panel.boundingBox();

    expect(new Set(keys.map((k) => k.y)).size).toBe(2);
    expect(strip.y).toBeGreaterThan(keys[35].y + keys[35].height);
    for (const [i, dial] of dials.entries()) {
      if (i < 3) expect(dial.x + dial.width).toBeLessThan(strip.x);
      else expect(dial.x).toBeGreaterThan(strip.x + strip.width);
      if (i % 3) expect(dial.y).toBeGreaterThan(dials[i - 1].y);
    }
    if (path.startsWith('/kiosk/')) {
      const viewport = await page.evaluate(() => document.documentElement.clientWidth);
      expect(Math.abs(bounds.width - (viewport - 5))).toBeLessThan(1);
    }
    for (const item of [...keys, ...dials, strip]) {
      expect(item.x).toBeGreaterThanOrEqual(bounds.x - 1);
      expect(item.x + item.width).toBeLessThanOrEqual(bounds.x + bounds.width + 1);
      expect(item.y).toBeGreaterThanOrEqual(bounds.y - 1);
      expect(item.y + item.height).toBeLessThanOrEqual(bounds.y + bounds.height + 1);
    }
    expect(requests).toContain('/api/layouts');
    // The fixture reports a connected device, so no USB attachment is requested.
    expect(requests.filter((p) => p.endsWith('/connect'))).toEqual([]);
  });
}
