import { expect, test } from "@playwright/test";

import { DEMO, officePath, uiLogin } from "./lib";

/** 1×1 saydam PNG (üst bant görseli; ağa çıkılmaz). */
const PNG_1X1 =
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==";

/**
 * Ofis web sitesi (O1): sahip panelde siteyi düzenler, önizler, yayınlar;
 * site /site/<alt alan> adresinde oturumsuz açılır. Gizli blok görünmez,
 * yayınlanmamış düzenleme siteye geçmez.
 *
 * #1167: şablon, üst bant görseli, Yazılar ve Mevzuat blokları,
 * "Mükellefimiz olun" formu (KVKK onayı) ve paneldeki Başvurular.
 *
 * Veri: demo ofisinin kendi sitesi (office_sites; demo seed yayında,
 * iki yazıyla kurar) ve sitesine gelen başvurular; başka dosyanın verisine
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
    // Demo seed siteyi yayınlar (yazılar ve mevzuat dolu); test kendi
    // başlığıyla yeniden yayınlar.
    await expect(page.getByTestId("site-status")).toBeVisible();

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

  test("şablon, görsel, yazı, mevzuat, başvuru formu (#1167)", async ({
    page,
    browser,
  }) => {
    const run = Date.now().toString().slice(-6);
    const visitorName = `Ziyaretçi ${run}`;
    await page.setViewportSize({ width: 1440, height: 900 });
    await uiLogin(page, DEMO.owner);
    await page.goto(officePath("/site"));

    // Modern şablon; üst banda görsel (1×1 PNG, ağa çıkmadan).
    await page.getByTestId("site-template-modern").click();
    await page.getByTestId("site-block-banner").click();
    await page.getByTestId("site-image-input").setInputFiles({
      name: "banner.png",
      mimeType: "image/png",
      buffer: Buffer.from(PNG_1X1, "base64"),
    });
    await expect(page.getByTestId("site-image-preview")).toBeVisible();

    // Yazılar bloğu: varsayılanda gizli; göster (yeniden denemede zaten
    // görünür) ve bir yazı ekle.
    await page.getByTestId("site-block-articles").click();
    const show = page
      .getByTestId("site-blocks")
      .locator("li", { has: page.getByTestId("site-block-articles") })
      .getByRole("button", { name: "Göster" });
    if (await show.count()) await show.click();
    // Demo seed'in iki yazısı var: yeni yazı en sonda.
    await page.getByTestId("site-add-item").click();
    await page
      .getByLabel("Yazı başlığı")
      .last()
      .fill(`Yıl sonu hatırlatmaları ${run}`);
    await page
      .getByLabel("Yazı", { exact: true })
      .last()
      .fill("Kısa bir not.");

    await page.getByTestId("site-publish").click();
    await expect(page.getByTestId("site-status")).toContainText("Yayında");

    // Oturumsuz ziyaretçi: şablon, görsel, yazı, mevzuat bloğu, form.
    const visitor = await browser.newPage();
    await visitor.goto(`/site/${sub}`);
    await expect(visitor.getByTestId("office-site")).toHaveAttribute(
      "data-template",
      "modern",
    );
    const banner = visitor.getByTestId("office-site-banner").locator("img");
    await expect(banner).toBeVisible();
    await expect(banner).toHaveJSProperty("naturalWidth", 1);
    await expect(visitor.getByTestId("office-site-articles")).toContainText(
      `Yıl sonu hatırlatmaları ${run}`,
    );
    await expect(visitor.getByTestId("office-site-legislation")).toBeVisible();
    await expect(
      visitor.locator('meta[property="og:image"]').first(),
    ).toHaveAttribute("content", /opengraph-image/);

    const form = visitor.getByTestId("site-signup-form");
    await form.getByLabel("Ad soyad").fill(visitorName);
    await form.getByLabel("E-posta").fill(`ziyaretci-${run}@example.com`);
    // Onay olmadan gönderilmez.
    await visitor.getByTestId("site-signup-submit").click();
    await expect(visitor.getByTestId("site-signup-error")).toContainText(
      "aydınlatma",
    );
    await visitor.getByTestId("site-signup-consent").click();
    await visitor.getByTestId("site-signup-submit").click();
    await expect(visitor.getByTestId("site-signup-sent")).toBeVisible();

    // "Tümü": ofisin mevzuat sayfası oturumsuz açılır.
    const list = await visitor.goto(`/mevzuat/${DEMO.org}`);
    expect(list?.status()).toBe(200);
    await expect(
      visitor.getByRole("heading", { level: 1, name: "Mevzuat gündemi" }),
    ).toBeVisible();
    await visitor.close();

    // Başvurular sekmesi: yeni başvuru görünür, "Arandı" işaretlenir.
    await page.reload();
    await page.getByTestId("site-tab-applications").click();
    const row = page
      .getByTestId("site-application")
      .filter({ hasText: visitorName });
    await expect(row).toBeVisible();
    await expect(row).toContainText("Yeni");
    await row.getByRole("combobox").click();
    await page.getByRole("option", { name: "Arandı" }).click();
    await expect(row.getByRole("combobox")).toContainText("Arandı");

    // Sonraki koşular için klasik şablona dön.
    await page.getByTestId("site-tab-site").click();
    await page.getByTestId("site-template-klasik").click();
    await page.getByTestId("site-publish").click();
    await expect(page.getByTestId("site-status")).toContainText("Yayında");
  });

  test("bilinmeyen site 404", async ({ page }) => {
    const res = await page.goto("/site/boyle-bir-ofis-yok");
    expect(res?.status()).toBe(404);
  });
});
