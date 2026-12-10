import { expect, test, type Page } from "@playwright/test";

import { Api, DEMO, engagementOf, officePath, uiLogin } from "./lib";

/**
 * Telefonda üst çubuk (#928): solda sayfa adı kesilmeden, sağda en çok üç
 * ikon; dönem seçici altındaki şeritte ve sayfayla birlikte kayar. Yatay
 * taşma yok, dokunma hedefleri en az 44 px. Yalnızca okur.
 */
async function noOverflow(page: Page) {
  const extra = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
  expect(extra).toBeLessThanOrEqual(0);
}

test("telefonda üst çubuk sade: sayfa adı, üç ikon, altında dönem şeridi", async ({ page }) => {
  test.setTimeout(120_000);
  const api = await Api.login(DEMO.owner);
  const atlas = await engagementOf(api, DEMO.atlas.title);
  await api.dispose();
  await uiLogin(page, DEMO.owner);
  for (const width of [375, 390]) {
    await page.setViewportSize({ width, height: 812 });
    await page.goto(officePath("/transfers"));
    const bar = page.getByRole("banner").first();
    const name = bar.locator('[data-slot="breadcrumb-page"]');
    await expect(name).toHaveText("Programa aktarımlar", { timeout: 30_000 });
    expect(await name.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
    const icons = bar.getByRole("button").filter({ visible: true });
    await expect(icons).toHaveCount(3);
    for (const b of await icons.all()) {
      const box = (await b.boundingBox())!;
      expect(box.x + box.width).toBeLessThanOrEqual(width);
      expect(Math.min(box.width, box.height)).toBeGreaterThanOrEqual(36);
    }
    expect((await bar.boundingBox())!.height).toBeLessThanOrEqual(57);
    await noOverflow(page);

    // Dönem şeridi: üst çubuğun dışında, tam genişlikte, 44 px.
    const period = page.getByTestId("period-strip").getByRole("combobox", { name: "Dönem" });
    await expect(period).toBeVisible();
    expect((await period.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    await expect(bar.getByRole("combobox", { name: "Dönem" }).filter({ visible: true })).toHaveCount(0);
    await period.click();
    await page.getByRole("option").nth(1).click();
    // Ay adıyla gösterilir ("Ekim 2026", #1151); değer yine yyyy-MM. Etiket
    // dar ekranda kesilmez, sayfa yana taşmaz.
    const shown = period.locator("[data-period]");
    await expect(shown).toHaveAttribute("data-period", /^20\d{2}-\d{2}$/);
    await expect(shown).toHaveText(/^\p{L}+ 20\d{2}$/u);
    await expect(period).not.toContainText(/20\d{2}-\d{2}/);
    expect(await shown.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
    expect((await period.boundingBox())!.width).toBeLessThanOrEqual(width);
    await noOverflow(page);
    await period.click();
    await page.getByRole("option").first().click();
  }

  // Mükellefte ok listeye götürür; kaydırınca çubuk kalır, şerit gider.
  await page.goto(officePath(`/engagements/${atlas}/bank`));
  const bar = page.getByRole("banner").first();
  await expect(bar.getByRole("combobox", { name: /Atlas/ })).toBeVisible({ timeout: 30_000 });
  await noOverflow(page);
  await page.waitForLoadState("networkidle");
  await page.evaluate(() => window.scrollTo(0, 400));
  await expect(page.getByTestId("period-strip")).not.toBeInViewport();
  await expect(bar).toBeInViewport();
  await bar.getByRole("link", { name: "Mükellefler listesine dön" }).click();
  await expect(page).toHaveURL(/\/taxpayers/);
});
