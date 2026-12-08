// Sahte Tauri IPC'si (#206): ui/ dosyaları tarayıcıda, kabuk ve sidecar
// olmadan çalışır. Test `window.__mock` ile durumu kurar, olay yollar ve
// çağrıları denetler. Sayfadan önce `addInitScript` ile yüklenir.
(() => {
  const ORG = { uuid: "0b6a3c1e-7d2f-4c55-9a10-3f1e2d4c5b6a", slug: "atlas-ymm", name: "Atlas YMM", status: "active" };
  const ENGAGEMENTS = [
    { uuid: "6f1d2e3c-4b5a-4c7d-8e9f-0a1b2c3d4e5f", taxpayer_uuid: "aa11bb22-cc33-4d44-8e55-ff6677889900", taxpayer_title: "Zeytin Gıda Ltd. Şti.", status: "active" },
    { uuid: "7a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d", taxpayer_uuid: "bb22cc33-dd44-4e55-9f66-007788990011", taxpayer_title: "Ahmet Yılmaz", status: "active" },
  ];
  const m = {
    calls: [],
    handlers: {},
    signedIn: false,
    running: false,
    mfa: true,
    // true: mükellef listesi yüklenemez (sunucuya ulaşılamadı).
    engagementsFail: false,
    watches: [],
    // Sistem izinleri ve Luca ara katmanına bağlanan programlar (#1045).
    permissions: { notifications: "granted", autostart: "off", folder_page: true },
    clients: [],
    targets: [],
    transfer: { recent: [] },
    picked: "/home/ofis/E-Faturalar/Zeytin",
    // Ofis paneli (tek program): kabuktaki pencere ve indirme klasörü.
    office: { web_url: "https://app.ornek.com/", open: false, download_dir: null },
    pickedDownloadDir: "/home/ofis/Luca indirmeleri",
    // Luca yardımcısı (helper.*): tarayıcı yok; durum testten kurulur.
    helper: {
      enabled: false,
      browser: { open: false },
      map: { version: "1", verified: true, placeholder: false },
      recent: [],
      always_on: false,
      login: { saved: false, rejected: false, supported: false },
      office: {
        known: true,
        luca_enabled: true,
        consent: { given_at: "2026-11-28T09:00:00Z", given_by_name: "Ayşe Demir", text_version: "1" },
        runner: null,
      },
    },
    // Kayıtlı Luca girişi (kabukta, OS şifre kasası). Şifre arayüze dönmez.
    lucaLogin: null,
    // SGK yardımcısı (helper.sgk_status): null iken kart gizli.
    sgk: null,
    sgkLogins: [],
    update: {
      enabled: false,
      disabled_reason: "Bu derlemede otomatik güncelleme kapalı: imza anahtarı tanımlanmamış.",
      current: "0.2.0",
      channel: "stable",
      state: "disabled",
      available: null,
      notes: null,
      checked_at: null,
      error: null,
    },
    status() {
      return {
        base_url: "https://hakan.ornek.com",
        signed_in: this.signedIn,
        organization: this.running ? ORG : null,
        agent_uuid: this.running ? "c0ffee00-1111-4222-8333-444455556666" : undefined,
        agent_name: this.running ? "Muhasebe masası" : undefined,
        machine_id: "hk-0123456789abcdef0123456789abcdef",
        running: this.running,
        last_heartbeat: this.running ? new Date().toISOString() : undefined,
        watches: this.watches,
        stats: { watched_folders: this.watches.length, uploaded: 3, failed: 1 },
        uploaded_total: 3,
        heartbeat_error: this.heartbeatError || undefined,
        transfer_targets: this.targets,
        transfer: this.transfer,
      };
    },
    emit(name, payload) {
      for (const h of this.handlers[name] || []) h({ event: name, payload });
    },
    sidecar(method, p) {
      switch (method) {
        case "agent.status":
          return this.status();
        case "api.health":
          return { ok: true, app_name: "Hakan", latency_ms: 12 };
        case "auth.login":
          if (p.password !== "dogru") throw { code: "INVALID_CREDENTIALS", message: "invalid email or password" };
          if (this.mfa && !p.totp_code) throw { code: "MFA_REQUIRED", message: "mfa required" };
          this.signedIn = true;
          return { organizations: [ORG, { ...ORG, slug: "eski", name: "Kapanmış Ofis", status: "suspended" }] };
        case "agent.organizations":
          if (this.officesFail > 0) {
            this.officesFail -= 1;
            throw { code: "UNAVAILABLE", message: "dial tcp: connection refused" };
          }
          return { organizations: [ORG] };
        case "agent.use_organization":
          this.running = true;
          return this.status();
        case "agent.engagements":
          if (this.engagementsFail) throw { code: "UNAVAILABLE", message: "dial tcp: connection refused" };
          return { items: ENGAGEMENTS };
        case "watch.add":
          this.watches.push({
            path: p.path,
            engagement_uuid: p.engagement_uuid,
            label: p.label,
            taxpayer_title: p.taxpayer_title,
            activity: {
              uploaded: 2,
              last_file: "fatura-002.xml",
              last_outcome: "rejected",
              last_upload_at: new Date(Date.now() - 5 * 60000).toISOString(),
              errors: [
                { name: "bozuk.xml", message: "Dosya e-fatura (UBL-TR) değil; yüklenmedi.", retry: false, at: new Date().toISOString() },
              ],
            },
          });
          return this.watches.at(-1);
        case "watch.remove":
          this.watches = this.watches.filter((w) => w.path !== p.path);
          return this.status();
        case "watch.check":
          return this.status();
        case "gateway.status":
          return { clients: this.clients };
        case "gateway.client_approve":
          for (const c of this.clients) if (c.id === p.id) c.approved = true;
          return { clients: this.clients };
        case "gateway.client_remove":
          this.clients = this.clients.filter((c) => c.id !== p.id);
          return { clients: this.clients };
        case "watch.clear_errors":
          for (const w of this.watches) if (w.path === p.path) w.activity.errors = [];
          return this.status();
        case "transfer.add_target": {
          const t = { path: p.path, engagement_uuid: p.engagement_uuid, driver: p.driver, taxpayer_title: p.taxpayer_title };
          this.targets = this.targets.filter((x) => !(x.engagement_uuid === t.engagement_uuid && x.driver === t.driver)).concat(t);
          return t;
        }
        case "transfer.remove_target":
          this.targets = this.targets.filter((x) => !(x.engagement_uuid === p.engagement_uuid && x.driver === p.driver));
          return this.status();
        case "transfer.run":
          return this.status();
        case "upload.drop":
          if (!p.engagement_uuid) throw { code: "INVALID_PARAMS", message: "mükellef seçilmeli" };
          return { files: p.paths.map((x) => x.split("/").pop()) };
        case "auth.logout":
          this.signedIn = false;
          this.running = false;
          return this.status();
        case "helper.status":
          return this.helper;
        // SGK girişleri (sözleşme 1.7): test `m.sgk` kurmazsa kart görünmez.
        case "helper.sgk_status":
          if (!this.sgk) throw { code: "FORBIDDEN_METHOD", message: `izin verilmeyen yöntem: ${method}` };
          return this.sgk;
        case "helper.start":
          this.helper = { ...this.helper, enabled: true, browser: { open: true, browser: "Google Chrome" }, note: "Bekleyen Luca görevi yok." };
          return this.helper;
        case "helper.stop":
          this.helper = { ...this.helper, enabled: false, browser: { open: false }, current: undefined, note: undefined };
          return this.helper;
        case "helper.run_now":
          return this.helper;
        case "helper.logout_luca":
          return this.helper;
        case "helper.reopen_luca":
          if (this.helper?.current) throw { code: "HELPER_BUSY", message: "yardımcı şu an başka bir iş yapıyor" };
          this.helper = { ...this.helper, browser: { open: true, browser: "Microsoft Edge" } };
          return this.helper;
        case "helper.office":
          return this.helper;
        case "helper.consent":
          this.helper = {
            ...this.helper,
            office: { ...this.helper.office, consent: { given_at: new Date().toISOString(), given_by_name: "Ayşe Demir", text_version: "1" } },
          };
          return this.helper;
        case "helper.withdraw_consent":
          this.helper = { ...this.helper, office: { ...this.helper.office, consent: null } };
          return this.helper;
        case "helper.set_always_on":
          this.helper = { ...this.helper, always_on: !!p.on };
          return this.helper;
        // Luca ekranlarını tanıt (keşif): yalnızca yapı; değer yok.
        case "helper.discovery_start":
          this.discoverySite = p.site;
          if (p.site === "sgk") {
            this.helper = {
              ...this.helper,
              discovery: {
                active: true,
                site: "sgk",
                message: "Yardımcı pencerede SGK İşveren Sistemi'ne kendiniz giriş yapın, listedeki ekranları sırayla açıp her birinde \"Bu ekranı kaydet\"e basın.",
                steps: [
                  { key: "login", title: "Giriş sayfası (İşveren Sistemi)", hint: "Güvenlik kodu resmi görünürken kaydedin.", captured: false },
                  { key: "home", title: "Giriş sonrası ana sayfa", hint: "İlk sayfa.", captured: false },
                  { key: "debt_menu", title: "e-Borcu Yoktur menüsü", hint: "Menü açıkken kaydedin.", captured: false },
                ],
              },
            };
            return this.helper;
          }
          this.helper = {
            ...this.helper,
            discovery: {
              active: true,
              site: "luca",
              message: "Yardımcı pencerede Luca'ya giriş yapın, listedeki ekranları sırayla açıp her birinde \"Bu ekranı kaydet\"e basın.",
              steps: [
                { key: "home", title: "Giriş sonrası ana sayfa", hint: "Luca'ya girdikten sonra açılan ilk sayfa.", captured: false },
                { key: "import", title: "Muhasebe > Fiş İşlemleri > Excel Veri Aktarımı", hint: "Dosya seçmeyin.", captured: false },
                { key: "mizan", title: "Mizan raporu", hint: "Dönem seçimi ve Excel'e aktar.", captured: false },
              ],
            },
          };
          return this.helper;
        // Önizleme salt okur: başlık, alan adı + yol, madde; aynı ekran başka
        // maddeye kaydedildiyse uyarı (sahte sitede bütün ekranlar aynıdır).
        case "helper.discovery_preview": {
          const steps = this.helper.discovery.steps;
          const step = steps.find((s) => s.key === p.step);
          if (!step) throw { code: "UNKNOWN_STEP", message: "bu ekran kontrol listesinde yok" };
          const dup = steps.find((s) => s.captured && s.key !== p.step);
          this.previews = (this.previews || 0) + 1;
          return {
            token: `onizleme-${p.step}-${this.previews}`,
            step: p.step,
            step_title: step.title,
            screen_title: "LUCA - Mizan",
            heading: "Mizan Raporu",
            url_path: "web.luca.com.tr/Luca/ana.erp",
            menu_path: ["Muhasebe", "Fiş İşlemleri", "Excel Veri Aktarımı"],
            recapture: !!step.captured,
            duplicate_of: dup ? dup.key : undefined,
            duplicate_title: dup ? dup.title : undefined,
            warning: dup ? `Bu ekran "${dup.title}" olarak zaten kaydedildi; Luca'da doğru ekrana geçtiğinizden emin olun.` : undefined,
          };
        }
        case "helper.cancel_task": {
          const c = this.helper.current;
          if (!c) throw { code: "NO_TASK", message: "şu an çalışan bir görev yok" };
          this.taskCancelled = c.task_uuid;
          this.helper = {
            ...this.helper,
            current: undefined,
            recent: [{ task_uuid: c.task_uuid, kind: c.kind, taxpayer: c.taxpayer, outcome: "cancelled", reason: "Görev bu bilgisayarda iptal edildi; yardımcı durdu. Yarım kalan adım Luca'da tamamlanmadı.", at: new Date().toISOString() }, ...(this.helper.recent || [])],
          };
          return this.helper;
        }
        case "helper.discovery_capture": {
          const steps = this.helper.discovery.steps.map((s) =>
            s.key === p.step ? { ...s, captured: true, url_path: "agiris.luca.com.tr/LUCA/ana.erp", elements: 42, frames: 2, labels: 9 } : s,
          );
          this.helper = { ...this.helper, discovery: { ...this.helper.discovery, message: "", steps } };
          return this.helper;
        }
        case "helper.discovery_summary": {
          const steps = this.helper.discovery.steps;
          return { screens: steps.filter((s) => s.captured).length, bytes: 4096, preview: '{"format": "hakan.luca-screens/1"}', preview_cut: false, steps };
        }
        case "helper.discovery_send":
          this.discoverySent = true;
          this.helper = { ...this.helper, discovery: { ...this.helper.discovery, sent_uuid: "33334444-5555-4666-8777-888899990000" } };
          return { uuid: "33334444-5555-4666-8777-888899990000", status: this.helper };
        case "helper.discovery_stop":
          this.helper = { ...this.helper, discovery: undefined };
          return this.helper;
        case "guide.list":
          return { screens: [] };
        case "guide.status":
          return { status: { active: false, speed: "normal", paused: false, plan: [], window_open: false }, steps: [] };
        case "ping":
          return { pong: true };
        case "source.test":
          return { ok: false, tables: ["LG_001_01_INVOICE", "LG_001_CLCARD", "LG_001_01_STFICHE"], missing: ["LG_001_CLCARD"] };
        case "source.preview":
          return {
            source: "logo_tiger",
            total: 2,
            skipped: 0,
            truncated: false,
            by_direction: { sales: 1, purchase: 1 },
            warning_counts: {},
            batch_warnings: [],
            sample: [
              { doc_no: "ABC2026000000012", date: "2026-10-03", direction: "sales", counterparty_title: "Deniz Market", guid: "11112222-3333-4444-8555-666677778888", ettn: "99998888-7777-4666-8555-444433332222", totals: { net: "1180.50" }, raw: { LOGICALREF: 5 } },
              { doc_no: "XYZ2026000000034", date: "2026-10-09", direction: "purchase", counterparty_title: "Kırtasiye A.Ş.", totals: { net: "240" }, raw: {} },
            ],
          };
        default:
          throw { code: "FORBIDDEN_METHOD", message: `izin verilmeyen yöntem: ${method}` };
      }
    },
    async invoke(cmd, args = {}) {
      this.calls.push({ cmd, args: JSON.parse(JSON.stringify(args)) });
      switch (cmd) {
        case "sidecar_call":
          // Denetim O1/O2: arka plan hizmeti çalışmıyorsa her çağrı SIDECAR_DOWN.
          if (this.sidecarProblem) throw { code: "SIDECAR_DOWN", message: "sidecar çalışmıyor" };
          return this.sidecar(args.method, args.params || {});
        case "sidecar_status":
          return {
            alive: !this.sidecarProblem,
            ready: { version: "0.2.0", commit: "abc1234", os: "linux", arch: "amd64", pid: 4242 },
            problem: this.sidecarProblem || null,
          };
        case "sidecar_restart":
          this.sidecarProblem = null;
          return null;
        case "pick_folder":
          return this.picked;
        case "luca_screens_save":
          return args?.site === "sgk" ? "/home/ofis/Belgeler/sgk-ekranlar.json" : "/home/ofis/Belgeler/luca-ekranlar.json";
        case "shell_settings":
          return { autostart: false, paused: false };
        case "permission_states":
          return { ...this.permissions };
        case "permission_request_notifications":
          // Sistem soruyu gösteremedi (imzasız paket, #1079).
          if (this.askFails) throw { code: "NOTIFICATIONS_NOT_ASKED", message: "The operation couldn’t be completed. (UNErrorDomain error 1.)" };
          return (this.permissions.notifications = "granted");
        case "permission_open":
          this.opened = args.page;
          return null;
        case "set_autostart_enabled":
          this.permissions.autostart = args.enabled ? "granted" : "off";
          return args.enabled;
        case "set_watch_paused":
          return args.paused;
        case "set_language":
          this.language = args.language;
          return null;
        case "notify":
          this.notifications = [...(this.notifications || []), { title: args.title, body: args.body }];
          return null;
        case "update_status":
        case "update_check":
          return this.update;
        case "office_status":
          return { ...this.office };
        case "office_open":
        case "office_reload":
          this.office.open = true;
          return { ...this.office };
        case "office_pick_download_dir":
          this.office.download_dir = this.pickedDownloadDir;
          return { ...this.office };
        case "office_clear_download_dir":
          this.office.download_dir = null;
          return { ...this.office };
        case "luca_login_status":
          return this.lucaLogin ? { saved: true, customer: this.lucaLogin.customer, user: this.lucaLogin.user, ...(this.lucaProblem ? { problem: this.lucaProblem } : {}) } : { saved: false };
        case "luca_login_save":
          if (!args.user || !args.password) throw "Kullanıcı adı ve şifre gerekli.";
          this.lucaLogin = { customer: args.customer, user: args.user, password: args.password };
          this.helper = { ...this.helper, login: { saved: true, rejected: false, supported: false } };
          return { saved: true, customer: args.customer, user: args.user };
        case "luca_login_delete":
          this.lucaLogin = null;
          this.helper = { ...this.helper, login: { saved: false, rejected: false, supported: false } };
          return { saved: false };
        case "sgk_logins_list":
          return this.sgkLogins.map(({ secret, ...l }) => l);
        case "sgk_login_save": {
          if (!args.authorized) throw "“Bu mükellefin SGK işlemleri için yetkiliyim” onayını işaretleyin.";
          if (!/^[0-9]{4,8}$/.test(args.sicilSuffix || "")) throw "İşyeri sicil numarasının son 4–8 hanesini yazın.";
          const title = args.taxpayerTitle;
          this.sgkLogins = this.sgkLogins.filter((l) => !(l.engagement_uuid === args.engagementUuid && l.sicil_suffix === args.sicilSuffix));
          this.sgkLogins.push({
            engagement_uuid: args.engagementUuid,
            taxpayer_title: title,
            sicil_suffix: args.sicilSuffix,
            label: args.label,
            workplace_uuid: "dddddddd-0000-4000-8000-000000000001",
            rejected: false,
            secret: true,
          });
          return this.sgkLogins.map(({ secret, ...l }) => l);
        }
        case "sgk_login_delete":
          this.sgkLogins = this.sgkLogins.filter((l) => !(l.engagement_uuid === args.engagementUuid && l.sicil_suffix === args.sicilSuffix));
          return this.sgkLogins.map(({ secret, ...l }) => l);
        case "update_set_channel":
          this.update = { ...this.update, channel: args.channel };
          return this.update;
        case "update_set_night_install":
          this.update = { ...this.update, night_install: !!args.enabled };
          return this.update;
        default:
          throw `bilinmeyen komut: ${cmd}`;
      }
    },
  };
  window.__mock = m;
  window.__TAURI__ = {
    core: { invoke: (cmd, args) => m.invoke(cmd, args) },
    event: {
      listen: async (name, h) => {
        (m.handlers[name] ||= []).push(h);
        return () => {};
      },
    },
    app: { getVersion: async () => "0.2.0" },
  };
})();
