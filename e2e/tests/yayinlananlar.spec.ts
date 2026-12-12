import { expect, test } from "@playwright/test";

import { DEMO, officePath, uiLogin } from "./lib";

/**
 * Yayınlananlar ve diğer çıktılar (#1167): ofis bir maddeyi onaylar,
 * "Yayınlananlar"da sayılarla görür, başlığı düzenler, geri çeker
 * (herkese açık bağlantı kapanır) ve yeniden yayınlar. Kurumsal kimlikte
 * e-posta imzası adla önizlenir, hikâye görseli iner.
 *
 * Veri: demo seed'in uydurma maddeleri; ağa çıkılmaz.
 */
test("yayınlananlar: düzenle, geri çek, yeniden yayınla; imza ve hikâye", async ({
  page,
  browser,
}) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await uiLogin(page, DEMO.owner);
  await page.goto(officePath("/mevzuat"));
  await page.getByTestId("legislation-filter-all").click();
  const row = page
    .getByTestId("legislation-item")
    .filter({ has: page.getByTestId("legislation-approve") })
    .first();
  await row.getByTestId("legislation-approve").click();
  const stamp = Date.now().toString().slice(-5);
  await page.getByRole("dialog").getByLabel("Başlık").fill(`Arşiv ${stamp}`);
  await page.getByTestId("legislation-approve-submit").click();
  const url = await page.getByTestId("legislation-share-url").inputValue();
  await page.keyboard.press("Escape");

  await page.getByTestId("legislation-filter-published").click();
  await expect(page.getByTestId("legislation-posts-totals")).toBeVisible();
  const post = page
    .getByTestId("legislation-post")
    .filter({ hasText: `Arşiv ${stamp}` });
  await expect(post).toContainText("Yayında");

  await post.getByTestId("legislation-post-edit").click();
  await page.getByLabel("Başlık").fill(`Arşiv düzenlendi ${stamp}`);
  await page.getByTestId("legislation-post-save").click();
  const edited = page
    .getByTestId("legislation-post")
    .filter({ hasText: `Arşiv düzenlendi ${stamp}` });
  await expect(edited).toBeVisible();

  await edited.getByTestId("legislation-post-withdraw").click();
  await expect(edited).toContainText("Geri çekildi");
  const guest = await browser.newContext();
  const pub = await guest.newPage();
  const closed = await pub.goto(url);
  expect(closed?.status()).toBe(404);

  await edited.getByTestId("legislation-post-republish").click();
  await expect(edited).toContainText("Yayında");
  await pub.goto(url);
  await expect(
    pub.getByTestId("public-legislation-post").getByRole("heading", {
      level: 1,
    }),
  ).toHaveText(`Arşiv düzenlendi ${stamp}`);
  await guest.close();

  // E-posta imzası ve hikâye.
  await page.goto(officePath("/kurumsal-kimlik"));
  await page.getByTestId("signature-name").fill("Deneme Kişi");
  await expect(
    page
      .frameLocator('[data-testid="brand-preview-signature"]')
      .locator("body"),
  ).toContainText("Deneme Kişi");
  await page.getByTestId("brand-preview-tab-story").click();
  await expect(page.getByTestId("brand-preview-story")).toBeVisible();
  const story = page.waitForEvent("download");
  await page.getByTestId("brand-download-story").click();
  expect((await story).suggestedFilename()).toBe("hikaye.png");
});
