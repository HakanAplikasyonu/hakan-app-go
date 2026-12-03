// `@tauri-apps/api` çağrılarını sahte kabuğa (tests/ui/mock-tauri.js) bağlar.
// mock-tauri.js'ten sonra yüklenir.
(() => {
  const m = window.__mock;
  const callbacks = new Map();
  let next = 0;
  window.__TAURI_INTERNALS__ = {
    transformCallback(fn) {
      callbacks.set(++next, fn);
      return next;
    },
    unregisterCallback: (id) => callbacks.delete(id),
    async invoke(cmd, args) {
      if (cmd === "plugin:event|listen") {
        (m.handlers[args.event] ||= []).push((e) => callbacks.get(args.handler)?.({ ...e, id: args.handler }));
        return args.handler;
      }
      if (cmd === "plugin:event|unlisten") return null;
      return m.invoke(cmd, args);
    },
  };
  window.__TAURI_EVENT_PLUGIN_INTERNALS__ = { unregisterListener: (_event, id) => callbacks.delete(id) };
})();
