import { spawn, type ChildProcessWithoutNullStreams } from "node:child_process";
import { mkdirSync, mkdtempSync, readdirSync, readFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";

import { expect, test, type Page } from "@playwright/test";

/**
 * Rakip karşılaştırma ve karar sayfası (#947). Uygulama ortamına (e2e-up)
 * ihtiyaç duymaz: scripts/karar-sayfasi/sunucu.py'yi kendisi başlatır
 * (127.0.0.1, boş kapı, tarayıcı açmadan, issue yorumu göndermeden) ve
 * karar dosyasını geçici bir dizine yazdırır.
 *
 * Ekran görüntüleri (masaüstü ve 375 px telefon, açık ve koyu) KARAR_EKRAN_DIZINI
 * (varsayılan e2e/test-results-karar) altına yazılır; CI bunu
 * "karar-sayfasi-ekran" artefaktı olarak yükler (.github/workflows/karar-sayfasi.yml).
 */
test.describe.configure({ mode: "serial" });

const KOK = path.resolve(__dirname, "..", "..");
const EKRAN = process.env.KARAR_EKRAN_DIZINI ?? path.resolve(__dirname, "..", "test-results-karar");
const PYTHON = process.env.PYTHON ?? "python3";

let sunucu: ChildProcessWithoutNullStreams | undefined;
let adres = "";
let kararDizini = "";

test.beforeAll(async () => {
  mkdirSync(EKRAN, { recursive: true });
  kararDizini = mkdtempSync(path.join(os.tmpdir(), "karar-sayfasi-"));
  sunucu = spawn(
    PYTHON,
    ["-I", path.join(KOK, "scripts", "karar-sayfasi", "sunucu.py"), "--tarayici-acma", "--yorum-yok", "--kararlar-dizini", kararDizini],
    { cwd: KOK, stdio: ["pipe", "pipe", "pipe"] },
  );
  sunucu.stderr.on("data", (d: Buffer) => process.stderr.write(d));
  adres = await new Promise<string>((coz, reddet) => {
    let tampon = "";
    const zaman = setTimeout(() => reddet(new Error("karar sayfası sunucusu 20 sn içinde açılmadı")), 20_000);
    sunucu!.stdout.on("data", (d: Buffer) => {
      tampon += d.toString("utf8");
      const m = /KARAR_SAYFASI_URL=(\S+)/.exec(tampon);
      if (m) {
        clearTimeout(zaman);
        coz(m[1]);
      }
    });
    sunucu!.on("exit", (kod) => {
      clearTimeout(zaman);
      reddet(new Error(`sunucu kapandı (${kod})`));
    });
  });
  expect(adres).toMatch(/^http:\/\/127\.0\.0\.1:\d+\/$/);
});

test.afterAll(() => {
  sunucu?.kill();
});

async function ac(page: Page) {
  page.on("pageerror", (e) => console.error("sayfa hatası:", e.message));
  await page.goto(adres);
  await expect(page.locator("#yukleme-hatasi")).toBeHidden();
  await expect(page.locator("body[data-hazir='1']")).toBeAttached();
}

test("giriş: 5 rakip logoyla, matris HAKAN dahil, hücre açıklaması ve filtreler", async ({ page }) => {
  await ac(page);
  await expect(page.locator("#rakipler article.rakip")).toHaveCount(6);
  const logolar = page.locator("#rakipler img[data-logo]");
  await expect(logolar).toHaveCount(5);
  const yuklenen = await logolar.evaluateAll((imgs) =>
    Promise.all(
      (imgs as HTMLImageElement[]).map((i) =>
        i.complete ? i.naturalWidth : new Promise<number>((r) => i.addEventListener("load", () => r(i.naturalWidth), { once: true })),
      ),
    ),
  );
  expect(yuklenen.every((w) => w > 0)).toBe(true);

  const matris = page.locator("#matris");
  await expect(matris.locator("thead th")).toHaveCount(7);
  await expect(matris.locator("thead")).toContainText("HAKAN");

  const hucre = matris.locator("tbody button.hucre").first();
  await hucre.click();
  await expect(hucre).toHaveAttribute("aria-expanded", "true");
  await expect(page.locator("#hucre-aciklama")).toBeVisible();

  const satirlar = matris.locator("tbody tr[data-grup-satir]");
  const toplam = await satirlar.count();
  await page.getByLabel("Yalnız HAKAN'da olmayanlar").check();
  const gorunen = await matris.locator("tbody tr[data-grup-satir]:not([hidden])").count();
  expect(gorunen).toBeGreaterThan(0);
  expect(gorunen).toBeLessThan(toplam);
  await page.getByLabel("Yalnız riskli olanlar").check();
  await page.getByLabel("Yalnız HAKAN'da olmayanlar").uncheck();
  const riskli = await matris.locator("tbody tr[data-grup-satir]:not([hidden])").count();
  expect(riskli).toBeLessThan(toplam);
  await expect(page.locator("#guclu-zayif article")).toHaveCount(5);
});

test("sunucu: oturumsuz ve şemaya uymayan gönderim reddedilir", async ({ page, request }) => {
  await ac(page);
  const oturum = await page.locator('meta[name="karar-oturum"]').getAttribute("content");
  expect(oturum && oturum.length > 10).toBe(true);
  const url = new URL("api/kararlar", adres).toString();
  const oturumsuz = await request.post(url, { data: { surum: 1 } });
  expect(oturumsuz.status()).toBe(403);
  const kotu = await request.post(url, {
    data: { surum: 1, kartlar: {}, sira: [], captcha: {}, ozet: "x", dosya: "../../x.json" },
    headers: { "X-Karar-Oturum": oturum!, Origin: new URL(adres).origin },
  });
  expect(kotu.status()).toBe(400);
  expect(readdirSync(kararDizini)).toHaveLength(0);
});

test("kararlar: seçim, not, sıralama, kalıcılık, gönderim ve ekran görüntüleri", async ({ page }) => {
  await ac(page);
  await page.evaluate(() => window.localStorage.clear());
  await ac(page);

  for (const id of ["k938", "k958", "k948"]) {
    await page.locator(`input[name="k-${id}"][value="simdi"]`).check();
  }
  await page.locator('input[name="k-x-port"][value="hayir"]').check();
  await page.locator('input[name="k-k937"][value="gorusme"]').check();
  await page.locator("#not-k938").fill("Önce bu başlasın.");

  const sira = page.locator("#sira li");
  await expect(sira).toHaveCount(3);
  await expect(sira.first()).toContainText("Ofis Yardımcısı");
  await sira.first().getByRole("button", { name: /aşağı taşı/ }).click();
  await expect(sira.first()).toContainText("Luca QR Fatura");
  await expect(sira.nth(1)).toContainText("Ofis Yardımcısı");
  // Odak taşınan düğmede kalır; klavyeyle bir kez daha aşağı.
  await page.keyboard.press("Enter");
  await expect(sira.nth(2)).toContainText("Ofis Yardımcısı");
  await sira.nth(2).getByRole("button", { name: /yukarı taşı/ }).click();
  await expect(sira.nth(1)).toContainText("Ofis Yardımcısı");

  await page.locator('input[name="captcha"][value="b"]').check();
  await expect(page.locator("#captcha-portal")).toBeVisible();
  await page.locator('input[name="captcha-portal"][value="gib"]').check();
  await expect(page.locator("#belge")).toContainText("Hukuki görüş değildir");

  // Sayfa kapanıp açılınca seçimler kaybolmaz.
  await ac(page);
  await expect(page.locator('input[name="k-k958"][value="simdi"]')).toBeChecked();
  await expect(page.locator("#not-k938")).toHaveValue("Önce bu başlasın.");
  await expect(page.locator("#sira li").first()).toContainText("Luca QR Fatura");
  await expect(page.locator('input[name="captcha-portal"][value="gib"]')).toBeChecked();
  await expect(page.locator("#ilerleme-metin")).toContainText("6 /");

  await page.screenshot({ path: path.join(EKRAN, "masaustu.png"), fullPage: true });
  await page.emulateMedia({ colorScheme: "dark" });
  await page.screenshot({ path: path.join(EKRAN, "masaustu-koyu.png"), fullPage: true });
  await page.emulateMedia({ colorScheme: "light" });

  await page.locator("#gonder").click();
  const sonuc = page.locator("#gonder-sonuc");
  await expect(sonuc).toContainText("Kararlar kaydedildi");
  await expect(sonuc).toContainText("Yorum gönderimi bu çalıştırmada kapalı");
  await expect(page.locator("#kopyala")).toHaveClass(/vurgulu/);

  const dosyalar = readdirSync(kararDizini);
  expect(dosyalar).toHaveLength(1);
  expect(dosyalar[0]).toMatch(/^rakip-uzantilar-\d{4}-\d{2}-\d{2}\.json$/);
  const kayit = JSON.parse(readFileSync(path.join(kararDizini, dosyalar[0]), "utf8"));
  expect(kayit.issue).toBe(947);
  expect(kayit.sira).toEqual(["k958", "k938", "k948"]);
  expect(kayit.kartlar["x-port"].secim).toBe("hayir");
  expect(kayit.captcha).toMatchObject({ secim: "b", portal: "gib" });
  expect(kayit.ozet).toContain("1. Luca QR Fatura ekranına fatura aktarımı (#958)");
  expect(kayit.ozet).toContain("Önce bu başlasın.");

  const [indirilen] = await Promise.all([page.waitForEvent("download"), page.locator("#indir").click()]);
  expect(indirilen.suggestedFilename()).toMatch(/^rakip-uzantilar-\d{4}-\d{2}-\d{2}\.json$/);

  await page.locator("#kopyala").click();
  await expect(sonuc).toContainText(/kopyala/i);

  // Telefon genişliği: yatay kaydırma yok, sabit menü görünür.
  await page.setViewportSize({ width: 375, height: 812 });
  await ac(page);
  const genislik = await page.evaluate(() => document.documentElement.scrollWidth);
  expect(genislik).toBeLessThanOrEqual(375);
  await expect(page.locator("header.ust")).toBeVisible();
  await page.screenshot({ path: path.join(EKRAN, "telefon-375.png"), fullPage: true });
  await page.emulateMedia({ colorScheme: "dark" });
  await page.screenshot({ path: path.join(EKRAN, "telefon-375-koyu.png"), fullPage: true });
});
