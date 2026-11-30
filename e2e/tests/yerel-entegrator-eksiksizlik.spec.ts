import { expect, test } from "@playwright/test";

import {
  addConsentedTaxpayer,
  Api,
  DEMO,
  expectNoRawText,
  officePath,
  uiLogin,
  uniqueVkn,
} from "./lib";

/**
 * Entegratör dönem eksiksizliği (#780).
 *
 * - Bağlantının dönem özeti: entegratörde listelenen, panele inen, eksik,
 *   sırada ve entegratörde artık görünmeyen belge sayıları; son 12 ay ve
 *   eksik belgelerin listesi. Yanlış dönem 400 INVALID_PERIOD.
 * - "Yeniden dene" UBL'i inmeyen belgeleri kuyruğa geri koyar.
 * - Bağlantı kartında "Dönem eksiksizliği": "Entegratörde N belge,
 *   panelde M; eksik K" Türkçe, ham kod yok.
 * - UBL_MISSING ve MISSING_AT_SOURCE uyarı kuralı olarak listelenir ve
 *   Ayarlar → Belgeler'de anahtarı görünür (değiştirilmez: ofis geneli).
 *
 * UBL'i inmeyen belgede uyarının açılıp fatura inince kapanması, çoklu
 * entegratör / mükellef ayrımı ve iki tam taramadan sonra
 * MISSING_AT_SOURCE sahte entegratörle Go testinde doğrulanır
 * (entegrator/completeness_db_test.go); bu koşuda gerçek entegratör yok.
 */
test.describe.configure({ mode: "serial" });

const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Eksiksizlik ${run} A.Ş.` };

type Month = {
  period: string;
  listed: number;
  in_panel: number;
  missing: number;
  pending: number;
  not_at_source: number;
};
type Completeness = Month & {
  months: Month[];
  items: { ettn: string; state: string }[];
  truncated: boolean;
};

test.describe("Entegratör dönem eksiksizliği (#780)", () => {
  let engagement = "";
  let conn = "";
  let api: Api;
  const base = () =>
    `/v1/tenant/engagements/${engagement}/einvoice-connections`;

  test.beforeAll(async ({ browser }) => {
    test.setTimeout(240_000);
    api = await Api.login(DEMO.owner);
    engagement = await addConsentedTaxpayer(browser, api, taxpayer, "eksik");
    const res = await api.post(base(), {
      integrator_id: "isnet",
      environment: "test",
    });
    expect(res.status()).toBe(201);
    conn = (await api.json<{ uuid: string }>(res)).uuid;
  });

  test.afterAll(async () => {
    await api?.dispose();
  });

  test("dönem özeti ve yeniden dene", async () => {
    const res = await api.get(`${base()}/${conn}/completeness`);
    expect(res.status()).toBe(200);
    const c = await api.json<Completeness>(res);
    expect(c.period).toMatch(/^\d{4}-(0[1-9]|1[0-2])$/);
    expect(c.in_panel).toBeLessThanOrEqual(c.listed);
    expect(c.missing + c.pending).toBeLessThanOrEqual(c.listed);
    expect(Array.isArray(c.months)).toBe(true);
    expect(c.items.length).toBeLessThanOrEqual(c.missing + c.not_at_source);

    const bad = await api.get(`${base()}/${conn}/completeness?period=2026-13`);
    expect(bad.status()).toBe(400);

    const retry = await api.post(`${base()}/${conn}/retry-missing`, {
      period: c.period,
    });
    expect(retry.status()).toBe(200);
    const r = await api.json<{ reset: number; queued: boolean }>(retry);
    expect(r.reset).toBeGreaterThanOrEqual(0);
  });

  test("uyarı kuralları listede", async () => {
    const rules = await api.json<{ items: { code: string }[] }>(
      await api.get("/v1/tenant/warning-rules"),
    );
    const codes = rules.items.map((r) => r.code);
    expect(codes).toContain("UBL_MISSING");
    expect(codes).toContain("MISSING_AT_SOURCE");
  });

  test("bağlantı kartında dönem özeti Türkçe görünür", async ({ page }) => {
    test.setTimeout(120_000);
    await uiLogin(page, DEMO.owner);
    await page.goto(officePath(`/engagements/${engagement}/connections`));
    const card = page.locator("article").filter({ hasText: "İşNet" });
    await expect(card).toBeVisible();
    const summary = card.getByTestId("einvoice-completeness");
    await expect(summary).toBeVisible({ timeout: 30_000 });
    await expect(summary).toContainText("Dönem eksiksizliği");
    await expect(card.getByTestId("einvoice-completeness-line")).toHaveText(
      /Entegratörde \d+ belge, panelde \d+; eksik \d+\./,
    );
    await expectNoRawText(summary);

    await page.goto(officePath("/settings"));
    await expect(page.getByTestId("einvoice-gap-setting")).toBeVisible({
      timeout: 30_000,
    });
  });
});
