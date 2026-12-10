import { expect, test } from "@playwright/test";

import { addConsentedTaxpayer, Api, DEMO, expectNoRawText, officePath, uiLogin, uniqueVkn } from "./lib";

/**
 * Masraf toplu onayı (#780, aday 9): "Temiz olanları toplu onayla" önce
 * önizleme gösterir (kaç belge, toplam tutar, kaç belge hangi nedenle dışarıda
 * kaldı); müşavir onaylayınca temizler tek seferde onaylanır, gerisi bekler.
 * Toplu onay gerekçeyle geri alınır ve belgeler yeniden onay bekler.
 *
 * Veri: demo ofisine her koşuda yeni bir mükellef; Ekim 2026'da üç elle
 * masraf. İkisinin hesabı ofisçe seçilir (temiz), üçüncüsü genel fiş, hesabı
 * belli değil (dışarıda kalır). Ofis ayarı test sonunda eski hâline döner.
 */
const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Toplu Onay ${run} A.S.` };
const period = "2026-10";

type Expense = { uuid: string; approval_status: string };
type Settings = { enabled: boolean; confidence_threshold: string };

test("temiz masraflar önizlemeden sonra toplu onaylanır, dışarıda kalan nedeniyle görünür, onay geri alınır (#780)", async ({
  browser,
  page,
}) => {
  test.setTimeout(240_000);
  const api = await Api.login(DEMO.owner);
  const engagement = await addConsentedTaxpayer(browser, api, taxpayer, "topluonay");
  const base = `/v1/tenant/engagements/${engagement}`;
  const settings = await api.json<Settings>(await api.get("/v1/tenant/receipt-bulk-approve-settings"));
  try {
    const on = await api.put("/v1/tenant/receipt-bulk-approve-settings", {
      enabled: true,
      confidence_threshold: "0.80",
    });
    expect(on.status(), await on.text()).toBe(200);

    const create = async (day: string, vendor: string, kind: string, base100: number) => {
      const res = await api.post(`${base}/expenses`, {
        expense_date: `${period}-${day}`,
        vendor_name: `${vendor} ${run}`,
        receipt_type: kind,
        payment_method: "cash",
        vat_lines: [{ tax_rate: "20", tax_base: String(base100), tax_amount: String(base100 / 5) }],
      });
      expect(res.status(), await res.text()).toBe(201);
      return api.json<Expense>(res);
    };
    const a = await create("03", "Akaryakit", "fuel_receipt", 100);
    const b = await create("04", "Akaryakit", "fuel_receipt", 200);
    await create("05", "Kirtasiye", "okc_receipt", 50);
    for (const x of [a, b]) {
      const res = await api.patch(`${base}/expenses/${x.uuid}`, { account_code: "770.01" });
      expect(res.status(), await res.text()).toBe(200);
    }
    const pending = async () => {
      const page = await api.json<{ pending: number }>(
        await api.get(`${base}/expenses?period=${period}&limit=50`),
      );
      return page.pending;
    };
    expect(await pending()).toBe(3);

    await uiLogin(page, DEMO.owner);
    await page.goto(officePath(`/engagements/${engagement}/expenses?period=${period}`));
    // Toplu onay bırakma alanının "Diğer yollar"ı altında (#1167).
    await page.getByTestId("smart-drop-other-ways").click();
    await page.getByTestId("bulk-approve-open-expense").click();
    const dialog = page.getByTestId("bulk-approve-dialog");
    await expect(dialog.getByTestId("bulk-approve-summary")).toContainText("2 belge onaylanacak");
    // 120 + 240 TL.
    await expect(dialog.getByTestId("bulk-approve-summary")).toContainText("360");
    await expect(dialog.getByTestId("bulk-approve-excluded")).toContainText("1 belge şu nedenlerle dışarıda kaldı");
    await expect(dialog.getByTestId("bulk-reason-account_unclear")).toContainText("Hesap ya da kategori belli değil");
    await expectNoRawText(dialog);
    await dialog.getByTestId("bulk-approve-confirm").click();
    await expect(dialog).toBeHidden();
    await expect.poll(pending).toBe(1);
    const notice = page.getByTestId("bulk-approval-notice");
    await expect(notice).toContainText("2 belge toplu onaylandı");

    // Geri al: gerekçe zorunlu; belgeler yeniden onay bekler.
    await notice.getByTestId("bulk-undo-open").click();
    const undo = page.getByTestId("bulk-undo-dialog");
    await expect(undo.getByTestId("bulk-undo-confirm")).toBeDisabled();
    await undo.getByTestId("bulk-undo-reason").fill("Yanlış dönem seçildi");
    await undo.getByTestId("bulk-undo-confirm").click();
    await expect.poll(pending).toBe(3);
    await expect(notice).toBeHidden();

    // Sunucu: önizlemede olmayan belge istenirse hiçbir şey onaylanmaz.
    const stale = await api.post(`${base}/expenses/bulk-approve`, {
      period,
      documents: [a.uuid, "00000000-0000-0000-0000-000000000000"],
    });
    expect(stale.status(), await stale.text()).toBe(409);
    expect(await pending()).toBe(3);
  } finally {
    await api.put("/v1/tenant/receipt-bulk-approve-settings", {
      enabled: settings.enabled,
      confidence_threshold: settings.confidence_threshold,
    });
    await api.dispose();
  }
});
