import { expect, test } from "@playwright/test";

import { addConsentedTaxpayer, Api, DEMO, officePath, uiLogin, uniqueVkn } from "./lib";

/**
 * #1167 Fotoğraf ekstre: banka sayfasının bırakma alanına bir ekstrenin iki
 * sayfasının fotoğrafı bırakılır. Fotoğraf okuma (yapay zekâ) sahtedir:
 * `…/bank-statements/photo-read` dosya çağrısı page.route ile yanıtlanır ve
 * 2. sayfada yanlış okunmuş bir tutar döner. Düzeltilen sayfaların yeniden
 * denetimi ve kayıt gerçek sunucudan geçer: bakiye tutmadan kaydet kapalıdır,
 * hücre düzeltilince bakiye tutar, hesap seçilir, hareketler aktarılır.
 *
 * Veri: her koşuda yeni bir mükellef ve IBAN'sız bir banka hesabı (yalnız banka seçili); tutarlar
 * ve açıklamalar uydurmadır.
 */
test.describe.configure({ mode: "serial" });

const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Foto Ekstre ${run} A.Ş.` };
const ACCOUNT = `Örnek Banka TL ${run}`;

const hdr = ["Tarih", "Açıklama", "Borç", "Alacak", "Bakiye"];
const pages = [
  [
    hdr,
    ["", "DEVREDEN BAKIYE", "", "", "1.000,00"],
    ["01.10.2026", "EFT GELEN ORNEK", "", "500,00", "1.500,00"],
    ["02.10.2026", "KIRA ODEMESI", "200,00", "", "1.300,00"],
  ],
  [
    hdr,
    // Yanlış okunmuş tutar: fotoğrafta 50,00.
    ["03.10.2026", "POS ORNEK MARKET", "80,00", "", "1.250,00"],
    ["", "KAPANIS BAKIYESI", "", "", "1.250,00"],
  ],
];

const fakeReview = {
  pages,
  lines: 3,
  from: "2026-10-01",
  to: "2026-10-03",
  total_in: "500.00",
  total_out: "280.00",
  opening_balance: "1000.00",
  closing_balance: "1250.00",
  has_balance: true,
  balanced: false,
  issue: {
    code: "RUNNING_BALANCE_BREAK",
    page: 2,
    row: 2,
    date: "2026-10-03",
    description: "POS ORNEK MARKET",
    amount: "80",
    direction: "out",
    expected: "1220.00",
    actual: "1250.00",
  },
};

// JPEG imzası yeterli: dosya sunucuya gitmez (sahte okuma).
const jpeg = (name: string) => ({
  name,
  mimeType: "image/jpeg",
  buffer: Buffer.concat([Buffer.from([0xff, 0xd8, 0xff, 0xe0]), Buffer.alloc(64)]),
});

test.describe("#1167 fotoğraf ekstre", () => {
  let engagement = "";
  let api: Api;

  test.beforeAll(async ({ browser }) => {
    test.setTimeout(240_000);
    api = await Api.login(DEMO.owner);
    engagement = await addConsentedTaxpayer(browser, api, taxpayer, "fotoekstre");
    await api.json(
      await api.post(`/v1/tenant/engagements/${engagement}/cash-boxes`, { name: ACCOUNT, bank_id: "ziraat", currency: "TRY" }),
    );
  });

  test.afterAll(async () => {
    await api?.dispose();
  });

  test("sayfalar okunur, bozuk satır düzeltilir, bakiye tutunca kaydedilir", async ({ page }) => {
    test.setTimeout(120_000);
    let reads = 0;
    await page.route("**/bank-statements/photo-read", async (route) => {
      const body = route.request().postDataBuffer()?.toString("latin1") ?? "";
      // Düzeltilen sayfaların denetimi gerçek sunucuya gider.
      if (body.includes('name="pages"')) return route.continue();
      reads++;
      // Sayfalar ad sırasıyla gelir (sayfa1, sayfa2).
      expect(body.indexOf("sayfa1.jpg")).toBeLessThan(body.indexOf("sayfa2.jpg"));
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ success: true, data: fakeReview, meta: {} }),
      });
    });

    await uiLogin(page, DEMO.owner);
    await page.goto(officePath(`/engagements/${engagement}/bank`));
    await page.getByTestId("smart-drop-input").setInputFiles([jpeg("sayfa2.jpg"), jpeg("sayfa1.jpg")]);

    const dialog = page.getByTestId("bank-photo-review");
    await expect(dialog).toBeVisible();
    expect(reads).toBe(1);
    const status = dialog.getByTestId("bank-photo-status");
    await expect(status).toContainText("2. sayfanın 2. satırında tutmuyor");
    await expect(dialog.getByTestId("bank-photo-page-2").locator("[data-broken=true]")).toHaveCount(1);
    const save = dialog.getByTestId("bank-photo-save");
    await expect(save).toBeDisabled();

    await dialog.getByLabel("2. sayfa, 2. satır, 3. sütun").fill("50,00");
    await expect(status).toContainText("Yeniden denetle");
    await dialog.getByRole("button", { name: "Yeniden denetle" }).click();
    await expect(status).toContainText("Bakiyeler tutuyor");
    await expect(save).toBeEnabled();
    await save.click();

    // Fotoğrafta hesap yok: hesap seçilir, aynı tablo aktarılır.
    const pick = page.getByTestId("bank-statement-account");
    await expect(pick).toBeVisible();
    await pick.getByRole("combobox", { name: "Banka hesabı" }).click();
    await page.getByRole("option", { name: new RegExp(ACCOUNT) }).click();
    await pick.getByRole("button", { name: "Devam et" }).click();
    await expect(page.getByText(/3 yeni hareket eklendi/)).toBeVisible();

    const txs = await api.json<{ items: { amount: string; debit_credit: string }[] }>(
      await api.get(`/v1/tenant/engagements/${engagement}/bank-transactions?period=2026-10&limit=10`),
    );
    expect(txs.items.map((x) => x.amount).sort()).toEqual(["200.00", "50.00", "500.00"]);
  });

  // WhatsApp'tan gelen ve bakiyesi tutmadığı için aktarılmayan ekstre
  // (#1167): Banka sayfasında sayıyla görünür, "Kontrol et" aynı pencereyi
  // okunan sayfalarla dolu açar; düzeltilip kaydedilince listeden düşer.
  // Bekleyen liste sahtedir (WhatsApp okuması yapay zekâ ister); kayıt
  // gerçek sunucudan geçer ve review_uuid ile gider.
  test("WhatsApp'tan kontrol bekleyen ekstre Banka sayfasından düzeltilip kaydedilir", async ({ page }) => {
    test.setTimeout(120_000);
    const reviewUuid = "5b1f7d2e-0000-4000-8000-0000000c1167";
    const waiting = pages.map((p) =>
      p.map((r) => (r[0] ? [r[0].replace(/^0(\d)\./, "1$1."), ...r.slice(1)] : r)),
    );
    let saved = false;
    page.on("request", (req) => {
      const body = req.postDataBuffer()?.toString("latin1") ?? "";
      if (req.method() === "POST" && /\/bank-statements$/.test(req.url()) && body.includes(reviewUuid)) saved = true;
    });
    await page.route("**/bank-statements/reviews", async (route) => {
      const items = saved
        ? []
        : [
            {
              uuid: reviewUuid,
              source: "whatsapp",
              file_name: "ekstre-foto.jpg",
              status: "pending",
              reason: "BALANCE_BREAK",
              lines: 3,
              page_count: 2,
              import_id: null,
              created_at: "2026-10-14T09:00:00Z",
              review: { ...fakeReview, pages: waiting, from: "2026-10-11", to: "2026-10-13" },
            },
          ];
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ success: true, data: { items, total: items.length }, meta: {} }),
      });
    });

    await uiLogin(page, DEMO.owner);
    await page.goto(officePath(`/engagements/${engagement}/bank`));
    const bar = page.getByTestId("bank-statement-reviews");
    await expect(bar).toContainText("1 ekstre kontrol bekliyor");
    await expect(bar).toContainText("Bakiye tutmuyor");
    await bar.getByTestId("bank-statement-review-open").click();

    const dialog = page.getByTestId("bank-photo-review");
    await expect(dialog).toBeVisible();
    const status = dialog.getByTestId("bank-photo-status");
    await expect(status).toContainText("2. sayfanın 2. satırında tutmuyor");
    await dialog.getByLabel("2. sayfa, 2. satır, 3. sütun").fill("50,00");
    await dialog.getByRole("button", { name: "Yeniden denetle" }).click();
    await expect(status).toContainText("Bakiyeler tutuyor");
    await dialog.getByTestId("bank-photo-save").click();

    const pick = page.getByTestId("bank-statement-account");
    await expect(pick).toBeVisible();
    await pick.getByRole("combobox", { name: "Banka hesabı" }).click();
    await page.getByRole("option", { name: new RegExp(ACCOUNT) }).click();
    await pick.getByRole("button", { name: "Devam et" }).click();
    await expect(page.getByText(/3 yeni hareket eklendi/)).toBeVisible();
    expect(saved).toBe(true);
    await expect(bar).toBeHidden();
  });
});
