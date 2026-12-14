import { mkdirSync, writeFileSync } from "node:fs";
import path from "node:path";

import { expect, test, type Page } from "@playwright/test";

import { Api, DEMO, DEMO_PERIOD, engagementOf, officePath, setOfficePeriod, uiLogin } from "./lib";

/**
 * Müşavirin günü görüntüleri (#1167 UX): ana sayfa ("Bugün" listesi;
 * "Ayrıntılar" açık hali), Mükellefler listesi, bir mükellefin Özet'i ve
 * Faturalar sekmesi, kenar menü üç genişlikte. Yatay taşma
 * bulgular.json'a yazılır. Yalnız okur; hiçbir şey göndermez.
 *
 *   npx playwright test --grep @demo demo-musavir-gunu
 *
 * Görüntüler e2e/demo-luca/musavir-gunu/<genişlik>/ altına (CI "demo-luca").
 */
test.describe.configure({ mode: "serial" });

const OUT = path.resolve(__dirname, "..", "demo-luca", "musavir-gunu");

type Finding = { screen: string; width: number; kind: string; detail: string };
const findings: Finding[] = [];

test.afterAll(() => {
  mkdirSync(OUT, { recursive: true });
  writeFileSync(path.join(OUT, "bulgular.json"), JSON.stringify(findings, null, 2));
});

async function settle(page: Page) {
  await page.waitForLoadState("networkidle").catch(() => undefined);
  await expect
    .poll(async () => page.locator('[data-slot="skeleton"], .animate-pulse').count(), { timeout: 15_000 })
    .toBe(0)
    .catch(() => undefined);
  await page.waitForTimeout(600);
}

async function shot(page: Page, width: number, name: string, full = true) {
  await settle(page);
  const over = await page.evaluate(() => {
    const d = document.documentElement;
    return d.scrollWidth > d.clientWidth + 1 ? `${d.scrollWidth}>${d.clientWidth}` : "";
  });
  if (over) findings.push({ screen: name, width, kind: "overflow", detail: over });
  mkdirSync(path.join(OUT, String(width)), { recursive: true });
  await page.screenshot({ path: path.join(OUT, String(width), `${name}.png`), fullPage: full });
}

for (const width of [1440, 1280, 390]) {
  test(`@demo müşavirin günü ${width}`, async ({ page }) => {
    test.setTimeout(240_000);
    await page.setViewportSize({ width, height: width > 500 ? 900 : 844 });
    await uiLogin(page, DEMO.owner);
    await setOfficePeriod(page, DEMO_PERIOD);

    await page.goto(officePath());
    await shot(page, width, "ana-sayfa");
    const details = page.getByTestId("home-details-toggle");
    if (await details.count()) {
      await details.click();
      await shot(page, width, "ana-sayfa-ayrintilar");
    }

    // Mükellef sayfası: Özet (Sıradaki iş + ayın durumu) ve bir sekme.
    const api = await Api.login(DEMO.owner);
    const atlas = await engagementOf(api, DEMO.atlas.title);
    await api.dispose();
    await page.goto(officePath(`/engagements/${atlas}`));
    await shot(page, width, "mukellef-ozet");
    await page.goto(officePath(`/engagements/${atlas}/invoices`));
    await shot(page, width, "mukellef-faturalar");

    await page.goto(officePath("/taxpayers"));
    await shot(page, width, "mukellefler");

    // "Dikkat ister" süzgeci (varsa).
    const attention = page.getByTestId("taxpayers-attention-filter");
    if (await attention.count()) {
      await attention.click();
      await shot(page, width, "mukellefler-dikkat");
    }

    // Kenar menü: dar ekranda alt çubuğun "Daha" düğmesiyle açılır.
    if (width < 768) {
      await page.goto(officePath());
      await settle(page);
      const more = page.getByRole("button", { name: "Daha" });
      if (await more.count()) {
        await more.first().click();
        await shot(page, width, "menu", false);
      }
    } else {
      await page.goto(officePath());
      await settle(page);
      const menu = page.locator('[data-slot="sidebar"]').first();
      if (await menu.count()) {
        await menu.screenshot({ path: path.join(OUT, String(width), "menu.png") }).catch(() => undefined);
      }
    }
  });
}
