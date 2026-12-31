export const info = {
  id: 'plus-xl',
  name: 'Stream Deck + XL',
  rows: 4,
  cols: 9,
  dials: 6,
  quarterTurn: true,
  strip: { w: 1200, h: 100 },
  touchKeys: 0,
  link: { id: 'plus-xl', state: 'disconnected' },
};
export const layout = {
  id: 'custom',
  name: 'Custom XL',
  sourceId: 'plus-xl',
  width: 25.8,
  height: 4.54,
  elements: [
    ...Array.from({ length: 36 }, (_, index) => ({
      type: 'key',
      index,
      x: 1.36 + (index % 18) * 1.3,
      y: 0.2 + Math.floor(index / 18) * 1.24,
      width: 1,
      height: 1,
    })),
    { type: 'strip', index: 0, x: 1.36, y: 2.58, width: 23.08, height: 1.923333 },
    ...Array.from({ length: 6 }, (_, index) => ({
      type: 'dial',
      index,
      x: index < 3 ? 0.1 : 24.9,
      y: 0.32 + (index % 3) * 1.64,
      width: 0.8,
      height: 0.8,
    })),
  ],
};

