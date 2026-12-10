import { randomUUID } from "node:crypto";
import { readFileSync } from "node:fs";
import path from "node:path";

import { expect, test, type Locator } from "@playwright/test";

import {
  addConsentedTaxpayer,
  Api,
  DEMO,
  deriveUbl,
  officePath,
  uiLogin,
  uniqueVkn,
  waitForUploads,
} from "./lib";

/**
 * Çoklu fatura editörü (#1167): faturalar listesinde iki fatura seçilir,
 * "Seçilenleri aç" ile tek pencerede alt alta açılır.
 *
 *   - İki kartta arka arkaya hesap değiştirilir (beklemeden): ikisi de
 *     kaydedilir, hiçbiri kaybolmaz (API'den doğrulanır); kart "Kaydedildi",
 *     üstte "2/2 kaydedildi".
 *   - Arama: fatura numarası bulunur, Enter geçerli eşleşmeyi işaretler;
 *     arama kutusunda Esc pencereyi kapatmaz.
 *   - "Fiş oluştur": satış ve alış ayrı fiş; hesap yeniden değişince ikinci
 *     basış aynı fişi yeni hesapla yeniden kurar, öbürü günceldir.
 *   - Geçersiz kod varken "Kapat" uyarır; düzeltilince pencere kapanır.
 *
 * Veri: demo ofisine her koşuda yeni bir mükellef; bir satış ve bir alış
 * faturası ona türetilir.
 */
test.describe.configure({ mode: "serial" });

const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Çoklu Fatura ${run} A.Ş.` };
const supplier = uniqueVkn();

type Suggestion = {
  uuid: string;
  status: string;
  target_type: string;
  target_field: string;
  applied_value: unknown;
};
type Invoice = { uuid: string; invoice_number: string; direction: string };
type DraftRef = { uuid: string; entry_no: number; period: string };
type Draft = { uuid: string; items: { account: string }[] };

/** Alış faturası: alıcı mükellef, satıcı başka bir VKN. */
function purchaseUbl(file: string) {
  let xml = readFileSync(path.join(DEMO.ublDir, file), "utf8");
  const ettn = xml.match(/<(?:cbc:)?UUID\b[^>]*>([^<]+)<\/(?:cbc:)?UUID>/)?.[1];
  if (!ettn) throw new Error(`no ETTN in ${file}`);
  xml = xml
    .split(`schemeID="TCKN">${DEMO.selin.taxId}`)
    .join(`schemeID="VKN">${taxpayer.vkn}`)
    .split(DEMO.atlas.taxId)
    .join(supplier)
    .split(ettn)
    .join(randomUUID().toUpperCase());
  return {
    name: file.replace("selin-", "e2e-cf-"),
    mimeType: "application/xml",
    buffer: Buffer.from(xml, "utf8"),
  };
}

const codeOf = (v: unknown) =>
  v && typeof v === "object"
    ? String((v as Record<string, unknown>).account_code ?? "")
    : "";

test.describe("çoklu fatura editörü (#1167)", () => {
  let api: Api;
  let engagement = "";
  const base = () => `/v1/tenant/engagements/${engagement}`;
  let sale: Invoice;
  let purchase: Invoice;

  const lineSuggestions = async (invoice: string) =>
    (
      await api.json<{ items: Suggestion[] }>(
        await api.get(
          `${base()}/suggestions?status=all&kind=account_code&invoice=${invoice}&limit=100`,
        ),
      )
    ).items.filter(
      (s) => !["superseded", "reverted", "rejected"].includes(s.status),
    );

  const draftOf = async (invoice: string) => {
    const link = await api.json<{ draft: DraftRef | null }>(
      await api.get(`${base()}/invoices/${invoice}/journal-draft`),
    );
    expect(link.draft, `draft of ${invoice}`).not.toBeNull();
    return api.json<Draft>(
      await api.get(`${base()}/journal-drafts/${link.draft!.uuid}`),
    );
  };

  /** Kartın ilk hesap kutusuna yazar ve kutudan çıkar (kayıt başlar). */
  async function setFirstCode(card: Locator, code: string) {
    const box = card.getByTestId("invoice-stack-code").first();
    await box.fill(code);
    await box.press("Tab");
  }

  /** Kayıt bitince bekleyen öneri kaldıysa kart onaylanır; kart "Kaydedildi". */
  async function settle(card: Locator) {
    await expect(card).not.toHaveAttribute("data-badge", /saving|loading/, {
      timeout: 20_000,
    });
    const approve = card.getByTestId("invoice-stack-approve");
    if (await approve.isVisible()) await approve.click();
    await expect(card).toHaveAttribute("data-badge", "saved", {
      timeout: 20_000,
    });
    await expect(card.getByTestId("invoice-stack-badge")).toHaveText(
      "Kaydedildi",
    );
  }

  test.beforeAll(async ({ browser }) => {
    test.setTimeout(300_000);
    api = await Api.login(DEMO.owner);
    engagement = await addConsentedTaxpayer(browser, api, taxpayer, "cokfat");
    for (const file of [
      deriveUbl("atlas-01-temel-satis.xml", taxpayer.vkn, taxpayer.title),
      purchaseUbl("selin-01-temel-alis.xml"),
    ]) {
      const up = await api.upload(`${base()}/ubl-uploads`, file);
      expect(up.status(), await up.text()).toBeLessThan(300);
    }
    await waitForUploads(api, engagement, 2);
    const items = (
      await api.json<{ items: Invoice[] }>(
        await api.get(`${base()}/invoices?limit=10`),
      )
    ).items;
    sale = items.find((i) => i.direction === "outgoing")!;
    purchase = items.find((i) => i.direction === "incoming")!;
    expect([sale, purchase].every(Boolean), JSON.stringify(items)).toBe(true);
    for (const inv of [sale, purchase]) {
      const res = await api.post(
        `${base()}/invoices/${inv.uuid}/account-suggestions`,
        {},
      );
      expect(res.status(), await res.text()).toBeLessThan(300);
      expect((await lineSuggestions(inv.uuid)).length).toBeGreaterThan(0);
    }
  });

  test.afterAll(async () => {
    await api?.dispose();
  });

  test("seçilen faturalar tek pencerede; değişiklik kaybolmaz, fiş kurulur ve yeniden kurulur", async ({
    page,
  }) => {
    test.setTimeout(180_000);
    await uiLogin(page, DEMO.owner);
    await page.goto(
      officePath(`/invoices?taxpayer=${engagement}&period=2026-10`),
    );
    await page.getByRole("checkbox", { name: "Tümünü seç" }).first().check();
    await page.getByRole("button", { name: "Seçilenleri aç" }).click();

    const dialog = page.getByTestId("invoice-stack");
    await expect(dialog).toBeVisible();
    await expect(page).toHaveURL(/coklu=/);
    await expect(dialog.getByTestId("invoice-stack-card")).toHaveCount(2);
    const saleCard = dialog.locator(`[data-invoice="${sale.uuid}"]`);
    const purchaseCard = dialog.locator(`[data-invoice="${purchase.uuid}"]`);
    await expect(
      saleCard.getByTestId("invoice-stack-code").first(),
    ).toBeVisible({ timeout: 20_000 });
    await purchaseCard.scrollIntoViewIfNeeded();
    await expect(
      purchaseCard.getByTestId("invoice-stack-code").first(),
    ).toBeVisible({ timeout: 20_000 });
    await expect(saleCard.getByTestId("invoice-stack-balance")).toHaveText(
      "Dengeli",
    );

    // İki kartta arka arkaya, kayıt beklenmeden.
    await setFirstCode(saleCard, "600.05");
    await setFirstCode(purchaseCard, "153.05");
    await settle(saleCard);
    await settle(purchaseCard);
    await expect(dialog.getByTestId("invoice-stack-counter")).toContainText(
      "2/2 kaydedildi",
    );

    // Hiçbir değişiklik kaybolmadı, bekleyen öneri kalmadı.
    const saleS = await lineSuggestions(sale.uuid);
    const purchaseS = await lineSuggestions(purchase.uuid);
    expect(saleS.map((s) => codeOf(s.applied_value))).toContain("600.05");
    expect(purchaseS.map((s) => codeOf(s.applied_value))).toContain("153.05");
    expect(
      [...saleS, ...purchaseS].filter((s) => s.status === "pending"),
    ).toEqual([]);

    // Arama: Enter geçerli eşleşmeyi işaretler; Esc pencereyi kapatmaz.
    const search = dialog.getByTestId("invoice-stack-search");
    await search.fill(purchase.invoice_number);
    await search.press("Enter");
    await expect(dialog.getByTestId("invoice-stack-search-count")).toHaveText(
      "1 / 1",
    );
    await expect(purchaseCard.locator("mark[data-match-current]")).toHaveText(
      purchase.invoice_number,
    );
    await search.press("Escape");
    await expect(dialog).toBeVisible();
    await search.fill("");

    // Fiş oluştur: satış ve alış ayrı fiş.
    const post = dialog.getByTestId("invoice-stack-post");
    await expect(post).toHaveText(/Fiş oluştur \(2 fatura\)/);
    await post.click();
    const result = dialog.getByTestId("invoice-stack-post-result");
    await expect(result).toContainText("2 fiş oluşturuldu");
    await expect(
      result.getByTestId("invoice-stack-preview-link"),
    ).toBeVisible();
    const saleDraft = await draftOf(sale.uuid);
    const purchaseDraft = await draftOf(purchase.uuid);
    expect(saleDraft.uuid).not.toBe(purchaseDraft.uuid);
    expect(saleDraft.items.map((l) => l.account)).toContain("600.05");
    expect(purchaseDraft.items.map((l) => l.account)).toContain("153.05");

    // Hesap yeniden değişir: ikinci basış aynı fişi yeni hesapla kurar.
    await setFirstCode(saleCard, "600.06");
    await settle(saleCard);
    await post.click();
    await expect(result).toContainText(
      "0 fiş oluşturuldu, 1 fiş yeni hesaplarla yeniden kuruldu, 1 fiş zaten günceldi",
    );
    const rebuilt = await draftOf(sale.uuid);
    expect(rebuilt.uuid).toBe(saleDraft.uuid);
    expect(rebuilt.items.map((l) => l.account)).toContain("600.06");
    expect(rebuilt.items.map((l) => l.account)).not.toContain("600.05");

    // Geçersiz kod varken kapatma uyarır; düzeltilince kapanır.
    const box = saleCard.getByTestId("invoice-stack-code").first();
    await box.fill("abc");
    await box.press("Tab");
    await expect(saleCard).toHaveAttribute("data-badge", "invalid");
    await dialog.getByTestId("invoice-stack-close").click();
    const confirm = page.getByTestId("invoice-stack-confirm-close");
    await expect(confirm).toContainText("kaydedilmemiş değişiklik var");
    await confirm.getByRole("button", { name: "Pencerede kal" }).click();
    await expect(dialog).toBeVisible();
    await box.fill("600.06");
    await box.press("Tab");
    await expect(saleCard).toHaveAttribute("data-badge", "saved");
    await dialog.getByTestId("invoice-stack-close").click();
    await expect(dialog).toBeHidden();
    await expect(page).not.toHaveURL(/coklu=/);
  });
});
