import { expect, test, type Page } from "@playwright/test";

import { addConsentedTaxpayer, Api, DEMO, officePath, uiLogin, uniqueVkn } from "./lib";

/**
 * Ay ekranında kod girişi (#1167 UX, müşavirin geri bildirimi): kod satırda
 * doğrudan girilir; seçici açılınca masrafın gider hesapları (7xx) ana
 * hesaba göre hazır gelir, aramak gerekmez. Tab kaydedip sıradaki kaydın
 * koduna geçer. "Seçilenleri aç"ta bir kartın kodu "seçilenlerin hepsine"
 * uygulanır ve "Geri al" ile eski kodlar döner. Masraf sekmesinde yalnız
 * masraf kayıtları; düzenleme modu 1280 px'de yana kaymaz.
 *
 * Veri: her koşuda yeni bir mükellef; hesap planı (mizan) ve Ekim 2026'ya
 * üç masraf fişi.
 */
test.describe.configure({ mode: "serial" });

const PERIOD = "2026-10";
const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Ay Hazir Kod ${run} Ltd. Şti.` };

let api: Api;
let office: Page;
let engagement = "";
const expenses: string[] = [];

const base = () => `/v1/tenant/engagements/${engagement}`;
const monthUrl = (q = "") => officePath(`/engagements/${engagement}/month?period=${PERIOD}${q}`);
const row = (uuid: string) => office.locator(`[data-testid="month-record"][data-record="expense:${uuid}"]`);
const codeOf = async (uuid: string) =>
  (await api.json<{ account_code?: string | null }>(await api.get(`${base()}/expenses/${uuid}`))).account_code ?? "";

test.beforeAll(async ({ browser }) => {
  test.setTimeout(240_000);
  api = await Api.login(DEMO.owner);
  engagement = await addConsentedTaxpayer(browser, api, taxpayer, "hazirkod");
  const plan = [
    `HAZIR KOD ${run} GENEL GEÇİCİ MİZAN 01.01.2026 - 31.10.2026`,
    "Hesap Kodu;Hesap Adı;Borç;Alacak;Borç Bakiye;Alacak Bakiye",
    "100;KASA;0,00;0,00;;",
    "100.01;MERKEZ KASA;0,00;0,00;;",
    "600;YURTİÇİ SATIŞLAR;0,00;0,00;;",
    "600.01;MAL SATIŞLARI;0,00;0,00;;",
    "760;PAZARLAMA SATIŞ VE DAĞITIM GİDERLERİ;0,00;0,00;;",
    "760.01;REKLAM GİDERLERİ;0,00;0,00;;",
    "770;GENEL YÖNETİM GİDERLERİ;0,00;0,00;;",
    "770.01;KIRTASİYE GİDERLERİ;0,00;0,00;;",
    "770.02;KARGO GİDERLERİ;0,00;0,00;;",
  ];
  const up = await api.uploadWith(
    `${base()}/account-plan/imports`,
    { name: `hazir-kod-${run}.csv`, mimeType: "text/csv", buffer: Buffer.from(plan.join("\n") + "\n", "utf8") },
    { period: PERIOD },
  );
  expect(up.status(), await up.text()).toBe(201);

  for (const day of ["12", "13", "14"]) {
    const created = await api.post(`${base()}/expenses`, {
      expense_date: `${PERIOD}-${day}`,
      vendor_name: `Tedarikci ${day} ${run}`,
      receipt_number: `HK${day}${run}`,
      receipt_type: "okc_receipt",
      payment_method: "cash",
      vat_lines: [{ tax_rate: "20", tax_base: "100.00", tax_amount: "20.00" }],
    });
    expect(created.status(), await created.text()).toBe(201);
    expenses.push((await api.json<{ uuid: string }>(created)).uuid);
  }

  office = await (await browser.newContext()).newPage();
  await office.setViewportSize({ width: 1440, height: 900 });
  await uiLogin(office, DEMO.owner);
});

test.afterAll(async () => {
  await office?.context().close();
  await api?.dispose();
});

test("masraf sekmesi yalnız masraf; kod satırda hazır listeden, Tab sıradakine geçer", async () => {
  test.setTimeout(180_000);
  await office.goto(monthUrl("&tur=expense"));
  const rows = office.getByTestId("month-record");
  await expect(rows).toHaveCount(3);
  for (const k of await rows.evaluateAll((els) => els.map((e) => e.getAttribute("data-kind"))))
    expect(k).toBe("expense");

  // Tıkla: gider hesapları ana hesaba göre hazır; tek tıkla seçilir.
  const [a, b, c] = expenses;
  await row(a).getByTestId("month-record-code-edit").click();
  const picker = office.getByTestId("code-picker");
  await expect(picker).toBeVisible();
  const groups = picker.getByTestId("code-picker-group");
  await expect(groups.first()).toBeVisible();
  expect(await groups.evaluateAll((els) => els.map((e) => e.getAttribute("data-main")))).toEqual(["760", "770"]);
  // Satış ve kasa hesapları masrafın hazır listesinde yok.
  await expect(picker.locator('[data-testid="code-picker-quick-item"][data-code="600.01"]')).toHaveCount(0);
  await picker.locator('[data-testid="code-picker-group"] [data-code="770.02"]').click();
  await expect(row(a)).toHaveAttribute("data-code", "770.02", { timeout: 30_000 });
  // Seçicideki tıklama satırın yan panelini açmaz.
  await expect(office.getByTestId("month-record-sheet")).toHaveCount(0);

  // Klavye: satırda C seçiciyi açar; yazınca planda arar; Tab kaydedip
  // sıradaki kaydın seçicisini açar.
  await expect(picker).toHaveCount(0);
  await expect(async () => {
    await row(b).focus();
    await office.keyboard.press("c");
    await expect(picker).toBeVisible({ timeout: 2_000 });
  }).toPass({ timeout: 20_000 });
  // Üstte kaydın önerilen kodu (varsa), ardından son kullanılanlar.
  const top = picker.getByTestId("code-picker-quick-item");
  await expect(top.first()).toHaveAttribute("data-value", /^[sr]:/);
  await expect(picker.locator('[data-testid="code-picker-quick-item"][data-value$=":770.02"]').first()).toBeVisible();
  expect(await top.evaluateAll((els) => els.findIndex((e) => e.getAttribute("data-code") === "770.02"))).toBeLessThan(2);
  await office.keyboard.type("760.01");
  await expect(office.getByRole("option", { name: /760\.01/ }).first()).toBeVisible();
  await office.keyboard.press("Tab");
  await expect(row(b)).toHaveAttribute("data-code", "760.01", { timeout: 30_000 });
  await expect(picker).toBeVisible();
  await office.keyboard.type("770.01");
  await expect(office.getByRole("option", { name: /770\.01/ }).first()).toBeVisible();
  await office.keyboard.press("Enter");
  await expect(row(c)).toHaveAttribute("data-code", "770.01", { timeout: 30_000 });
  await expect(picker).toHaveCount(0);
});

test("Seçilenleri aç: kartın kodu seçilenlerin hepsine uygulanır, Geri al eski kodları döndürür", async () => {
  test.setTimeout(180_000);
  const [a, b, c] = expenses;
  await office.goto(monthUrl("&tur=expense"));
  await expect(office.getByTestId("month-record")).toHaveCount(3);
  await office.getByTestId("month-records-select-all").click();
  const bar = office.getByTestId("month-selection-bar");
  await expect(bar.getByTestId("month-selected")).toContainText("3 kayıt seçili");
  await bar.getByTestId("month-records-open-selected").click();
  const stack = office.getByTestId("month-stack");
  await expect(stack).toBeVisible();

  const card = stack.locator(`[data-testid="month-stack-card"][data-record="expense:${a}"]`);
  const apply = card.getByTestId("month-stack-code-apply-all");
  await apply.scrollIntoViewIfNeeded();
  await expect(apply).toHaveAttribute("data-count", "2");
  await expect(apply).toContainText("770.02");
  await apply.click();
  await expect.poll(async () => [await codeOf(b), await codeOf(c)], { timeout: 30_000 }).toEqual(["770.02", "770.02"]);

  // Geri al: her kayıt önceki koduna döner.
  // Geri al kartta (pencere açıkken bildirimdeki düğmeye tıklanamaz).
  await expect(card.getByTestId("month-stack-code-applied")).toContainText("2 kayda yazıldı");
  await card.getByTestId("month-stack-code-apply-undo").click();
  await expect.poll(async () => [await codeOf(b), await codeOf(c)], { timeout: 30_000 }).toEqual(["760.01", "770.01"]);
  expect(await codeOf(a)).toBe("770.02");

  await stack.getByTestId("month-stack-close").click();
  const confirm = office.getByTestId("month-stack-confirm-close");
  if (await confirm.isVisible().catch(() => false))
    await confirm.getByRole("button", { name: "Yine de kapat" }).click();
  await expect(stack).toHaveCount(0);
});

test("düzenleme modu 1280 px'de yana kaymaz; Liste | Düzenle listenin üstünde", async () => {
  await office.setViewportSize({ width: 1280, height: 900 });
  try {
    await office.goto(monthUrl());
    await office.getByTestId("month-edit-toggle").click();
    await expect(office).toHaveURL(/duzen=1/);
    const grid = office.getByTestId("month-edit-grid");
    await expect(grid).toBeVisible();
    const over = await grid.evaluate((el) => el.scrollWidth - el.clientWidth);
    expect(over).toBeLessThanOrEqual(1);
    const page = await office.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
    expect(page).toBeLessThanOrEqual(1);
    await office.getByTestId("month-view-list").click();
    await expect(office).not.toHaveURL(/duzen=1/);
    await expect(office.getByTestId("month-records-list")).toBeVisible();
  } finally {
    await office.setViewportSize({ width: 1440, height: 900 });
  }
});
