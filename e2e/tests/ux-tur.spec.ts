import { mkdirSync } from "node:fs";
import path from "node:path";

import { test, type Page } from "@playwright/test";

import { Api, DEMO, engagementOf, uiLogin } from "./lib";

// Geçici: sade ay ekranı (#1167) önce / sonra görüntüleri. Main'e girmez.
const OUT = path.resolve(__dirname, "../ux-tur");
const org = `/t/${DEMO.org}`;

async function shot(page: Page, name: string, full = true) {
  mkdirSync(OUT, { recursive: true });
  await page.waitForLoadState("networkidle").catch(() => {});
  await page.waitForTimeout(1200);
  await page.screenshot({ path: path.join(OUT, `${name}.jpg`), type: "jpeg", quality: 72, fullPage: full });
}

async function attempt(fn: () => Promise<unknown>) {
  try {
    await fn();
  } catch (e) {
    console.log("skip:", String(e).slice(0, 200));
  }
}

for (const [label, viewport] of [
  ["masa", { width: 1440, height: 900 }],
  ["mobil", { width: 390, height: 844 }],
] as const) {
  test.describe(`ux turu ${label}`, () => {
    test.use({ viewport, colorScheme: "light" });
    test(`ay sade ${label}`, async ({ page }) => {
      test.setTimeout(480_000);
      const api = await Api.login(DEMO.owner);
      const atlas = await engagementOf(api, DEMO.atlas.title);
      await api.dispose();
      await uiLogin(page, DEMO.owner);
      const month = (q: string) => `${org}/engagements/${atlas}/month?${q}`;
      // İlk açılış: bildirim ve süzgeç notu (dönem bağlantıyla geldi).
      await page.goto(month("period=2026-10"));
      await shot(page, `${label}-00-ilk-acilis`, false);
      await attempt(async () => {
        await page.getByTestId("effort-privacy").getByRole("button").last().click({ timeout: 5000 });
      });
      await page.reload();
      await shot(page, `${label}-00b-anladim-sonra`, false);
      for (const [name, q] of [
        ["01-ay-ekim", "period=2026-10"],
        ["02-ay-ekim-satis", "period=2026-10&tur=sales_invoice"],
        ["03-ay-ekim-alis", "period=2026-10&tur=purchase_invoice"],
        ["04-ay-ekim-banka", "period=2026-10&tur=bank"],
        ["05-ay-ekim-z", "period=2026-10&tur=z_report"],
        ["06-ay-ekim-masraf", "period=2026-10&tur=expense"],
        ["07-ay-ekim-diger", "period=2026-10&tur=other"],
        ["08-ay-ekim-dikkat", "period=2026-10&sorunlu=1"],
        ["09-ay-ekim-fisler", "period=2026-10&view=fis"],
        ["10-ay-ekim-excel", "period=2026-10&view=excel"],
      ] as const) {
        await page.goto(month(q));
        await shot(page, `${label}-${name}`);
      }
      // Seçim çubuğu (görünen alan).
      await page.goto(month("period=2026-10"));
      await page.waitForLoadState("networkidle").catch(() => {});
      await attempt(async () => {
        await page.getByTestId("month-record-select").first().click({ timeout: 5000 });
        await page.getByTestId("month-record-select").nth(2).click({ timeout: 5000, modifiers: ["Shift"] });
      });
      await page.evaluate(() => window.scrollTo(0, 0));
      await shot(page, `${label}-11-ay-secili`, false);
      // Menüler.
      await page.goto(month("period=2026-10"));
      await page.waitForLoadState("networkidle").catch(() => {});
      await attempt(() => page.getByTestId("month-upload").click({ timeout: 5000 }));
      await shot(page, `${label}-12-yukle-menusu`, false);
      await page.keyboard.press("Escape");
      await attempt(() => page.getByTestId("month-more").click({ timeout: 5000 }));
      await shot(page, `${label}-13-diger-menu`, false);
      await page.keyboard.press("Escape");
      // Sürükleme: bütün sayfa bırakma alanı.
      await attempt(async () => {
        const dt = await page.evaluateHandle(() => {
          const d = new DataTransfer();
          d.items.add(new File(["x"], "fatura.xml", { type: "text/xml" }));
          return d;
        });
        await page.dispatchEvent("[data-testid=month-page]", "dragenter", { dataTransfer: dt });
        await page.dispatchEvent("[data-testid=month-page]", "dragover", { dataTransfer: dt });
      });
      await shot(page, `${label}-14-surukle`, false);
      // Yan panel.
      await page.goto(month("period=2026-10&tur=sales_invoice"));
      await page.waitForLoadState("networkidle").catch(() => {});
      await attempt(async () => {
        await page.getByTestId("month-record").first().click({ timeout: 5000, position: { x: 200, y: 10 } });
      });
      await shot(page, `${label}-15-panel`, false);
    });
  });
}
