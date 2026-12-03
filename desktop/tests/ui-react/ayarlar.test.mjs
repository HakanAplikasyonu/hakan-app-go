// React arayüzü (#1032): derlenmiş desktop/ui-react/dist, paketteki CSP ile,
// Chromium (Windows WebView2) ve WebKit (macOS WKWebView) motorlarında açılır.
//
//   npm --prefix ui-react run build && npm run test:ui-react
//
// PW_TARAYICI=chromium,webkit ile motor seçilir. GORUNTU_DIR verilirse her
// bölümün ekran görüntüsü oraya yazılır.
import { test, before, after } from "node:test";
import assert from "node:assert/strict";
import http from "node:http";
import { mkdir, readFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import * as playwright from "playwright";

const here = path.dirname(fileURLToPath(import.meta.url));
const kok = path.resolve(here, "../..");
const dist = path.join(kok, "ui-react/dist");
const TYPES = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".woff2": "font/woff2" };
const MOTORLAR = (process.env.PW_TARAYICI || "chromium,webkit").split(",");
const BOLUMLER = ["Bu bilgisayar", "Luca", "SGK girişleri", "Görünüm ve dil", "Güncellemeler", "Gelişmiş"];
const UUID = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i;
const goruntuDir = process.env.GORUNTU_DIR;

let server, base;
before(async () => {
  const { csp } = JSON.parse(await readFile(path.join(kok, "src-tauri/tauri.conf.json"), "utf8")).app.security;
  assert.doesNotMatch(csp, /unsafe-/, "CSP gevşetilmez");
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
  if (goruntuDir) await mkdir(goruntuDir, { recursive: true });
});
after(() => server?.close());

const SGK = { active: true, map: { version: "1", verified: true, placeholder: false }, browser: { open: false }, logins: [], recent: [] };

async function ac(browser, { hazirla, depo = {}, genislik = 960 } = {}) {
  const page = await browser.newPage({ viewport: { width: genislik, height: 680 }, reducedMotion: "reduce" });
  page.setDefaultTimeout(8000);
  const sorunlar = [];
  page.on("pageerror", (e) => sorunlar.push(e.message));
  page.on("console", (m) => m.type() === "error" && sorunlar.push(m.text()));
  page.on("requestfailed", (r) => sorunlar.push(`yüklenemedi: ${r.url()}`));
  await page.addInitScript({ path: path.join(here, "../ui/mock-tauri.js") });
  await page.addInitScript({ path: path.join(here, "tauri-uyarlayici.js") });
  await page.addInitScript((d) => {
    window.__csp = [];
    document.addEventListener("securitypolicyviolation", (e) => window.__csp.push(`${e.violatedDirective} ${e.blockedURI} ${e.sourceFile}:${e.lineNumber} ${e.sample}`));
    for (const [k, v] of Object.entries(d)) if (localStorage.getItem(k) === null) localStorage.setItem(k, v);
    Object.assign(window.__mock, { signedIn: true, running: true });
  }, depo);
  await page.addInitScript((s) => (window.__mock.sgk = s), SGK);
  if (hazirla) await page.addInitScript(hazirla);
  await page.goto(base);
  await page.getByRole("heading", { level: 1 }).waitFor();
  return {
    page,
    bolum: async (ad) => {
      await page.getByRole("navigation").getByRole("button", { name: ad, exact: true }).click();
      await page.getByRole("heading", { level: 1, name: ad === "Bu bilgisayar" ? "Bu bilgisayar çalışıyor" : ad, exact: true }).waitFor();
    },
    cagri: (cmd) => page.evaluate((c) => window.__mock.calls.filter((x) => x.cmd === c || x.args?.method === c), cmd),
    bitir: async () => {
      assert.deepEqual(await page.evaluate(() => window.__csp), [], "CSP ihlali");
      assert.deepEqual(sorunlar, [], "konsol hatası");
      await page.close();
    },
  };
}

for (const motor of MOTORLAR) {
  test(motor, async (t) => {
    const browser = await playwright[motor].launch();
    t.after(() => browser.close());

    for (const [palet, kip] of [["m3", "light"], ["m3", "dark"], ["n3", "light"], ["n3", "dark"]]) {
      await t.test(`bölümler ${palet}-${kip}: CSP temiz, taşma ve iç kod yok`, async () => {
        const { page, bolum, bitir } = await ac(browser, { depo: { "hakan.palet": palet, "hakan.kip": kip }, genislik: 720 });
        for (const ad of BOLUMLER) {
          await bolum(ad);
          const metin = await page.evaluate(() => document.body.innerText);
          assert.doesNotMatch(metin, UUID, `${ad}: UUID görünüyor`);
          assert.doesNotMatch(metin, /\b(settings|common|errors)\.[a-z_]+|\{\{/, `${ad}: çevrilmemiş metin`);
          assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `${ad}: yatay taşma`);
          // Playwright WebKit görüntü alırken kendi stilini ekler; önce bakılır.
          assert.deepEqual(await page.evaluate(() => window.__csp.splice(0)), [], `${ad}: CSP ihlali`);
          if (goruntuDir) await page.screenshot({ path: path.join(goruntuDir, `${motor}-${palet}-${kip}-${BOLUMLER.indexOf(ad) + 1}.png`) });
        }
        if (goruntuDir) await page.close();
        else await bitir();
      });
    }

    await t.test("görünüm ve dil hemen değişir, yeniden açılınca kalır", async () => {
      const { page, bolum, bitir } = await ac(browser, { depo: { "hakan.kip": "light" } });
      await bolum("Görünüm ve dil");
      const zemin = () => page.evaluate(() => getComputedStyle(document.querySelector("h1")).color);
      const acik = await zemin();
      await page.getByRole("radio", { name: "Koyu" }).click();
      await page.waitForFunction((o) => getComputedStyle(document.querySelector("h1")).color !== o, acik);
      await page.getByRole("radio", { name: "English" }).click();
      await page.getByRole("heading", { level: 1, name: "Appearance and language" }).waitFor();
      assert.equal(await page.evaluate(() => document.documentElement.lang), "en");
      await page.reload();
      await page.getByRole("heading", { level: 1, name: "This computer is working" }).waitFor();
      assert.notEqual(await zemin(), acik, "koyu kip kalıcı");
      await bitir();
    });

    await t.test("genel: duraklatma kabuktan da gelir, klasör seçilir, çıkış sorar", async () => {
      const { page, cagri, bitir } = await ac(browser);
      await page.evaluate(() => window.__mock.emit("shell://paused", true));
      await page.getByRole("heading", { name: "Klasör izleme duraklatıldı" }).waitFor();
      await page.getByRole("button", { name: "İzlemeye devam et" }).click();
      await page.getByRole("heading", { name: "Bu bilgisayar çalışıyor" }).waitFor();
      assert.equal((await cagri("set_watch_paused")).at(-1).args.paused, false);
      // Taç gerçek durumu gösterir ve eksik olan yere götürür.
      await page.getByRole("button", { name: "Luca: Giriş bekliyor" }).waitFor();
      await page.getByRole("button", { name: "HAKAN: Bağlı" }).waitFor();
      await page.getByRole("button", { name: "Klasör seç" }).click();
      await page.getByText("/home/ofis/Luca indirmeleri").waitFor();
      await page.getByRole("button", { name: "İndirilenler'e dön" }).click();
      await page.getByText("İndirilenler klasörü").waitFor();

      await page.getByRole("button", { name: "Oturumu kapat" }).click();
      const soru = page.getByRole("alertdialog");
      await soru.getByRole("button", { name: "Vazgeç" }).click();
      await soru.waitFor({ state: "hidden" });
      assert.equal((await cagri("auth.logout")).length, 0);
      await page.getByRole("button", { name: "Oturumu kapat" }).click();
      await soru.getByRole("button", { name: "Oturumu kapat" }).click();
      await page.getByRole("heading", { name: "Bu bilgisayar bağlı değil" }).waitFor();
      await bitir();
    });

    await t.test("güncelleme: kanal seçilir, indirme ilerler", async () => {
      const { page, bolum, cagri, bitir } = await ac(browser, {
        hazirla: () => Object.assign(window.__mock.update, { enabled: true, state: "up_to_date", checked_at: new Date().toISOString() }),
      });
      await bolum("Güncellemeler");
      await page.getByRole("combobox", { name: "Kanal" }).click();
      await page.getByRole("option", { name: "Beta (erken erişim)" }).click();
      await page.waitForFunction(() => window.__mock.update.channel === "beta");
      assert.equal((await cagri("update_set_channel")).length, 1);
      await page.evaluate(() => {
        window.__mock.emit("updater://status", { ...window.__mock.update, state: "downloading", available: "0.3.0" });
        window.__mock.emit("updater://progress", { downloaded: 5242880, total: 10485760 });
      });
      await page.getByText("5.0 MB / 10.0 MB").waitFor();
      assert.equal(await page.getByRole("button", { name: "Güncelle ve yeniden başlat" }).isDisabled(), true);
      await bitir();
    });

    await t.test("luca: kaydedilince şifre silinir, elle girişe geçiş sorar", async () => {
      const { page, bolum, cagri, bitir } = await ac(browser);
      await bolum("Luca");
      await page.getByLabel("Müşteri no").fill("12345");
      await page.getByLabel("Kullanıcı adı").fill("ayse");
      const sifre = page.getByRole("textbox", { name: "Şifre" });
      assert.equal(await sifre.getAttribute("type"), "password");
      await sifre.fill("gizli");
      await page.getByRole("button", { name: "Bu bilgisayarda kaydet" }).click();
      await page.getByText("Müşteri no 12345").waitFor();
      await page.getByRole("button", { name: "Bilgileri değiştir" }).click();
      assert.equal(await sifre.inputValue(), "", "şifre ekranda kalmaz");
      assert.deepEqual((await cagri("luca_login_save"))[0].args, { customer: "12345", user: "ayse", password: "gizli" });
      await page.getByRole("radio", { name: "Her seferinde ben gireyim" }).click();
      await page.getByRole("alertdialog").getByRole("button", { name: "Sil" }).click();
      await page.getByText("Müşteri no 12345").waitFor({ state: "hidden" });
      assert.equal((await cagri("luca_login_delete")).length, 1);

      await page.getByRole("switch", { name: "Bu bilgisayar aktarıcı olsun" }).click();
      await page.waitForFunction(() => window.__mock.calls.some((c) => c.cmd === "set_autostart_enabled" && c.args.enabled));
      await bitir();
    });

    await t.test("sgk: onaysız kaydedilmez, kayıt ve silme, ret işareti", async () => {
      const { page, bolum, cagri, bitir } = await ac(browser);
      await bolum("SGK girişleri");
      await page.getByRole("button", { name: "İşyeri ekle" }).click();
      const kaydet = page.getByRole("button", { name: "Bu bilgisayarda kaydet" });
      await page.getByRole("button", { name: /^Mükellef/ }).click();
      await page.getByRole("option", { name: "Zeytin Gıda Ltd. Şti." }).click();
      await page.getByLabel("Sicil no").fill("48");
      await page.getByText("4–8 rakam yazın.").first().waitFor();
      await page.getByLabel("Sicil no").fill("4821");
      await page.getByLabel("İşyeri adı").fill("Merkez");
      await page.getByLabel("Kullanıcı adı").fill("k");
      await page.getByRole("textbox", { name: "Sistem şifresi" }).fill("s1");
      await page.getByRole("textbox", { name: "İşyeri şifresi" }).fill("s2");
      assert.equal(await kaydet.isDisabled(), true, "yetki onayı olmadan kaydedilmez");
      await page.getByRole("checkbox").click();
      await kaydet.click();
      await page.getByText("Merkez, sicil …4821").waitFor();
      assert.equal((await cagri("sgk_login_save"))[0].args.authorized, true);
      await page.getByRole("button", { name: "İşyeri ekle" }).click();
      assert.equal(await page.getByRole("textbox", { name: "Sistem şifresi" }).inputValue(), "", "şifre ekranda kalmaz");
      await page.getByRole("button", { name: "Vazgeç" }).click();

      await page.evaluate((s) => {
        window.__mock.emit("sidecar://event", {
          event: "helper_sgk",
          data: {
            ...s,
            logins: [{ engagement_uuid: window.__mock.sgkLogins[0].engagement_uuid, sicil_suffix: "4821", rejected: true }],
            recent: [
              { taxpayer: "Ahmet Yılmaz", outcome: "failed", reason: "SGK_WRONG_PASSWORD", at: new Date().toISOString() },
              { taxpayer: "Deniz Market", outcome: "failed", reason: "BILINMEYEN_KOD", at: new Date().toISOString() },
            ],
          },
        });
      }, SGK);
      await page.getByText("Şifre kabul edilmedi, güncelleyin").waitFor();
      await page.getByText(/SGK şifreyi kabul etmedi; şifreyi güncelleyin\./).waitFor();
      assert.equal(await page.getByText("BILINMEYEN_KOD").count(), 0);

      await page.getByRole("button", { name: "Sil", exact: true }).click();
      await page.getByRole("alertdialog").getByRole("button", { name: "Sil" }).click();
      await page.getByRole("heading", { name: "Kayıtlı SGK girişi yok" }).waitFor();
      await bitir();
    });

    await t.test("gelişmiş: hizmet düşünce Türkçe hata, yeniden başlatma, e-fatura", async () => {
      const { page, bolum, bitir } = await ac(browser, { hazirla: () => (window.__mock.sidecarProblem = { detail: "exit 1" }) });
      await bolum("Gelişmiş");
      await page.getByRole("button", { name: "Hizmeti dene" }).click();
      const bildirim = page.getByRole("region", { name: "Bildirimler" });
      await bildirim.getByText("HAKAN arka plan hizmeti çalışmıyor;").waitFor();
      await bildirim.getByRole("button", { name: "Bildirimi kapat" }).click();
      await page.getByText(/SIDECAR_DOWN/).waitFor();
      await page.getByRole("button", { name: "Hizmeti yeniden başlat" }).click();
      await page.getByText("Çalışıyor (sürüm 0.2.0)").waitFor();
      await page.evaluate(() => {
        const eski = window.__mock.sidecar;
        window.__mock.sidecar = function (y, p) {
          return y === "ubl.inspect" ? { id: "ABC2026000000012", profile: "TICARIFATURA", type: "SATIS", payable: "1180.5", currency: "TRY" } : eski.call(this, y, p);
        };
        window.__mock.emit("tauri://drag-drop", { paths: ["C:\\Gelen\\fatura.xml"], position: { x: 1, y: 1 } });
      });
      await page.getByText("1.180,50 TRY").waitFor();
      await page.getByText("fatura.xml", { exact: true }).waitFor();
      await bitir();
    });
  });
}
