import { expect, test, type Page } from "@playwright/test";

import { addConsentedTaxpayer, Api, DEMO, officePath, uiLogin, uniqueVkn } from "./lib";

/**
 * Ayda 500'ü aşkın kayıt (#1167 UX): tek liste ilk 300 satırı çizer, "N
 * kayıt daha göster" kalanını getirir; düzenleme modu yalnız görünen
 * satırları çizer (sanal kaydırma) ve klavyeyle (Ctrl+End) son kayda gider.
 * Ekran açılırken ve modlar arasında geçerken donmaz.
 *
 * Veri: her koşuda yeni bir mükellef; Ekim 2026'ya API ile 520 elle masraf
 * fişi. Luca'ya bir şey gönderilmez.
 */
test.describe.configure({ mode: "serial" });

const PERIOD = "2026-10";
const COUNT = 520;
const PAGE = 300;
const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Ay Cok ${run} Ltd. Şti.` };

let api: Api;
let office: Page;
let engagement = "";

const base = () => `/v1/tenant/engagements/${engagement}`;
const monthUrl = (q = "") => officePath(`/engagements/${engagement}/month?period=${PERIOD}${q}`);

test.beforeAll(async ({ browser }) => {
  test.setTimeout(480_000);
  api = await Api.login(DEMO.owner);
  engagement = await addConsentedTaxpayer(browser, api, taxpayer, "aycok");
  for (let i = 0; i < COUNT; i += 20) {
    await Promise.all(
      Array.from({ length: Math.min(20, COUNT - i) }, async (_, k) => {
        const n = String(i + k + 1).padStart(3, "0");
        const res = await api.post(`${base()}/expenses`, {
          expense_date: `${PERIOD}-${String(((i + k) % 28) + 1).padStart(2, "0")}`,
          vendor_name: `Cok Tedarikci ${run} ${n}`,
          receipt_number: `CK${run}${n}`,
          receipt_type: "okc_receipt",
          payment_method: "cash",
          vat_lines: [{ tax_rate: "20", tax_base: "50.00", tax_amount: "10.00" }],
        });
        expect(res.status(), await res.text()).toBe(201);
      }),
    );
  }
  office = await (await browser.newContext()).newPage();
  await office.setViewportSize({ width: 1440, height: 900 });
  await uiLogin(office, DEMO.owner);
});

test.afterAll(async () => {
  await office?.context().close();
  await api?.dispose();
});

test("520 kayıt: liste sayfa sayfa, düzenleme modu sanal kaydırmayla", async () => {
  test.setTimeout(240_000);
  await office.goto(monthUrl());
  await expect(office.getByTestId("month-tab-all")).toHaveAttribute("data-total", String(COUNT), {
    timeout: 90_000,
  });
  const rows = office.getByTestId("month-record");
  await expect(rows).toHaveCount(PAGE, { timeout: 60_000 });
  await expect(office.getByTestId("month-records-shown")).toHaveAttribute("data-shown", String(COUNT));
  const more = office.getByTestId("month-records-more");
  await expect(more).toContainText(String(COUNT - PAGE));
  await more.click();
  await expect(rows).toHaveCount(COUNT);
  await expect(more).toHaveCount(0);
  await office.screenshot({ path: test.info().outputPath("1-liste-520.png") });

  // Düzenleme modu: 520 kayıt tabloda ama yalnız görünenler çizilir.
  const started = Date.now();
  await office.getByTestId("month-edit-toggle").click();
  const grid = office.getByTestId("month-edit-grid");
  await expect(grid).toBeVisible();
  await expect(grid).toHaveAttribute("data-rows", String(COUNT));
  await expect(grid).toHaveAttribute("aria-rowcount", String(COUNT + 1));
  const drawn = await office.getByTestId("month-edit-record").count();
  expect(drawn).toBeGreaterThan(5);
  expect(drawn).toBeLessThan(120);
  expect(Date.now() - started, "düzenleme modu hızlı açılır").toBeLessThan(15_000);

  // Klavye: Ctrl+End son kaydın son hücresine gider; satır çizilir.
  await grid.locator('[data-testid="month-edit-record"] [data-col="record"]').first().click();
  await office.keyboard.press("Control+End");
  await expect(grid).toHaveAttribute("aria-activedescendant", new RegExp(`^meg-${COUNT - 1}-`));
  const last = office.locator(`[aria-rowindex="${COUNT + 1}"]`);
  await expect(last).toBeVisible();
  await expect(last).toContainText("Cok Tedarikci");
  expect(await office.getByTestId("month-edit-record").count()).toBeLessThan(120);
  await office.screenshot({ path: test.info().outputPath("2-duzenleme-520-son.png") });

  // Aramayla süzülür: tek kayıt.
  await office.getByTestId("month-records-search").fill(`CK${run}${String(COUNT).padStart(3, "0")}`);
  await expect(grid).toHaveAttribute("data-rows", "1");
  await expect(office.getByTestId("month-edit-record")).toHaveCount(1);
});
