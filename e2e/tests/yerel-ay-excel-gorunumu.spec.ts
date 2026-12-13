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
 * Ay ekranının tek çalışma alanı ve düzenleme modu (#1167 UX; eski Excel
 * görünümü): fişi henüz kurulmamış kayıt satırında "fiş yok" yazar, satır
 * açılınca "Fiş henüz kurulmadı" ve fişi kuran eylem ("Fişi kur": faturanın
 * fişi taslak olarak). Kurulan fişin satırları satırın içinde ve düzenleme
 * modunda kaydın altında görünür; fiş satırının hesap kodu hesap aramasıyla,
 * açıklaması yerinde düzenlenir. Seçili tür sekmesi düzenleme modunda da
 * seçili kalır. Eski `view=excel` / `view=fis` adresleri yönlenir.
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
let invoice = "";

const base = () => `/v1/tenant/engagements/${engagement}`;
const monthUrl = (q = "") => officePath(`/engagements/${engagement}/month?period=${PERIOD}${q}`);
const recordKey = () => `invoice:${invoice}`;
const record = () => office.locator(`[data-testid="month-record"][data-record="${recordKey()}"]`);
const panel = () => office.locator(`[data-testid="month-record-panel"][data-record="${recordKey()}"]`);
const editLines = () => office.locator(`[data-testid="month-edit-line"][data-record="${recordKey()}"]`);

type Draft = { uuid: string; items: { line_no: number; account: string; description: string }[] };
/** Faturanın fişi (taslak) satırlarıyla. */
async function invoiceDraft(): Promise<Draft | null> {
  const res = await api.json<{ draft: { uuid: string } | null }>(
    await api.get(`${base()}/invoices/${invoice}/journal-draft`),
  );
  if (!res.draft) return null;
  return api.json<Draft>(await api.get(`${base()}/journal-drafts/${res.draft.uuid}`));
}
/** Ekran görüntüsü teste eklenir (rapor artefaktında). */
async function shot(name: string) {
  const path = test.info().outputPath(name);
  await office.screenshot({ path, fullPage: false });
  await test.info().attach(name, { path, contentType: "image/png" });
}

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
  invoice = invoices.items[0].uuid;
  await approveLineAccounts(invoice, "600.01");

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

test("fişi olmayan kayıt: satırda 'fiş yok', açılınca 'Fiş henüz kurulmadı' ve Fişi kur", async () => {
  await office.goto(monthUrl());
  await expect(office.getByTestId("month-edit-toggle")).toHaveAttribute("aria-pressed", "false");
  await expect(record()).toBeVisible();
  await expect(record()).toHaveAttribute("data-voucher", "none");
  await expect(record().getByTestId("month-record-no-voucher")).toHaveText("fiş yok");

  await record().getByTestId("month-record-expand").click();
  const voucher = panel().getByTestId("month-record-voucher");
  await expect(voucher).toHaveAttribute("data-state", "none");
  await expect(voucher.getByTestId("month-record-voucher-state")).toHaveText("Fiş henüz kurulmadı");
  const build = voucher.getByTestId("month-record-voucher-build");
  await expect(build).toHaveAttribute("data-action", "post_invoice");
  await expect(build).toHaveText(/Fişi kur/);
  await shot("1-fis-henuz-kurulmadi.png");

  // Düzenleme modunda da kayıt satırı "fiş yok" der.
  await office.getByTestId("month-edit-toggle").click();
  await expect(office).toHaveURL(/duzen=1/);
  await expect(office.getByTestId("month-edit-toggle")).toHaveAttribute("aria-pressed", "true");
  const row = office.locator(`[data-testid="month-edit-record"][data-record="${recordKey()}"]`);
  await expect(row.getByTestId("month-edit-no-voucher")).toBeVisible();
  await expect(editLines()).toHaveCount(0);
  await office.getByTestId("month-edit-toggle").click();
  await expect(office).not.toHaveURL(/duzen=1/);
  await expect(office.getByTestId("month-records-list")).toBeVisible();
});

test("Fişi kur: fiş taslak olarak kurulur, satırları satırın içinde ve tabloda", async () => {
  await office.goto(monthUrl("&tur=sales_invoice"));
  await expect(record()).toBeVisible();
  await record().getByTestId("month-record-expand").click();
  await panel().getByTestId("month-record-voucher-build").click();

  // Fiş taslak; satırları (600.01 dahil) satırın içinde.
  await expect.poll(async () => (await invoiceDraft())?.uuid ?? "", { timeout: 30_000 }).not.toBe("");
  const voucher = panel().getByTestId("month-record-voucher");
  await expect(voucher).toHaveAttribute("data-state", "draft", { timeout: 30_000 });
  await expect(voucher.locator('[data-testid="month-record-voucher-line"][data-account="600.01"]').first()).toBeVisible();
  await expect(record()).toHaveAttribute("data-voucher", "draft");
  await shot("2-fis-kuruldu-satir-acik.png");

  // Düzenleme modu: seçili tür kalır, fişin satırları kaydın altında.
  await office.getByTestId("month-edit-toggle").click();
  await expect(office).toHaveURL(/duzen=1/);
  await expect(office).toHaveURL(/tur=sales_invoice/);
  await expect(office.getByTestId("month-tab-sales_invoice")).toHaveAttribute("aria-selected", "true");
  await expect(editLines().first()).toBeVisible();
  await expect(editLines().getByTestId("month-edit-line-account").filter({ hasText: "600.01" }).first()).toBeVisible();

  // Başka türün sekmesi: kayıt yok.
  await office.getByTestId("month-tab-purchase_invoice").click();
  await expect(office).toHaveURL(/tur=purchase_invoice/);
  await expect(office.getByTestId("month-kind-empty")).toBeVisible();
  await office.getByTestId("month-tab-all").click();
  await expect(editLines().first()).toBeVisible();
});

test("düzenleme modu: fiş satırının açıklaması ve hesap kodu yerinde değişir", async () => {
  await office.goto(monthUrl("&duzen=1"));
  const draft = (await invoiceDraft())!;
  expect(draft).not.toBeNull();
  const line = draft.items.find((l) => l.account === "600.01") ?? draft.items[0];
  const row = office.locator(
    `[data-testid="month-edit-line"][data-record="${recordKey()}"][data-line="${line.line_no}"]`,
  );
  await expect(row).toBeVisible();

  // Açıklama: hücre seçilir, Enter, yazılır, Enter.
  const text = `E2E satır ${run}`;
  await row.locator('[data-col="record"]').click();
  await office.keyboard.press("Enter");
  const input = office.getByTestId("month-edit-input");
  await expect(input).toBeVisible();
  await input.fill(text);
  await input.press("Enter");
  await expect
    .poll(async () => (await invoiceDraft())?.items.find((l) => l.line_no === line.line_no)?.description, {
      timeout: 30_000,
    })
    .toBe(text);
  await expect(row.getByTestId("month-edit-line-description")).toHaveText(text, { timeout: 30_000 });

  // Hesap kodu: hücrede Enter hesap aramasını açar; yazılan kod seçilir.
  await row.locator('[data-col="account"]').click();
  await office.keyboard.press("Enter");
  const search = office.getByPlaceholder("Hesap kodu ya da adı…");
  await expect(search).toBeVisible();
  await search.fill("600.02");
  await expect(office.getByRole("option", { name: "600.02" }).first()).toBeVisible();
  await search.press("Enter");
  await expect
    .poll(async () => (await invoiceDraft())?.items.find((l) => l.line_no === line.line_no)?.account, {
      timeout: 30_000,
    })
    .toBe("600.02");
  await expect(row.getByTestId("month-edit-line-account")).toHaveText("600.02", { timeout: 30_000 });
  await shot("3-duzenleme-modu.png");

  // Klavye: aşağı ok etkin hücreyi bir satır indirir.
  const grid = office.getByTestId("month-edit-grid");
  const before = await grid.getAttribute("aria-activedescendant");
  await grid.focus();
  await office.keyboard.press("ArrowUp");
  await expect(grid).not.toHaveAttribute("aria-activedescendant", before ?? "");
});

test("eski adresler: view=excel düzenleme moduna, view=fis tek listeye yönlenir", async () => {
  await office.goto(monthUrl("&view=excel"));
  await expect(office).toHaveURL(/duzen=1/);
  await expect(office).not.toHaveURL(/view=/);
  await expect(office.getByTestId("month-edit-grid")).toBeVisible();
  await expect(editLines().first()).toBeVisible();
  await office.reload();
  await expect(office.getByTestId("month-edit-grid")).toBeVisible();

  await office.goto(monthUrl("&view=fis&tur=sales_invoice"));
  await expect(office).not.toHaveURL(/view=/);
  await expect(office).toHaveURL(/tur=sales_invoice/);
  await expect(office.getByTestId("month-records-list")).toBeVisible();
  await expect(office.getByTestId("month-edit-toggle")).toHaveAttribute("aria-pressed", "false");
});
