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
 * Belge isteği şablonları ve "Şimdi hatırlat": ofis "Belge iste" formunda
 * hazır bir şablona tıklar (başlık, açıklama, son tarih dolar), isteği
 * açar, satırdan "Şimdi hatırlat" der; aynı gün ikinci tıklama 24 saat
 * kuralıyla reddedilir. "Mesajı kopyala" açık istekleri panoya koyar.
 *
 * Veri: demo ofisine her koşuda yeni bir mükellef (başka dosyaların demo
 * mükellefleri kullanılmaz). Ofis ayarlarına yazılmaz; yalnız geçersiz
 * şablonun reddedildiği denenir.
 */
const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Belge Sablon ${run} A.S.` };

test("şablonla belge istenir, şimdi hatırlatılır, ikinci hatırlatma 24 saat kuralına takılır", async ({
  browser,
  page,
}) => {
  test.setTimeout(240_000);
  const api = await Api.login(DEMO.owner);
  try {
    const engagement = await addConsentedTaxpayer(browser, api, taxpayer, "belgesablon");
    const base = `/v1/tenant/engagements/${engagement}/document-tasks`;

    // Ofis şablonu sınırları sunucuda denetlenir (ayar değişmez).
    const bad = await api.patch("/v1/tenant/settings", {
      settings: { doc_request_templates: [{ title: "A", due_days: 500 }] },
    });
    expect(bad.status(), await bad.text()).toBe(400);

    await page.context().grantPermissions(["clipboard-read", "clipboard-write"]);
    await uiLogin(page, DEMO.owner);
    await page.goto(officePath(`/engagements/${engagement}`));

    // 1) Şablon: tek tıkla başlık ve açıklama dolar.
    await page.getByTestId("doc-request-open").click();
    const form = page.getByTestId("doc-request-form");
    const chip = form.locator('[data-testid="doc-request-template"][data-template="z_reports"]');
    await expect(chip).toHaveText("Z raporları");
    await chip.click();
    const title = form.getByLabel("Ne istiyorsunuz?");
    await expect(title).toHaveValue(/Z raporları$/);
    await expect(form.getByLabel("Açıklama (isteğe bağlı)")).toHaveValue(/Z raporlarının/);
    const requested = await title.inputValue();
    await form.getByTestId("doc-request-submit").click();
    await expect(form).toBeHidden();

    const row = page.getByTestId("doc-task-row").filter({ hasText: requested });
    await expect(row).toBeVisible();
    await expectNoRawText(row);

    // 2) Şimdi hatırlat: ilk tıklama gider.
    const remind = row.getByTestId("doc-task-remind");
    await expect(remind).toHaveText("Şimdi hatırlat");
    await remind.click();
    await expect(page.getByText("Hatırlatma gönderildi.", { exact: true })).toBeVisible();

    // 3) Aynı gün ikinci tıklama: 24 saat kuralı, anlaşılır Türkçe mesaj.
    await expect(remind).toBeEnabled();
    await remind.click();
    await expect(page.getByText(/son 24 saat içinde hatırlatma gönderildi/)).toBeVisible();

    // Mükellefin bütün açık istekleri: bugün hatırlatılan atlanır.
    const all = await api.post(`${base}/remind`);
    expect(all.status(), await all.text()).toBe(200);
    expect((await all.json()).data).toEqual({ reminded: 0, skipped: 1 });

    // 4) Mesajı kopyala: WhatsApp'a yapıştırılacak metin açık istekleri sayar.
    await row.getByTestId("doc-task-copy-message").click();
    await expect(page.getByText("Mesaj kopyalandı", { exact: false })).toBeVisible();
    const copied = await page.evaluate(() => navigator.clipboard.readText());
    expect(copied).toContain(requested);
    expect(copied).toContain("Merhaba");
  } finally {
    await api.dispose();
  }
});
