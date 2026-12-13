import { readFileSync } from "node:fs";

import { expect, test, type Page } from "@playwright/test";

import {
  addConsentedTaxpayer,
  Api,
  DEMO,
  deriveUbl,
  officePath,
  uiLogin,
  uniqueVkn,
  waitForUploads,
} from "./lib";

/**
 * Ay ekranında "Seçilenleri aç" (#1167): Kayıtlar görünümünde farklı
 * türlerden kayıtlar seçilir (satış faturası, masraf fişi, Z raporları,
 * banka hareketi) ve tek pencerede alt alta açılır; her tür kendi kartıyla.
 * Masraf kartında hesap kodu değiştirilir (kutudan çıkınca kaydedilir),
 * Z raporu kartı düğmeyle, banka kartı Ctrl+S ile, satış faturası kartı
 * listedeki gibi (öneriler, fiş kurulur ve onaylanır) onaylanır; sayaç
 * "x/y kaydedildi". Pencere kapanınca listede durumlar güncel.
 *
 * Veri: her koşuda yeni bir mükellef; Ekim 2026'ya bir satış faturası
 * (hesap önerileriyle), bir masraf fişi, Z numarası atlayan iki Z raporu
 * ve Ziraat ekstresi (eşleştirme + karşı hesap önerisi).
 */
test.describe.configure({ mode: "serial" });

const PERIOD = "2026-10";
const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Ay Coklu ${run} Ltd. Şti.` };
const okc = `TR${run}`;
const receiptNo = `MC${run}`;

let api: Api;
let office: Page;
let engagement = "";
let expense = "";
let targetCode = "770.01";

const base = () => `/v1/tenant/engagements/${engagement}`;
const monthUrl = () => officePath(`/engagements/${engagement}/month?period=${PERIOD}`);
const rows = () => office.getByTestId("month-record");
const row = (key: string) => office.locator(`[data-testid="month-record"][data-record="${key}"]`);

test.beforeAll(async ({ browser }) => {
  test.setTimeout(300_000);
  api = await Api.login(DEMO.owner);
  engagement = await addConsentedTaxpayer(browser, api, taxpayer, "aycok");

  // Satış faturası (hesap önerileriyle).
  const up = await api.upload(
    `${base()}/ubl-uploads`,
    deriveUbl("atlas-02-ticari-satis.xml", taxpayer.vkn, taxpayer.title),
  );
  expect(up.status(), await up.text()).toBeLessThan(300);
  await waitForUploads(api, engagement, 1);
  const invoices = await api.json<{ items: { uuid: string }[] }>(await api.get(`${base()}/invoices?limit=10`));
  expect(invoices.items).toHaveLength(1);
  const sug = await api.post(`${base()}/invoices/${invoices.items[0].uuid}/account-suggestions`, {});
  expect(sug.status(), await sug.text()).toBeLessThan(500);

  // Masraf fişi (elle girilmiş, onay bekliyor).
  const created = await api.post(`${base()}/expenses`, {
    expense_date: `${PERIOD}-12`,
    vendor_name: `Kirtasiye ${run}`,
    receipt_number: receiptNo,
    receipt_type: "okc_receipt",
    payment_method: "cash",
    vat_lines: [{ tax_rate: "20", tax_base: "100.00", tax_amount: "20.00" }],
  });
  expect(created.status(), await created.text()).toBe(201);
  const x = await api.json<{ uuid: string; account_code?: string | null }>(created);
  expense = x.uuid;
  targetCode = x.account_code === "770.01" ? "770.02" : "770.01";

  // Z raporları: aynı ÖKC, Z numarası atlıyor (biri uyarılı).
  const imp = await api.upload(`${base()}/retail-sales/import`, {
    name: `z-coklu-${run}.csv`,
    mimeType: "text/csv",
    buffer: Buffer.from(
      "Tarih;ÖKC Seri No;Z No;Nakit;Kart;%20 Matrah;%20 KDV;Toplam\n" +
        `10.10.2026;${okc};0101;600,00;600,00;1000,00;200,00;1200,00\n` +
        `11.10.2026;${okc};0103;300,00;300,00;500,00;100,00;600,00\n`,
      "utf8",
    ),
  });
  expect(imp.status(), await imp.text()).toBeLessThan(300);

  // Banka: ekstre, eşleştirme, karşı hesap önerisi.
  await api.json(await api.post(`${base()}/cash-boxes`, { iban: "TR76 0001 0005 1978 6457 8413 26", name: "Ziraat TL" }));
  await api.json(
    await api.upload(`${base()}/bank-statements`, {
      name: "atlas-ziraat-2026-10.sta",
      mimeType: "text/plain",
      buffer: readFileSync("fixtures/atlas-ziraat-2026-10.sta"),
    }),
  );
  await api.json(await api.post(`${base()}/bank-matching?period=${PERIOD}`));
  await api.json(await api.post(`${base()}/bank-postings/suggest`, { period: PERIOD }));

  office = await (await browser.newContext()).newPage();
  await office.setViewportSize({ width: 1440, height: 900 });
  await uiLogin(office, DEMO.owner);
});

test.afterAll(async () => {
  await office?.context().close();
  await api?.dispose();
});

test("karışık seçim tek pencerede açılır; masraf kodu değişir, Z ve banka onaylanır", async () => {
  test.setTimeout(180_000);
  await office.goto(monthUrl());
  await expect(office.getByTestId("month-records")).toBeVisible();
  await office.getByTestId("month-tab-all").click();

  // Seçim: satış faturası, masraf, iki Z raporu, önerili bir banka hareketi.
  const invoiceRow = rows().and(office.locator('[data-kind="sales_invoice"]')).first();
  await expect(invoiceRow).toBeVisible();
  const invoiceKey = (await invoiceRow.getAttribute("data-record"))!;
  const zRows = rows().and(office.locator('[data-kind="z_report"]'));
  await expect(zRows).toHaveCount(2);
  const zGap = zRows.filter({ has: office.getByTestId("month-record-warning") });
  await expect(zGap).toHaveCount(1);
  const zGapKey = (await zGap.getAttribute("data-record"))!;
  const zOk = zRows.filter({ hasNot: office.getByTestId("month-record-warning") });
  const zOkKey = (await zOk.getAttribute("data-record"))!;
  const bankRow = rows()
    .and(office.locator('[data-kind="bank"]'))
    .filter({ has: office.getByTestId("month-record-confidence"), hasNot: office.getByTestId("month-record-warning") })
    .first();
  await expect(bankRow).toBeVisible();
  const bankKey = (await bankRow.getAttribute("data-record"))!;
  const expenseKey = `expense:${expense}`;
  await expect(row(expenseKey)).toBeVisible();

  // Yapışkan seçim çubuğu alttaki satırları örtebilir: tıklama olayı doğrudan.
  for (const key of [invoiceKey, expenseKey, zGapKey, zOkKey, bankKey])
    await row(key).getByTestId("month-record-select").dispatchEvent("click");
  const bar = office.getByTestId("month-selection-bar");
  await expect(bar.getByTestId("month-selected")).toContainText("5 kayıt seçili");

  // Seçilenleri aç: kayıtlar alt alta, her tür kendi kartıyla.
  await bar.getByTestId("month-records-open-selected").click();
  const stack = office.getByTestId("month-stack");
  await expect(stack).toBeVisible();
  await expect(stack.getByRole("heading", { name: "Seçilen kayıtlar (5)" })).toBeVisible();
  await expect(stack.getByTestId("month-stack-item")).toHaveCount(5);
  // Kartlar görünür oldukça çizilir: bütün kartlar için sona kadar kaydırılır.
  const scroller = stack.getByTestId("month-stack-scroller");
  for (let i = 0; i < 4; i++) {
    await scroller.evaluate((el) => el.scrollTo(0, el.scrollHeight));
    await office.waitForTimeout(200);
  }
  await expect(stack.getByTestId("invoice-stack-card")).toHaveCount(1);
  await expect(stack.getByTestId("month-stack-card")).toHaveCount(4);
  await expect(stack.getByTestId("month-stack-counter")).toContainText("kaydedildi");

  const card = (key: string) => stack.locator(`[data-testid="month-stack-card"][data-record="${key}"]`);

  // Uyarılı Z raporunun uyarısı kartında; kodu fiş ayarlarından (salt okunur).
  await expect(card(zGapKey).getByTestId("month-stack-warnings")).toContainText("Z numarası");
  await expect(card(zOkKey).getByTestId("month-stack-code-hint")).toBeVisible();
  await expect(card(zOkKey).getByTestId("month-stack-code-input")).toHaveCount(0);

  // Masraf kartı: kod yazılır, kutudan çıkınca kaydedilir.
  const exp = card(expenseKey);
  const input = exp.getByTestId("month-stack-code-input");
  await input.scrollIntoViewIfNeeded();
  await input.fill(targetCode);
  await input.press("Tab");
  await expect
    .poll(
      async () =>
        (await api.json<{ account_code?: string | null }>(await api.get(`${base()}/expenses/${expense}`)))
          .account_code,
      { timeout: 30_000 },
    )
    .toBe(targetCode);
  await expect(exp).not.toHaveAttribute("data-badge", /saving|error/, { timeout: 30_000 });

  // Z raporu kartı: düğmeyle onay.
  const z = card(zOkKey);
  await z.getByTestId("month-stack-approve").scrollIntoViewIfNeeded();
  await z.getByTestId("month-stack-approve").click();
  await expect(z).toHaveAttribute("data-badge", "saved", { timeout: 30_000 });

  // Banka kartı: kart seçilir, Ctrl+S onaylar.
  const bank = card(bankKey);
  await bank.scrollIntoViewIfNeeded();
  await bank.click({ position: { x: 12, y: 12 } });
  await office.keyboard.press("Control+s");
  await expect(bank).toHaveAttribute("data-badge", "saved", { timeout: 30_000 });
  await expect
    .poll(async () => Number(await stack.getByTestId("month-stack-counter").getAttribute("data-saved")))
    .toBeGreaterThanOrEqual(2);

  // Satış faturası kartı: onay listedeki gibi (öneriler kabul, fiş kurulur ve onaylanır).
  const invoice = stack.locator(`[data-testid="month-stack-item"][data-record="${invoiceKey}"]`);
  await expect(invoice).toHaveAttribute("data-badge", "needs_approval", { timeout: 60_000 });
  await invoice.getByTestId("invoice-stack-approve").scrollIntoViewIfNeeded();
  await invoice.getByTestId("invoice-stack-approve").click();
  await expect(invoice).toHaveAttribute("data-badge", "saved", { timeout: 60_000 });
  await expect
    .poll(async () => Number(await stack.getByTestId("month-stack-counter").getAttribute("data-saved")))
    .toBeGreaterThanOrEqual(3);

  // Kapat: onaylanmayan kayıt var, yine de kapatılır.
  await stack.getByTestId("month-stack-close").click();
  const confirm = office.getByTestId("month-stack-confirm-close");
  await expect(confirm).toBeVisible();
  await confirm.getByRole("button", { name: "Yine de kapat" }).click();
  await expect(stack).toHaveCount(0);

  // Listede durumlar güncel.
  await expect(row(invoiceKey)).toHaveAttribute("data-status", "approved", { timeout: 30_000 });
  await expect(row(zOkKey)).toHaveAttribute("data-status", "approved", { timeout: 30_000 });
  await expect(row(bankKey)).toHaveAttribute("data-status", "approved", { timeout: 30_000 });
  await expect(row(expenseKey)).toHaveAttribute("data-code", targetCode, { timeout: 30_000 });
});
