import { expect, test } from "@playwright/test";

import { addConsentedTaxpayer, Api, DEMO, officePath, uiLogin, uniqueVkn } from "./lib";

/**
 * Doğruluk denetimleri (#780 denetim):
 *  - Fatura satır KDV'si (LINE_VAT_MISMATCH) ve tevkifat tutarı
 *    (WITHHOLDING_MISMATCH) uyarı kataloğunda; ofis uyarı ayarlarından
 *    kapatabilir.
 *  - Fatura toplam denetimlerinin "tolerans" eşiği hiçbir şeyi
 *    değiştirmiyordu (UBL eşleme sabit tolerans kullanır); ayar kaldırıldı,
 *    API artık kabul etmez.
 *  - ÖKC seri no'su olmayan Z raporu Z raporları ekranında "seri no
 *    okunamadı, Z sürekliliği denetlenemedi" uyarısıyla görünür.
 *
 * Veri: kendi mükellefi (yeni, onaylı); ofis ayarına yazmaz.
 */
test.describe.configure({ mode: "serial" });

const PERIOD = "2026-11";
const run = String(Date.now()).slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Denetim Market ${run} Ltd. Şti.` };
let engagement = "";
let office: Api;

type Rule = { code: string; default: { params: Record<string, unknown> } };
type RetailSale = { uuid: string; z_report_number: string | null; okc_serial_number: string | null; read_checks?: string[] };

test.beforeAll(async ({ browser }) => {
  test.setTimeout(240_000);
  office = await Api.login(DEMO.owner);
  engagement = await addConsentedTaxpayer(browser, office, taxpayer, "denetim");
});

test.afterAll(async () => {
  await office.dispose();
});

test("fatura satır KDV'si ve tevkifat denetimi katalogda; kullanılmayan tolerans ayarı kaldırıldı", async () => {
  const rules = await office.json<{ items: Rule[] }>(await office.get("/v1/tenant/warning-rules"));
  const codes = rules.items.map((r) => r.code);
  expect(codes).toContain("LINE_VAT_MISMATCH");
  expect(codes).toContain("WITHHOLDING_MISMATCH");
  const total = rules.items.find((r) => r.code === "TAX_TOTAL_MISMATCH");
  expect(total, "TAX_TOTAL_MISMATCH").toBeTruthy();
  expect(total!.default.params).not.toHaveProperty("tolerance");

  const res = await office.put("/v1/tenant/warning-rules/TAX_TOTAL_MISMATCH", { params: { tolerance: "0.10" } });
  expect(res.status(), await res.text()).toBe(400);
});

test("ÖKC seri no'su olmayan Z raporu: süreklilik denetlenemedi uyarısı", async ({ page }) => {
  test.setTimeout(120_000);
  const base = `/v1/tenant/engagements/${engagement}`;
  const zNo = `7${run.slice(-3)}`;
  const imp = await office.upload(`${base}/retail-sales/import`, {
    name: `z-seri-yok-${run}.csv`,
    mimeType: "text/csv",
    buffer: Buffer.from(
      "Tarih;ÖKC Seri No;Z No;Nakit;Kart;%20 Matrah;%20 KDV;Toplam\n" +
        `20.11.2026;;${zNo};600,00;600,00;1000,00;200,00;1200,00\n` +
        `20.11.2026;TR${run};8${run.slice(-3)};600,00;600,00;1000,00;200,00;1200,00\n`,
      "utf8",
    ),
  });
  expect(imp.status(), await imp.text()).toBeLessThan(300);

  const sales = await office.json<{ items: RetailSale[] }>(
    await office.get(`${base}/retail-sales?period=${PERIOD}&limit=100`),
  );
  const noSerial = sales.items.find((s) => s.z_report_number === zNo);
  const withSerial = sales.items.find((s) => s.z_report_number === `8${run.slice(-3)}`);
  expect(noSerial && withSerial, "iki Z raporu").toBeTruthy();
  expect(noSerial!.read_checks).toContain("READ_OKC_SERIAL_MISSING");
  expect(withSerial!.read_checks ?? []).not.toContain("READ_OKC_SERIAL_MISSING");

  await uiLogin(page, DEMO.owner);
  await page.goto(officePath(`/engagements/${engagement}/z-reports?period=${PERIOD}`));
  await expect(page.getByRole("heading", { name: "Z raporları" })).toBeVisible();
  const row = page.getByRole("row").filter({ hasText: `Z ${zNo}` });
  await expect(row.getByTestId("zreport-read-check")).toContainText("ÖKC seri no okunamadı");
  const other = page.getByRole("row").filter({ hasText: `Z 8${run.slice(-3)}` });
  await expect(other).toBeVisible();
  await expect(other.getByTestId("zreport-read-check")).toHaveCount(0);
});
