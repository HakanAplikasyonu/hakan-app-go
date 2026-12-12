import { expect, test } from "@playwright/test";

import { addConsentedTaxpayer, Api, DEMO, deriveUbl, officePath, uiLogin, uniqueVkn, waitForUploads } from "./lib";

/**
 * Ekranlarda hiyerarşi (#710): üst çubuktaki konum ofis → mükellef → dönem
 * → sayfa → kayıt sırasını gösterir. Fatura ayrıntısında "Faturalar"
 * listeye geri götürür; dönem sayfanın dönemiyle aynıdır.
 *
 * Veri: demo ofisine her koşuda yeni bir mükellef; Atlas'ın satış faturası
 * (atlas-01, Ekim 2026) ona türetilir. Demo seed fatura yüklemez: Atlas'ın
 * Ekim faturaları ancak başka bir dosya yüklediyse vardır (CI payında yok).
 */
const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Konum ${run} A.Ş.` };

test("konum: ofis → mükellef → dönem → sayfa → kayıt; kayıttan listeye dönülür (#710)", async ({
  browser,
  page,
}) => {
  test.setTimeout(240_000);
  await page.setViewportSize({ width: 1440, height: 900 });
  const api = await Api.login(DEMO.owner);
  const engagement = await addConsentedTaxpayer(browser, api, taxpayer, "konum");
  const base = `/v1/tenant/engagements/${engagement}`;
  const up = await api.upload(`${base}/ubl-uploads`, deriveUbl("atlas-01-temel-satis.xml", taxpayer.vkn, taxpayer.title));
  expect(up.status(), await up.text()).toBeLessThan(300);
  await waitForUploads(api, engagement, 1);
  const invoice = (
    await api.json<{ items: { uuid: string }[] }>(
      await api.get(`${base}/invoices?period=2026-10&limit=1`),
    )
  ).items[0];
  expect(invoice).toBeTruthy();
  await api.dispose();

  await uiLogin(page, DEMO.owner);
  await page.goto(
    officePath(`/engagements/${engagement}/invoices?period=2026-10`),
  );
  const crumbs = page.getByRole("navigation", { name: "Konum" });
  await expect(
    crumbs.getByRole("combobox", { name: /Mükellef değiştir/ }),
  ).toContainText(taxpayer.title);
  await expect(crumbs.getByTestId("crumb-period")).toHaveText("Ekim 2026");
  await expect(crumbs.locator('[aria-current="page"]')).toHaveText("Faturalar");

  // Kayıt ayrıntısı: son halka "Kayıt", sayfa adı listeye götürür.
  await page.goto(
    officePath(`/engagements/${engagement}/invoices/${invoice!.uuid}`),
  );
  await expect(crumbs.locator('[aria-current="page"]')).toHaveText("Kayıt");
  await expect(crumbs.getByTestId("crumb-period")).toHaveText("Ekim 2026");
  await crumbs.getByRole("link", { name: "Faturalar" }).click();
  await expect(page).toHaveURL(
    new RegExp(`/engagements/${engagement}/invoices(\\?|$)`),
  );
  await expect(crumbs.locator('[aria-current="page"]')).toHaveText("Faturalar");
});
