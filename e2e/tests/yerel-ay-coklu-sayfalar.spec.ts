import { expect, test, type Page } from "@playwright/test";

import { addConsentedTaxpayer, Api, DEMO, officePath, uiLogin, uniqueVkn } from "./lib";

/**
 * Ay ekranında yüzlerce kayıt (#1167): "Seçilenleri aç" artık 100 kayıtla
 * sınırlı değil; editör seçimin tamamını sayfa sayfa (50 kart) gösterir.
 * Sayaç ve arama bütün seçimin üstünde; sayfa değişince yapılan düzeltme
 * kaybolmaz. Masraf kartında hesap kodu kutusu her zaman var: fişi henüz
 * olmayan masrafta da, onaylanıp fişi taslakta kalan masrafta da kod yazılır
 * ve kutudan çıkınca kaydedilir (taslak fişin gider satırı da değişir).
 *
 * Veri: her koşuda yeni bir mükellef; Ekim 2026'ya API ile 120 elle masraf
 * fişi, biri onaylanmış (fişi taslak).
 */
test.describe.configure({ mode: "serial" });

const PERIOD = "2026-10";
const COUNT = 120;
const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Ay Sayfa ${run} Ltd. Şti.` };

let api: Api;
let office: Page;
let engagement = "";
let approved = "";
let approvedNo = "";

type Expense = {
  uuid: string;
  receipt_number?: string | null;
  account_code?: string | null;
  approval_status: string;
  journal?: { uuid: string; status: string } | null;
};

const base = () => `/v1/tenant/engagements/${engagement}`;
const monthUrl = () => officePath(`/engagements/${engagement}/month?period=${PERIOD}`);
const expense = async (uuid: string) => api.json<Expense>(await api.get(`${base()}/expenses/${uuid}`));
const otherCode = (code: string | null | undefined) => (code === "770.03" ? "770.04" : "770.03");

test.beforeAll(async ({ browser }) => {
  test.setTimeout(300_000);
  api = await Api.login(DEMO.owner);
  engagement = await addConsentedTaxpayer(browser, api, taxpayer, "aysay");

  // 120 masraf fişi, onar onar.
  const made: Expense[] = [];
  for (let i = 0; i < COUNT; i += 10) {
    const part = await Promise.all(
      Array.from({ length: Math.min(10, COUNT - i) }, async (_, k) => {
        const n = String(i + k + 1).padStart(3, "0");
        const res = await api.post(`${base()}/expenses`, {
          expense_date: `${PERIOD}-${String(((i + k) % 27) + 1).padStart(2, "0")}`,
          vendor_name: `Tedarikci ${run} ${n}`,
          receipt_number: `SY${run}${n}`,
          receipt_type: "okc_receipt",
          payment_method: "cash",
          vat_lines: [{ tax_rate: "20", tax_base: "100.00", tax_amount: "20.00" }],
        });
        expect(res.status(), await res.text()).toBe(201);
        return api.json<Expense>(res);
      }),
    );
    made.push(...part);
  }
  expect(made).toHaveLength(COUNT);

  // Biri onaylanır: fişi taslak kalır.
  const last = made[COUNT - 1]!;
  const ok = await api.post(`${base()}/expenses/${last.uuid}/approve`, {});
  expect(ok.status(), await ok.text()).toBeLessThan(300);
  const x = await expense(last.uuid);
  expect(x.approval_status).toBe("approved");
  expect(x.journal?.status).toBe("draft");
  approved = last.uuid;
  approvedNo = x.receipt_number ?? "";

  office = await (await browser.newContext()).newPage();
  await office.setViewportSize({ width: 1440, height: 900 });
  await uiLogin(office, DEMO.owner);
});

test.afterAll(async () => {
  await office?.context().close();
  await api?.dispose();
});

test("120 kayıt sayfa sayfa açılır; düzeltme sayfa değişince kaybolmaz", async () => {
  test.setTimeout(240_000);
  await office.goto(monthUrl());
  await expect(office.getByTestId("month-records")).toBeVisible();
  await office.getByTestId("month-tab-all").click();
  await expect(office.getByTestId("month-record")).toHaveCount(COUNT, { timeout: 60_000 });

  // Hepsini seç: 120 kaydın tamamı (sınır yok).
  await office.getByTestId("month-records-select-all").click();
  const bar = office.getByTestId("month-selection-bar");
  await expect(bar.getByTestId("month-selected")).toContainText(`${COUNT} kayıt seçili`);
  await bar.getByTestId("month-records-open-selected").click();

  const stack = office.getByTestId("month-stack");
  await expect(stack).toBeVisible();
  await expect(stack.getByRole("heading", { name: `Seçilen kayıtlar (${COUNT})` })).toBeVisible();
  const pager = stack.getByTestId("month-stack-pager");
  await expect(pager.getByTestId("month-stack-pager-label")).toHaveText("Sayfa 1 / 3");
  await expect(stack.getByTestId("month-stack-item")).toHaveCount(50);
  // Sayaç bütün seçimin üstünde.
  await expect(stack.getByTestId("month-stack-counter")).toContainText(`/${COUNT} kaydedildi`);

  // Sonraki sayfa, sonra sayfaya git: 3.
  await pager.getByTestId("month-stack-pager-next").click();
  await expect(pager.getByTestId("month-stack-pager-label")).toHaveText("Sayfa 2 / 3");
  await pager.getByTestId("month-stack-pager-jump").click();
  await office.getByRole("option", { name: "3", exact: true }).click();
  await expect(pager.getByTestId("month-stack-pager-label")).toHaveText("Sayfa 3 / 3");
  await expect(stack.getByTestId("month-stack-item")).toHaveCount(COUNT - 100);

  // 3. sayfanın ilk kartı (fişi henüz olmayan masraf): kod yazılır.
  const keys = await stack
    .getByTestId("month-stack-item")
    .evaluateAll((els) => els.map((el) => el.getAttribute("data-record") ?? ""));
  const key = keys.find((k) => k !== `expense:${approved}`)!;
  expect(key).toMatch(/^expense:/);
  const uuid = key.slice("expense:".length);
  const before = await expense(uuid);
  expect(before.journal ?? null).toBeNull();
  const code = otherCode(before.account_code);
  const card = stack.locator(`[data-testid="month-stack-card"][data-record="${key}"]`);
  await expect(card).toBeVisible();
  const no = (await card.getByRole("heading", { level: 3 }).first().innerText()).trim();
  expect(no).toMatch(new RegExp(`^SY${run}\\d{3}$`));
  const input = card.getByTestId("month-stack-code-input");
  await input.scrollIntoViewIfNeeded();
  await input.fill(code);
  await input.press("Tab");
  await expect
    .poll(async () => (await expense(uuid)).account_code, { timeout: 30_000 })
    .toBe(code);
  await expect(card).not.toHaveAttribute("data-badge", /saving|error/, { timeout: 30_000 });

  // 1. sayfaya dön.
  await pager.getByTestId("month-stack-pager-jump").click();
  await office.getByRole("option", { name: "1", exact: true }).click();
  await expect(pager.getByTestId("month-stack-pager-label")).toHaveText("Sayfa 1 / 3");
  await expect(stack.getByTestId("month-stack-counter")).toContainText(`/${COUNT} kaydedildi`);

  // Arama bütün seçimde: 3. sayfadaki fiş bulunur, o sayfa açılır; kod yerinde.
  const search = stack.getByTestId("month-stack-search");
  await search.fill(no);
  await expect(stack.getByTestId("month-stack-search-count")).toHaveText("0 / 1");
  await search.press("Enter");
  await expect(stack.getByTestId("month-stack-search-count")).toHaveText("1 / 1");
  await expect(pager.getByTestId("month-stack-pager-label")).toHaveText("Sayfa 3 / 3");
  await expect(card.getByTestId("month-stack-code-input")).toHaveValue(code);

  // Onaylı, fişi taslak masraf: kod kutusu var; kod hem kayıtta hem fişte.
  await search.fill(approvedNo);
  await search.press("Enter");
  await expect(stack.getByTestId("month-stack-search-count")).toHaveText("1 / 1");
  const ap = stack.locator(`[data-testid="month-stack-card"][data-record="expense:${approved}"]`);
  await expect(ap).toBeVisible();
  const apBefore = await expense(approved);
  const apCode = otherCode(apBefore.account_code);
  const apInput = ap.getByTestId("month-stack-code-input");
  await apInput.scrollIntoViewIfNeeded();
  await apInput.fill(apCode);
  await apInput.press("Tab");
  await expect
    .poll(async () => (await expense(approved)).account_code, { timeout: 30_000 })
    .toBe(apCode);
  const draft = await api.json<{ items: { account: string }[] }>(
    await api.get(`${base()}/journal-drafts/${apBefore.journal!.uuid}`),
  );
  expect(draft.items.map((l) => l.account)).toContain(apCode);
  await expect(ap).not.toHaveAttribute("data-badge", /saving|error/, { timeout: 30_000 });

  // Kapat: onaylanmayan kayıt var, yine de kapatılır.
  await stack.getByTestId("month-stack-close").click();
  const confirm = office.getByTestId("month-stack-confirm-close");
  await expect(confirm).toBeVisible();
  await confirm.getByRole("button", { name: "Yine de kapat" }).click();
  await expect(stack).toHaveCount(0);
});
