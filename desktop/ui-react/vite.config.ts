import path from 'node:path';
import {pathToFileURL} from 'node:url';
import react from '@vitejs/plugin-react';
import {defineConfig, type Plugin} from 'vite';

/**
 * Astryx birkaç sabit kuralı çalışırken `<style>` olarak ekler; CSP
 * (`style-src 'self'`) bunu engeller. Aynı kurallar derlemede Astryx'in kendi
 * kodundan dosyaya yazılır ve aradığı işaretlerle sayfaya bağlanır: Astryx
 * kuralları yerinde bulur, yenisini eklemez. CSP gevşetilmez (#1032).
 */
function astryxStaticRules(): Plugin {
  const FILE_NAME = 'astryx-rules.css';
  const readRules = async () => {
    const load = (name: string) =>
      import(pathToFileURL(path.resolve(import.meta.dirname, 'node_modules/@astryxdesign/core/dist', name)).href);
    const added: {textContent: string}[] = [];
    const fakeDocument = {
      getElementById: () => null,
      createElement: () => ({textContent: '', setAttribute() {}}),
      head: {querySelector: () => null, appendChild: (s: {textContent: string}) => added.push(s)},
    };
    const {ensureSlideRules, SLIDE_RULES_ID} = await load('Layer/layerSlideRules.js');
    ensureSlideRules(fakeDocument);
    const {setScrollAnchoringOff} = await load('privateAttributes/scrollAnchoring.stylex.js');
    setScrollAnchoringOff({ownerDocument: fakeDocument, setAttribute() {}}, true);
    if (added.length !== 2 || added.some((s) => !s.textContent) || !SLIDE_RULES_ID) {
      throw new Error('Astryx sabit kuralları okunamadı; sürüm değiştiyse bu eklenti güncellenmeli.');
    }
    return {id: SLIDE_RULES_ID as string, css: added.map((s) => s.textContent).join('\n')};
  };
  return {
    name: 'astryx-static-rules',
    async generateBundle() {
      this.emitFile({type: 'asset', fileName: FILE_NAME, source: (await readRules()).css});
    },
    configureServer(server) {
      server.middlewares.use(`/${FILE_NAME}`, async (_request, response) => {
        response.setHeader('content-type', 'text/css');
        response.end((await readRules()).css);
      });
    },
    async transformIndexHtml() {
      const {id} = await readRules();
      return [
        {
          tag: 'link',
          injectTo: 'head',
          attrs: {rel: 'stylesheet', href: `./${FILE_NAME}`, id, 'data-astryx-scroll-anchoring': 'rule'},
        },
      ];
    },
  };
}

export default defineConfig({
  plugins: [react(), astryxStaticRules()],
  // Uygulama dosyaları paketin içinden açılır.
  base: './',
  server: {port: 1420, strictPort: true, host: '127.0.0.1'},
  build: {
    // light-dark() ve @scope Safari 17.5 ister (#1032, eski macOS riski).
    target: 'safari17.5',
    // CSP: satır içi betik ve stil yok; her şey dosya olarak çıkar.
    assetsInlineLimit: 0,
    modulePreload: {polyfill: false},
    // Dosyalar ağdan değil paketin içinden okunur; parça boyu uyarısı gereksiz.
    chunkSizeWarningLimit: 2000,
  },
});
