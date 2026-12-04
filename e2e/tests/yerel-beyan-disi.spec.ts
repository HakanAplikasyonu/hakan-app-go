import { expect, test } from "@playwright/test";

import { addConsentedTaxpayer, Api, DEMO, deriveUbl, expectNoRawText, officePath, uiLogin, uniqueVkn, waitForUploads, pickOption } from "./lib";

/**
 * Beyan dışı bırakma (#546): tedarikçi aynı faturayı ikinci bir numarayla
 * gönderir, "olası mükerrer" uyarısı çıkar. Uyarıdan kopya beyan dışı
 * bırakılır: uyarı kapanır, KDV beyanı tek faturaya iner, fatura listede
 * "Beyan dışı" rozetiyle kalır. "Beyana geri al" her şeyi eski hâline döndürür.
 * Kilitli dönemde aynı karar değişiklik talebi olarak bekler.
 *
 * Veri: demo ofisine her koşuda yeni bir mükellef; Atlas'ın gelen faturası
 * (atlas-05, Ekim 2026) iki farklı numarayla bu mükellefe türetilir. Başka
 * dosyanın kaydına dokunmaz.
 */
const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Beyan Dışı ${run} A.Ş.` };
const period = "2026-10";

type Warning = { uuid: string; code: string; status: string };

test("mükerrer fatura uyarıdan beyan dışı bırakılır, KDV düşer, geri alınır", async ({ browser, page }) => {
  test.setTimeout(240_000);
  const api = await Api.login(DEMO.owner);
  const engagement = await addConsentedTaxpayer(browser, api, taxpayer, "beyandisi");
  const base = `/v1/tenant/engagements/${engagement}`;

  const original = deriveUbl("atlas-05-iade-alis.xml", taxpayer.vkn, taxpayer.title);
  const copy = deriveUbl("atlas-05-iade-alis.xml", taxpayer.vkn, taxpayer.title);
  const xml = copy.buffer.toString("utf8");
  // Faturanın kendi numarası: kök öğenin ilk ID'si (sonrakiler VKN, satır…).
  const number = xml.match(/<(?:cbc:)?ID\b[^>]*>([A-Z0-9]{3}20\d{2}\d{9})</)?.[1];
  expect(number, "fatura numarası").toBeTruthy();
  const copyNumber = `${number!.slice(0, 7)}999999999`;
  copy.buffer = Buffer.from(xml.split(number!).join(copyNumber), "utf8");
  copy.name = "e2e-kopya.xml";
  for (const [i, file] of [original, copy].entries()) {
    const up = await api.upload(`${base}/ubl-uploads`, file);
    expect(up.status(), await up.text()).toBeLessThan(300);
    await waitForUploads(api, engagement, i + 1);
  }

  const inputVat = async () =>
    (await api.json<{ totals: { input_vat: string } }>(await api.get(`${base}/vat-forecast?period=${period}`))).totals
      .input_vat;
  const warning = async () =>
    (await api.json<{ items: Warning[] }>(await api.get(`${base}/warnings?limit=50`))).items.filter(
      (w) => w.code === "POSSIBLE_DUPLICATE" && w.status === "open",
    );
  await expect.poll(async () => (await warning()).length).toBe(1);
  expect(await inputVat()).toBe("1800.00");

  // Uyarı panelinden: form "mükerrer" nedeni ve uyarının gösterdiği asıl
  // faturayla açık gelir.
  await uiLogin(page, DEMO.owner);
  await page.goto(officePath(`/engagements/${engagement}/warnings?view=list`));
  await page.getByRole("row").filter({ hasText: "Olası mükerrer" }).getByText("Olası mükerrer").first().click();
  const sheet = page.getByTestId("warning-sheet");
  await expect(sheet.getByRole("button", { name: "Mükerrer değil", exact: true })).toBeVisible();
  await sheet.getByRole("button", { name: "Mükerrer, bunu beyan dışı bırak" }).click();
  const box = sheet.getByTestId("invoice-exclusion");
  await expect(box.getByLabel("Neden", { exact: true })).toHaveAttribute("data-value", "duplicate");
  await expect(box.getByRole("radio", { name: new RegExp(number!) })).toBeChecked();
  await box.getByLabel("Açıklama (isteğe bağlı)").fill("Tedarikçi iki kez gönderdi.");
  await box.getByRole("button", { name: "Beyan dışı bırak", exact: true }).click();
  await expect(page.getByText("Fatura beyan dışı bırakıldı.").first()).toBeVisible();
  await expect(sheet.getByText("Bu uyarı kapandı.")).toBeVisible();

  // Uyarı kendiliğinden kapandı, KDV tek faturaya indi.
  await expect.poll(async () => (await warning()).length).toBe(0);
  expect(await inputVat()).toBe("900.00");

  // Fatura listede "Beyan dışı" rozetiyle kalır; filtre gizler.
  await page.goto(officePath(`/engagements/${engagement}/invoices?period=${period}`));
  const row = page.getByRole("row").filter({ hasText: copyNumber });
  await expect(row.getByTestId("invoice-excluded-badge")).toHaveText("Beyan dışı");
  await expect(page.getByTestId("invoice-excluded-badge")).toHaveCount(1);
  await page.goto(officePath(`/engagements/${engagement}/invoices?period=${period}&beyan=girenler`));
  await expect(page.getByRole("row").filter({ hasText: number! })).toHaveCount(1);
  await expect(row).toHaveCount(0);

  // Ayrıntıdan geri alınır: KDV ve uyarı eski hâline döner.
  const excluded = (
    await api.json<{ items: { uuid: string; invoice_number: string }[] }>(await api.get(`${base}/invoices?limit=10`))
  ).items.find((i) => i.invoice_number === copyNumber);
  await page.goto(officePath(`/engagements/${engagement}/documents?belge=${excluded!.uuid}`));
  const detail = page.getByTestId("invoice-exclusion");
  await expect(detail).toContainText("Mükerrer: aynı faturanın ikinci kaydı.");
  await expect(detail.getByRole("link", { name: number! })).toBeVisible();
  await expect(detail).toContainText("Tedarikçi iki kez gönderdi.");
  // KDV'si hiçbir ayda indirilmeyen faturada indirim dönemi kutusu yok.
  await expect(page.getByRole("region", { name: "KDV indirim dönemi" })).toHaveCount(0);
  await detail.getByRole("button", { name: "Beyana geri al" }).click();
  await expect(detail.getByRole("button", { name: "Beyan dışı bırak", exact: true })).toBeVisible();
  await expect.poll(inputVat).toBe("1800.00");
  await expect.poll(async () => (await warning()).length).toBe(1);

  // Kilitli dönemde karar talep olarak bekler; uygulanınca geçerli olur.
  const locked = await api.post(`${base}/periods/${period}/lock`);
  expect(locked.status(), await locked.text()).toBe(200);
  await page.reload();
  await detail.getByRole("button", { name: "Beyan dışı bırak", exact: true }).click();
  await pickOption(detail.getByLabel("Neden", { exact: true }), "not_this_taxpayer");
  await detail.getByRole("button", { name: "Beyan dışı bırak", exact: true }).click();
  await expect(page.getByText(/kilitli olduğu için fatura değişmedi/)).toBeVisible();
  expect(await inputVat()).toBe("1800.00");
  await page.goto(officePath(`/engagements/${engagement}?talepler=ac`));
  const requests = page.locator("#change-requests-list");
  await expect(requests).toContainText("beyan dışı bırakılmak isteniyor");
  await expectNoRawText(requests);
  await requests.getByRole("button", { name: /Uygula/ }).first().click();
  await expect.poll(inputVat).toBe("900.00");
  await api.dispose();
});
