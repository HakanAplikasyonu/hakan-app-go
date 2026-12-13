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
 * Ay ekranının Excel görünümü kayıtlar dünyasında (#1167): ay "Kayıtlar"
 * ile açılır; fişi henüz kurulmamış kayıtları olan ayda "Excel görünümü"
 * boş sayfa değil, kaç kaydın fişi olmadığını yazar. Faturaların fişi
 * Faturalar ekranındaki "faturalarından fiş oluştur" ile aynı çağrıyla
 * kurulur; ardından tablo satırlarıyla görünür. Kayıtlar görünümünde seçili
 * tür sekmesi Excel görünümüne geçince de seçili kalır ve tabloyu süzer.
 *
 * Veri: her koşuda yeni bir mükellef; Ekim 2026'ya türetilmiş bir satış
 * faturası (satır hesabı onaylı, fişi yok). Luca'ya bir şey gönderilmez.
 */
test.describe.configure({ mode: "serial" });

const PERIOD = "2026-10";
const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Ay Excel ${run} Ltd. Şti.` };

type Suggestion = {
  uuid: string;
  status: string;
  target_type: string;
  target_field: string;
  proposed_value: unknown;
};

let api: Api;
let office: Page;
let engagement = "";

const base = () => `/v1/tenant/engagements/${engagement}`;
const monthUrl = (q = "") => officePath(`/engagements/${engagement}/month?period=${PERIOD}${q}`);
const sheetRows = () => office.getByTestId("luca-sheet-row");
const pending = () => office.getByTestId("month-sheet-pending");

/** Faturanın satır hesabı önerileri verilen koda düzeltilir (onaylı kod). */
async function approveLineAccounts(invoice: string, code: string) {
  await api.post(`${base()}/invoices/${invoice}/account-suggestions`, {});
  const lines = (
    await api.json<{ items: Suggestion[] }>(
      await api.get(`${base()}/suggestions?status=all&kind=account_code&invoice=${invoice}&limit=100`),
    )
  ).items.filter(
    (s) =>
      s.target_type === "invoice_item" &&
      s.target_field === "account_code" &&
      !["superseded", "reverted", "rejected"].includes(s.status),
  );
  expect(lines.length, `line suggestions of ${invoice}`).toBeGreaterThan(0);
  for (const s of lines) {
    const value: Record<string, unknown> = {
      ...(s.proposed_value as Record<string, unknown>),
      account_code: code,
    };
    delete value.account_name;
    delete value.open_new;
    const res = await api.post(`${base()}/suggestions/${s.uuid}/correct`, {
      value,
      reason: "e2e ay excel",
    });
    expect(res.status(), await res.text()).toBeLessThan(300);
  }
}

test.beforeAll(async ({ browser }) => {
  test.setTimeout(300_000);
  api = await Api.login(DEMO.owner);
  engagement = await addConsentedTaxpayer(browser, api, taxpayer, "ayexcel");
  const up = await api.upload(
    `${base()}/ubl-uploads`,
    deriveUbl("atlas-01-temel-satis.xml", taxpayer.vkn, taxpayer.title),
  );
  expect(up.status(), await up.text()).toBeLessThan(300);
  await waitForUploads(api, engagement, 1);
  const invoices = await api.json<{ items: { uuid: string }[] }>(await api.get(`${base()}/invoices?limit=10`));
  expect(invoices.items).toHaveLength(1);
  await approveLineAccounts(invoices.items[0].uuid, "600.01");

  // Ayın kaydı var, fişi yok.
  const preview = await api.json<{ items: unknown[] }>(await api.get(`${base()}/journal-preview?period=${PERIOD}`));
  expect(preview.items).toHaveLength(0);

  office = await (await browser.newContext()).newPage();
  await office.setViewportSize({ width: 1440, height: 900 });
  await uiLogin(office, DEMO.owner);
});

test.afterAll(async () => {
  await office?.context().close();
  await api?.dispose();
});

test("fişi olmayan kayıtlar: Excel görünümü boş değil, ne yapılacağını yazar", async () => {
  await office.goto(monthUrl());
  await expect(office.getByTestId("month-view-records")).toHaveAttribute("aria-pressed", "true");
  await expect(office.getByTestId("month-record").first()).toBeVisible();

  await office.getByTestId("month-view-excel").click();
  await expect(office).toHaveURL(/view=excel/);
  await expect(office.getByTestId("month-view-excel")).toHaveAttribute("aria-pressed", "true");
  await expect(pending()).toBeVisible();
  await expect(pending()).toHaveAttribute("data-count", "1");
  await expect(pending()).toContainText("henüz fişi yok");
  await expect(pending().getByRole("button", { name: /faturalarından fiş oluştur/ })).toBeVisible();
  await expect(office.getByTestId("luca-sheet")).toHaveCount(0);

  // "Kayıtlara git" Kayıtlar görünümüne döner.
  await office.getByTestId("month-sheet-to-records").click();
  await expect(office.getByTestId("month-view-records")).toHaveAttribute("aria-pressed", "true");
  await expect(office.getByTestId("month-record").first()).toBeVisible();
});

test("tür sekmesi seçiliyken Excel görünümü: fiş kurulur, tablo satırlarla görünür", async () => {
  await office.goto(monthUrl());
  await office.getByTestId("month-tab-sales_invoice").click();
  await expect(office).toHaveURL(/tur=sales_invoice/);
  await expect(office.getByTestId("month-record")).toHaveCount(1);

  await office.getByTestId("month-view-excel").click();
  await expect(office).toHaveURL(/view=excel/);
  await expect(office).toHaveURL(/tur=sales_invoice/);
  await expect(office.getByTestId("month-tab-sales_invoice")).toHaveAttribute("aria-selected", "true");
  await expect(pending()).toHaveAttribute("data-count", "1");

  await pending().getByRole("button", { name: /faturalarından fiş oluştur/ }).click();
  await expect(sheetRows().first()).toBeVisible({ timeout: 30_000 });
  await expect(pending()).toHaveCount(0);
  await expect(office.getByTestId("luca-sheet-header")).toContainText("Hesap Kodu");
  await expect(sheetRows().locator('[data-col="account"]', { hasText: "600.01" }).first()).toBeVisible();

  // Başka türün sekmesi: o türde fiş yok, tablo boş durumunu yazar.
  await office.getByTestId("month-tab-purchase_invoice").click();
  await expect(office).toHaveURL(/tur=purchase_invoice/);
  await expect(sheetRows()).toHaveCount(0);
  await expect(office.getByTestId("luca-sheet")).toContainText("Luca'ya gidecek fiş yok");

  // Tümü: satış faturasının satırları yine görünür.
  await office.getByTestId("month-tab-all").click();
  await expect(sheetRows().first()).toBeVisible();
});

test("Excel görünümü adresle açılır; yenileyince satırlar yerinde", async () => {
  await office.goto(monthUrl("&view=excel"));
  await expect(office.getByTestId("luca-sheet-grid")).toBeVisible();
  await expect(sheetRows().first()).toBeVisible();
  await expect(pending()).toHaveCount(0);
  await office.reload();
  await expect(sheetRows().first()).toBeVisible();
});
