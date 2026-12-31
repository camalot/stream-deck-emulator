import { expect, test } from '@playwright/test';
import { stylesheets } from './fixtures.mjs';

// The image region that lands on the key's visible area, in image pixels.
function visibleRegion(key) {
  const k = key.getBoundingClientRect();
  const f = key.querySelector('.face').getBoundingClientRect();
  const left = k.left + key.clientLeft;
  const top = k.top + key.clientTop;
  const sx = 144 / f.width;
  const sy = 112 / f.height;
  return {
    x0: (left - f.left) * sx,
    x1: (left + key.clientWidth - f.left) * sx,
    y0: (top - f.top) * sy,
    y1: (top + key.clientHeight - f.top) * sy,
  };
}

// The app draws a Studio key as a 96x96 face at (24, 8) inside a 144x112 image.
test("Studio keys show only the visible face of the app's image", async ({ page }) => {
  await page.setViewportSize({ width: 1480, height: 320 });
  await page.setContent(`${await stylesheets()}
    <body><main class="device"><div class="panel" style="--layout-width:22.08;--layout-height:2.24" data-model="studio">
    <div class="key" style="width:${100 / 22.08}%;height:${100 / 2.24}%"><img class="face"></div></div></main>`);
  await page.locator('.face').evaluate(async (face) => {
    const canvas = Object.assign(document.createElement('canvas'), { width: 144, height: 112 });
    const ctx = canvas.getContext('2d');
    ctx.fillStyle = '#000';
    ctx.fillRect(0, 0, 144, 112);
    ctx.fillStyle = '#0f0';
    ctx.fillRect(24, 8, 96, 96);
    face.src = canvas.toDataURL();
    await face.decode();
  });
  const key = page.locator('.key');
  const expectFace = async (mode) => {
    const region = await key.evaluate(visibleRegion);
    for (const [edge, want] of Object.entries({ x0: 24, x1: 120, y0: 8, y1: 104 })) {
      expect(Math.abs(region[edge] - want), `${mode} ${edge}: ${region[edge]}, want ${want}`).toBeLessThan(0.5);
    }
  };

  await expectFace('normal');
  await page.locator('body').evaluate((body) => (body.className = 'kiosk'));
  await expectFace('kiosk');

  // Other models keep showing the whole image.
  await page.locator('.panel').evaluate((panel) => (panel.dataset.model = 'plus'));
  const plus = await key.evaluate(visibleRegion);
  expect(Math.abs(plus.x0)).toBeLessThan(0.5);
  expect(Math.abs(plus.x1 - 144)).toBeLessThan(0.5);
});
