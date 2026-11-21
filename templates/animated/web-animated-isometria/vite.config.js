import { defineConfig } from 'vite';

export default defineConfig(({ command }) => ({
  base: command === 'serve' ? process.env.SHIPYARD_PREVIEW_BASE_PATH || '/' : './',
  build: { license: { fileName: 'THIRD_PARTY_LICENSES.md' } },
}));
