import { expect, test, type Page } from "@playwright/test";

import {
  addConsentedTaxpayer,
  Api,
  DEMO,
  engagementOf,
  officePath,
  uiLogin,
  uniqueVkn,
} from "./lib";

/**
 * Ay ekranında "Seçilenleri aç" masraf akışı (#1167):
 *
 * - Fotoğraflı masraflar (demo Atlas, Kasım 2026) birlikte açılınca her
 *   kartta fişin görseli görünür.
 * - Belgesi olmayan masraf kartı boş kalmaz: nedenini yazar (elle girildi /
 *   Excel'den geldi) ve ne yapılacağını söyler.
 * - Fişi onaylanmış masrafın kodu kilitli değil, tek tıkla açılır: "Onayı
 *   geri al, kodu değiştir" → kod yazılır → kart yeniden onaylanır.
 * - Excel görünümü karışık ayda (fatura, masraf, Z, banka) ve her tür
 *   sekmesinde hata vermeden açılır.
 *
 * Veri: Atlas yalnız okunur. Yazılanlar her koşuda yeni bir mükellefte
 * (Ekim 2026: elle girilmiş iki masraf, Excel'den bir masraf).
 */
test.describe.configure({ mode: "serial" });

const PERIOD = "2026-10";
const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Ay Masraf ${run} Ltd. Şti.` };
/** Ekran görüntüsü teste eklenir (rapor artefaktında, test çıktı klasöründe). */
async function shot(name: string) {
  const path = test.info().outputPath(name);
  await office.screenshot({ path, fullPage: false });
  await test.info().attach(name, { path, contentType: "image/png" });
}

type Expense = {
  uuid: string;
  account_code?: string | null;
  approval_status: string;
  receipt_number?: string | null;
  has_attachment?: boolean;
  journal?: { uuid: string; status: string } | null;
};

let api: Api;
let office: Page;
let engagement = "";
let pendingExp = "";
let lockedExp = "";
let importedExp = "";

const base = () => `/v1/tenant/engagements/${engagement}`;
const rows = () => office.getByTestId("month-record");
const row = (key: string) =>
  office.locator(`[data-testid="month-record"][data-record="${key}"]`);
const getExpense = async (uuid: string) =>
  api.json<Expense>(await api.get(`${base()}/expenses/${uuid}`));

async function newExpense(no: string) {
  const res = await api.post(`${base()}/expenses`, {
    expense_date: `${PERIOD}-12`,
    vendor_name: `Kirtasiye ${run} ${no}`,
    receipt_number: `MB${run}${no}`,
    receipt_type: "okc_receipt",
    payment_method: "cash",
    vat_lines: [{ tax_rate: "20", tax_base: "100.00", tax_amount: "20.00" }],
  });
  expect(res.status(), await res.text()).toBe(201);
  return (await api.json<Expense>(res)).uuid;
}

/** Seçilen satırlar "Seçilenleri aç" ile açılır; bütün kartlar çizilir. */
async function openStack(keys: string[]) {
  for (const key of keys)
    await row(key).getByTestId("month-record-select").dispatchEvent("click");
  const bar = office.getByTestId("month-selection-bar");
  await expect(bar.getByTestId("month-selected")).toContainText(
    `${keys.length} kayıt seçili`,
  );
  await bar.getByTestId("month-records-open-selected").click();
  const stack = office.getByTestId("month-stack");
  await expect(stack).toBeVisible();
  await expect(stack.getByTestId("month-stack-item")).toHaveCount(keys.length);
  const scroller = stack.getByTestId("month-stack-scroller");
  for (let i = 0; i < 3; i++) {
    await scroller.evaluate((el) => el.scrollTo(0, el.scrollHeight));
    await office.waitForTimeout(200);
  }
  await scroller.evaluate((el) => el.scrollTo(0, 0));
  return stack;
}

test.beforeAll(async ({ browser }) => {
  test.setTimeout(300_000);
  api = await Api.login(DEMO.owner);
  engagement = await addConsentedTaxpayer(browser, api, taxpayer, "aymasraf");

  // Onay bekleyen, elle girilmiş masraf.
  pendingExp = await newExpense("1");

  // Fişi onaylanmış masraf: masraf onayı fişi taslak kurar, fiş onaylanır.
  lockedExp = await newExpense("2");
  const ok = await api.post(`${base()}/expenses/${lockedExp}/approve`, {});
  expect(ok.status(), await ok.text()).toBeLessThan(300);
  const x = await getExpense(lockedExp);
  expect(x.journal?.status).toBe("draft");
  const jr = await api.post(`${base()}/journal-drafts/${x.journal!.uuid}/approve`, {});
  expect(jr.status(), await jr.text()).toBeLessThan(300);
  expect((await getExpense(lockedExp)).journal?.status).toBe("approved");

  // Excel'den gelen masraf.
  const up = await api.upload(`${base()}/expenses/import`, {
    name: `ay-masraf-${run}.csv`,
    mimeType: "text/csv",
    buffer: Buffer.from(
      "Tarih;Satıcı;VKN / TCKN;Fiş No;Açıklama;Kategori;KDV Oranı;KDV;Toplam;Ödeme;Plaka\n" +
        `14.10.2026;Hızlı Kargo A.Ş.;;MX${run};Kargo E2E;;20;30,00;180,00;Nakit;\n`,
      "utf8",
    ),
  });
  expect(up.status(), await up.text()).toBeLessThan(300);
  const list = await api.json<{ items: Expense[] }>(
    await api.get(`${base()}/expenses?limit=50`),
  );
  importedExp = list.items.find((e) => e.receipt_number === `MX${run}`)?.uuid ?? "";
  expect(importedExp, "Excel'den gelen masraf").not.toBe("");

  office = await (await browser.newContext()).newPage();
  await office.setViewportSize({ width: 1440, height: 900 });
  await uiLogin(office, DEMO.owner);
});

test.afterAll(async () => {
  await office?.context().close();
  await api?.dispose();
});

test("fotoğraflı masraflar birlikte açılınca her kartta fişin görseli var", async () => {
  test.setTimeout(120_000);
  const atlas = await engagementOf(api, DEMO.atlas.title);
  await office.goto(officePath(`/engagements/${atlas}/month?period=2026-11&tur=expense`));
  await expect(office.getByTestId("month-records")).toBeVisible();
  const withPhoto = rows().filter({
    has: office.getByTestId("month-record-thumb").locator("img"),
  });
  await expect(withPhoto.first()).toBeVisible({ timeout: 30_000 });
  const keys: string[] = [];
  for (const r of (await withPhoto.all()).slice(0, 3))
    keys.push((await r.getAttribute("data-record"))!);

  const stack = await openStack(keys);
  for (const key of keys) {
    const card = stack.locator(`[data-testid="month-stack-card"][data-record="${key}"]`);
    await card.scrollIntoViewIfNeeded();
    const img = card.getByTestId("month-record-image");
    await expect(img).toBeVisible({ timeout: 30_000 });
    await expect
      .poll(() => img.evaluate((el: HTMLImageElement) => el.naturalWidth))
      .toBeGreaterThan(0);
    await expect(card.getByTestId("month-record-no-document")).toHaveCount(0);
  }
  await shot("1-fotografli-kartlar.png");
  await stack.getByTestId("month-stack-close").click();
});

test("belgesiz masraf nedenini yazar; onaylı fişin kodu tek tıkla açılır ve yeniden onaylanır", async () => {
  test.setTimeout(180_000);
  await office.goto(officePath(`/engagements/${engagement}/month?period=${PERIOD}&tur=expense`));
  await expect(office.getByTestId("month-records")).toBeVisible();
  const keys = [pendingExp, lockedExp, importedExp].map((u) => `expense:${u}`);
  for (const key of keys) await expect(row(key)).toBeVisible();

  const stack = await openStack(keys);
  const card = (uuid: string) =>
    stack.locator(`[data-testid="month-stack-card"][data-record="expense:${uuid}"]`);

  // Belgesi olmayan kartlar: neden ve ne yapılacağı.
  const manual = card(pendingExp).getByTestId("month-record-no-document");
  await expect(manual).toHaveAttribute("data-reason", "DOCUMENT_NONE");
  await expect(manual).toContainText("elle girildi");
  const imported = card(importedExp).getByTestId("month-record-no-document");
  await expect(imported).toContainText("Excel'den aktarıldı");

  // Onay bekleyen masrafın kodu yazılır.
  const pendingInput = card(pendingExp).getByTestId("month-stack-code-input");
  await pendingInput.scrollIntoViewIfNeeded();
  await pendingInput.fill("770.03");
  await pendingInput.press("Tab");
  await expect
    .poll(async () => (await getExpense(pendingExp)).account_code, { timeout: 30_000 })
    .toBe("770.03");

  // Fişi onaylı masraf: kod kilitli ama çıkış yolu var.
  const locked = card(lockedExp);
  await locked.scrollIntoViewIfNeeded();
  await expect(locked.getByTestId("month-stack-code-input")).toHaveCount(0);
  await expect(locked.getByTestId("month-stack-code-locked")).toContainText("Onayı geri alınca");
  await shot("2-belgesiz-ve-kilitli.png");
  await locked.getByTestId("month-stack-code-unlock").click();
  await expect
    .poll(async () => (await getExpense(lockedExp)).journal?.status, { timeout: 30_000 })
    .toBe("draft");
  const input = locked.getByTestId("month-stack-code-input");
  await expect(input).toBeVisible({ timeout: 30_000 });
  await expect(locked.getByTestId("month-stack-code-unlock-error")).toHaveCount(0);
  const next = (await getExpense(lockedExp)).account_code === "770.04" ? "770.05" : "770.04";
  await input.fill(next);
  await input.press("Tab");
  await expect
    .poll(async () => (await getExpense(lockedExp)).account_code, { timeout: 30_000 })
    .toBe(next);
  await expect(locked).not.toHaveAttribute("data-badge", /saving|error/, { timeout: 30_000 });

  // Yeniden onay: fiş onaylı, yeni kodla.
  await locked.getByTestId("month-stack-approve").click();
  await expect(locked).toHaveAttribute("data-badge", "saved", { timeout: 30_000 });
  await expect
    .poll(async () => (await getExpense(lockedExp)).journal?.status, { timeout: 30_000 })
    .toBe("approved");
  await shot("3-kod-degisti-onaylandi.png");
});

test("düzenleme modu (eski Excel adresi) karışık ayda ve her tür sekmesinde hata vermeden açılır", async () => {
  test.setTimeout(120_000);
  const atlas = await engagementOf(api, DEMO.atlas.title);
  const errors = () =>
    office.locator(
      '[data-testid="luca-sheet-error"], [data-testid="month-sheet-error"], [data-testid="month-preview-error"]',
    );
  const failed: string[] = [];
  office.on("response", (r) => {
    if (r.url().includes("/journal-preview") && r.status() >= 400)
      failed.push(`${r.status()} ${r.url()}`);
  });
  for (const [eng, period] of [
    [atlas, "2026-11"],
    [atlas, "2026-10"],
    [engagement, PERIOD],
  ] as const) {
    for (const kind of ["", "sales_invoice", "purchase_invoice", "expense", "z_report", "bank", "other"]) {
      await office.goto(
        officePath(`/engagements/${eng}/month?period=${period}&view=excel${kind ? `&tur=${kind}` : ""}`),
      );
      // Eski Excel adresi düzenleme moduna yönlenir: tablo, türün boş
      // durumu ya da ayın boş durumu (hata değil).
      const ready = office.locator(
        '[data-testid="month-edit-grid"], [data-testid="month-records"], [data-testid="month-kind-empty"], [data-testid="month-empty"], [data-testid="month-preview-error"]',
      );
      await expect(ready.first()).toBeVisible({ timeout: 30_000 });
      await expect(errors(), `${period} ${kind || "tümü"}`).toHaveCount(0);
    }
  }
  expect(failed).toEqual([]);
  await office.goto(officePath(`/engagements/${atlas}/month?period=2026-11&view=excel`));
  await expect(office).toHaveURL(/duzen=1/);
  await expect(office.getByTestId("month-edit-grid")).toBeVisible({ timeout: 30_000 });
  await shot("4-excel-atlas-kasim.png");
});
