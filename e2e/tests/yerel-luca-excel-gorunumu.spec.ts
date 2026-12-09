import { expect, test, type Page } from "@playwright/test";

import { addConsentedTaxpayer, Api, DEMO, officePath, uiLogin, uniqueVkn } from "./lib";

/**
 * Luca önizlemesinin Excel görünümü: dönemin taslak fişleri Luca'nın fiş
 * Excel'indeki gibi (sütun harfleri, satır numaraları, başlık satırı) hücre
 * hücre görünür. Taslağın hesap kodu hücrede Enter ile düzeltilir; değişiklik
 * kaydedilir, sayfa yenilenince (görünüm adreste kalır) yeni kod durur ve
 * API'deki taslak da aynıdır. Kaynaktan gelen sütun (Borç) kilitlidir.
 * Luca'ya bir şey gönderilmez, çıktı alınmaz.
 *
 * Veri: her koşuda yeni bir mükellef ve ona API ile açılan tek taslak fiş
 * (Ekim 2026). Başka dosyanın kaydına dokunmaz.
 */
test.describe.configure({ mode: "serial" });

const PERIOD = "2026-10";
const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Excel Görünümü ${run} Ltd. Şti.` };

let api: Api;
let office: Page;
let engagement = "";
let draft = "";

test.beforeAll(async ({ browser }) => {
  test.setTimeout(180_000);
  api = await Api.login(DEMO.owner);
  engagement = await addConsentedTaxpayer(browser, api, taxpayer, "excelgorunum");
  const created = await api.json<{ uuid: string; period: string }>(
    await api.post(`/v1/tenant/engagements/${engagement}/journal-drafts`, {
      entry_type: "mahsup",
      entry_date: `${PERIOD}-15T00:00:00Z`,
      description: `E2E Excel görünümü ${run}`,
      lines: [
        { account: "770.01", description: "Test gideri", debit: "150.00", credit: "0" },
        { account: "320.01", description: "Test satıcı", debit: "0", credit: "150.00" },
      ],
    }),
  );
  expect(created.period).toBe(PERIOD);
  draft = created.uuid;

  office = await (await browser.newContext()).newPage();
  await uiLogin(office, DEMO.owner);
});

test.afterAll(async () => {
  await office?.context().close();
  await api?.dispose();
});

const row = (line: number) =>
  office.locator(`[data-testid="luca-sheet-row"][data-draft="${draft}"][data-line="${line}"]`);

test("Excel görünümünde hesap kodu düzeltilir ve yenileyince kalır", async () => {
  await office.goto(officePath(`/engagements/${engagement}/journals/preview?period=${PERIOD}`));
  await office.getByTestId("luca-preview-view-excel").click();
  await expect(office).toHaveURL(/view=excel/);

  // Luca'nın başlık satırı ve sütun harfleri.
  const header = office.getByTestId("luca-sheet-header");
  await expect(header).toContainText("Fiş No");
  await expect(header).toContainText("Hesap Kodu");
  const account = row(1).locator('[data-col="account"]');
  await expect(account).toHaveText("770.01");
  await expect(row(1).locator('[data-col="debit"]')).toHaveText("150,00");

  // Kaynaktan gelen sütun kilitli: Enter düzenleyici açmaz, neden yazar.
  await row(1).locator('[data-col="debit"]').click();
  await office.keyboard.press("Enter");
  await expect(office.getByTestId("luca-sheet-formula")).toContainText("Kilitli");

  // Hesap kodu: Enter ile düzenle, yaz, Enter ile kaydet.
  await account.click();
  await office.keyboard.press("Enter");
  const input = office.getByRole("textbox", { name: /Hesap Kodu/ });
  await expect(input).toHaveValue("770.01");
  await input.fill("770.02");
  await input.press("Enter");
  await expect(account).toHaveText("770.02");

  // Kayıt sunucuda: taslağın ilk satırı yeni kodda.
  await expect
    .poll(async () => {
      const d = await api.json<{ items: { line_no: number; account: string }[] }>(
        await api.get(`/v1/tenant/engagements/${engagement}/journal-drafts/${draft}`),
      );
      return d.items.find((l) => l.line_no === 1)?.account;
    })
    .toBe("770.02");

  // Yenileyince görünüm ve yeni kod yerinde.
  await office.reload();
  await expect(office.getByTestId("luca-sheet-grid")).toBeVisible();
  await expect(row(1).locator('[data-col="account"]')).toHaveText("770.02");
  await expect(row(2).locator('[data-col="account"]')).toHaveText("320.01");
});
