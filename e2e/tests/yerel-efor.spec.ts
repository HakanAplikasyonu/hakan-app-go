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
 * durdur, süre ekle, kendi kaydını düzeltme, aylık efor raporu (süre "7 sa
 * 33 dk" biçiminde, zorluk, maliyet, ücret, kâr), puantaj ve Excel. Süre
 * ölçer çalışırken haber süre eklemez; çalışan süre üst çubukta her
 * sayfada. Saatlik maliyet ve ücreti yalnız sahip / yönetici girer.
 *
 * Veri: demo ofisine her koşuda yeni bir mükellef.
 */
test.describe.configure({ mode: "serial" });

const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Efor ${run} Ltd.` };

type Row = {
  engagement_uuid: string;
  seconds: number;
  auto_seconds: number;
  manual_seconds: number;
  fee?: string;
  cost?: string;
  margin?: string;
  difficulty: number;
  by_staff: { user_uuid: string; seconds: number; cost?: string }[];
};

type Report = {
  manager: boolean;
  rows: Row[];
  staff: { name: string; days: number[]; seconds: number }[];
};

const thisMonth = () => {
  const d = new Date(
    new Date().toLocaleString("en-US", { timeZone: "Europe/Istanbul" }),
  );
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
};

/** Ekranın süre yazımı (frontend durationLabel, backend Duration). */
const durationLabel = (seconds: number) => {
  const mins = Math.round(Math.max(0, seconds) / 60);
  const h = Math.floor(mins / 60);
  const m = mins % 60;
  return h === 0 ? `${m} dk` : `${h} sa ${String(m).padStart(2, "0")} dk`;
};

/** "470.83" → "470,83"; "15000.00" → "15.000,00". */
const trMoney = (v: string) =>
  new Intl.NumberFormat("tr-TR", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(Number(v));

/** Kuruş: saniye × saatlik maliyet ÷ 3600, yarım yukarı (tek yuvarlama). */
const costOf = (seconds: number, hourly: string) => {
  const kurus = Math.round(Number(hourly) * 100);
  return (Math.round((seconds * kurus) / 3600) / 100).toFixed(2);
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
    const month = thisMonth();
    const report = async () => {
      const rep = await api.json<Report>(
        await api.get(`/v1/tenant/effort/report?month=${month}`),
      );
      return { rep, row: rep.rows.find((r) => r.engagement_uuid === engagement) };
    };

    const beat = await api.post(`${base()}/heartbeat`, { actions: 2 });
    expect(beat.status(), await beat.text()).toBe(200);
    // Kişinin süresi bir kez sayılır: aynı anda başka bir testteki sekme
    // saymışsa bu haber daha az ekler, ama hiçbir zaman bir aralıktan çok.
    const credited = (await beat.json()).data.credited_seconds;
    expect(credited).toBeGreaterThanOrEqual(0);
    expect(credited).toBeLessThanOrEqual(35);

    const bad = await api.post(`${base()}/timer/start`, { category: "yok" });
    expect(bad.status()).toBe(400);
    const before = (await report()).row;
    const start = await api.post(`${base()}/timer/start`, {
      category: "gorusme",
      note: `görüşme ${run}`,
    });
    expect(start.status(), await start.text()).toBe(201);
    expect((await start.json()).data.here).toBe(true);
    // Süre ölçer üst çubukta her sayfada: ofis düzeyindeki uç da görür.
    const running = await api.json<{ timer: { engagement_uuid: string } }>(
      await api.get("/v1/tenant/effort/timer"),
    );
    expect(running.timer.engagement_uuid).toBe(engagement);

    // Süre ölçer çalışırken haber süre eklemez (iki kez sayılmaz).
    for (let i = 0; i < 2; i++) {
      const b = await api.post(`${base()}/heartbeat`, { actions: 1 });
      expect(b.status()).toBe(200);
      const d = (await b.json()).data;
      expect(d.timer_running).toBe(true);
      expect(d.credited_seconds).toBe(0);
    }
    const stop = await api.post(`${base()}/timer/stop`, {});
    expect(stop.status()).toBe(200);
    const entry = (await stop.json()).data;
    expect((await api.post(`${base()}/timer/stop`, {})).status()).toBe(404);
    expect(
      (await api.json<{ timer: null }>(await api.get("/v1/tenant/effort/timer")))
        .timer,
    ).toBeNull();
    const after = (await report()).row;
    // Otomatik süre süre ölçer boyunca artmadı; elle süre tam süre ölçerin
    // süresi kadar arttı.
    expect(after?.auto_seconds ?? 0).toBe(before?.auto_seconds ?? 0);
    expect(after?.manual_seconds).toBe(
      (before?.manual_seconds ?? 0) + entry.active_seconds,
    );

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

    // HAKAN dışında yapılan iş: 1 sa 30 dk elle eklenir.
    const added = await api.post(`${base()}/entries`, {
      category: "diger",
      note: `Luca ${run}`,
      started_at: new Date(Date.now() - 2 * 60 * 60_000).toISOString(),
      minutes: 90,
    });
    expect(added.status(), await added.text()).toBe(201);
    expect((await added.json()).data.active_seconds).toBe(5400);
    const future = await api.post(`${base()}/entries`, {
      category: "diger",
      started_at: new Date(Date.now() + 60 * 60_000).toISOString(),
      minutes: 30,
    });
    expect(future.status()).toBe(400);

    // Ücret: Türkçe yazılır, 5000 TL.
    const fee = await api.put(`${base()}/fee`, { amount: "5.000,00" });
    expect(fee.status(), await fee.text()).toBe(200);
    expect((await fee.json()).data.monthly_fee).toBe("5000.00");
    const grouped = await api.put(`${base()}/fee`, { amount: "5.000" });
    expect((await grouped.json()).data.monthly_fee).toBe("5000.00");

    const { rep, row } = await report();
    expect(rep.manager).toBe(true);
    expect(row?.manual_seconds).toBe(2700 + 5400);
    expect(row?.fee).toBe("5000.00");
    expect(row?.difficulty).toBeGreaterThan(0);

    // Maliyet = Σ çalışan saniyesi ÷ 3600 × saatlik maliyet; kâr = ücret −
    // maliyet. Bu mükellefte yalnız sahip çalıştı.
    const rates = await api.json<{
      items: { user_uuid: string; hourly_cost: string | null }[];
    }>(await api.get("/v1/tenant/effort/rates"));
    expect(row?.by_staff).toHaveLength(1);
    const staff = row!.by_staff[0];
    expect(staff.seconds).toBe(row!.seconds);
    const hourly =
      rates.items.find((r) => r.user_uuid === staff.user_uuid)?.hourly_cost ??
      "0";
    const cost = costOf(row!.seconds, hourly);
    expect(row?.cost).toBe(cost);
    expect(staff.cost).toBe(cost);
    expect(row?.margin).toBe((5000 - Number(cost)).toFixed(2));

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

  test("ekran: süre başlat / durdur, süre ekle ve efor raporu", async ({
    page,
  }) => {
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

    await timer.getByRole("button", { name: "Sürelerim", exact: true }).click();
    await expect(page.getByRole("dialog", { name: "Sürelerim" })).toContainText(
      `danışmanlık ${run}`,
    );
    await expect(page.getByRole("dialog", { name: "Sürelerim" })).toContainText(
      "1 sa 30 dk",
    );
    await page.keyboard.press("Escape");

    // HAKAN dışındaki iş: tarih, süre, not.
    await timer.getByRole("button", { name: "Süre ekle", exact: true }).click();
    const add = page.getByRole("dialog", { name: "Süre ekle" });
    await add.getByLabel("Saat", { exact: true }).fill("0");
    await add.getByLabel("Dakika", { exact: true }).fill("20");
    await add.getByLabel("Not").fill(`telefon ${run}`);
    await add.getByRole("button", { name: "Süre ekle" }).click();
    await expect(page.getByText("Süre eklendi: 20 dk")).toBeVisible();

    await timer.getByRole("button", { name: "Süre başlat", exact: true }).click();
    const dialog = page.getByRole("dialog", { name: "Süre başlat" });
    await dialog.getByLabel("Not").fill(`ekran ${run}`);
    await dialog.getByRole("button", { name: "Süre başlat" }).click();
    await expect(page.getByTestId("effort-clock")).toBeVisible();
    // Çalışan süre üst çubukta; başka sayfada da görünür ve oradan durur.
    const header = page.getByTestId("effort-header-timer");
    await expect(header).toBeVisible();
    await page.goto(officePath("/effort"));
    await expect(header).toBeVisible();
    await expect(page.getByTestId("effort-header-clock")).toHaveText(
      /^\d{2}:\d{2}$/,
    );
    await header.getByRole("button", { name: /süreyi durdur/ }).click();
    await expect(header).toHaveCount(0);

    // Efor sayfası: kendi ay seçicisi, süre "sa dk" ile; ondalık saat yok.
    await expect(page.getByTestId("effort-month")).toBeVisible();
    const table = page.getByTestId("effort-table");
    await expect(table).toContainText(taxpayer.title);
    const { rows } = await api.json<Report>(
      await api.get(`/v1/tenant/effort/report?month=${thisMonth()}`),
    );
    const row = rows.find((r) => r.engagement_uuid === engagement)!;
    const tr = table.getByRole("row").filter({ hasText: taxpayer.title });
    // Süre sütunu "1 sa 55 dk" gibi; "1,92" gibi ondalık saat değil.
    await expect(tr.getByRole("cell").nth(1)).toHaveText(
      durationLabel(row.seconds),
    );
    // Seed: maliyet ve kâr Türkçe biçimde.
    await expect(tr).toContainText(trMoney(row.cost!));
    await expect(tr).toContainText(trMoney(row.margin!));
    // Ücret alanı "5.000,00"; tablo başına tek "Kaydet".
    const feeInput = tr.getByRole("textbox");
    await expect(feeInput).toHaveValue("5.000,00");
    await expect(table.getByRole("button", { name: "Kaydet" })).toHaveCount(0);
    const feesSave = page.getByTestId("effort-fees-save");
    await expect(feesSave).toBeDisabled();
    await feeInput.fill("5.000");
    await expect(feesSave).toBeDisabled();
    await feeInput.fill("5.500");
    await expect(feesSave).toBeEnabled();
    await feeInput.fill("5.000,00");

    const sheet = page.getByTestId("effort-timesheet");
    await expect(sheet).toBeVisible();
    await expect(sheet).toContainText(/\d+ (sa \d{2} )?dk/);
    // Özet kartlar; formül "?" ipucunda.
    await expect(page.getByTestId("effort-totals")).toContainText(
      "Toplam süre",
    );
    await expect(
      page.getByRole("button", { name: /Zorluk puanı/ }),
    ).toBeVisible();
    // Saatlik maliyet tek tabloda, Türkçe tutarla, tek "Kaydet".
    const rates = page.getByTestId("effort-rates");
    await expect(rates).toBeVisible();
    await expect(page.getByTestId("effort-rates-save")).toBeDisabled();
    const first = rates.getByRole("textbox").first();
    await expect(first).toHaveValue(/^(\d{1,3}(\.\d{3})*,\d{2})?$/);
    await first.fill("1.234,50");
    await expect(page.getByTestId("effort-rates-save")).toBeEnabled();
  });
});
