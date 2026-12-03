// Masaüstü arayüz testi (#206): ui/ dosyaları gerçek Chromium'da, sahte
// Tauri IPC'si (mock-tauri.js) üzerinden çalışır. Kabuk ve sidecar gerekmez.
//
//   npm run test:ui
//
// Tarayıcı: `npx playwright install chromium`; başka bir Chromium için
// PW_CHROMIUM_PATH verilebilir.
import { test, before, after } from "node:test";
import assert from "node:assert/strict";
import http from "node:http";
import { mkdir, readFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { chromium } from "playwright";

const here = path.dirname(fileURLToPath(import.meta.url));
const uiDir = path.resolve(here, "../../ui");
const mockPath = path.join(here, "mock-tauri.js");
const TYPES = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".woff2": "font/woff2" };
const UUID = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i;

let server, base, browser;

before(async () => {
  server = http.createServer(async (req, res) => {
    const name = req.url === "/" ? "index.html" : decodeURIComponent(req.url.slice(1).split("?")[0]);
    const file = path.join(uiDir, name);
    if (!file.startsWith(uiDir)) return res.writeHead(403).end();
    try {
      const body = await readFile(file);
      res.writeHead(200, { "content-type": TYPES[path.extname(file)] || "application/octet-stream" }).end(body);
    } catch {
      res.writeHead(404).end();
    }
  });
  await new Promise((r) => server.listen(0, "127.0.0.1", r));
  base = `http://127.0.0.1:${server.address().port}/`;
  browser = await chromium.launch({ executablePath: process.env.PW_CHROMIUM_PATH || undefined });
});

after(async () => {
  await browser?.close();
  server?.close();
});

async function open() {
  const page = await browser.newPage();
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.addInitScript({ path: mockPath });
  await page.goto(base);
  return { page, errors };
}

/** Görünen metinde UUID ya da ham JSON olmamalı. */
async function assertClean(page, where) {
  const text = await page.evaluate(() => document.body.innerText);
  assert.doesNotMatch(text, UUID, `${where}: UUID görünüyor`);
  assert.doesNotMatch(text, /[{[]\s*"/, `${where}: ham JSON görünüyor`);
  assert.doesNotMatch(text, /\b[A-Z]{3,}_[A-Z_]{3,}\b/, `${where}: iç hata kodu görünüyor`);
}

async function login(page) {
  await page.getByRole("heading", { name: "HAKAN hesabınla gir" }).waitFor();
  await page.getByLabel("E-posta").fill("ayse@ornek.com");
  await page.locator("#password").fill("dogru");
  await page.getByRole("button", { name: "Devam" }).click();
  await page.getByLabel("Doğrulama uygulamasındaki 6 haneli kod").fill("123456");
  await page.getByRole("button", { name: "Devam" }).click();
  await page.getByRole("heading", { name: "Bu bilgisayarı tanıt" }).waitFor();
}

async function signIn(page) {
  await login(page);
  await page.getByRole("button", { name: "Kaydet" }).click();
  await page.getByRole("heading", { name: "İlk klasörü bağla" }).waitFor();
  await page.getByRole("button", { name: "Şimdilik atla" }).click();
  await page.getByRole("heading", { name: "İzlenen klasörler" }).waitFor();
}

const upload = (page, data) => page.evaluate((d) => window.__mock.emit("sidecar://event", { event: "upload", data: d }), data);
const ZEYTIN = "6f1d2e3c-4b5a-4c7d-8e9f-0a1b2c3d4e5f";

test("kurulum 1–2: Türkçe hata, iki adımlı doğrulama, ofis ve bilgisayar adı", async () => {
  const { page, errors } = await open();
  await page.getByRole("heading", { name: "HAKAN hesabınla gir" }).waitFor();
  assert.equal(await page.getByLabel("Ofisine verilen Hakan adresi").isVisible(), false, "sunucu adresi gizli 'gelişmiş'te");
  await page.getByLabel("E-posta").fill("ayse@ornek.com");
  await page.locator("#password").fill("yanlis");
  await page.getByRole("button", { name: "Devam" }).click();
  await page.getByText("E-posta ya da parola hatalı.").waitFor();
  await assertClean(page, "hatalı giriş");

  await page.locator("#password").fill("dogru");
  await page.getByRole("button", { name: "Devam" }).click();
  await page.getByText("Doğrulama kodunu girin").waitFor();
  await page.getByLabel("Doğrulama uygulamasındaki 6 haneli kod").fill("123456");
  await page.getByRole("button", { name: "Devam" }).click();

  await page.getByRole("heading", { name: "Bu bilgisayarı tanıt" }).waitFor();
  assert.equal(await page.getByRole("radio", { name: "Atlas YMM" }).isChecked(), true);
  assert.equal(await page.getByText("Kapanmış Ofis").count(), 0, "askıdaki ofis listelenmemeli");
  await assertClean(page, "ofis seçimi");
  await page.getByLabel("Bu bilgisayarın adı").fill("Muhasebe masası");
  await page.getByRole("button", { name: "Kaydet" }).click();
  await page.getByRole("heading", { name: "İlk klasörü bağla" }).waitFor();
  const use = await page.evaluate(() => window.__mock.calls.find((c) => c.args.method === "agent.use_organization"));
  assert.deepEqual(use.args.params, { slug: "atlas-ymm", agent_name: "Muhasebe masası" });
  assert.deepEqual(errors, []);
  await page.close();
});

test("kurulum 3: ilk klasör mükellef adıyla bağlanır, sonra ana pencere", async () => {
  const { page, errors } = await open();
  await login(page);
  await page.getByRole("button", { name: "Kaydet" }).click();
  await page.getByRole("heading", { name: "İlk klasörü bağla" }).waitFor();
  await page.getByRole("button", { name: "Bitir ve tepsiye geç" }).click();
  // datalist yok: mükellef görünür listeden seçilir; tam unvan yazmak gerekmez.
  assert.equal(await page.locator("#view-first datalist").count(), 0, "WebView'e bağlı datalist olmamalı");
  const first = page.locator("#first-engagement");
  assert.deepEqual(await first.locator("option").allTextContents(), ["Ahmet Yılmaz", "Zeytin Gıda Ltd. Şti."]);
  await page.locator("#first-taxpayer").fill("zeyt");
  assert.deepEqual(await first.locator("option").allTextContents(), ["Zeytin Gıda Ltd. Şti."], "küçük harfle, unvanın bir parçasıyla aranır");
  await page.locator("#first-taxpayer").fill("");
  await first.selectOption({ label: "Zeytin Gıda Ltd. Şti." });
  await page.getByRole("button", { name: "Bitir ve tepsiye geç" }).click();
  await page.getByText("İzlenecek klasörü seçin.").waitFor();
  await page.getByRole("button", { name: /Klasör seç ya da pencereye sürükle/ }).click();
  await page.getByText("/home/ofis/E-Faturalar/Zeytin").waitFor();
  await page.getByRole("button", { name: "Bitir ve tepsiye geç" }).click();
  await page.getByRole("heading", { name: "İzlenen klasörler" }).waitFor();
  const add = await page.evaluate(() => window.__mock.calls.find((c) => c.args.method === "watch.add"));
  assert.deepEqual(add.args.params, { path: "/home/ofis/E-Faturalar/Zeytin", engagement_uuid: ZEYTIN, label: "", taxpayer_title: "Zeytin Gıda Ltd. Şti." });
  assert.equal(await page.locator("#office-name").textContent(), "Atlas YMM");
  await page.locator("#agent-card").getByText("Muhasebe masası").waitFor();
  assert.deepEqual(errors, []);
  await page.close();
});

// Denetim D2-7: kurulumda "bilgisayar açılınca başlasın" varsayılan açık;
// kapatılırsa kabuğa kapalı gider.
test("kurulum 3: otomatik başlatma varsayılan açık, kapatılabilir", async () => {
  const { page, errors } = await open();
  await login(page);
  await page.getByRole("button", { name: "Kaydet" }).click();
  await page.getByRole("heading", { name: "İlk klasörü bağla" }).waitFor();
  const sw = page.getByRole("switch", { name: "Bilgisayar açılınca HAKAN kendiliğinden başlasın" });
  assert.equal(await sw.isChecked(), true, "varsayılan açık");
  await sw.uncheck();
  await page.getByRole("button", { name: "Şimdilik atla" }).click();
  await page.getByRole("heading", { name: "İzlenen klasörler" }).waitFor();
  await page.waitForFunction(() => window.__mock.calls.some((c) => c.cmd === "set_autostart_enabled"));
  const calls = await page.evaluate(() => window.__mock.calls.filter((c) => c.cmd === "set_autostart_enabled").map((c) => c.args.enabled));
  assert.deepEqual(calls, [false]);
  assert.deepEqual(errors, []);
  await page.close();
});

test("mükellef listesi yüklenemezse hata görünür, boş liste sanılmaz; yeniden açınca gelir", async () => {
  const { page, errors } = await open();
  await page.evaluate(() => (window.__mock.engagementsFail = true));
  await login(page);
  await page.getByRole("button", { name: "Kaydet" }).click();
  await page.getByRole("heading", { name: "İlk klasörü bağla" }).waitFor();
  await page.locator("#first-msg").getByText("Sunucuya ulaşılamadı.", { exact: false }).waitFor();
  assert.equal(await page.locator("#first-engagement-empty").isVisible(), false, "hata 'atanmış mükellef yok' diye gösterilmemeli");
  await page.getByRole("button", { name: "Şimdilik atla" }).click();
  await page.getByRole("heading", { name: "İzlenen klasörler" }).waitFor();

  // Belge bırakma: hata pencerede yazar, Yükle kapalı.
  await page.evaluate(() => window.__mock.emit("tauri://drag-drop", { paths: ["/home/ofis/Ekim/fatura.pdf"] }));
  const dlg = page.getByRole("dialog", { name: "Belge yükle" });
  await dlg.getByText("Sunucuya ulaşılamadı.", { exact: false }).waitFor();
  assert.equal(await dlg.getByText("Size atanmış etkin mükellef yok.").count(), 0);
  assert.equal(await dlg.getByRole("button", { name: "Yükle" }).isDisabled(), true);
  await dlg.getByRole("button", { name: "Vazgeç" }).click();

  // Bağlantı gelince pencere her açılışta listeyi yeniden ister.
  await page.evaluate(() => (window.__mock.engagementsFail = false));
  await page.evaluate(() => window.__mock.emit("tauri://drag-drop", { paths: ["/home/ofis/Ekim/fatura.pdf"] }));
  await dlg.getByLabel("Mükellef").selectOption({ label: "Zeytin Gıda Ltd. Şti." });
  assert.equal(await dlg.getByRole("button", { name: "Yükle" }).isDisabled(), false);
  assert.equal(await page.locator("#drop-msg").isVisible(), false);
  await dlg.getByRole("button", { name: "Vazgeç" }).click();

  // Klasör ekleme formu da açılışta tazelenir.
  await page.getByRole("button", { name: "+ Klasör ekle" }).first().click();
  assert.deepEqual(await page.locator("#engagement option").allTextContents(), ["Ahmet Yılmaz", "Zeytin Gıda Ltd. Şti."]);
  assert.equal(await page.locator("#add-msg").isVisible(), false);
  assert.deepEqual(errors, []);
  await page.close();
});

test("klasörler: yol yazmadan, mükellef adıyla; durum, menü ve kaldırma", async () => {
  const { page, errors } = await open();
  await signIn(page);
  await page.getByRole("heading", { name: "Henüz izlenen klasör yok" }).waitFor();
  assert.equal(await page.locator("input#watch-path").count(), 0, "elle yol alanı olmamalı");

  await page.getByRole("button", { name: "+ Klasör ekle" }).first().click();
  const options = await page.locator("#engagement option").allTextContents();
  assert.deepEqual(options, ["Ahmet Yılmaz", "Zeytin Gıda Ltd. Şti."], "mükellefler adlarıyla, alfabetik");
  await page.getByPlaceholder("Mükellef adıyla arayın").fill("zeytin");
  assert.deepEqual(await page.locator("#engagement option").allTextContents(), ["Zeytin Gıda Ltd. Şti."]);

  await page.getByRole("button", { name: "İzlemeye al" }).click();
  await page.getByText("İzlenecek klasörü seçin.").waitFor();
  await page.getByRole("button", { name: /Klasör seç…/ }).click();
  await page.getByText("/home/ofis/E-Faturalar/Zeytin").waitFor();
  await page.getByLabel("Kısa ad (isteğe bağlı)").fill("Gelen e-faturalar");
  await page.getByRole("button", { name: "İzlemeye al" }).click();

  const row = page.locator("#watches .fl").first();
  await row.getByText("Zeytin Gıda Ltd. Şti. · Gelen e-faturalar").waitFor();
  await row.getByText("1 dosyada sorun").waitFor();
  await row.getByText("5 dk önce · 2").waitFor();
  assert.equal(await page.locator("#cnt-folders").textContent(), "1");
  assert.equal(await page.locator("#cnt-problems").textContent(), "1");
  const add = await page.evaluate(() => window.__mock.calls.find((c) => c.args.method === "watch.add"));
  assert.deepEqual(add.args.params, { path: "/home/ofis/E-Faturalar/Zeytin", engagement_uuid: ZEYTIN, label: "Gelen e-faturalar", taxpayer_title: "Zeytin Gıda Ltd. Şti." });
  await assertClean(page, "klasörler");

  await row.getByRole("button", { name: "Zeytin Gıda Ltd. Şti.: seçenekler" }).click();
  await row.getByRole("button", { name: "İzlemeden çıkar" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "İzlemeden çıkar" }).click();
  await page.getByRole("heading", { name: "Henüz izlenen klasör yok" }).waitFor();
  assert.deepEqual(errors, []);
  await page.close();
});

test("geçmiş ve sorunlar: geçici / kalıcı ayrımı, ham hata yok", async () => {
  const { page, errors } = await open();
  await signIn(page);
  await page.getByRole("button", { name: "+ Klasör ekle" }).first().click();
  await page.getByPlaceholder("Mükellef adıyla arayın").fill("zeytin");
  await page.getByRole("button", { name: /Klasör seç…/ }).click();
  await page.getByRole("button", { name: "İzlemeye al" }).click();
  await page.locator("#watches .fl").first().waitFor();

  await upload(page, { path: "/x/a.xml", name: "fatura-003.xml", engagement_uuid: ZEYTIN, outcome: "uploaded", job_uuid: "d3adb33f-0000-4000-8000-000000000000" });
  await upload(page, { path: "/x/b.xml", name: "fatura-004.xml", engagement_uuid: ZEYTIN, outcome: "failed", error: 'Post "https://x": dial tcp: connection refused', reason: "Sunucuya gönderilemedi; bir sonraki taramada yeniden denenecek." });
  await upload(page, { path: "/x/c.xml", name: "fatura-001.xml", engagement_uuid: ZEYTIN, outcome: "duplicate" });

  await page.getByRole("tab", { name: "Geçmiş" }).click();
  const table = page.locator("#history-table");
  await table.getByText("fatura-003.xml").waitFor();
  await table.getByText("Sunucuya gönderilemedi; bir sonraki taramada yeniden denenecek.").waitFor();
  await table.getByText("Zaten var").waitFor();
  assert.equal(await table.getByText("Zeytin Gıda Ltd. Şti.").count(), 3);
  assert.equal(await table.getByText("connection refused").count(), 0, "ham hata gösterilmemeli");
  await page.getByText("Bugün 1 dosya · son 7 gün 1").waitFor();
  await page.getByLabel("Dosya ya da mükellef ara").fill("004");
  assert.equal(await table.locator("tbody tr").count(), 1);
  await assertClean(page, "geçmiş");

  // Sorunlar: mock'taki hata kalıcı (retry: false); bir geçici hata ekle.
  await page.evaluate(() => {
    window.__mock.watches[0].activity.errors.unshift({ name: "fatura-004.xml", message: "Sunucuya gönderilemedi; bir sonraki taramada yeniden denenecek.", retry: true, at: new Date().toISOString() });
  });
  await page.getByRole("tab", { name: "Sorunlar" }).click();
  await page.evaluate(() => window.__mock.emit("sidecar://event", { event: "agent.heartbeat", data: {} }));
  const box = page.locator("#problems");
  await box.getByText("Geçici · kendiliğinden yeniden denenir").waitFor();
  await box.getByText(/Sonraki taramada otomatik yeniden denenecek/).waitFor();
  await box.getByRole("progressbar", { name: "Sonraki deneme" }).waitFor();
  await box.getByText("Kalıcı · senin kararını bekler").waitFor();
  await box.getByText("bozuk.xml · Zeytin Gıda Ltd. Şti.").waitFor();
  await box.getByText("1 dosya · zaten var").waitFor();
  assert.equal(await page.locator("#cnt-problems").textContent(), "2");
  await assertClean(page, "sorunlar");

  await box.getByRole("button", { name: "Yok say" }).click();
  await box.getByText("bozuk.xml · Zeytin Gıda Ltd. Şti.").waitFor({ state: "detached" });
  assert.equal(await page.locator("#cnt-problems").textContent(), "1");
  assert.deepEqual(errors, []);
  await page.close();
});

test("sunucuya ulaşılamıyor (#332, denetim O5): Türkçe yönlendirme, veri güvende, ham hata yalnızca Gelişmiş'te", async () => {
  const { page, errors } = await open();
  await signIn(page);
  await page.evaluate(() => {
    window.__mock.heartbeatError = "NETWORK_TIMEOUT: dial tcp 10.0.0.1:443";
  });
  await page.getByRole("tab", { name: "Sorunlar" }).click();
  await page.evaluate(() => window.__mock.emit("sidecar://event", { event: "agent.heartbeat", data: {} }));
  const box = page.locator("#problems");
  const alert = box.getByRole("alert");
  await alert.getByRole("heading", { name: "Sunucuya ulaşılamıyor" }).waitFor();
  await alert.getByText(/Hiçbir şey kaybolmadı\./).waitFor();
  assert.equal(await box.getByText("Sorun yok, taç tamam").count(), 0, "hata varken \"sorun yok\" denmemeli");
  await alert.getByText(/Sunucu zamanında yanıt vermedi/).waitFor();
  assert.equal(await alert.getByRole("button", { name: "Ayrıntı" }).count(), 0, "kartta ham hata düğmesi yok");
  const cardText = await alert.innerText();
  assert.ok(!cardText.includes("dial tcp") && !cardText.includes("NETWORK_TIMEOUT"), "kartta ham Go hatası görünmemeli");
  await assertClean(page, "sunucu hatası");
  await alert.getByRole("button", { name: "Yeniden dene" }).click();
  // Ham metin destek için Ayarlar → Gelişmiş'te.
  await page.getByRole("tab", { name: "Ayarlar" }).click();
  await page.getByText("Gelişmiş", { exact: true }).click();
  await page.locator("#adv-info").getByText(/dial tcp 10\.0\.0\.1/).waitFor();
  // Oturum ve sunucu hatası da Türkçe karşılık bulur.
  const texts = await page.evaluate(async () => {
    const m = await import("./app.js");
    return [m.heartbeatText("unexpected status 401"), m.heartbeatText("unexpected status 503"), m.heartbeatText("dial tcp: no such host")];
  });
  assert.match(texts[0], /Oturum doğrulanamadı/);
  assert.match(texts[1], /Sunucu şu an yanıt veremiyor/);
  assert.match(texts[2], /İnternet bağlantınızı denetleyin/);
  assert.deepEqual(errors, []);
  await page.close();
});

test("tepsi menüsü sekme ister (#325): kurulumda yok sayılır, sonra sekme açılır", async () => {
  const { page, errors } = await open();
  const nav = (tab) => page.evaluate((t) => window.__mock.emit("shell://navigate", t), tab);
  await login(page);
  await nav("problems");
  assert.equal(await page.locator("#view-problems").isHidden(), true, "kurulumda sekme açılmamalı");
  await page.getByRole("button", { name: "Kaydet" }).click();
  await page.getByRole("heading", { name: "İlk klasörü bağla" }).waitFor();
  await page.getByRole("button", { name: "Şimdilik atla" }).click();
  await page.getByRole("heading", { name: "İzlenen klasörler" }).waitFor();
  await nav("problems");
  await page.locator("#view-problems").waitFor({ state: "visible" });
  assert.equal(await page.getByRole("tab", { name: "Sorunlar" }).getAttribute("aria-selected"), "true");
  await nav("history");
  await page.locator("#view-history").waitFor({ state: "visible" });
  await nav("settings");
  await page.locator("#view-settings").waitFor({ state: "visible" });
  await nav("bilinmeyen");
  await page.locator("#view-settings").waitFor({ state: "visible" });
  assert.deepEqual(errors, []);
  await page.close();
});

test("muhasebe programı, ayarlar ve gelişmiş: okunur sonuçlar", async () => {
  const { page, errors } = await open();
  await signIn(page);

  // Tek program: Muhasebe programı Ayarlar'ın altında; menüde Ayarlar seçili kalır.
  await page.getByRole("tab", { name: "Ayarlar" }).click();
  await page.getByRole("button", { name: "Muhasebe programı ayarlarını aç" }).click();
  await page.getByRole("heading", { name: "Muhasebe programı" }).waitFor();
  assert.equal(await page.getByRole("tab", { name: "Ayarlar" }).getAttribute("aria-selected"), "true");

  // Luca / Zirve aktarım klasörü (#391): mükellef + program + klasör.
  await page.getByText("Henüz aktarım klasörü yok.").waitFor();
  await page.getByRole("button", { name: "Klasörü kaydet" }).click();
  await page.getByText("Aktarım klasörünü seçin.").waitFor();
  await page.evaluate(() => (window.__mock.picked = "/home/ofis/Luca aktarım"));
  await page.locator("#xfer-engagement").selectOption({ label: "Zeytin Gıda Ltd. Şti." });
  await page.locator("#xfer-pick").click();
  await page.getByRole("button", { name: "Klasörü kaydet" }).click();
  const xfer = page.getByRole("list", { name: "Aktarım klasörleri" });
  await xfer.getByText("Zeytin Gıda Ltd. Şti. · Luca").waitFor();
  const added = await page.evaluate(() => window.__mock.calls.find((c) => c.args?.method === "transfer.add_target")?.args.params);
  assert.equal(added.driver, "luca");
  assert.equal(added.path, "/home/ofis/Luca aktarım");
  await page.evaluate(() => {
    window.__mock.transfer = {
      recent: [
        { transfer_uuid: "1f2e3d4c-0000-4000-8000-000000000001", engagement_uuid: "6f1d2e3c-4b5a-4c7d-8e9f-0a1b2c3d4e5f", taxpayer_title: "Zeytin Gıda Ltd. Şti.", driver: "luca", period: "2026-10", outcome: "delivered", files: ["luca_2026-10_0f1e2d3c.xlsx"], folder: "Luca aktarım", at: new Date().toISOString() },
        { transfer_uuid: "1f2e3d4c-0000-4000-8000-000000000002", engagement_uuid: "6f1d2e3c-4b5a-4c7d-8e9f-0a1b2c3d4e5f", taxpayer_title: "Zeytin Gıda Ltd. Şti.", driver: "zirve", outcome: "failed", folder: "Zirve", reason: "Aktarım klasörüne yazma izni yok.", at: new Date().toISOString() },
      ],
    };
    window.__mock.emit("sidecar://event", { event: "transfer", data: {} });
  });
  const recent = page.getByRole("list", { name: "Son aktarımlar" });
  await recent.getByText("Klasöre bırakıldı").waitFor();
  await recent.getByText("Aktarım klasörüne yazma izni yok.").waitFor();
  assert.doesNotMatch(await page.locator("#xfer").innerText(), UUID);
  await xfer.getByRole("button", { name: "Kaldır" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Kaldır" }).click();
  await page.getByText("Henüz aktarım klasörü yok.").waitFor();

  await page.getByLabel("Sunucu", { exact: true }).fill("MUHASEBE-PC");
  await page.getByLabel("Veritabanı").fill("LOGODB");
  await page.getByLabel("Kullanıcı", { exact: true }).fill("okur");
  await page.locator("#src-pass").fill("x");
  await page.getByRole("button", { name: "Bağlantıyı dene" }).click();
  await page.getByText("Beklenen 3 tablonun 2 tanesi bulundu.").waitFor();
  await page.getByText("LG_001_CLCARD").waitFor();
  await page.getByRole("button", { name: "Geçen ayı önizle" }).click();
  const table = page.locator("table.grid");
  await table.getByText("Deniz Market").waitFor();
  await table.getByText("1.180,50").waitFor();
  assert.equal(await table.getByText("Satış").count(), 1);
  const resultText = await page.locator("#src-result").innerText();
  assert.doesNotMatch(resultText, UUID);
  assert.doesNotMatch(resultText, /LOGICALREF|[{}]/);
  await page.getByRole("radio", { name: "Mikro" }).check();
  assert.equal(await page.getByLabel("Firma no").isVisible(), false, "Mikro'da firma no yok");

  await page.getByRole("tab", { name: "Ayarlar" }).click();
  await page.getByText("Bu derlemede otomatik güncelleme kapalı: imza anahtarı tanımlanmamış.").waitFor();
  assert.equal(await page.getByLabel("Kanal").isDisabled(), true);
  await page.getByRole("switch", { name: "Klasör izlemeyi duraklat" }).check();
  await page.getByText("Klasör izleme duraklatıldı.").waitFor();
  await page.locator("#agent-card").getByText("Duraklatıldı").waitFor();
  await page.getByRole("button", { name: "İzlemeyi sürdür" }).click();
  await page.getByText("Klasör izleme duraklatıldı.").waitFor({ state: "hidden" });

  // Güncelleme hazır: kenar menüde nokta, ayarlarda kart, üstte şerit.
  await page.evaluate(() =>
    window.__mock.emit("updater://status", { enabled: true, current: "0.2.0", channel: "stable", state: "available", available: "0.3.0" }),
  );
  await page.getByText("Hakan 0.3.0 sürümü hazır.").waitFor();
  await page.locator("#up-badge").getByText("0.3.0 hazır").waitFor();
  assert.equal(await page.locator("#cnt-settings").textContent(), "•");
  await page.evaluate(() => window.__mock.emit("updater://status", { enabled: true, current: "0.2.0", channel: "stable", state: "downloading", available: "0.3.0" }));
  await page.evaluate(() => window.__mock.emit("updater://progress", { downloaded: 524288, total: 1048576 }));
  await page.getByText("512 KB / 1.0 MB (%50)").waitFor();

  // Görünüm: palet ve kip seçimi tema'yı değiştirir.
  await page.getByRole("radio", { name: "Yeşil" }).check();
  await page.getByRole("radio", { name: "Koyu" }).check();
  assert.equal(await page.evaluate(() => document.documentElement.dataset.theme), "n3-dark");

  await page.getByText("Gelişmiş", { exact: true }).click();
  await page.getByText("Çalışıyor (sürüm 0.2.0)").waitFor();
  await page.getByRole("button", { name: "Arka plan hizmetini dene" }).click();
  await page.getByText("Arka plan hizmeti yanıt verdi").waitFor();
  await assertClean(page, "ayarlar");
  assert.deepEqual(errors, []);
  await page.close();
});

test("tek program: ofis paneli, sürükle-bırak yükleme ve Luca indirme klasörü", async () => {
  const { page, errors } = await open();
  await signIn(page);
  const tabs = await page.locator("#tabs [role=tab] .side-label").allTextContents();
  assert.deepEqual(tabs, ["Ofis paneli", "Klasörler", "Geçmiş", "Sorunlar", "Ayarlar"]);

  // Ofis paneli kabuktaki ayrı pencerede açılır; parola istenmez.
  await page.getByRole("tab", { name: "Ofis paneli" }).click();
  await page.getByRole("heading", { name: "Ofis paneli" }).waitFor();
  await page.getByText("Adres: https://app.ornek.com/").waitFor();
  await page.getByRole("button", { name: "Ofis panelini aç" }).click();
  await page.getByRole("button", { name: "Ofis paneline geç" }).waitFor();
  assert.ok(await page.evaluate(() => window.__mock.calls.some((c) => c.cmd === "office_open")));

  // Yeni belge geldi: yenileme sinyali şerit olarak görünür, tek tıkla yenilenir.
  await page.evaluate(() => window.__mock.emit("office://new-documents", { count: 2 }));
  await page.getByText("2 yeni belge geldi. Panelde görmek için yenileyin.").waitFor();
  await page.getByRole("button", { name: "Paneli yenile" }).click();
  await page.locator("#panel-new").waitFor({ state: "hidden" });
  assert.ok(await page.evaluate(() => window.__mock.calls.some((c) => c.cmd === "office_reload")));

  // Sürükle-bırak: mükellef, dönem ve tür seçilir; sidecar yükler.
  await page.evaluate(() => window.__mock.emit("tauri://drag-drop", { paths: ["/home/ofis/Ekim/z-raporu.jpg", "/home/ofis/Ekim/fis.png"] }));
  const dlg = page.getByRole("dialog", { name: "Belge yükle" });
  await dlg.getByText("2 öğe: z-raporu.jpg, fis.png").waitFor();
  assert.equal(await dlg.getByRole("button", { name: "Klasörü izlemeye al" }).isVisible(), false, "dosyada izleme seçeneği yok");
  await dlg.getByLabel("Mükellef").selectOption({ label: "Ahmet Yılmaz" });
  await dlg.getByLabel("Belge türü").selectOption({ label: "Z raporu" });
  const period = await dlg.getByLabel("Dönem").inputValue();
  assert.match(period, /^\d{4}-\d{2}$/);
  await dlg.getByRole("button", { name: "Yükle" }).click();
  await page.getByText("2 dosya yükleniyor.", { exact: false }).waitFor();
  const sent = await page.evaluate(() => window.__mock.calls.find((c) => c.args?.method === "upload.drop")?.args.params);
  assert.deepEqual(sent, {
    paths: ["/home/ofis/Ekim/z-raporu.jpg", "/home/ofis/Ekim/fis.png"],
    engagement_uuid: "7a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d",
    period,
    doc_type: "z_report",
  });
  await upload(page, { name: "z-raporu.jpg", engagement_uuid: "7a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d", outcome: "uploaded", source: "drop" });
  await page.locator("#uploads").getByText("z-raporu.jpg").waitFor();

  // Klasör bırakılınca izlemeye alma da seçilebilir; seçim hatırlanır.
  await page.evaluate(() => window.__mock.emit("tauri://drag-drop", { paths: ["/home/ofis/Kasım"] }));
  await dlg.getByText("“Kasım” klasöründeki dosyalar").waitFor();
  assert.equal(await dlg.getByLabel("Belge türü").inputValue(), "z_report");
  await dlg.getByRole("button", { name: "Klasörü izlemeye al" }).click();
  await page.getByRole("heading", { name: "İzlenen klasörler" }).waitFor();
  await page.locator("#picked-folder").getByText("/home/ofis/Kasım").waitFor();

  // Luca dosyası: indirme klasörü Ayarlar'da seçilir, indirilen dosya listelenir.
  await page.getByRole("tab", { name: "Ayarlar" }).click();
  await page.getByText("Seçilmedi: bilgisayarın İndirilenler klasörü kullanılıyor.").waitFor();
  await page.getByRole("button", { name: "Klasör seç…", exact: true }).click();
  await page.locator("#dl-dir").getByText("/home/ofis/Luca indirmeleri").waitFor();
  await page.evaluate(() => window.__mock.emit("office://download", { name: "luca_2026-10.xlsx", folder: "Luca indirmeleri", ok: true }));
  await page.getByRole("tab", { name: "Ofis paneli" }).click();
  const list = page.getByRole("list", { name: "Son indirilen dosyalar" });
  await list.getByText("luca_2026-10.xlsx").waitFor();
  await list.getByText("Kaydedildi").waitFor();
  await page.getByText("“Luca indirmeleri” klasörüne kaydedilir", { exact: false }).waitFor();
  await assertClean(page, "ofis paneli");
  assert.deepEqual(errors, []);
  await page.close();
});

test("Luca yardımcısı: aç / kapat, giriş bekleme ve görev sonucu; şifre ya da kod sorulmaz", async () => {
  const { page, errors } = await open();
  await signIn(page);
  await page.getByRole("tab", { name: "Ofis paneli" }).click();
  const card = page.locator("#helper-card");
  await card.getByText("Luca yardımcısı", { exact: true }).waitFor();
  await card.getByText("Kapalı", { exact: true }).waitFor();
  assert.equal(await card.locator("input").count(), 0, "yardımcı kartında şifre ya da kod alanı yok");

  await card.getByRole("button", { name: "Yardımcıyı aç" }).click();
  await card.getByText("Açık", { exact: true }).waitFor();
  await card.getByText("Bekleyen Luca görevi yok.").waitFor();
  assert.ok(await page.evaluate(() => window.__mock.calls.some((c) => c.args?.method === "helper.start")));

  // Sidecar "giriş bekleniyor" der: kart kullanıcıyı yardımcı pencereye yönlendirir.
  const waiting = {
    enabled: true,
    browser: { open: true, browser: "Google Chrome" },
    map: { version: "1", verified: true, placeholder: false },
    current: { task_uuid: "11112222-3333-4444-8555-666677778888", kind: "luca_bulk_export", taxpayer: "Zeytin Gıda Ltd. Şti.", position: 1, total: 2, message: "Mükellef 1/2 · hazırlanıyor", waiting: "login" },
    recent: [],
    login_required: true,
  };
  await page.evaluate((d) => window.__mock.emit("sidecar://event", { event: "helper", data: d }), waiting);
  await card.getByText("Sizi bekliyor", { exact: true }).waitFor();
  await card.getByText("Yardımcı pencerede Luca'ya giriş yapın.", { exact: false }).waitFor();
  // Tek uyarı: "Luca girişi gerekiyor".
  const loginAlert = card.locator("#helper-login-required");
  await loginAlert.getByText("Luca girişi gerekiyor", { exact: true }).waitFor();

  // Görev bitti: sonuç listede mükellef adıyla, iç kod olmadan görünür.
  const done = {
    ...waiting,
    login_required: false,
    current: undefined,
    recent: [
      { task_uuid: "11112222-3333-4444-8555-666677778888", kind: "luca_bulk_export", taxpayer: "Zeytin Gıda Ltd. Şti.", outcome: "needs_check", reason: "Yükle'ye basıldı ama sonuç okunamadı.", at: new Date().toISOString() },
      { task_uuid: "22223333-4444-4555-8666-777788889999", kind: "luca_cari_sync", taxpayer: "Ahmet Yılmaz", outcome: "done", at: new Date().toISOString() },
    ],
  };
  await page.evaluate((d) => window.__mock.emit("sidecar://event", { event: "helper", data: d }), done);
  const list = page.getByRole("list", { name: "Son Luca görevleri" });
  await list.getByText("Luca'ya bakın").waitFor();
  await list.getByText("Aktarıldı").waitFor();
  await list.getByText("Ahmet Yılmaz · Cari eşitleme").waitFor();
  assert.ok(await loginAlert.isHidden(), "giriş yapılınca uyarı kalkar");
  await assertClean(page, "Luca yardımcısı");

  await card.getByRole("button", { name: "Luca oturumunu kapat" }).click();
  await card.getByText("Luca oturumu kapatıldı", { exact: false }).waitFor();
  await card.getByRole("button", { name: "Yardımcıyı kapat" }).click();
  await card.getByText("Kapalı", { exact: true }).waitFor();
  assert.deepEqual(errors, []);
  await page.close();
});

test("Luca yardımcısı: ekranlar tanıtılmadan Hazır değil; geçmişte Türkçe neden (denetim O9, O10)", async () => {
  const { page, errors } = await open();
  await page.evaluate(() => {
    window.__mock.helper.map = { version: "placeholder-1", verified: false, placeholder: true };
  });
  await signIn(page);
  await page.getByRole("tab", { name: "Ofis paneli" }).click();
  const card = page.locator("#helper-card");
  // Yardımcı kapalıyken de neden görev alınmadığı ve elle yol görünür.
  await card.getByText("Luca otomatik aktarımı henüz açılmadı", { exact: false }).waitFor();
  await card.getByRole("button", { name: "Yardımcıyı aç" }).click();
  await card.getByText("Hazır değil", { exact: true }).waitFor();
  assert.equal(await card.getByText("Açık", { exact: true }).count(), 0, "yer tutucu haritayla Açık görünmemeli");

  const at = new Date().toISOString();
  const st = {
    enabled: true,
    browser: { open: false },
    map: { version: "placeholder-1", verified: false, placeholder: true },
    note: "Luca otomatik aktarımı henüz açılmadı. Fiş dosyasını HAKAN panelinden indirip Luca'ya elle yükleyebilirsiniz.",
    recent: [
      { task_uuid: "11112222-3333-4444-8555-666677778888", kind: "luca_bulk_export", taxpayer: "Zeytin Gıda Ltd. Şti.", outcome: "nothing", reason: "Aktarılacak belge yoktu.", code: "NOTHING_TO_EXPORT", at },
      { task_uuid: "22223333-4444-4555-8666-777788889999", kind: "luca_trial_balance_export", taxpayer: "Ahmet Yılmaz", outcome: "failed", reason: "HAKAN Luca'dan gelen dosyayı içe aktaramadı.", code: "IMPORT_FAILED", at },
    ],
  };
  await page.evaluate((d) => window.__mock.emit("sidecar://event", { event: "helper", data: d }), st);
  await card.getByText("Luca otomatik aktarımı henüz açılmadı", { exact: false }).waitFor();
  await card.getByText("HAKAN panelinden indirip", { exact: false }).waitFor();
  const list = page.getByRole("list", { name: "Son Luca görevleri" });
  await list.getByText("Aktarılacak belge yoktu", { exact: true }).waitFor();
  assert.equal(await list.getByText("Aktarıldı", { exact: true }).count(), 0, "belge yokken Aktarıldı denmemeli");
  await list.getByText("Aktarılmadı", { exact: true }).waitFor();
  await list.getByText("içe aktaramadı", { exact: false }).waitFor();
  await assertClean(page, "Luca görev geçmişi");
  assert.deepEqual(errors, []);
  await page.close();
});

test("Luca yardımcısı: ofis izni, aktarıcı bilgisayar ve kayıtlı giriş; şifre arayüze dönmez", async () => {
  const { page, errors } = await open();
  await signIn(page);
  await page.evaluate(() => {
    const m = window.__mock;
    m.helper.office = {
      known: true,
      luca_enabled: true,
      consent: null,
      runner: { agent_uuid: "c0ffee00-1111-4222-8333-444455556666", name: "Muhasebe masası", last_seen_at: new Date().toISOString(), online: true },
    };
  });
  await page.getByRole("tab", { name: "Ofis paneli" }).click();
  const card = page.locator("#helper-card");
  await card.getByText("Ofis izni gerekiyor").waitFor();
  await card.getByText("Aktarıcı bilgisayar: Muhasebe masası", { exact: false }).waitFor();
  await card.getByText("Çevrimiçi", { exact: true }).waitFor();
  assert.equal(await card.locator("input").count(), 0, "yardımcı kartında şifre ya da kod alanı yok");

  // İzin yokken yardımcı açılmaz.
  await card.getByRole("button", { name: "Yardımcıyı aç" }).click();
  await card.getByText("Önce ofis iznini onaylayın", { exact: false }).waitFor();
  assert.ok(!(await page.evaluate(() => window.__mock.calls.some((c) => c.args?.method === "helper.start"))));

  await card.getByRole("button", { name: "Okudum, izin veriyorum" }).click();
  await card.getByText("Ofis izni kaydedildi", { exact: false }).waitFor();
  await card.getByText("Ofis izni: Ayşe Demir", { exact: false }).waitFor();
  assert.ok(await card.getByText("Ofis izni gerekiyor").isHidden());
  await assertClean(page, "ofis izni");

  // Kayıtlı giriş Ayarlar'da: kaydedilince şifre alanı boşalır, şifre geri okunmaz.
  await card.getByRole("button", { name: "Luca girişi ayarları" }).click();
  const lc = page.locator("#luca-login-card");
  await lc.getByText("Kayıtlı giriş yok.").waitFor();
  await lc.getByLabel("Müşteri no").fill("12345");
  await lc.getByLabel("Kullanıcı adı").fill("ali");
  await lc.getByLabel("Şifre").fill("Gz-81");
  await lc.getByRole("button", { name: "Bu bilgisayarda kaydet" }).click();
  await lc.getByText("Kayıtlı: müşteri no 12345 · ali").waitFor();
  assert.equal(await lc.getByLabel("Şifre").inputValue(), "");
  assert.ok(!(await page.evaluate(() => document.body.innerText.includes("Gz-81"))), "şifre ekranda görünmemeli");
  const saved = await page.evaluate(() => window.__mock.calls.find((c) => c.cmd === "luca_login_save")?.args);
  assert.deepEqual(saved, { customer: "12345", user: "ali", password: "Gz-81" });

  // Aktarıcı bilgisayar: yoklama arka planda sürer, bilgisayar açılınca başlar.
  await lc.getByRole("switch", { name: "Bu bilgisayar aktarıcı olsun", exact: false }).check();
  await page.waitForFunction(() => window.__mock.calls.some((c) => c.args?.method === "helper.set_always_on" && c.args.params.on === true));
  assert.ok(await page.evaluate(() => window.__mock.calls.some((c) => c.cmd === "set_autostart_enabled" && c.args.enabled === true)));

  // "Her seferinde kendim gireyim": kayıtlı giriş silinir.
  await lc.getByRole("radio", { name: "Her seferinde kendim gireyim" }).check();
  await lc.getByText("Kayıtlı giriş silindi", { exact: false }).waitFor();
  assert.ok(await page.evaluate(() => window.__mock.calls.some((c) => c.cmd === "luca_login_delete")));
  assert.ok(await lc.locator("#luca-login-form").isHidden());
  assert.deepEqual(errors, []);
  await page.close();
});

test("şifre kasası izin vermezse Luca girişi nedeni söyler (#1033)", async () => {
  for (const [problem, text] of [
    ["denied", "Şifre kasası izin vermedi"],
    ["missing", "şifre kasasında bulunamadı"],
  ]) {
    const { page, errors } = await open();
    await page.evaluate((p) => {
      window.__mock.lucaLogin = { customer: "12•••", user: "al•••" };
      window.__mock.lucaProblem = p;
    }, problem);
    await signIn(page);
    await page.getByRole("tab", { name: "Ayarlar" }).click();
    const lc = page.locator("#luca-login-card");
    await lc.locator("#luca-login-state", { hasText: text }).waitFor();
    assert.match(await lc.textContent(), /şifre kasasına yazılır; sistem izin isteyebilir/);
    assert.deepEqual(errors, []);
    await page.close();
  }
});

test("sekmeler klavyeyle gezilir; dar pencerede ikon rayı", async () => {
  const { page, errors } = await open();
  await signIn(page);
  await page.getByRole("tab", { name: "Klasörler" }).focus();
  await page.keyboard.press("ArrowDown");
  assert.equal(await page.getByRole("tab", { name: "Geçmiş" }).getAttribute("aria-selected"), "true");
  await page.keyboard.press("End");
  assert.equal(await page.getByRole("tab", { name: "Ayarlar" }).getAttribute("aria-selected"), "true");
  await page.setViewportSize({ width: 720, height: 600 });
  const w = await page.locator("aside.side").evaluate((n) => n.getBoundingClientRect().width);
  assert.equal(w, 64, "768'in altında ikon rayı");
  await page.setViewportSize({ width: 480, height: 700 });
  const h = await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth);
  assert.ok(h, "dar pencerede yatay kaydırma olmamalı");
  assert.deepEqual(errors, []);
  await page.close();
});

test("arayüz v1 temeli (#324): tema, yazı tipi ve ortak bileşenler", async () => {
  const { page, errors } = await open();
  // Varsayılan M3 + sistemi izle.
  assert.equal(await page.evaluate(() => document.documentElement.dataset.theme), "m3-light");
  await page.emulateMedia({ colorScheme: "dark" });
  await page.waitForFunction(() => document.documentElement.dataset.theme === "m3-dark");
  const bg = await page.evaluate(() => getComputedStyle(document.body).backgroundColor);
  assert.equal(bg, "rgb(10, 10, 10)");
  await page.evaluate(async () => (await import("./tema.js")).temaSec({ palet: "n3", kip: "light" }));
  assert.equal(await page.evaluate(() => document.documentElement.dataset.theme), "n3-light");

  await page.evaluate(() => document.fonts.ready);
  assert.ok(await page.evaluate(() => document.fonts.check("13px Inter")), "Inter yüklenmeli");

  const out = await page.evaluate(async () => {
    const ui = await import("./hakan-ui.js");
    const tac = ui.TacRozeti({ durum: "onaylandi" });
    const etiketli = ui.TacRozeti({ durum: "sorun", boyut: 30, etiket: true, metin: "Okunamadı" });
    const guven = ui.GuvenOlcegi({ deger: 0.42, kaynak: "kural" });
    const yukleyici = ui.KristalYukleyici({ gecikme: 0 });
    const bos = ui.BosDurum({ baslik: "Kuyruk boş, taç tamam" });
    document.body.append(tac, etiketli, guven, yukleyici, bos);
    return {
      tac: tac.getAttribute("aria-label"),
      sagDolu: getComputedStyle(tac.children[2]).backgroundColor,
      etiket: etiketli.textContent,
      kademe: guven.dataset.kademe,
      guvenAd: guven.getAttribute("aria-label"),
      yukleyici: yukleyici.getAttribute("role"),
      kademeler: [0.59, 0.6, 0.9].map((d) => ui.guvenKademesi(d)),
    };
  });
  assert.equal(out.tac, "Müşavir onayladı");
  assert.equal(out.sagDolu, "rgb(10, 10, 10)"); // n3-light --c-dark
  assert.equal(out.etiket, "Okunamadı");
  assert.equal(out.kademe, "yuksek"); // kural eşleşmesi her zaman yüksek
  assert.match(out.guvenAd, /^Yüksek güven · %42 · kural eşleşmesi$/);
  assert.equal(out.yukleyici, "status");
  assert.deepEqual(out.kademeler, ["dusuk", "orta", "yuksek"]);
  await page.getByRole("heading", { name: "Kuyruk boş, taç tamam" }).waitFor();
  assert.deepEqual(errors, []);
  await page.close();
});

test("Luca ekranlarını tanıt: kontrol listesi, ekran kaydı, özet onayıyla gönderme ve dosyaya kaydetme", async () => {
  const { page, errors } = await open();
  await signIn(page);
  await page.getByRole("tab", { name: "Ofis paneli" }).click();
  const card = page.locator("#helper-card");
  await card.getByRole("button", { name: "Luca ekranlarını tanıt" }).click();
  const steps = page.getByRole("list", { name: "Tanıtılacak Luca ekranları" });
  await steps.getByText("Mizan raporu").waitFor();
  assert.equal(await card.locator("input").count(), 0, "keşifte şifre ya da kod alanı yok");
  assert.ok(await card.getByRole("button", { name: "Gönder…" }).isDisabled(), "ekran kaydedilmeden gönderilemez");

  // "Bu ekranı kaydet" önce önizler: başlık, adres yolu, madde; kaydetmez.
  const capCalls = () => page.evaluate(() => window.__mock.calls.filter((c) => c.args?.method === "helper.discovery_capture").map((c) => c.args.params));
  await steps.getByRole("listitem").filter({ hasText: "Excel Veri Aktarımı" }).getByRole("button", { name: "Bu ekranı kaydet" }).click();
  const check = card.getByRole("region", { name: /Kaydedilecek ekran/ });
  await check.getByText("Kaydedilecek ekran: LUCA - Mizan", { exact: false }).waitFor();
  await check.getByText("Adres: web.luca.com.tr/Luca/ana.erp").waitFor();
  await check.getByText("Menü yolu: Muhasebe › Fiş İşlemleri › Excel Veri Aktarımı").waitFor();
  await check.getByText("Kontrol listesindeki madde: Muhasebe > Fiş İşlemleri > Excel Veri Aktarımı").waitFor();
  assert.deepEqual(await capCalls(), [], "önizleme kaydetmez");
  assert.equal(await steps.getByText("Kaydedildi", { exact: true }).count(), 0);
  await check.getByRole("button", { name: "Kaydet", exact: true }).click();
  await steps.getByText("Kaydedildi", { exact: true }).waitFor();
  await steps.getByText("42 öğe", { exact: false }).waitFor();
  assert.ok(await check.isHidden(), "kayıttan sonra önizleme kapanır");
  assert.deepEqual(await capCalls(), [{ step: "import", token: "onizleme-import-1" }], "önizlenen okuma saklanır");

  // Aynı ekran başka maddeye: uyarı ve "Yine de kaydet"; Vazgeç kaydetmez.
  await steps.getByRole("listitem").filter({ hasText: "Mizan raporu" }).getByRole("button", { name: "Bu ekranı kaydet" }).click();
  await check.getByText("olarak zaten kaydedildi; Luca'da doğru ekrana geçtiğinizden emin olun", { exact: false }).waitFor();
  await check.getByRole("button", { name: "Yine de kaydet" }).waitFor();
  await check.getByRole("button", { name: "Vazgeç" }).click();
  await card.getByText("Ekran kaydedilmedi", { exact: false }).waitFor();
  assert.equal((await capCalls()).length, 1, "Vazgeç kaydetmez");
  // Aynı maddeye yeniden kayıt: "Yeniden kaydet" davranışı.
  await steps.getByRole("listitem").filter({ hasText: "Excel Veri Aktarımı" }).getByRole("button", { name: "Yeniden kaydet" }).click();
  await check.getByRole("button", { name: "Yeniden kaydet" }).waitFor();
  assert.equal(await check.getByRole("alert").count(), 0, "aynı maddede uyarı yok");
  await check.getByRole("button", { name: "Vazgeç" }).click();

  // Gönder: önce özet görünür, sunucuya onaydan sonra gider.
  await card.getByRole("button", { name: "Gönder…" }).click();
  await card.getByText("1 ekran, yaklaşık 4 KB", { exact: false }).waitFor();
  assert.ok(!(await page.evaluate(() => window.__mock.calls.some((c) => c.args?.method === "helper.discovery_send"))), "onaysız gönderilmez");
  await card.getByRole("button", { name: "Onaylıyorum, HAKAN'a gönder" }).click();
  await card.getByText("Ekran raporu HAKAN'a gönderildi", { exact: false }).waitFor();
  await assertClean(page, "Luca ekranlarını tanıt");

  await card.getByRole("button", { name: "Dosyaya kaydet" }).click();
  await card.getByText("Ekran raporu kaydedildi: luca-ekranlar.json").waitFor();

  // Tanıtma açıkken büyük kırmızı uyarı; yanındaki Bitir tanıtmayı kapatır.
  const paused = card.locator("#disc-paused");
  await paused.getByText("Ekran tanıtma açık, aktarım duraklatıldı").waitFor();
  if (process.env.DEMO_DIR) {
    // Demo görüntüsü (08): sahte IPC verisiyle ekran tanıtma uyarısı.
    await mkdir(process.env.DEMO_DIR, { recursive: true });
    await page.screenshot({ path: path.join(process.env.DEMO_DIR, "08-yardimci-tanitma-uyarisi.png"), fullPage: true });
  }
  await paused.getByRole("button", { name: "Bitir" }).click();
  await card.getByRole("button", { name: "Luca ekranlarını tanıt" }).waitFor();
  assert.ok(await paused.isHidden(), "tanıtma kapanınca uyarı gizlenir");
  assert.deepEqual(errors, []);
  await page.close();
});

test("SGK ekranlarını tanıt: SGK girişleri yanından açılır, kontrol listesi, ekran kaydı ve SGK dosya adı", async () => {
  const { page, errors } = await open();
  await page.evaluate(() => {
    window.__mock.sgk = { active: false, map: { version: "placeholder-1", verified: false, placeholder: true }, browser: { open: false }, logins: [], recent: [] };
  });
  await signIn(page);
  await page.getByRole("tab", { name: "Ayarlar" }).click();
  await page.locator("#sgk-card").getByRole("button", { name: "SGK ekranlarını tanıt" }).click();
  const card = page.locator("#helper-card");
  const steps = page.getByRole("list", { name: "Tanıtılacak SGK ekranları" });
  await steps.getByText("e-Borcu Yoktur menüsü").waitFor();
  assert.ok(await page.evaluate(() => window.__mock.calls.some((c) => c.args?.method === "helper.discovery_start" && c.args?.params?.site === "sgk")), "keşif site=sgk ile açılır");
  assert.equal(await card.locator("input").count(), 0, "SGK keşfinde şifre ya da güvenlik kodu alanı yok");
  assert.ok(await card.getByRole("button", { name: "Luca ekranlarını tanıt" }).isHidden(), "keşif açıkken başka site başlatılmaz");

  await steps.getByRole("listitem").filter({ hasText: "Giriş sayfası" }).getByRole("button", { name: "Bu ekranı kaydet" }).click();
  await card.getByRole("region", { name: /Kaydedilecek ekran/ }).getByRole("button", { name: "Kaydet", exact: true }).click();
  await steps.getByText("Kaydedildi", { exact: true }).waitFor();
  await card.getByText("Sıradaki ekranı SGK'da açın", { exact: false }).waitFor();

  await card.getByRole("button", { name: "Dosyaya kaydet" }).click();
  await card.getByText("Ekran raporu kaydedildi: sgk-ekranlar.json").waitFor();
  assert.ok(await page.evaluate(() => window.__mock.calls.some((c) => c.cmd === "luca_screens_save" && c.args?.site === "sgk")));

  // Gönderilmemiş kayıt varken bitirmek onay ister.
  await card.locator("#disc-stop").click();
  await page.getByRole("dialog").getByRole("button", { name: "Bitir" }).click();
  await card.getByRole("button", { name: "Luca ekranlarını tanıt" }).waitFor();
  assert.deepEqual(errors, []);
  await page.close();
});

test("ekran tanıtma: çalışan görevin adı ve onaylı \"Görevi iptal et\"; görev yoksa düğme yok", async () => {
  const { page, errors } = await open();
  await signIn(page);
  await page.getByRole("tab", { name: "Ofis paneli" }).click();
  const card = page.locator("#helper-card");
  await card.getByRole("button", { name: "Luca ekranlarını tanıt" }).waitFor();
  assert.ok(await card.getByRole("button", { name: "Görevi iptal et" }).isHidden(), "görev yokken düğme görünmez");

  await page.evaluate(() => {
    const m = window.__mock;
    m.helper = {
      ...m.helper,
      enabled: true,
      browser: { open: true, browser: "Google Chrome" },
      current: { task_uuid: "c0ffee00-1111-4222-8333-444455556666", kind: "luca_trial_balance_export", title: "Luca'dan mizan çekme", taxpayer: "Zeytin Gıda Ltd. Şti.", position: 1, total: 1, message: "Mükellef 1/1 · hazırlanıyor" },
    };
    m.emit("sidecar://event", { event: "helper", data: m.helper });
  });
  await card.getByText("Çalışan görev: Luca'dan mizan çekme · Zeytin Gıda Ltd. Şti.").waitFor();
  const cancel = card.getByRole("button", { name: "Görevi iptal et" });
  await cancel.waitFor();

  // Onay sorusu: Vazgeç görevi sürdürür.
  const calls = () => page.evaluate(() => window.__mock.calls.filter((c) => c.args?.method === "helper.cancel_task").length);
  await cancel.click();
  const dialog = page.getByRole("dialog");
  await dialog.getByText("“Luca'dan mizan çekme” görevi iptal edilsin mi?", { exact: false }).waitFor();
  await dialog.getByRole("button", { name: "Vazgeç" }).click();
  assert.equal(await calls(), 0, "onaysız iptal edilmez");

  await cancel.click();
  await dialog.getByRole("button", { name: "Görevi iptal et" }).click();
  await card.getByText("Görev iptal edildi; yardımcı durdu", { exact: false }).waitFor();
  assert.equal(await calls(), 1);
  assert.equal(await page.evaluate(() => window.__mock.taskCancelled), "c0ffee00-1111-4222-8333-444455556666");
  await card.getByText("Vazgeçildi", { exact: true }).waitFor();
  assert.ok(await cancel.isHidden(), "görev bitince düğme gizlenir");
  await assertClean(page, "Görevi iptal et");
  assert.deepEqual(errors, []);
  await page.close();
});

test("\"Luca penceresini yeniden aç\": görev yokken çağrılır, görev çalışırken kapalı", async () => {
  const { page, errors } = await open();
  await signIn(page);
  await page.getByRole("tab", { name: "Ofis paneli" }).click();
  const card = page.locator("#helper-card");
  const reopen = card.locator("#helper-reopen");
  await reopen.waitFor();
  const calls = () => page.evaluate(() => window.__mock.calls.filter((c) => c.args?.method === "helper.reopen_luca").length);
  await reopen.click();
  await card.getByText("Luca penceresi açıldı ve öne getirildi.").waitFor();
  assert.equal(await calls(), 1);

  await page.evaluate(() => {
    const m = window.__mock;
    m.helper = {
      ...m.helper,
      enabled: true,
      current: { task_uuid: "c0ffee00-1111-4222-8333-444455556666", kind: "luca_bulk_export", title: "Luca'ya fiş aktarımı", taxpayer: "Zeytin Gıda Ltd. Şti.", position: 1, total: 1, message: "Mükellef 1/1 · hazırlanıyor" },
    };
    m.emit("sidecar://event", { event: "helper", data: m.helper });
  });
  await card.getByText("Çalışan görev: Luca'ya fiş aktarımı", { exact: false }).waitFor();
  assert.ok(await reopen.isDisabled(), "görev çalışırken düğme kapalı");
  assert.equal(await calls(), 1);
  assert.deepEqual(errors, []);
  await page.close();
});

test("SGK girişleri: yetki onayı zorunlu, şifreler arayüze dönmez, silinir", async () => {
  const { page, errors } = await open();
  await page.evaluate(() => {
    window.__mock.sgk = { active: false, map: { version: "placeholder-1", verified: false, placeholder: true }, browser: { open: false }, logins: [], recent: [] };
  });
  await signIn(page);
  await page.getByRole("tab", { name: "Ayarlar" }).click();
  const card = page.locator("#sgk-card");
  await card.getByText("SGK ekran haritası henüz doldurulmadı", { exact: false }).waitFor();
  await card.getByLabel("Mükellef", { exact: true }).selectOption({ label: "Zeytin Gıda Ltd. Şti." });
  await card.getByLabel("İşyeri sicil no", { exact: false }).fill("4821");
  await card.getByLabel("İşyeri adı", { exact: false }).fill("Merkez");
  await card.getByLabel("Kullanıcı adı").fill("isveren1");
  await card.getByLabel("Sistem şifresi").fill("Sx-81");
  await card.getByLabel("İşyeri şifresi").fill("Wy-27");
  // Onay işaretlenmeden form gönderilmez (tarayıcı zorunlu alanı).
  await card.getByRole("button", { name: "Bu bilgisayarda kaydet" }).click();
  assert.ok(!(await page.evaluate(() => window.__mock.calls.some((c) => c.cmd === "sgk_login_save"))));
  await card.getByLabel("Bu mükellefin SGK işlemleri için yetkiliyim").check();
  await card.getByRole("button", { name: "Bu bilgisayarda kaydet" }).click();
  await card.getByText("SGK girişi bu bilgisayarın şifre kasasına kaydedildi.").waitFor();
  await card.getByText("Zeytin Gıda Ltd. Şti. · sicil …4821 · Merkez").waitFor();
  assert.equal(await card.getByLabel("Sistem şifresi").inputValue(), "");
  assert.equal(await card.getByLabel("İşyeri şifresi").inputValue(), "");
  const text = await page.evaluate(() => document.body.innerText);
  assert.ok(!text.includes("Sx-81") && !text.includes("Wy-27"), "şifre ekranda görünmemeli");
  const saved = await page.evaluate(() => window.__mock.calls.find((c) => c.cmd === "sgk_login_save")?.args);
  assert.deepEqual(saved, {
    engagementUuid: ZEYTIN,
    taxpayerTitle: "Zeytin Gıda Ltd. Şti.",
    sicilSuffix: "4821",
    label: "Merkez",
    user: "isveren1",
    systemPassword: "Sx-81",
    workplacePassword: "Wy-27",
    authorized: true,
  });
  await assertClean(page, "SGK girişleri");

  await card.getByRole("button", { name: "Sil" }).click();
  await card.getByText("SGK girişi bu bilgisayardan silindi.").waitFor();
  assert.ok(await page.evaluate(() => window.__mock.calls.some((c) => c.cmd === "sgk_login_delete" && c.args.sicilSuffix === "4821")));
  assert.deepEqual(errors, []);
  await page.close();
});

// --- Denetim (masaüstü) PR 1: kabuk, kurulum ve arayüz bulguları -------------

async function openWith(init) {
  const page = await browser.newPage();
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.addInitScript({ path: mockPath });
  await page.addInitScript(init);
  await page.goto(base);
  return { page, errors };
}

test("arka plan hizmeti başlatılamazsa (O1) neden ve Yeniden başlat görünür; teknik terim yok (O12)", async () => {
  const { page, errors } = await openWith(() => {
    window.__mock.sidecarProblem = { kind: "start_failed", count: 3, detail: "erişim engellendi (os error 5)" };
  });
  const msg = page.locator("#loading-problem");
  await msg.getByText(/3 denemede başlatılamadı/).waitFor();
  await msg.getByText(/güvenlik yazılımı/).waitFor();
  const body = await page.evaluate(() => document.body.innerText);
  assert.ok(!/yerel ajan/i.test(body), "\"Yerel ajan\" teknik terimi görünmemeli");
  assert.ok(!body.includes("os error 5"), "teknik ayrıntı kurulum ekranında görünmemeli");
  await assertClean(page, "hizmet başlatılamadı");
  await page.getByRole("button", { name: "Yeniden başlat" }).click();
  assert.ok(await page.evaluate(() => window.__mock.calls.some((c) => c.cmd === "sidecar_restart")));
  // Kabuk sorunun kalktığını bildirir, hizmet hazır olunca giriş ekranı gelir.
  await page.evaluate(() => {
    window.__mock.emit("sidecar://health", null);
    window.__mock.emit("sidecar://event", { event: "ready", data: { version: "0.2.0", os: "linux", arch: "amd64", pid: 1 } });
  });
  await msg.waitFor({ state: "hidden" });
  await page.getByRole("heading", { name: "HAKAN hesabınla gir" }).waitFor();
  assert.deepEqual(errors, []);
  await page.close();
});

test("arka plan hizmeti art arda kapanırsa (O2) şerit açıklar, ayrıntı Gelişmiş'te; adlar sözlüğe uygun (O12)", async () => {
  const { page, errors } = await open();
  await signIn(page);
  await page.evaluate(() =>
    window.__mock.emit("sidecar://health", { kind: "crashing", count: 5, detail: "ajan durumu yüklenemedi: bozuk dosya" }),
  );
  const banner = page.locator("#sidecar-banner");
  await banner.getByText(/art arda 5 kez kapandı/).waitFor();
  await page.locator("#agent-card").getByText("Arka plan hizmeti çalışmıyor").waitFor();
  assert.ok(!(await banner.innerText()).includes("bozuk dosya"), "teknik ayrıntı şeritte görünmemeli");
  await page.getByRole("tab", { name: "Ayarlar" }).click();
  await page.getByText("Gelişmiş", { exact: true }).click();
  await page.locator("#adv-info").getByText("ajan durumu yüklenemedi: bozuk dosya").waitFor();
  await page.getByRole("button", { name: "Arka plan hizmetini yeniden başlat" }).waitFor();
  const body = await page.evaluate(() => document.body.innerText);
  assert.ok(!/yerel ajan/i.test(body), "\"Yerel ajan\" teknik terimi görünmemeli");
  await banner.getByRole("button", { name: "Yeniden başlat" }).click();
  assert.ok(await page.evaluate(() => window.__mock.calls.some((c) => c.cmd === "sidecar_restart")));
  await page.evaluate(() => window.__mock.emit("sidecar://health", null));
  await banner.waitFor({ state: "hidden" });
  assert.deepEqual(errors, []);
  await page.close();
});

test("gece kurulumu ayarı (O11): güncelleme açıkken seçilir ve kabuğa kaydedilir", async () => {
  const { page, errors } = await openWith(() => {
    window.__mock.update = { ...window.__mock.update, enabled: true, disabled_reason: null, state: "up_to_date", night_install: false };
  });
  await signIn(page);
  await page.getByRole("tab", { name: "Ayarlar" }).click();
  const night = page.getByRole("switch", { name: /gece kendiliğinden kur/ });
  await night.waitFor();
  assert.equal(await night.isDisabled(), false);
  assert.equal(await night.isChecked(), false);
  await night.check();
  await page.waitForFunction(() => window.__mock.calls.some((c) => c.cmd === "update_set_night_install" && c.args.enabled === true));
  assert.equal(await night.isChecked(), true);
  // Güncelleyici kapalı derlemede ayar seçilemez.
  await page.evaluate(() => window.__mock.emit("updater://status", { enabled: false, current: "0.2.0", channel: "stable", state: "disabled" }));
  await page.waitForFunction(() => document.getElementById("up-night").disabled);
  assert.deepEqual(errors, []);
  await page.close();
});

test("SGK çalıştırıcısının durumu (Y7): uyarı, o anki görev, güvenlik kodu bildirimi ve son görevler", async () => {
  const { page, errors } = await openWith(() => {
    window.__mock.sgk = {
      active: true,
      map: { version: "1", verified: true, placeholder: false },
      browser: { open: false },
      logins: [],
      recent: [],
      last_error: "SGK için tarayıcı açılamadı: Bu bilgisayarda Microsoft Edge ya da Google Chrome bulunamadı.",
    };
  });
  await signIn(page);
  await page.getByRole("tab", { name: "Ayarlar" }).click();
  const card = page.locator("#sgk-card");
  await card.getByText("SGK için tarayıcı açılamadı", { exact: false }).waitFor();

  const sgk = (d) => page.evaluate((x) => window.__mock.emit("sidecar://event", { event: "helper_sgk", data: x }), d);
  await sgk({
    active: true,
    map: { version: "1", verified: true, placeholder: false },
    browser: { open: true },
    logins: [],
    recent: [],
    current: { task_uuid: "11112222-3333-4444-8555-666677778888", kind: "sgk_debt_clearance", taxpayer: "Zeytin Gıda Ltd. Şti.", position: 1, total: 1, message: "Güvenlik kodu telefonda bekleniyor" },
  });
  await card.getByText("Zeytin Gıda Ltd. Şti. · Güvenlik kodu telefonda bekleniyor").waitFor();
  await page.waitForFunction(() => (window.__mock.notifications || []).some((n) => n.title === "SGK güvenlik kodu bekleniyor"));
  assert.equal(await card.getByText("SGK için tarayıcı açılamadı", { exact: false }).count(), 0, "eski uyarı silinmeli");

  await sgk({
    active: true,
    map: { version: "1", verified: true, placeholder: false },
    browser: { open: true },
    logins: [],
    note: "Bekleyen SGK görevi yok.",
    recent: [
      { task_uuid: "11112222-3333-4444-8555-666677778888", kind: "sgk_debt_clearance", taxpayer: "Zeytin Gıda Ltd. Şti.", outcome: "done", at: new Date().toISOString() },
      { task_uuid: "22223333-4444-4555-8666-777788889999", kind: "sgk_debt_clearance", taxpayer: "Ahmet Yılmaz", outcome: "failed", reason: "SGK_WRONG_PASSWORD", at: new Date().toISOString() },
      { task_uuid: "33334444-5555-4666-8777-888899990000", kind: "sgk_debt_clearance", taxpayer: "Deniz Market", outcome: "failed", reason: "BILINMEYEN_KOD", at: new Date().toISOString() },
    ],
  });
  const list = page.getByRole("list", { name: "Son SGK görevleri" });
  await list.getByText("Belge alındı").waitFor();
  await list.getByText("SGK şifreyi kabul etmedi; Ayarlar'dan şifreyi güncelleyin.").waitFor();
  await list.getByText("Görev tamamlanamadı.").waitFor();
  await card.getByText("Bekleyen SGK görevi yok.").waitFor();
  assert.equal(await card.locator("#sgk-current").isHidden(), true, "görev bitince o anki görev satırı gizlenir");
  await assertClean(page, "SGK çalıştırıcısı");
  assert.deepEqual(errors, []);
  await page.close();
});
