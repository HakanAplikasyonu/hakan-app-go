// `@tauri-apps/api` çağrılarını sahte kabuğa (tests/ui/mock-tauri.js) bağlar.
// mock-tauri.js'ten sonra yüklenir.
(() => {
  const m = window.__mock;
  const geriler = new Map();
  let sira = 0;
  window.__TAURI_INTERNALS__ = {
    transformCallback(is) {
      geriler.set(++sira, is);
      return sira;
    },
    unregisterCallback: (id) => geriler.delete(id),
    async invoke(cmd, args) {
      if (cmd === "plugin:event|listen") {
        (m.handlers[args.event] ||= []).push((e) => geriler.get(args.handler)?.({ ...e, id: args.handler }));
        return args.handler;
      }
      if (cmd === "plugin:event|unlisten") return null;
      return m.invoke(cmd, args);
    },
  };
  window.__TAURI_EVENT_PLUGIN_INTERNALS__ = { unregisterListener: (_olay, id) => geriler.delete(id) };
})();
