import { randomUUID } from "node:crypto";
import { mkdirSync, readFileSync } from "node:fs";
import path from "node:path";

import { expect, test, type Locator, type Page } from "@playwright/test";

import { addConsentedTaxpayer, Api, DEMO, deriveUbl, officePath, setOfficePeriod, uiLogin, uniqueVkn } from "./lib";

/**
 * HAKAN Asistan (#1167): tek sohbete karışık dosya bırakılır; her dosya
 * tanınır ve doğru mükellefin doğru ayına kaydedilir. Yapay zekâ anahtarı
 * yok (CI): yanıtlar kurallarla verilir.
 *
 * Veri: demo ofisinde bu dosyanın eklediği yeni bir mükellef (kendi banka
 * hesabıyla), Mart 2025. Demo mükelleflerine (Atlas) dokunulmaz: duman
 * testi Atlas'ın UBL yüklemelerini sayar.
 * Fotoğrafın ayı okunan tarihten gelir (CI'de okuma yok, başlıkta ay yok).
 * Her koşu benzersiz dosya üretir (fotoğrafa rastgele kuyruk, ekstreye
 * benzersiz referans, e-faturaya yeni ETTN); tekrar koşu "zaten yüklü" olmaz.
 * Sohbet kullanıcı başına tutulduğu için dosyadaki testler sırayla koşar.
 *
 *   npx playwright test asistan              (akış)
 *   npx playwright test --grep @demo asistan (görüntüler: e2e/demo-luca/asistan/)
 */
test.describe.configure({ mode: "serial" });

const PERIOD = "2025-03";
const OUT = path.resolve(__dirname, "..", "demo-luca", "asistan");
const PHOTO = readFileSync(path.resolve(__dirname, "..", "..", "frontend", "public", "yardim", "img", "mukellef-fisler.jpg"));

type FilePayload = { name: string; mimeType: string; buffer: Buffer };

let eng = "";
const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Kardelen Gıda ${run} Ticaret A.Ş.` };
const SHORT = `Kardelen Gıda ${run}`;

/** Geçerli denetim haneli rastgele bir TR IBAN'ı (Ziraat banka kodu). */
function iban(): string {
  const bban = "000100" + Array.from({ length: 16 }, () => Math.floor(Math.random() * 10)).join("");
  const check = 98n - (BigInt(bban + "292700") % 97n);
  return `TR${check.toString().padStart(2, "0")}${bban}`;
}
const IBAN = iban();

/** Gerçek bir JPEG; sona eklenen rastgele bayt onu her koşuda yeni kılar. */
function photo(name: string): FilePayload {
  return { name, mimeType: "image/jpeg", buffer: Buffer.concat([PHOTO, Buffer.from(randomUUID())]) };
}

/** Mükellefin IBAN'ına Mart 2025 MT940 ekstresi (benzersiz referans). */
function statement(): FilePayload {
  const ref = randomUUID().slice(0, 8).toUpperCase();
  const amount = (1000 + Math.floor(Math.random() * 9000)).toString();
  const body = [
    `:20:AS${ref}`,
    `:25:${IBAN}`,
    ":28C:1/1",
    ":60F:C250301TRY1000,00",
    `:61:2503050305C${amount},00NTRFNONREF//A${ref}`,
    `:86:EFT GELEN ASISTAN ${ref}`,
    `:62F:C250305TRY${1000 + Number(amount)},00`,
    "",
  ].join("\n");
  return { name: `ekstre-${ref}.sta`, mimeType: "text/plain", buffer: Buffer.from(body, "utf8") };
}

/** Mükellefin satış e-faturası (demo UBL'inden), yeni ETTN ile Mart 2025 tarihli. */
function eInvoice(): FilePayload {
  const f = deriveUbl("atlas-01-temel-satis.xml", taxpayer.vkn, taxpayer.title);
  const xml = f.buffer.toString("utf8").split("2026-10-").join(`${PERIOD}-`);
  return { ...f, name: `efatura-${run}.xml`, buffer: Buffer.from(xml, "utf8") };
}

const CRC = (() => {
  const t = new Uint32Array(256);
  for (let n = 0; n < 256; n++) {
    let c = n;
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    t[n] = c >>> 0;
  }
  return t;
})();

function crc32(b: Buffer) {
  let c = 0xffffffff;
  for (const x of b) c = CRC[(c ^ x) & 0xff]! ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
}

/** Sıkıştırmasız (stored) en küçük ZIP. */
function zip(name: string, files: FilePayload[]): FilePayload {
  const locals: Buffer[] = [];
  const central: Buffer[] = [];
  let offset = 0;
  for (const f of files) {
    const fn = Buffer.from(f.name, "utf8");
    const crc = crc32(f.buffer);
    const lh = Buffer.alloc(30);
    lh.writeUInt32LE(0x04034b50, 0);
    lh.writeUInt16LE(20, 4);
    lh.writeUInt16LE(0x0800, 6);
    lh.writeUInt32LE(crc, 14);
    lh.writeUInt32LE(f.buffer.length, 18);
    lh.writeUInt32LE(f.buffer.length, 22);
    lh.writeUInt16LE(fn.length, 26);
    locals.push(lh, fn, f.buffer);
    const ch = Buffer.alloc(46);
    ch.writeUInt32LE(0x02014b50, 0);
    ch.writeUInt16LE(20, 4);
    ch.writeUInt16LE(20, 6);
    ch.writeUInt16LE(0x0800, 8);
    ch.writeUInt32LE(crc, 16);
    ch.writeUInt32LE(f.buffer.length, 20);
    ch.writeUInt32LE(f.buffer.length, 24);
    ch.writeUInt16LE(fn.length, 28);
    ch.writeUInt32LE(offset, 42);
    central.push(ch, fn);
    offset += 30 + fn.length + f.buffer.length;
  }
  const cd = Buffer.concat(central);
  const end = Buffer.alloc(22);
  end.writeUInt32LE(0x06054b50, 0);
  end.writeUInt16LE(files.length, 8);
  end.writeUInt16LE(files.length, 10);
  end.writeUInt32LE(cd.length, 12);
  end.writeUInt32LE(offset, 16);
  return { name, mimeType: "application/zip", buffer: Buffer.concat([...locals, cd, end]) };
}

/** Karışık paket: Z, masraf, ekstre, e-fatura, ZIP (e-fatura + akaryakıt), tanınmayan dosya. */
function batch(sta: FilePayload = statement()): FilePayload[] {
  return [
    photo("z-raporu.jpg"),
    photo("masraf-fisi.jpg"),
    sta,
    eInvoice(),
    zip(`belgeler-${run}.zip`, [{ ...eInvoice(), name: `zip-fatura-${run}.xml` }, photo("akaryakit-fisi.jpg")]),
    { name: "notlar.txt", mimeType: "text/plain", buffer: Buffer.from(`Toplantı notları ${randomUUID()}\n`, "utf8") },
  ];
}

const monthUrl = () => officePath(`/engagements/${eng}/month?period=${PERIOD}`);

async function openDrawer(page: Page): Promise<Locator> {
  // Telefonda üst çubukta düğme yok (üç ikon kuralı): kısayol aynı çekmeceyi açar.
  const button = page.getByTestId("asistan-open");
  if (await button.isVisible()) await button.click();
  else await page.keyboard.press("Control+i");
  const drawer = page.getByTestId("asistan-drawer");
  await expect(drawer).toBeVisible();
  return drawer;
}

/** Önceki koşunun sohbeti varsa yenisine geçer. */
async function freshChat(scope: Locator) {
  await expect(scope.getByTestId("asistan-log")).toBeVisible();
  const reset = scope.getByRole("button", { name: "Yeni sohbet" });
  // Kayıtlı sohbet yüklenene kadar kısa bekleme.
  await scope.page().waitForTimeout(800);
  if (await reset.isVisible()) await reset.click();
  await expect(scope.getByText("Mükelleften gelen dosyaları buraya bırakın")).toBeVisible();
}

function fileCard(scope: Locator, name: string) {
  return scope.getByTestId("asistan-file").filter({ hasText: name });
}

async function dropBatch(scope: Locator, sta?: FilePayload) {
  await scope.getByTestId("asistan-file-input").setInputFiles(batch(sta));
  // 6 dosya, ZIP iki dosya açar: 7 kart; özet en sonda.
  await expect(scope.getByTestId("asistan-file")).toHaveCount(7, { timeout: 60_000 });
  await expect(scope.getByTestId("asistan-upload")).toHaveCount(0, { timeout: 60_000 });
  await expect(scope.getByTestId("asistan-answer").filter({ hasText: "tanınmadı" })).toBeVisible({ timeout: 20_000 });
}

test.beforeAll(async ({ browser }) => {
  test.setTimeout(240_000);
  const api = await Api.login(DEMO.owner);
  try {
    eng = await addConsentedTaxpayer(browser, api, taxpayer, "asistan");
    const box = await api.post(`/v1/tenant/engagements/${eng}/cash-boxes`, { iban: IBAN, name: "Ziraat TL" });
    expect(box.status(), await box.text()).toBeLessThan(300);
  } finally {
    await api.dispose();
  }
});

test.describe("asistan", () => {
  test("karışık paket: her dosya yerine; tanınmayan tek soruyla", async ({ page }) => {
    test.setTimeout(180_000);
    await uiLogin(page, DEMO.owner);
    await page.goto(monthUrl());
    const drawer = await openDrawer(page);
    await expect(drawer.getByText(`${SHORT} · Mart 2025`)).toBeVisible();
    await freshChat(drawer);
    const sta = statement();
    await dropBatch(drawer, sta);

    await expect(fileCard(drawer, "z-raporu.jpg")).toContainText(`Z raporu · ${SHORT}`);
    await expect(fileCard(drawer, "masraf-fisi.jpg")).toContainText(`Masraf fişi · ${SHORT}`);
    await expect(fileCard(drawer, "akaryakit-fisi.jpg")).toContainText(`Akaryakıt fişi · ${SHORT}`);
    await expect(fileCard(drawer, sta.name)).toContainText(`Banka ekstresi · ${SHORT} · Mart 2025`);
    await expect(fileCard(drawer, `efatura-${run}.xml`)).toContainText(`e-Fatura · ${SHORT} · Mart 2025`);
    await expect(fileCard(drawer, `efatura-${run}.xml`)).toHaveAttribute("data-state", "imported");
    await expect(fileCard(drawer, `zip-fatura-${run}.xml`)).toContainText(`e-Fatura · ${SHORT}`);
    // Her kaydedilen kartın tek bir sonraki adımı var.
    await expect(fileCard(drawer, "z-raporu.jpg").getByRole("link")).toHaveCount(1);

    // Tanınmayan dosya: kısa soru ve düğmeler.
    const unknown = fileCard(drawer, "notlar.txt");
    await expect(unknown).toHaveAttribute("data-state", "needs_match");
    await expect(unknown.getByText("Bu dosya ne?")).toBeVisible();
    await unknown.getByRole("button", { name: "Yok say" }).click();
    await expect(unknown).toHaveAttribute("data-state", "dismissed");

    // Aynı ekstre yeniden (başka adla): yazılmaz; kart ilk yüklemeyi
    // gösterir, "zaten yüklenmiş" der ve bağlantısını verir.
    await drawer.getByTestId("asistan-file-input").setInputFiles({ ...sta, name: "ekstre-tekrar.sta" });
    const dup = drawer.locator('[data-testid="asistan-file"][data-state="duplicate"]');
    await expect(dup).toHaveAttribute("data-state", "duplicate", { timeout: 30_000 });
    await expect(dup).toContainText("zaten yüklenmiş");
    await expect(dup.getByRole("link")).toHaveCount(1);

    // Karttaki bağlantı ay ekranına götürür.
    await fileCard(drawer, sta.name).first().getByRole("link").click();
    await expect(page).toHaveURL(new RegExp(`/engagements/${eng}/`));
  });

  test("eşleşmeyen dosya: mükellef sorulur, cevapla kaydedilir", async ({ page }) => {
    test.setTimeout(120_000);
    await uiLogin(page, DEMO.owner);
    await setOfficePeriod(page, PERIOD);
    await page.goto(officePath("/copilot"));
    const chat = page.locator("[data-asistan-page]");
    await expect(chat.getByRole("heading", { name: "HAKAN Asistan" })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Sıradaki iş" })).toBeVisible();
    await freshChat(chat);

    await chat.getByTestId("asistan-file-input").setInputFiles(photo(`IMG_${run}.jpg`));
    const card = fileCard(chat, `IMG_${run}.jpg`);
    await expect(card).toHaveAttribute("data-state", "needs_match", { timeout: 30_000 });
    // Fotoğraf olduğu belli (fiş); adında ne tür ne VKN var, sohbet de ofis
    // geneli: tek soru, hangi mükellef.
    await expect(card.getByText("Hangi mükellefin?")).toBeVisible();
    await card.getByRole("textbox", { name: "Mükellef ara" }).fill(SHORT);
    await card.getByRole("button", { name: new RegExp(SHORT) }).first().click();
    const month = card.getByText("Hangi ay?");
    if (await month.isVisible().catch(() => false)) {
      await card.getByRole("button", { name: "Ay" }).click();
      await page.getByRole("button", { name: /Mart/ }).first().click();
      await card.getByRole("button", { name: "Bu aya kaydet" }).click();
    }
    await expect(card).toHaveAttribute("data-state", "imported", { timeout: 30_000 });
    await expect(card).toContainText(`Fiş · ${SHORT}`);
    await expect(card.getByRole("link")).toHaveCount(1);
  });

  test("onay kartı: onaylanmadan hiçbir şey değişmez", async ({ page }) => {
    test.setTimeout(120_000);
    const api = await Api.login(DEMO.owner);
    for (let i = 0; i < 2; i++) {
      const res = await api.post(`/v1/tenant/engagements/${eng}/expenses`, {
        expense_date: `${PERIOD}-1${i}`,
        vendor_name: `Asistan Tedarikci ${run} ${i}`,
        receipt_number: `AS${run}${i}`,
        receipt_type: "okc_receipt",
        payment_method: "cash",
        vat_lines: [{ tax_rate: "20", tax_base: "100.00", tax_amount: "20.00" }],
      });
      expect(res.status(), await res.text()).toBe(201);
    }
    await api.dispose();

    await uiLogin(page, DEMO.owner);
    await page.goto(monthUrl());
    await page.keyboard.press("Control+i");
    const drawer = page.getByTestId("asistan-drawer");
    await expect(drawer).toBeVisible();
    await freshChat(drawer);

    const input = drawer.getByRole("textbox", { name: "Asistana mesaj" });
    await input.fill("Bu ayın masraflarını 770.01 hesabına kodla");
    await input.press("Enter");
    const action = drawer.getByTestId("asistan-action");
    await expect(action).toHaveAttribute("data-status", "pending", { timeout: 30_000 });
    await expect(action).toContainText(`Asistan Tedarikci ${run}`);
    // Vazgeç değil, onay: tek açık birincil düğme.
    await action.getByRole("button").first().click();
    await expect(action).toHaveAttribute("data-status", "done", { timeout: 30_000 });
    await expect(action.getByRole("button")).toHaveCount(0);
  });
});

async function settle(page: Page) {
  await page.waitForLoadState("networkidle").catch(() => undefined);
  await page.evaluate(() => document.fonts.ready);
  await page.waitForTimeout(500);
}

async function shot(page: Page, name: string, fullPage = false) {
  await settle(page);
  mkdirSync(OUT, { recursive: true });
  await page.screenshot({ path: path.join(OUT, `${name}.png`), fullPage });
}

for (const width of [1440, 390]) {
  for (const mode of ["light", "dark"] as const) {
    test(`@demo asistan ${width} ${mode}`, async ({ page }) => {
      test.setTimeout(180_000);
      await page.setViewportSize({ width, height: width === 390 ? 844 : 900 });
      await uiLogin(page, DEMO.owner);
      await page.evaluate((m) => {
        localStorage.setItem("app.palette", "m3");
        localStorage.setItem("app.theme", m);
      }, mode);
      const tag = `${width}-${mode}`;

      await page.goto(monthUrl());
      const drawer = await openDrawer(page);
      await freshChat(drawer);
      await shot(page, `01-bos-${tag}`);

      await dropBatch(drawer);
      await shot(page, `02-dosyalar-${tag}`);

      const unknown = fileCard(drawer, "notlar.txt");
      await unknown.scrollIntoViewIfNeeded();
      await shot(page, `03-soru-${tag}`);
      await unknown.getByRole("button", { name: "Yok say" }).click();

      const input = drawer.getByRole("textbox", { name: "Asistana mesaj" });
      await input.fill("Bu ayın durumu ne?");
      await input.press("Enter");
      await expect(drawer.getByTestId("asistan-answer").last()).toContainText(SHORT, { timeout: 30_000 });
      await shot(page, `04-yanit-${tag}`);

      await page.goto(officePath("/copilot"));
      await expect(page.locator("[data-asistan-page]").getByTestId("asistan-file").first()).toBeVisible();
      await shot(page, `05-tam-ekran-${tag}`);
    });
  }
}
