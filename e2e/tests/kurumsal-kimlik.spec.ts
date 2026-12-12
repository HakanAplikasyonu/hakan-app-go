import { expect, test } from "@playwright/test";

import { DEMO, officePath, uiLogin } from "./lib";

/**
 * Kurumsal kimlik ve mevzuat paylaşımı (#1167): ofis hazır renk ve slogan
 * seçip kaydeder, antetli kağıdı indirir; bir mevzuat maddesini onaylayınca
 * paylaşım penceresi açılır (bağlantı, WhatsApp, PDF); bağlantı oturumsuz
 * açılır ve ofisin markasıyla görünür.
 *
 * Veri: demo seed'in uydurma maddeleri; ağa çıkılmaz.
 */
test("kurumsal kimlik: kaydet, antetli kağıt, mevzuat paylaşımı", async ({
  page,
  browser,
}) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await uiLogin(page, DEMO.owner);
  await page.goto(officePath("/kurumsal-kimlik"));
  await expect(
    page.getByRole("heading", { level: 1, name: "Kurumsal kimlik" }),
  ).toBeVisible();

  const slogan = `Güvenilir çözüm ortağınız ${Date.now().toString().slice(-4)}`;
  await page.getByTestId("brand-palette-zumrut").click();
  await expect(page.getByTestId("brand-primary")).toHaveValue("#0f766e");
  await page.getByTestId("brand-slogan").fill(slogan);
  await page.getByTestId("brand-phone").fill("0212 555 00 00");
  // Canlı önizleme kaydetmeden değişir.
  await expect(page.getByTestId("brand-preview-letterhead")).toContainText(
    slogan,
  );
  await page.getByTestId("brand-save").click();
  await expect(page.getByText("Kurumsal kimlik kaydedildi.")).toBeVisible();

  await page.reload();
  await expect(page.getByTestId("brand-slogan")).toHaveValue(slogan);
  await expect(page.getByTestId("brand-preview-letterhead")).toContainText(
    "0212 555 00 00",
  );

  const pdf = page.waitForEvent("download");
  await page.getByTestId("brand-download-letterhead").click();
  expect((await pdf).suggestedFilename()).toBe("antetli-kagit.pdf");

  await page.getByTestId("brand-preview-tab-card").click();
  await expect(page.getByTestId("brand-preview-card")).toBeVisible();

  // Bir maddeyi onayla: paylaşım penceresi açılır.
  await page.goto(officePath("/mevzuat"));
  await page.getByTestId("legislation-filter-all").click();
  const row = page
    .getByTestId("legislation-item")
    .filter({ has: page.getByTestId("legislation-approve") })
    .first();
  await row.getByTestId("legislation-approve").click();
  const title = `Paylaşım duyurusu ${Date.now().toString().slice(-5)}`;
  await page.getByRole("dialog").getByLabel("Başlık").fill(title);
  await page.getByTestId("legislation-approve-submit").click();

  const share = page.getByTestId("legislation-share-dialog");
  await expect(share).toBeVisible();
  const url = page.getByTestId("legislation-share-url");
  await expect(url).toHaveValue(/\/mevzuat\/demo-smmm\/[0-9a-f-]{36}$/);
  await expect(share.getByTestId("legislation-share-whatsapp")).toHaveAttribute(
    "href",
    /^https:\/\/wa\.me\/\?text=/,
  );
  const postPdf = page.waitForEvent("download");
  await share.getByTestId("legislation-share-pdf").click();
  expect((await postPdf).suggestedFilename()).toMatch(/^mevzuat-.*\.pdf$/);
  const publicUrl = await url.inputValue();
  await page.keyboard.press("Escape");
  await expect(page.getByTestId("legislation-share").first()).toBeVisible();

  // Oturumsuz: ofisin markasıyla bülten.
  const guest = await browser.newContext();
  const pub = await guest.newPage();
  await pub.goto(publicUrl);
  const bulletin = pub.getByTestId("public-legislation-post");
  await expect(bulletin.getByRole("heading", { level: 1 })).toHaveText(title);
  await expect(bulletin).toContainText(slogan);
  await expect(pub.getByTestId("public-legislation-original")).toHaveAttribute(
    "href",
    /^https:\/\/www\.resmigazete\.gov\.tr\//,
  );
  await expect(pub.locator('meta[name="robots"]')).toHaveAttribute(
    "content",
    /noindex/,
  );
  await guest.close();
});
