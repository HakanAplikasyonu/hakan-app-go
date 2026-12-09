import { expect, test, type Page } from "@playwright/test";

import { addConsentedTaxpayer, Api, DEMO, officePath, uiLogin, uniqueVkn } from "./lib";

/**
 * Toplu hesap değişikliği (#1154): Luca önizlemesinden açılan panelde süzgeç
 * (hesap kodu başı + açıklamada geçen söz) ve yeni kod yazılır; önce neyin
 * değişeceği (önce → sonra) görünür ve bu aşamada hiçbir şey değişmez.
 * Onaylanınca yalnız süzgece uyan taslak satır değişir; "Geri al" eski koda
 * döndürür. Luca'ya bir şey gönderilmez.
 *
 * Veri: her koşuda yeni bir mükellef ve ona API ile açılan iki taslak fiş
 * (Ekim 2026). Başka dosyanın kaydına dokunmaz.
 */
test.describe.configure({ mode: "serial" });

const PERIOD = "2026-10";
const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Hesap Değişikliği ${run} Ltd. Şti.` };

let api: Api;
let office: Page;
let engagement = "";
let fuel = "";
let other = "";

const draft = async (description: string) => {
  const created = await api.json<{ uuid: string; period: string }>(
    await api.post(`/v1/tenant/engagements/${engagement}/journal-drafts`, {
      entry_type: "mahsup",
      entry_date: `${PERIOD}-15T00:00:00Z`,
      description,
      lines: [
        { account: "770.01", description, debit: "80.00", credit: "0" },
        { account: "320.01", description: "Test satıcı", debit: "0", credit: "80.00" },
      ],
    }),
  );
  expect(created.period).toBe(PERIOD);
  return created.uuid;
};

const firstLine = async (uuid: string) => {
  const d = await api.json<{ items: { line_no: number; account: string }[] }>(
    await api.get(`/v1/tenant/engagements/${engagement}/journal-drafts/${uuid}`),
  );
  return d.items.find((l) => l.line_no === 1)?.account;
};

test.beforeAll(async ({ browser }) => {
  test.setTimeout(180_000);
  api = await Api.login(DEMO.owner);
  engagement = await addConsentedTaxpayer(browser, api, taxpayer, "hesapdegisikligi");
  fuel = await draft(`E2E akaryakıt ${run}`);
  other = await draft(`E2E kırtasiye ${run}`);

  office = await (await browser.newContext()).newPage();
  await uiLogin(office, DEMO.owner);
});

test.afterAll(async () => {
  await office?.context().close();
  await api?.dispose();
});

test("öneri → onay → kodlar değişir → geri al", async () => {
  await office.goto(officePath(`/engagements/${engagement}/journals/preview?period=${PERIOD}`));
  await office.getByTestId("luca-preview-account-change").click();
  await expect(office).toHaveURL(/panel=account-change/);
  const panel = office.getByTestId("account-change-panel");
  await expect(panel).toBeVisible();

  // Mevcut hesap kodunun başı zorunlu: kasa, banka, KDV satırları
  // yanlışlıkla değişmesin. Yazılmadan öneri hazırlanmaz.
  await panel.getByTestId("account-change-text").fill("AKARYAKIT");
  await panel.getByTestId("account-change-target").fill("770.05");
  await panel.getByTestId("account-change-preview").click();
  await expect(panel.getByRole("alert")).toContainText("hesap kodunun başını");
  await expect(panel.getByTestId("account-change-prefix")).toHaveAttribute("aria-invalid", "true");
  await expect(panel.getByTestId("account-change-row")).toHaveCount(0);

  // Sunucu da öneki ister.
  const refused = await api.post(`/v1/tenant/engagements/${engagement}/journal-account-changes`, {
    period: PERIOD,
    text: "akaryakıt",
    target_account: "770.05",
  });
  expect(refused.status()).toBe(400);
  expect(await refused.text()).toContain("ACCOUNT_PREFIX_REQUIRED");

  await panel.getByTestId("account-change-prefix").fill("770");
  await panel.getByTestId("account-change-preview").click();

  // Önizleme: yalnız akaryakıt satırı, önce → sonra; henüz bir şey değişmedi.
  const rows = panel.getByTestId("account-change-row");
  await expect(rows).toHaveCount(1);
  await expect(rows.first()).toContainText("770.01");
  await expect(rows.first()).toContainText("770.05");
  await expect(rows.first()).toContainText("akaryakıt");
  expect(await firstLine(fuel)).toBe("770.01");

  // Onay: tek satır değişir, öteki fiş yerinde kalır.
  await panel.getByTestId("account-change-apply").click();
  await expect(panel.getByTestId("account-change-summary")).toContainText("770.05");
  await expect.poll(() => firstLine(fuel)).toBe("770.05");
  expect(await firstLine(other)).toBe("770.01");

  // Geri al: eski koda döner.
  await panel.getByTestId("account-change-undo").click();
  await expect(panel.getByTestId("account-change-undo")).toHaveCount(0);
  await expect.poll(() => firstLine(fuel)).toBe("770.01");
  expect(await firstLine(other)).toBe("770.01");
});
