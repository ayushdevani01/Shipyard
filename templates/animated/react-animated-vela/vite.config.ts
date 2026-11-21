import { fileURLToPath } from 'node:url';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

export default defineConfig(({ command }) => ({
  base: command === 'serve' ? process.env.SHIPYARD_PREVIEW_BASE_PATH || '/' : './',
  plugins: [react()],
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  build: { license: { fileName: 'THIRD_PARTY_LICENSES.md' } },
}));
