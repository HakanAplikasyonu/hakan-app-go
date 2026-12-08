// React arayüzü (#1032): derlenmiş desktop/ui-react/dist, paketteki CSP ile,
// Chromium (Windows WebView2) ve WebKit (macOS WKWebView) motorlarında açılır.
//
//   npm --prefix ui-react run build && npm run test:ui-react
//
// PW_BROWSERS=chromium,webkit ile motor seçilir, PW_CHROMIUM_PATH ile kurulu başka
// bir Chromium verilir. SHOTS_DIR verilirse her ekranın görüntüsü oraya yazılır.
import { test, before, after } from "node:test";
import assert from "node:assert/strict";
import http from "node:http";
import { mkdir, readFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import * as playwright from "playwright";

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, "../..");
const dist = path.join(root, "ui-react/dist");
const TYPES = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".woff2": "font/woff2" };
const ENGINES = (process.env.PW_BROWSERS || "chromium,webkit").split(",");
const PAGES = ["Aktarımlar", "Belgeler", "HAKAN Web", "Bağlantılar", "Neler yapabiliyorum?", "Ayarlar", "Yardım ve destek"];
const UUID = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i;
const shotsDir = process.env.SHOTS_DIR;

let server, base, sections;
before(async () => {
  const { csp } = JSON.parse(await readFile(path.join(root, "src-tauri/tauri.conf.json"), "utf8")).app.security;
  assert.doesNotMatch(csp, /unsafe-/, "CSP gevşetilmez");
  const i18n = await readFile(path.join(root, "ui-react/src/i18n/index.tsx"), "utf8");
  sections = [...i18n.matchAll(/(\w+): tr[A-Z]/g)].map((m) => m[1]);
  assert.ok(sections.length > 10);
  server = http.createServer(async (req, res) => {
    const file = path.join(dist, req.url === "/" ? "index.html" : decodeURIComponent(req.url.slice(1).split("?")[0]));
    if (!file.startsWith(dist)) return res.writeHead(403).end();
    try {
      const body = await readFile(file);
      res.writeHead(200, { "content-type": TYPES[path.extname(file)] || "application/octet-stream", "content-security-policy": csp }).end(body);
    } catch {
      res.writeHead(404).end();
    }
  });
  await new Promise((r) => server.listen(0, "127.0.0.1", r));
  base = `http://127.0.0.1:${server.address().port}/`;
  if (shotsDir) await mkdir(shotsDir, { recursive: true });
});
after(() => server?.close());

async function open(browser, { prepare, store = { "hakan.setup.skipped": "true" }, width = 960 } = {}) {
  const page = await browser.newPage({ viewport: { width, height: 680 }, reducedMotion: "reduce" });
  page.setDefaultTimeout(8000);
  const problems = [];
  page.on("pageerror", (e) => problems.push(e.message));
  page.on("console", (m) => m.type() === "error" && problems.push(m.text()));
  page.on("requestfailed", (r) => problems.push(`yüklenemedi: ${r.url()}`));
  await page.addInitScript({ path: path.join(here, "../ui/mock-tauri.js") });
  await page.addInitScript({ path: path.join(here, "tauri-adapter.js") });
  await page.addInitScript((entries) => {
    window.__csp = [];
    document.addEventListener("securitypolicyviolation", (e) => window.__csp.push(`${e.violatedDirective} ${e.blockedURI} ${e.sourceFile}:${e.lineNumber} ${e.sample}`));
    // Yalnız ilk açılışta yazılır; yeniden yükleme kalıcılığı sınar.
    if (!sessionStorage.getItem("seeded")) for (const [k, v] of Object.entries(entries)) localStorage.setItem(k, v);
    sessionStorage.setItem("seeded", "1");
    Object.assign(window.__mock, { signedIn: true, running: true });
  }, store);
  if (prepare) await page.addInitScript(prepare);
  await page.goto(base);
  await page.getByRole("heading", { level: 1 }).waitFor();
  return {
    page,
    visit: async (name) => {
      await page.getByRole("navigation").getByText(name, { exact: true }).first().click();
      await page.getByRole("heading", { level: 1, name, exact: true }).waitFor();
    },
    // Görüntü en sonda: WebKit görüntü alırken sayfaya kendi stilini ekler.
    finish: async (shot) => {
      assert.deepEqual(await page.evaluate(() => window.__csp), [], "CSP ihlali");
      assert.deepEqual(problems, [], "konsol hatası");
      if (shotsDir && shot) await page.screenshot({ path: path.join(shotsDir, `${shot}.png`) });
      await page.close();
    },
  };
}

for (const engine of ENGINES) {
  test(engine, async (t) => {
    const browser = await playwright[engine].launch(engine === "chromium" && process.env.PW_CHROMIUM_PATH ? { executablePath: process.env.PW_CHROMIUM_PATH } : {});
    t.after(() => browser.close());
    const rawKey = new RegExp(`(^|\\s)(${sections.join("|")})\\.[a-z][a-z_]+(\\s|$)|\\{\\{`);

    for (const [palette, mode] of [["m3", "light"], ["m3", "dark"], ["n3", "light"], ["n3", "dark"]]) {
      await t.test(`ekranlar ${palette}-${mode}: CSP temiz, taşma ve iç kod yok`, async () => {
        const { page, visit, finish } = await open(browser, { store: { "hakan.setup.skipped": "true", "hakan.palette": palette, "hakan.mode": mode }, width: 960 });
        for (const name of PAGES) {
          await visit(name);
          const text = await page.evaluate(() => document.body.innerText);
          assert.equal(text.match(UUID)?.[0], undefined, `${name}: UUID görünüyor`);
          assert.equal(text.match(rawKey)?.[0], undefined, `${name}: çevrilmemiş metin`);
          assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `${name}: yatay taşma`);
          // Playwright WebKit görüntü alırken kendi stilini ekler; önce bakılır.
          assert.deepEqual(await page.evaluate(() => window.__csp.splice(0)), [], `${name}: CSP ihlali`);
          if (shotsDir) await page.screenshot({ path: path.join(shotsDir, `${engine}-${palette}-${mode}-${PAGES.indexOf(name) + 1}.png`) });
        }
        if (shotsDir) await page.close();
        else await finish();
      });
    }

    await t.test("ad ekranı: ofis listesi okunamazsa yeniden dener, takılı kalmaz", async () => {
      const page = await browser.newPage({ viewport: { width: 960, height: 680 }, reducedMotion: "reduce" });
      page.setDefaultTimeout(12000);
      t.after(() => page.close());
      await page.addInitScript({ path: path.join(here, "../ui/mock-tauri.js") });
      await page.addInitScript({ path: path.join(here, "tauri-adapter.js") });
      await page.addInitScript(() => Object.assign(window.__mock, { signedIn: true, running: false, officesFail: 1 }));
      await page.goto(base);
      const next = page.getByRole("button", { name: "Devam et" });
      await next.waitFor();
      await page.waitForFunction(() => window.__mock.calls.some((c) => c.args?.method === "agent.organizations"));
      assert.ok(await next.isDisabled(), "liste yokken devam edilemez");
      await page.getByText("ofisine bağlanacak").waitFor();
      assert.ok(await next.isEnabled(), "liste gelince devam edilir");
      assert.equal(await page.evaluate(() => window.__mock.calls.filter((c) => c.args?.method === "agent.organizations").length), 2);
    });

    await t.test("eski sürümün tercihleri bir kez taşınır, yeni tercih ezilmez", async () => {
      const { page, finish } = await open(browser, {
        store: { "hakan.palet": "n3", "hakan.kip": "dark", "hakan.mode": "light", "hakan.kurulum.atlandi": "true", "hakan.yoksay": '["a"]', "hakan.dil": "en" },
      });
      await page.getByRole("navigation").getByText("Settings", { exact: true }).waitFor();
      assert.deepEqual(
        await page.evaluate(() => ["palette", "mode", "setup.skipped", "ignored", "language", "palet", "kip", "kurulum.atlandi", "yoksay", "dil"].map((k) => localStorage.getItem(`hakan.${k}`))),
        ["n3", "light", "true", '["a"]', "en", null, null, null, null, null],
      );
      await finish();
    });

    await t.test("İngilizce arayüz yardımcının kodlarını çevirir, hazır Türkçe metin göstermez", async () => {
      const { page, visit, finish } = await open(browser, {
        store: { "hakan.setup.skipped": "true", "hakan.language": "en" },
        // Yardımcı hem eski hazır metni hem kodu gönderir; arayüz kodu yazar.
        prepare: () => {
          const at = new Date().toISOString();
          const m = window.__mock;
          Object.assign(m, { heartbeatError: "HAZIR METİN", transfer: { last_error: "HAZIR METİN", last_error_note: { code: "target_missing" }, recent: [] } });
          m.watches = [{ path: "/x/Zeytin", engagement_uuid: "6f1d2e3c-4b5a-4c7d-8e9f-0a1b2c3d4e5f", taxpayer_title: "Zeytin", activity: { errors: [{ name: "a.xml", message: "HAZIR METİN", message_note: { code: "file_empty" }, retry: false, at }] } }];
          Object.assign(m.helper, {
            enabled: true,
            last_error: "HAZIR METİN",
            last_error_note: { code: "claim_failed" },
            current: { task_uuid: "t1", kind: "luca_bulk_export", title: "HAZIR METİN", message: "HAZIR METİN", message_note: { code: "file_step", args: { n: "1", total: "2", file: "3", files: "4" } } },
            recent: [
              { task_uuid: "t2", kind: "luca_bulk_export", outcome: "failed", reason: "HAZIR METİN", reason_note: { code: "file_differs" }, at },
              { task_uuid: "t3", kind: "luca_bulk_export", outcome: "failed", reason: "Luca'nın kendi iletisi", at },
            ],
          });
        },
      });
      assert.equal(await page.evaluate(() => window.__mock.language), "en", "kabuk dili öğrenmeli");
      const notes = JSON.parse(await readFile(path.join(root, "sidecar/notes/en.json"), "utf8"));
      let all = await page.evaluate(() => document.body.innerText);
      for (const name of ["Transfers", "Documents", "Connections", "Settings", "Help and support"]) {
        await visit(name);
        all += await page.evaluate(() => document.body.innerText);
      }
      assert.doesNotMatch(all, /HAZIR METİN/);
      assert.equal(all.match(rawKey)?.[0], undefined, "ham anahtar");
      for (const text of [notes.file_empty, notes.file_differs, notes.claim_failed, "Original message: “Luca'nın kendi iletisi”"]) assert.ok(all.includes(text), `görünmeli: ${text}`);
      await finish();
    });

    await t.test("izinler: durum sistemden gelir, eksik tek düğmeyle giderilir, pencereye dönünce yenilenir", async () => {
      const { page, finish } = await open(browser, {
        prepare: () => {
          const m = window.__mock;
          m.permissions = { notifications: "not_asked", autostart: "off", folder_page: true };
          m.watches = [{ path: "/x/Zeytin", label: "Zeytin", engagement_uuid: "6f1d2e3c-4b5a-4c7d-8e9f-0a1b2c3d4e5f", taxpayer_title: "Zeytin", activity: { folder_error: "x", folder_error_note: { code: "folder_denied" }, errors: [] } }];
          m.clients = [{ id: "c1", name: "Örnek Program", fingerprint: "ab12 cd34", approved: false, created_at: "2026-12-01T09:00:00Z" }];
        },
      });
      // Yerinde duran ama açılamayan klasör "bulunamadı" denmez; izne götürür.
      await page.getByText("Zeytin klasörü açılamıyor").waitFor();
      await page.getByRole("button", { name: "İzinlere bak" }).click();
      const row = (name) => page.locator(".row").filter({ has: page.getByText(name, { exact: true }) });
      await row("Bildirimler").getByText("Sorulmadı").waitFor();
      await row("Bildirimler").getByRole("button").click();
      await row("Bildirimler").getByText("İzin var").waitFor();
      await row("Açılışta başlatma").getByRole("button").click();
      await row("Açılışta başlatma").getByText("İzin var").waitFor();
      await row("İzlenen klasörler").getByRole("button", { name: "Sistem ayarını aç" }).click();
      assert.equal(await page.evaluate(() => window.__mock.opened), "folders");
      // Kullanıcı sistem ayarlarından dönüyor.
      await page.evaluate(() => {
        window.__mock.permissions.notifications = "denied";
        window.__mock.watches[0].activity = { errors: [] };
        window.__mock.emit("tauri://focus", null);
      });
      await row("Bildirimler").getByText("İzin yok").waitFor();
      await row("İzlenen klasörler").getByText("İzin var").waitFor();
      // Giriş kaydedilmediyse kasadan söz edilmez.
      assert.equal(await row("Şifre kasası").count(), 0);
      await row("Örnek Program").getByRole("button", { name: /İzin ver/ }).click();
      await row("Örnek Program").getByText("İzin var").waitFor();
      await row("Örnek Program").getByRole("button", { name: /Çıkar/ }).click();
      await page.getByRole("alertdialog").getByRole("button", { name: "Çıkar" }).click();
      await row("Örnek Program").waitFor({ state: "detached" });
      await finish(`${engine}-izinler`);
    });

    await t.test("bildirim izni istenemezse neden söylenir ve Sistem Ayarları'na götürülür (#1079)", async () => {
      const { page, finish } = await open(browser, {
        prepare: () => {
          const m = window.__mock;
          m.permissions = { notifications: "not_asked", autostart: "granted", folder_page: true };
          m.askFails = true;
          m.watches = [{ path: "/x/Zeytin", label: "Zeytin", engagement_uuid: "6f1d2e3c-4b5a-4c7d-8e9f-0a1b2c3d4e5f", taxpayer_title: "Zeytin", activity: { folder_error: "x", folder_error_note: { code: "folder_denied" }, errors: [] } }];
        },
      });
      await page.getByRole("button", { name: "İzinlere bak" }).click();
      const row = page.locator(".row").filter({ has: page.getByText("Bildirimler", { exact: true }) });
      await row.getByText("Sorulmadı").waitFor();
      await row.getByRole("button", { name: /İzin ver/ }).click();
      // Rozet "Sorulmadı" kalır ama kullanıcı ne olduğunu ve ne yapacağını görür.
      await row.getByText(/Sistem izin sorusunu gösteremedi/).waitFor();
      await row.getByText("Sorulmadı").waitFor();
      assert.equal(await row.getByRole("button", { name: /İzin ver/ }).count(), 0);
      await row.getByRole("button", { name: /Sistem ayarını aç/ }).click();
      assert.equal(await page.evaluate(() => window.__mock.opened), "notifications");
      // Kullanıcı Sistem Ayarları'ndan izin verip dönüyor.
      await page.evaluate(() => {
        window.__mock.permissions.notifications = "granted";
        window.__mock.emit("tauri://focus", null);
      });
      await row.getByText("İzin var").waitFor();
      assert.equal(await row.getByRole("button").count(), 0);
      await finish(`${engine}-bildirim-izni`);
    });

    await t.test("kurulumda iki izin sorulur, sonra amaç seçilir", async () => {
      const { page, finish } = await open(browser, { store: {}, prepare: () => (window.__mock.permissions = { notifications: "not_asked", autostart: "granted", folder_page: true }) });
      await page.getByRole("heading", { level: 1, name: "HAKAN'ın iki izne ihtiyacı var" }).waitFor();
      await page.getByRole("button", { name: /İzin ver/ }).click();
      await page.getByRole("button", { name: /İzin ver/ }).waitFor({ state: "detached" });
      await page.getByRole("button", { name: "Devam et" }).click();
      await page.getByRole("heading", { level: 1, name: "Ne yapmak istiyorsunuz?" }).waitFor();
      await finish(`${engine}-kurulum-amac`);
    });

    await t.test("ilk açılışta kurulum gelir", async () => {
      const { page, finish } = await open(browser, { store: {}, prepare: () => Object.assign(window.__mock, { signedIn: false, running: false }) });
      assert.equal(await page.getByRole("navigation").count(), 0);
      await page.getByRole("button").first().waitFor();
      await finish();
    });
  });
}
