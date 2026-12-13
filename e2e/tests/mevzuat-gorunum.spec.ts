import { mkdirSync } from "node:fs";
import path from "node:path";

import { expect, test, type Page } from "@playwright/test";

import { DEMO, officePath, uiLogin } from "./lib";

/**
 * Mevzuat görünümü (#1167): akış, okuma görünümü, herkese açık paylaşım
 * sayfası ve antetli PDF; 1440 ve 390 genişlikte, açık ve koyu temada tam
 * sayfa görüntü. Görüntüler e2e/demo-luca/mevzuat/ altına yazılır (CI
 * "demo-luca" artefaktı); karşılaştırılmaz, tasarım incelemesi içindir.
 *
 *   npx playwright test --grep @demo mevzuat-gorunum
 */
test.describe.configure({ mode: "serial" });

const OUT = path.resolve(__dirname, "..", "demo-luca", "mevzuat");

async function settle(page: Page) {
  await page.waitForLoadState("networkidle").catch(() => undefined);
  await page.evaluate(() => document.fonts.ready);
  await expect
    .poll(async () => page.locator('[data-slot="skeleton"]').count(), { timeout: 15_000 })
    .toBe(0)
    .catch(() => undefined);
  await page.waitForTimeout(500);
}

async function shot(page: Page, name: string) {
  await settle(page);
  mkdirSync(OUT, { recursive: true });
  await page.screenshot({ path: path.join(OUT, `${name}.png`), fullPage: true });
}

for (const width of [1440, 390]) {
  for (const mode of ["light", "dark"] as const) {
    test(`@demo mevzuat görünümü ${width} ${mode}`, async ({ page }) => {
      await page.setViewportSize({ width, height: width === 390 ? 844 : 900 });
      await uiLogin(page, DEMO.owner);
      await page.evaluate((m) => {
        localStorage.setItem("app.palette", "m3");
        localStorage.setItem("app.theme", m);
      }, mode);
      const tag = `${width}-${mode}`;

      await page.goto(officePath("/mevzuat"));
      await expect(page.getByTestId("legislation-item").first()).toBeVisible();
      await shot(page, `01-akis-${tag}`);

      const kdv = page
        .getByTestId("legislation-item")
        .filter({ has: page.getByRole("button", { name: /Katma Değer Vergisi/ }) });
      await kdv.getByTestId("legislation-preview-open").click();
      await expect(page.getByTestId("legislation-detail-sections")).toBeVisible();
      await shot(page, `02-okuma-${tag}`);
      await page.keyboard.press("Escape");

      await page.getByTestId("legislation-category-sgk").click();
      await expect(page.getByTestId("legislation-clear-filters")).toBeVisible();
      await shot(page, `03-suzgec-${tag}`);

      // Yayındaki bir paylaşım: okuma görünümü ve herkese açık sayfa.
      await page.getByTestId("legislation-clear-filters").click();
      await page.getByTestId("legislation-status").click();
      await page.getByRole("option", { name: "Yayındakiler" }).click();
      await page.getByTestId("legislation-item").first().getByTestId("legislation-preview-open").click();
      const site = page.getByTestId("legislation-detail-site");
      await expect(site).toBeVisible();
      await shot(page, `04-yayinda-${tag}`);
      if (mode === "light") {
        const href = await site.getAttribute("href");
        if (width === 1440) {
          const dl = page.waitForEvent("download");
          await page.getByTestId("legislation-detail-pdf").click();
          await (await dl).saveAs(path.join(OUT, "antetli.pdf"));
        }
        await page.goto(href ?? "/");
        await expect(page.getByTestId("public-legislation-post")).toBeVisible();
        await shot(page, `05-herkese-acik-${width}`);
      }
    });
  }
}
