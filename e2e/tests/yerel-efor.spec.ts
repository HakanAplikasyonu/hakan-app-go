import { expect, test } from "@playwright/test";

import {
  addConsentedTaxpayer,
  Api,
  DEMO,
  officePath,
  uiLogin,
  uniqueVkn,
} from "./lib";

/**
 * Efor / adam-saat ölçümü (#1167): mükellef sayfasında süre başlat /
 * durdur, kendi kaydını düzeltme, aylık efor raporu (saat, zorluk, maliyet,
 * ücret, kâr), puantaj ve Excel. Saatlik maliyet ve ücreti yalnız sahip /
 * yönetici girer.
 *
 * Veri: demo ofisine her koşuda yeni bir mükellef.
 */
test.describe.configure({ mode: "serial" });

const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Efor ${run} Ltd.` };

type Report = {
  manager: boolean;
  rows: {
    engagement_uuid: string;
    seconds: number;
    manual_seconds: number;
    fee?: string;
    cost?: string;
    margin?: string;
    difficulty: number;
  }[];
  staff: { name: string; days: number[]; seconds: number }[];
};

const thisMonth = () => {
  const d = new Date(
    new Date().toLocaleString("en-US", { timeZone: "Europe/Istanbul" }),
  );
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
};

test.describe("efor / adam-saat (#1167)", () => {
  let engagement = "";
  let api: Api;
  const base = () => `/v1/tenant/engagements/${engagement}/effort`;

  test.beforeAll(async ({ browser }) => {
    test.setTimeout(240_000);
    api = await Api.login(DEMO.owner);
    engagement = await addConsentedTaxpayer(browser, api, taxpayer, "efor");
  });

  test.afterAll(async () => {
    await api?.dispose();
  });

  test("uçlar: haber, süre ölçer, düzeltme, rapor, ücret, Excel", async () => {
    const beat = await api.post(`${base()}/heartbeat`, { actions: 2 });
    expect(beat.status(), await beat.text()).toBe(200);
    expect((await beat.json()).data.active_seconds).toBeGreaterThan(0);

    const bad = await api.post(`${base()}/timer/start`, { category: "yok" });
    expect(bad.status()).toBe(400);
    const start = await api.post(`${base()}/timer/start`, {
      category: "gorusme",
      note: `görüşme ${run}`,
    });
    expect(start.status(), await start.text()).toBe(201);
    expect((await start.json()).data.here).toBe(true);
    const stop = await api.post(`${base()}/timer/stop`, {});
    expect(stop.status()).toBe(200);
    const entry = (await stop.json()).data;
    expect((await api.post(`${base()}/timer/stop`, {})).status()).toBe(404);

    // Elle kayıt 45 dakikaya düzeltilir.
    const started = new Date(Date.now() - 50 * 60_000).toISOString();
    const fix = await api.put(`${base()}/entries/${entry.uuid}`, {
      category: "danismanlik",
      note: `danışmanlık ${run}`,
      started_at: started,
      minutes: 45,
    });
    expect(fix.status(), await fix.text()).toBe(200);
    expect((await fix.json()).data.active_seconds).toBe(2700);

    // Ücret: 5000 TL.
    const fee = await api.put(`${base()}/fee`, { amount: "5.000,00" });
    expect(fee.status(), await fee.text()).toBe(200);

    const month = thisMonth();
    const rep = await api.json<Report>(
      await api.get(`/v1/tenant/effort/report?month=${month}`),
    );
    expect(rep.manager).toBe(true);
    const row = rep.rows.find((r) => r.engagement_uuid === engagement);
    expect(row?.manual_seconds).toBe(2700);
    expect(row?.fee).toBe("5000.00");
    expect(row?.margin).toBeDefined();
    expect(row?.difficulty).toBeGreaterThan(0);

    const xlsx = await api.get(
      `/v1/tenant/effort/report/export?month=${month}`,
    );
    expect(xlsx.status()).toBe(200);
    expect(xlsx.headers()["content-type"]).toContain("spreadsheetml");

    // Stajyer saatlik maliyetleri göremez.
    const intern = await Api.login(DEMO.intern);
    expect((await intern.get("/v1/tenant/effort/rates")).status()).toBe(403);
    await intern.dispose();
  });

  test("ekran: süre başlat / durdur ve efor raporu", async ({ page }) => {
    await uiLogin(page, DEMO.owner);
    await page.goto(officePath(`/engagements/${engagement}`));
    const timer = page.getByTestId("effort-timer");
    await expect(timer).toBeVisible();

    // Bir kez gösterilen bilgi.
    const note = page.getByTestId("effort-privacy");
    if (await note.isVisible()) {
      await note.getByRole("button", { name: "Anladım" }).click();
      await expect(note).toHaveCount(0);
    }

    await timer.getByRole("button", { name: "Süre başlat" }).click();
    const dialog = page.getByRole("dialog", { name: "Süre başlat" });
    await dialog.getByLabel("Not").fill(`ekran ${run}`);
    await dialog.getByRole("button", { name: "Süre başlat" }).click();
    await expect(page.getByTestId("effort-clock")).toBeVisible();
    await timer.getByRole("button", { name: "Durdur" }).click();
    await expect(page.getByTestId("effort-clock")).toHaveCount(0);

    await timer.getByRole("button", { name: "Sürelerim" }).click();
    await expect(page.getByRole("dialog", { name: "Sürelerim" })).toContainText(
      `danışmanlık ${run}`,
    );
    await page.keyboard.press("Escape");

    await page.goto(officePath("/effort"));
    await expect(page.getByTestId("effort-table")).toContainText(
      taxpayer.title,
    );
    await expect(page.getByTestId("effort-timesheet")).toBeVisible();
    // Özet kartlar; formül "?" ipucunda.
    await expect(page.getByTestId("effort-totals")).toContainText(
      "Toplam saat",
    );
    await expect(
      page.getByRole("button", { name: /Zorluk puanı/ }),
    ).toBeVisible();
    // Saatlik maliyet tek tabloda, tek "Kaydet".
    const rates = page.getByTestId("effort-rates");
    await expect(rates).toBeVisible();
    await expect(page.getByTestId("effort-rates-save")).toBeDisabled();
    await rates.getByRole("textbox").first().fill("1.234,50");
    await expect(page.getByTestId("effort-rates-save")).toBeEnabled();
  });
});
