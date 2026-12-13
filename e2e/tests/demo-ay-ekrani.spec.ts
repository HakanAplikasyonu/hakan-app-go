import { mkdirSync, writeFileSync } from "node:fs";
import path from "node:path";

import { expect, test, type Page } from "@playwright/test";

import { Api, DEMO, DEMO_PERIOD, engagementOf, officePath, setOfficePeriod, uiLogin } from "./lib";

/**
 * Ay ekranı görüntüleri (#1167 UX, müşavirin geri bildirimi): liste, her
 * tür sekmesi, düzenleme modu ve "Seçilenleri aç" dört genişlikte. Her
 * ekranda yatay taşma ve sekmenin türü dışında satır olup olmadığı
 * bulgular.json'a yazılır. Yalnız okur; kod değiştirmez, Luca'ya bir şey
 * gitmez.
 *
 *   npx playwright test --grep @demo demo-ay-ekrani
 *
 * Görüntüler e2e/demo-luca/ay-ekrani/<genişlik>/ altına (CI "demo-luca").
 */
test.describe.configure({ mode: "serial" });

const OUT = path.resolve(__dirname, "..", "demo-luca", "ay-ekrani");
const KINDS = ["", "purchase_invoice", "sales_invoice", "expense", "z_report", "bank", "other"];

type Finding = { screen: string; width: number; kind: string; detail: string };
const findings: Finding[] = [];
let atlas = "";

test.beforeAll(async () => {
  const api = await Api.login(DEMO.owner);
  atlas = await engagementOf(api, DEMO.atlas.title);
  await api.dispose();
});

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

for (const width of [1280, 1440, 1920, 390]) {
  test(`@demo ay ekranı ${width}`, async ({ page }) => {
    test.setTimeout(300_000);
    await page.setViewportSize({ width, height: width > 500 ? 900 : 844 });
    await uiLogin(page, DEMO.owner);
    await setOfficePeriod(page, DEMO_PERIOD);
    const month = (q = "") => officePath(`/engagements/${atlas}/month?period=${DEMO_PERIOD}${q}`);

    for (const kind of KINDS) {
      const name = `liste-${kind || "tumu"}`;
      await page.goto(month(kind ? `&tur=${kind}` : ""));
      await shot(page, width, name);
      if (kind) {
        const other = await page
          .getByTestId("month-record")
          .evaluateAll((els, k) => els.filter((e) => e.getAttribute("data-kind") !== k).length, kind);
        if (other) findings.push({ screen: name, width, kind: "wrong-kind", detail: `${other} satır başka türden` });
      }
    }
    if (width >= 1280) {
      for (const kind of ["", "expense"]) {
        await page.goto(month(`&duzen=1${kind ? `&tur=${kind}` : ""}`));
        await shot(page, width, `duzenle-${kind || "tumu"}`);
      }
    }

    // Satırda kod: seçici hazır gider hesaplarıyla açılır.
    await page.goto(month("&tur=expense"));
    await settle(page);
    const edit = page.getByTestId("month-record-code-edit").first();
    if (await edit.count()) {
      await edit.click();
      await shot(page, width, "satir-kod", false);
      await page.keyboard.press("Escape");
    }

    // "Seçilenleri aç": masraf sekmesinde ilk üç kayıt.
    const rows = page.getByTestId("month-record");
    const n = Math.min(3, await rows.count());
    for (let i = 0; i < n; i++) await rows.nth(i).getByTestId("month-record-select").click();
    if (n) {
      await page.getByTestId("month-selection-bar").getByTestId("month-records-open-selected").click();
      await expect(page.getByTestId("month-stack")).toBeVisible();
      await shot(page, width, "yigin", false);
      const pick = page.getByTestId("month-stack").getByTestId("month-stack-code-search").first();
      if (await pick.count()) {
        await pick.click();
        await shot(page, width, "yigin-kod", false);
      }
    }
  });
}
