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
function astryxSabitKurallar(): Plugin {
  const DOSYA = 'astryx-kurallar.css';
  const oku = async () => {
    const modul = (ad: string) =>
      import(pathToFileURL(path.resolve(import.meta.dirname, 'node_modules/@astryxdesign/core/dist', ad)).href);
    const eklenen: {textContent: string}[] = [];
    const belge = {
      getElementById: () => null,
      createElement: () => ({textContent: '', setAttribute() {}}),
      head: {querySelector: () => null, appendChild: (s: {textContent: string}) => eklenen.push(s)},
    };
    const {ensureSlideRules, SLIDE_RULES_ID} = await modul('Layer/layerSlideRules.js');
    ensureSlideRules(belge);
    const {setScrollAnchoringOff} = await modul('privateAttributes/scrollAnchoring.stylex.js');
    setScrollAnchoringOff({ownerDocument: belge, setAttribute() {}}, true);
    if (eklenen.length !== 2 || eklenen.some((s) => !s.textContent) || !SLIDE_RULES_ID) {
      throw new Error('Astryx sabit kuralları okunamadı; sürüm değiştiyse bu eklenti güncellenmeli.');
    }
    return {id: SLIDE_RULES_ID as string, css: eklenen.map((s) => s.textContent).join('\n')};
  };
  return {
    name: 'astryx-sabit-kurallar',
    async generateBundle() {
      this.emitFile({type: 'asset', fileName: DOSYA, source: (await oku()).css});
    },
    configureServer(server) {
      server.middlewares.use(`/${DOSYA}`, async (_istek, yanit) => {
        yanit.setHeader('content-type', 'text/css');
        yanit.end((await oku()).css);
      });
    },
    async transformIndexHtml() {
      const {id} = await oku();
      return [
        {
          tag: 'link',
          injectTo: 'head',
          attrs: {rel: 'stylesheet', href: `./${DOSYA}`, id, 'data-astryx-scroll-anchoring': 'rule'},
        },
      ];
    },
  };
}

export default defineConfig({
  plugins: [react(), astryxSabitKurallar()],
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
