import { randomUUID } from "node:crypto";
import { readFileSync } from "node:fs";
import path from "node:path";

import { expect, test, type Page } from "@playwright/test";

import {
  addConsentedTaxpayer,
  Api,
  DEMO,
  officePath,
  uiLogin,
  uniqueVkn,
  waitForUploads,
} from "./lib";

/**
 * Faturaları Luca'ya aktarma düzeni (#1160, ofisin muhasebe kararı):
 * mükellef bazında "KDV oranına göre tek satır" (varsayılan) ya da "Kalem
 * kalem (stok tutan firmalar)".
 *
 * Veri: demo ofisine her koşuda yeni bir mükellef ve ona iki satış faturası.
 * Faturalar Atlas'ın temel satış UBL'inden türetilir; ikinci kalemin KDV'si
 * %10 yerine %20 yazılır (tutarlar ona göre: 300 + 120 matrah, 84 KDV,
 * 504 toplam), böylece iki kalem tek oranda olur. Uydurma veri; Luca'ya bir
 * şey gönderilmez.
 *
 *   KDV oranına göre tek satır: 120 B 504 / 600.01 A 420 (Miktar 1) /
 *   391 A 84 → 3 satır.
 *   Kalem kalem: 120 B 504 / 600.01 A 300 (Miktar 2) / 600.01 A 120
 *   (Miktar 3) / 391 A 84 → 4 satır.
 *
 * Ayar Fişler sayfasındaki panelden değiştirilir; ilk fatura varsayılan
 * düzende, ikincisi kalem kalem düzende fişlenir ve önizlemenin Excel
 * görünümünde satır sayıları ve Miktar sütunu farkı gösterir.
 */
test.describe.configure({ mode: "serial" });

const PERIOD = "2026-10";
const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Fatura Düzeni ${run} A.Ş.` };

type Invoice = { uuid: string; invoice_number: string; direction: string };
type Suggestion = {
  uuid: string;
  status: string;
  target_type: string;
  target_field: string;
  proposed_value: unknown;
};
type DraftRef = { uuid: string };

/** Atlas'ın temel satışı, iki kalemi de %20 KDV'li; numara ve ETTN yeni. */
function oneRateSale(no: number) {
  let xml = readFileSync(path.join(DEMO.ublDir, "atlas-01-temel-satis.xml"), "utf8");
  const ettn = xml.match(/<(?:cbc:)?UUID\b[^>]*>([^<]+)<\/(?:cbc:)?UUID>/)?.[1];
  const id = xml.match(/<(?:cbc:)?ID\b[^>]*>(ATL[^<]+)<\/(?:cbc:)?ID>/)?.[1];
  if (!ettn || !id) throw new Error("atlas-01: no ETTN or invoice number");
  xml = xml
    .split(DEMO.atlas.taxId)
    .join(taxpayer.vkn)
    .split(DEMO.atlas.title)
    .join(taxpayer.title)
    .split(ettn)
    .join(randomUUID().toUpperCase())
    .split(`>${id}<`)
    .join(`>DZN2026${run}00${no}<`)
    // İkinci kalem %10 → %20: KDV 12,00 → 24,00, toplamlar ona göre.
    .replace(/(<(?:cbc:)?Percent\b[^>]*>)10(<\/(?:cbc:)?Percent>)/g, "$120$2")
    .split(">12.00<")
    .join(">24.00<")
    .split(">72.00<")
    .join(">84.00<")
    .split(">492.00<")
    .join(">504.00<");
  return {
    name: `e2e-fatura-duzeni-${no}.xml`,
    mimeType: "application/xml",
    buffer: Buffer.from(xml, "utf8"),
  };
}

test.describe("Luca fatura aktarma düzeni (#1160)", () => {
  let api: Api;
  let office: Page;
  let engagement = "";
  const base = () => `/v1/tenant/engagements/${engagement}`;
  let first: Invoice;
  let second: Invoice;
  let draftA = "";
  let draftB = "";

  const sheetRows = (d: string) =>
    office.locator(`[data-testid="luca-sheet-row"][data-draft="${d}"]`);
  const quantities = async (d: string) =>
    (await sheetRows(d).locator('[data-col="quantity"]').allInnerTexts()).map((s) => s.trim());

  async function approveLineAccounts(invoice: string, code: string) {
    await api.post(`${base()}/invoices/${invoice}/account-suggestions`, {});
    const lines = (
      await api.json<{ items: Suggestion[] }>(
        await api.get(
          `${base()}/suggestions?status=all&kind=account_code&invoice=${invoice}&limit=100`,
        ),
      )
    ).items.filter(
      (s) =>
        s.target_type === "invoice_item" &&
        s.target_field === "account_code" &&
        !["superseded", "reverted", "rejected"].includes(s.status),
    );
    expect(lines.length, `line suggestions of ${invoice}`).toBeGreaterThan(0);
    for (const s of lines) {
      const value: Record<string, unknown> = {
        ...(s.proposed_value as Record<string, unknown>),
        account_code: code,
      };
      delete value.account_name;
      delete value.open_new;
      const res = await api.post(`${base()}/suggestions/${s.uuid}/correct`, {
        value,
        reason: "e2e fatura düzeni",
      });
      expect(res.status(), await res.text()).toBeLessThan(300);
    }
  }

  async function post(invoice: Invoice): Promise<string> {
    const res = await api.json<{
      outcome: string;
      draft: DraftRef | null;
      reason?: string;
    }>(await api.post(`${base()}/invoices/${invoice.uuid}/journal-draft`, {}));
    expect(res.outcome, JSON.stringify(res)).toBe("created");
    return res.draft!.uuid;
  }

  async function mode() {
    return (
      await api.json<{ luca_invoice_line_mode?: string }>(
        await api.get(`${base()}/journal-export-settings`),
      )
    ).luca_invoice_line_mode;
  }

  test.beforeAll(async ({ browser }) => {
    test.setTimeout(300_000);
    api = await Api.login(DEMO.owner);
    engagement = await addConsentedTaxpayer(browser, api, taxpayer, "faturaduzeni");
    for (const file of [oneRateSale(1), oneRateSale(2)]) {
      const up = await api.upload(`${base()}/ubl-uploads`, file);
      expect(up.status(), await up.text()).toBeLessThan(300);
    }
    await waitForUploads(api, engagement, 2);
    const items = (
      await api.json<{ items: Invoice[] }>(await api.get(`${base()}/invoices?limit=10`))
    ).items;
    first = items.find((i) => i.invoice_number.endsWith("001"))!;
    second = items.find((i) => i.invoice_number.endsWith("002"))!;
    expect([first, second].every(Boolean), JSON.stringify(items)).toBe(true);
    await approveLineAccounts(first.uuid, "600.01");
    await approveLineAccounts(second.uuid, "600.01");

    office = await (await browser.newContext()).newPage();
    await uiLogin(office, DEMO.owner);
  });

  test.afterAll(async () => {
    await office?.context().close();
    await api?.dispose();
  });

  test("ayar değişince yeni fişin satır sayısı ve Miktar'ı değişir", async () => {
    test.setTimeout(180_000);
    // Varsayılan: KDV oranına göre tek satır.
    expect(await mode()).toBe("vat_rate");
    draftA = await post(first);

    // Fişler sayfasındaki panelden "Kalem kalem".
    await office.goto(officePath(`/engagements/${engagement}/journals?period=${PERIOD}`));
    // Satır düzeni "Ayarlar ve kurulum" bölümünde (#1167).
    await office.getByTestId("setup-section-toggle").click();
    await expect(office.getByText("Faturaları Luca'ya aktarma düzeni").first()).toBeVisible();
    await expect(office.getByTestId("luca-line-mode")).toContainText(
      "Kalem kalem (stok tutan firmalar)",
    );
    await expect(office.getByTestId("luca-line-mode-vat_rate")).toBeChecked();
    await office.getByTestId("luca-line-mode-item").click();
    await office.getByTestId("luca-line-mode-save").click();
    await expect.poll(mode).toBe("item");
    await expect(office.getByTestId("luca-line-mode-item")).toBeChecked();

    draftB = await post(second);

    // Önizleme API'si: ilk fiş 3, ikinci fiş 4 satır.
    const preview = await api.json<{
      items: { uuid: string; lines: { account: string }[] }[];
    }>(await api.get(`${base()}/journal-preview?period=${PERIOD}`));
    const linesOf = (d: string) => preview.items.find((e) => e.uuid === d)?.lines.length;
    expect(linesOf(draftA), JSON.stringify(preview.items)).toBe(3);
    expect(linesOf(draftB)).toBe(4);

    // Excel görünümü: aynı satır sayıları; Miktar 1 / 2 ve 3.
    await office.goto(officePath(`/engagements/${engagement}/journals/preview?period=${PERIOD}`));
    await office.getByTestId("luca-preview-view-excel").click();
    await expect(office.getByTestId("luca-sheet-grid")).toBeVisible();
    await expect(sheetRows(draftA)).toHaveCount(3);
    await expect(sheetRows(draftB)).toHaveCount(4);
    expect(await quantities(draftA)).toEqual(["", "1", ""]);
    expect(await quantities(draftB)).toEqual(["", "2", "3", ""]);
  });

  test("Luca önizlemede düzen seçilir, dönemin fişleri yeniden kurulur ve geri döner", async () => {
    test.setTimeout(180_000);
    // Önceki testte düzen "Kalem kalem" oldu; ilk fiş eski düzende (3 satır).
    await office.goto(
      officePath(`/engagements/${engagement}/journals/preview?period=${PERIOD}&view=excel`),
    );
    const control = office.getByTestId("luca-preview-line-mode");
    await expect(control).toContainText("Fatura satırları");
    await expect(control).toContainText("Alış ve satış faturalarına uygulanır");
    await expect(office.getByTestId("luca-preview-line-mode-item")).toHaveAttribute(
      "aria-checked",
      "true",
    );
    await expect(office.getByTestId("luca-sheet-grid")).toBeVisible();
    await expect(sheetRows(draftA)).toHaveCount(3);

    // Düğmeyle: ilk fiş yeniden kurulur, ikincisi zaten bu düzende.
    await office.getByTestId("luca-preview-rebuild").click();
    const dialog = office.getByTestId("luca-rebuild-dialog");
    await expect(dialog.getByTestId("luca-rebuild-count")).toHaveAttribute("data-count", "1");
    await expect(dialog).toContainText("1 fiş yeniden kurulacak.");
    await expect(dialog).toContainText("1 fiş zaten bu düzende.");
    await dialog.getByTestId("luca-rebuild-confirm").click();
    await expect(dialog).toBeHidden();
    await expect(sheetRows(draftA)).toHaveCount(4);
    await expect.poll(() => quantities(draftA)).toEqual(["", "2", "3", ""]);

    // İkinci fişin bir satırı elle düzeltilir: yeniden kurulmaz.
    const edit = await api.patch(`${base()}/journal-drafts/${draftB}/lines/2`, {
      description: "e2e elle yazılan açıklama",
    });
    expect(edit.status(), await edit.text()).toBeLessThan(300);

    // Düzen değişince yeniden kurma önerilir: ilk fiş geri döner, ikincisi atlanır.
    await office.getByTestId("luca-preview-line-mode-vat_rate").click();
    await expect.poll(mode).toBe("vat_rate");
    await expect(dialog).toBeVisible();
    await expect(dialog.getByTestId("luca-rebuild-count")).toHaveAttribute("data-count", "1");
    await expect(dialog).toContainText("1 fiş elle düzenlendiği / onaylandığı için atlanacak.");
    await expect(dialog.getByTestId("luca-rebuild-skipped")).toContainText("Elle düzenlendi");
    await dialog.getByTestId("luca-rebuild-confirm").click();
    await expect(dialog).toBeHidden();
    await expect(sheetRows(draftA)).toHaveCount(3);
    await expect.poll(() => quantities(draftA)).toEqual(["", "1", ""]);
    await expect(sheetRows(draftB)).toHaveCount(4);
    await expect(office.getByTestId("luca-preview-line-mode-vat_rate")).toHaveAttribute(
      "aria-checked",
      "true",
    );
  });

  test("aylık toplu fiş: üçüncü seçenek, önizlemede ay sonu tarihli tek fiş (#1167)", async () => {
    test.setTimeout(180_000);
    await office.goto(officePath(`/engagements/${engagement}/journals/preview?period=${PERIOD}`));
    const control = office.getByTestId("luca-preview-line-mode");
    await expect(control).toContainText("Aylık toplu fiş");

    // Seçmeden önce de önizlenir; ayar seçili değil uyarısıyla.
    await office.getByTestId("luca-preview-groups").click();
    let dialog = office.getByTestId("luca-groups-dialog");
    await expect(dialog.getByTestId("luca-groups-not-chosen")).toBeVisible();
    const summary = dialog.getByTestId("luca-invoice-groups-summary");
    await expect(summary).toHaveAttribute("data-entries", "1");
    await expect(summary).toHaveAttribute("data-invoices", "2");
    await expect(summary).toContainText("31.10.2026");
    const group = dialog.getByTestId("luca-invoice-group");
    await expect(group).toHaveCount(1);
    await expect(group).toHaveAttribute("data-balanced", "true");
    await expect(group).toContainText("Ekim 2026");
    await expect(group).toContainText("2 fatura");
    await expect(group).toContainText(`DZN2026${run}001 – DZN2026${run}002`);
    await dialog.getByTestId("luca-groups-close").click();
    await expect(dialog).toBeHidden();

    // Üçüncü seçenek kaydedilir; yeniden kurma penceresi kapatılır.
    await office.getByTestId("luca-preview-line-mode-monthly").click();
    await expect.poll(mode).toBe("monthly");
    const rebuild = office.getByTestId("luca-rebuild-dialog");
    await expect(rebuild).toBeVisible();
    await rebuild.getByRole("button", { name: "Vazgeç" }).click();
    await expect(rebuild).toBeHidden();
    await expect(control).toContainText("ay sonunda");

    await office.getByTestId("luca-preview-groups").click();
    dialog = office.getByTestId("luca-groups-dialog");
    await expect(dialog.getByTestId("luca-invoice-groups-summary")).toHaveAttribute(
      "data-entries",
      "1",
    );
    await expect(dialog.getByTestId("luca-groups-not-chosen")).toHaveCount(0);

    // Hiçbir şey kaydedilmedi: önizleme sonrası belge hâlâ aktarılmamış.
    const pv = await api.json<{
      lists: { list: string; already_exported: number; invoices: number }[];
    }>(await api.get(`${base()}/luca-invoice-groups?period=${PERIOD}`));
    const out = pv.lists.find((l) => l.list === "outgoing-invoices");
    expect(out, JSON.stringify(pv)).toMatchObject({
      invoices: 2,
      already_exported: 0,
    });

    // Varsayılana geri dön (diğer koşular etkilenmesin).
    const back = await api.put(`${base()}/journal-export-settings`, {
      invoices_reach_luca_directly: false,
      block_on_unknown_account: true,
      luca_invoice_line_mode: "vat_rate",
    });
    expect(back.status(), await back.text()).toBeLessThan(300);
  });
});
