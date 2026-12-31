import { readFile } from 'node:fs/promises';

const ui = new URL('../../internal/ui/', import.meta.url);

export async function stylesheets() {
  const files = await Promise.all(['app.css', 'deck.css'].map((name) => readFile(new URL(`static/css/${name}`, ui), 'utf8')));
  return `<!doctype html><meta name="viewport" content="width=device-width, initial-scale=1"><style>${files.join('\n')}</style>`;
}

export function uiFile(path) {
  return new URL(path, ui);
}
