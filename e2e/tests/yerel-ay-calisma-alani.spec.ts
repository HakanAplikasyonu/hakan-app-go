import { expect, test, type Page } from "@playwright/test";

import { scan } from "./a11y";
import { addConsentedTaxpayer, Api, DEMO, officePath, uiLogin, uniqueVkn } from "./lib";

/**
 * Ayın tek çalışma alanı (#1167 UX): "Kayıtlar / Fişler / Excel" yerine tek
 * liste. Satır açılınca kaydın fişi; fişi kurulmamış masrafta "Onayla ve
 * fişi kur" fişi kurar ve satırları aynı yerde görünür. "Düzenleme modu"
 * aynı kayıtları tablo gibi gösterir: kaydın kodu hücrede hesap aramasıyla
 * değişir, seçilen kayıtların kodu toplu değişir ve seçilenler onaylanır.
 * Erişilebilirlik (axe) iki modda da; 390 px telefonda liste kullanılır.
 *
 * Veri: her koşuda yeni bir mükellef; Ekim 2026'ya API ile dört elle masraf
 * fişi (hesap kodları 770.01). Luca'ya bir şey gönderilmez.
 */
test.describe.configure({ mode: "serial" });

const PERIOD = "2026-10";
const COUNT = 4;
const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Ay Alan ${run} Ltd. Şti.` };

type Expense = {
  uuid: string;
  account_code?: string | null;
  approval_status: string;
  journal?: { uuid: string; status: string } | null;
};

let api: Api;
let office: Page;
let engagement = "";
const uuids: string[] = [];

const base = () => `/v1/tenant/engagements/${engagement}`;
const monthUrl = (q = "") => officePath(`/engagements/${engagement}/month?period=${PERIOD}&tur=expense${q}`);
const expense = async (uuid: string) => api.json<Expense>(await api.get(`${base()}/expenses/${uuid}`));
const key = (uuid: string) => `expense:${uuid}`;
const listRow = (uuid: string) => office.locator(`[data-testid="month-record"][data-record="${key(uuid)}"]`);
const gridRow = (uuid: string) => office.locator(`[data-testid="month-edit-record"][data-record="${key(uuid)}"]`);

/** Ekran görüntüsü teste eklenir (rapor artefaktında). */
async function shot(name: string) {
  const path = test.info().outputPath(name);
  await office.screenshot({ path, fullPage: false });
  await test.info().attach(name, { path, contentType: "image/png" });
}

/** Hesap aramasında kod yazılır ve seçilir. */
async function pickCode(code: string) {
  const search = office.getByPlaceholder("Hesap kodu ya da adı…");
  await expect(search).toBeVisible();
  await search.fill(code);
  await expect(office.getByRole("option", { name: code }).first()).toBeVisible();
  await search.press("Enter");
}

test.beforeAll(async ({ browser }) => {
  test.setTimeout(240_000);
  api = await Api.login(DEMO.owner);
  engagement = await addConsentedTaxpayer(browser, api, taxpayer, "ayalan");
  for (let i = 0; i < COUNT; i++) {
    const n = String(i + 1).padStart(2, "0");
    const res = await api.post(`${base()}/expenses`, {
      expense_date: `${PERIOD}-${String(i + 3).padStart(2, "0")}`,
      vendor_name: `Alan Tedarikci ${run} ${n}`,
      receipt_number: `AL${run}${n}`,
      receipt_type: "okc_receipt",
      payment_method: "cash",
      vat_lines: [{ tax_rate: "20", tax_base: "100.00", tax_amount: "20.00" }],
    });
    expect(res.status(), await res.text()).toBe(201);
    const e = await api.json<Expense>(res);
    // Kod önceden belli: kayıt onaylanabilir (fişi henüz yok).
    const patched = await api.patch(`${base()}/expenses/${e.uuid}`, { account_code: "770.01" });
    expect(patched.status(), await patched.text()).toBeLessThan(300);
    uuids.push(e.uuid);
  }
  office = await (await browser.newContext()).newPage();
  await office.setViewportSize({ width: 1440, height: 900 });
  await uiLogin(office, DEMO.owner);
});

test.afterAll(async () => {
  await office?.context().close();
  await api?.dispose();
});

test("satır açılır: fiş henüz kurulmadı; Onayla ve fişi kur, satırlar yerinde", async () => {
  test.setTimeout(120_000);
  await office.goto(monthUrl());
  await expect(office.getByTestId("month-record")).toHaveCount(COUNT);
  const row = listRow(uuids[0]);
  await expect(row).toHaveAttribute("data-voucher", "none");
  await shot("1-liste.png");

  await row.getByTestId("month-record-expand").click();
  const panel = office.locator(`[data-testid="month-record-panel"][data-record="${key(uuids[0])}"]`);
  const voucher = panel.getByTestId("month-record-voucher");
  await expect(voucher).toHaveAttribute("data-state", "none");
  await expect(voucher.getByTestId("month-record-voucher-none")).toContainText("Fiş henüz kurulmadı");
  const build = voucher.getByTestId("month-record-voucher-build");
  await expect(build).toHaveAttribute("data-action", "approve");
  await scan(office, "ay çalışma alanı: liste, satır açık", { include: '[data-testid="month-records"]' });
  await build.click();

  await expect
    .poll(async () => (await expense(uuids[0])).journal?.status ?? "", { timeout: 30_000 })
    .toBe("approved");
  await expect(voucher).toHaveAttribute("data-state", "approved", { timeout: 30_000 });
  const lines = voucher.getByTestId("month-record-voucher-line");
  await expect(lines.first()).toBeVisible();
  expect(await lines.count()).toBeGreaterThanOrEqual(2);
  await expect(voucher.locator('[data-testid="month-record-voucher-line"][data-account="770.01"]')).toHaveCount(1);
  await expect(row).toHaveAttribute("data-status", "approved");
  await shot("2-satir-acik-fis.png");
});

test("düzenleme modu: kodu hücrede değişir, toplu kod değişimi, seçilenleri onayla", async () => {
  test.setTimeout(180_000);
  await office.goto(monthUrl("&duzen=1"));
  const grid = office.getByTestId("month-edit-grid");
  await expect(grid).toBeVisible();
  await expect(office.getByTestId("month-edit-record")).toHaveCount(COUNT);
  // Onaylı kaydın fişinin satırları kaydın altında.
  await expect(office.locator(`[data-testid="month-edit-line"][data-record="${key(uuids[0])}"]`).first()).toBeVisible();
  await scan(office, "ay çalışma alanı: düzenleme modu", { include: '[data-testid="month-records"]' });

  // Onay bekleyen kaydın kodu: hücre seçilir, Enter, hesap araması.
  await gridRow(uuids[1]).locator('[data-col="account"]').click();
  await expect(office.getByTestId("month-edit-status")).toContainText("Enter");
  await office.keyboard.press("Enter");
  await pickCode("770.05");
  await expect.poll(async () => (await expense(uuids[1])).account_code, { timeout: 30_000 }).toBe("770.05");
  await expect(gridRow(uuids[1]).getByTestId("month-edit-code")).toHaveText("770.05", { timeout: 30_000 });

  // Yazmaya başlamak da aramayı açar (ilk harf arama kutusunda).
  await gridRow(uuids[2]).locator('[data-col="account"]').click();
  await office.keyboard.press("7");
  await expect(office.getByPlaceholder("Hesap kodu ya da adı…")).toHaveValue("7");
  await office.keyboard.press("Escape");
  await expect(office.getByPlaceholder("Hesap kodu ya da adı…")).toHaveCount(0);

  // Toplu: iki kayıt seçilir (Boşluk ve kutu), kodları birlikte değişir.
  await gridRow(uuids[2]).locator('[data-col="date"]').click();
  await office.keyboard.press(" ");
  await gridRow(uuids[3]).getByTestId("month-edit-select").click();
  const bar = office.getByTestId("month-selection-bar");
  await expect(bar.getByTestId("month-selected")).toContainText("2 kayıt seçili");
  await expect(bar.getByTestId("month-records-open-selected")).toBeVisible();
  await bar.getByTestId("month-records-change-code").click();
  await pickCode("770.06");
  for (const u of [uuids[2], uuids[3]])
    await expect.poll(async () => (await expense(u)).account_code, { timeout: 30_000 }).toBe("770.06");
  await shot("3-duzenleme-modu-toplu.png");

  // Seçilenleri onayla: ikisinin de fişi kurulur ve onaylanır.
  await bar.getByTestId("month-records-approve").click();
  await office.getByRole("alertdialog").or(office.getByRole("dialog")).getByRole("button", { name: "Onayla" }).click();
  for (const u of [uuids[2], uuids[3]])
    await expect
      .poll(async () => (await expense(u)).journal?.status ?? "", { timeout: 30_000 })
      .toBe("approved");
  await expect(office.locator(`[data-testid="month-edit-line"][data-record="${key(uuids[3])}"]`).first()).toBeVisible(
    { timeout: 30_000 },
  );
  await expect(office.getByTestId("month-selection-bar")).toHaveCount(0);
});

test("düzenleme modu: taslak fişin kaydında kod değişince bütün gider satırları değişir, KDV ve kasa kalır", async () => {
  test.setTimeout(120_000);
  // Kaynağı listede olmayan elle fiş: iki gider satırı (770.01), KDV, kasa.
  const res = await api.post(`${base()}/journal-drafts`, {
    entry_type: "mahsup",
    entry_date: `${PERIOD}-20T00:00:00Z`,
    description: `E2E çok satırlı fiş ${run}`,
    lines: [
      { account: "770.01", debit: "100.00", credit: "0" },
      { account: "770.01", debit: "50.00", credit: "0" },
      { account: "191.01", debit: "30.00", credit: "0" },
      { account: "100.01", debit: "0", credit: "180.00" },
    ],
  });
  expect(res.status(), await res.text()).toBeLessThan(300);
  const draft = await api.json<{ uuid: string }>(res);
  const accounts = async () =>
    (
      await api.json<{ items: { line_no: number; account: string }[] }>(
        await api.get(`${base()}/journal-drafts/${draft.uuid}`),
      )
    ).items
      .sort((a, b) => a.line_no - b.line_no)
      .map((l) => l.account);

  await office.goto(officePath(`/engagements/${engagement}/month?period=${PERIOD}&tur=other&duzen=1`));
  const row = office.locator(`[data-testid="month-edit-record"][data-record="journal_draft:${draft.uuid}"]`);
  await expect(row.getByTestId("month-edit-code")).toHaveText("770.01");
  await row.locator('[data-col="account"]').click();
  await office.keyboard.press("Enter");
  await pickCode("770.07");
  await expect.poll(accounts, { timeout: 30_000 }).toEqual(["770.07", "770.07", "191.01", "100.01"]);
  await expect(row.getByTestId("month-edit-code")).toHaveText("770.07", { timeout: 30_000 });
  const lines = office.locator(`[data-testid="month-edit-line"][data-record="journal_draft:${draft.uuid}"]`);
  await expect(lines).toHaveCount(4);
  await shot("3b-duzenleme-modu-fis-kodu.png");
});

test("390 px: liste ve satırın fişi telefonda kullanılır", async () => {
  await office.setViewportSize({ width: 390, height: 844 });
  try {
    await office.goto(monthUrl());
    await expect(office.getByTestId("month-record")).toHaveCount(COUNT);
    const row = listRow(uuids[0]);
    await row.getByTestId("month-record-expand").click();
    const voucher = office
      .locator(`[data-testid="month-record-panel"][data-record="${key(uuids[0])}"]`)
      .getByTestId("month-record-voucher");
    await expect(voucher.getByTestId("month-record-voucher-line").first()).toBeVisible();
    // Sayfa yatay taşmaz.
    const overflow = await office.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(overflow).toBeLessThanOrEqual(1);
    await shot("4-telefon-liste.png");
    // Düzenleme modu geniş ekran içindir: telefonda not ve liste, yatay kaydırma yok.
    await office.goto(monthUrl("&duzen=1"));
    await expect(office.getByTestId("month-edit-narrow")).toContainText("geniş ekran");
    await expect(office.getByTestId("month-record")).toHaveCount(COUNT);
    await expect(office.getByTestId("month-edit-grid")).toHaveCount(0);
    const editOverflow = await office.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(editOverflow).toBeLessThanOrEqual(1);
    await shot("5-telefon-duzenleme.png");
  } finally {
    await office.setViewportSize({ width: 1440, height: 900 });
  }
});
