// Taslak ekranlar masaüstü arayüzünün gerçek bileşenleriyle çizilir.
import path from 'node:path';
import react from '@vitejs/plugin-react';
import {defineConfig} from 'vite';

const ui = path.resolve(import.meta.dirname, '../../../../desktop/ui-react');
export default defineConfig({
  root: path.join(import.meta.dirname, 'screens'),
  publicDir: path.join(ui, 'public'),
  plugins: [react()],
  resolve: {alias: {'@ui': path.join(ui, 'src')}, dedupe: ['react', 'react-dom', '@astryxdesign/core']},
  server: {port: 1431, strictPort: true, host: '127.0.0.1', fs: {strict: false}},
});
