import { expect, test } from "@playwright/test";

import { DEMO, officePath, uiLogin } from "./lib";

/**
 * Ofis web sitesi (O1): sahip panelde siteyi düzenler, önizler, yayınlar;
 * site /site/<alt alan> adresinde oturumsuz açılır. Gizli blok görünmez,
 * yayınlanmamış düzenleme siteye geçmez.
 *
 * Veri: demo ofisinin kendi sitesi (office_sites); başka dosyanın verisine
 * dokunmaz.
 */
test.describe.serial("ofis web sitesi", () => {
  const sub = DEMO.org;
  const title = `Demo SMMM ${Date.now().toString().slice(-5)}`;

  test("kur, önizle, yayınla, herkese açık aç", async ({ page, browser }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await uiLogin(page, DEMO.owner);
    await page.goto(officePath("/site"));
    await expect(
      page.getByRole("heading", { level: 1, name: "Web sitesi" }),
    ).toBeVisible();
    await expect(page.getByTestId("site-status")).toContainText(
      "Yayında değil",
    );

    // Site başlığı (tarayıcı sekmesi), üst bant başlığı ve iletişim telefonu.
    await page.getByLabel("Site başlığı").fill(title);
    await page.getByTestId("site-block-banner").click();
    await page.getByLabel("Başlık", { exact: true }).fill(title);
    await page.getByTestId("site-block-contact").click();
    await page.getByLabel("Telefon").fill("0212 555 00 00");
    await page.getByLabel("WhatsApp numarası").fill("905321234567");

    // Önizleme kaydedilmemiş taslağı gösterir.
    await page.getByTestId("site-preview").click();
    const preview = page.getByRole("dialog");
    await expect(
      preview.getByRole("heading", { level: 1, name: title }),
    ).toBeVisible();
    await page.keyboard.press("Escape");

    await page.getByTestId("site-publish").click();
    await expect(page.getByTestId("site-status")).toContainText("Yayında");
    await expect(page.getByTestId("site-live-link")).toContainText(
      `/site/${sub}`,
    );

    // Oturumsuz ziyaretçi.
    const visitor = await browser.newPage();
    await visitor.goto(`/site/${sub}`);
    await expect(
      visitor.getByRole("heading", { level: 1, name: title }),
    ).toBeVisible();
    await expect(visitor).toHaveTitle(title);
    await expect(
      visitor.getByRole("link", { name: "0212 555 00 00" }),
    ).toHaveAttribute("href", "tel:02125550000");
    await expect(
      visitor.getByRole("link", { name: "WhatsApp'tan yazın" }),
    ).toHaveAttribute("href", "https://wa.me/905321234567");
    // Varsayılan taslakta ekip ve duyurular gizli.
    await expect(visitor.getByTestId("office-site-team")).toHaveCount(0);
    await expect(visitor.getByTestId("office-site-announcements")).toHaveCount(
      0,
    );
    await expect(visitor.getByTestId("office-site-login")).toHaveAttribute(
      "href",
      "/login",
    );

    // Yayından sonraki düzenleme, yeniden yayınlanana kadar siteye geçmez.
    await page.getByTestId("site-block-banner").click();
    await page.getByLabel("Başlık", { exact: true }).fill(`${title} yeni`);
    await page.getByTestId("site-save").click();
    await expect(page.getByTestId("site-status")).toContainText(
      "yayınlanmamış değişiklik var",
    );
    await visitor.reload();
    await expect(
      visitor.getByRole("heading", { level: 1, name: title, exact: true }),
    ).toBeVisible();
    await visitor.close();
  });

  test("bilinmeyen site 404", async ({ page }) => {
    const res = await page.goto("/site/boyle-bir-ofis-yok");
    expect(res?.status()).toBe(404);
  });
});
