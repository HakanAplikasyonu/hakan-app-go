import { randomUUID } from "node:crypto";
import { readFileSync } from "node:fs";
import path from "node:path";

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
 * e-Müstahsil makbuzu (#1167): mükellefin sol menüsünde "e-Müstahsil"
 * sayfası. Makbuz XML'i ortak bırakma alanından yüklenir, listede brüt,
 * stopaj, diğer kesintiler ve net görünür; "makbuzlarından fiş oluştur"
 * yalnız makbuzu fişe işler: 153 B brüt, 360 A stopaj + borsa tescil,
 * 320 A net (borç = alacak).
 *
 *   Makbuz (5.11.2026): Buğday 10.000 + Arpa 4.000 = 14.000 brüt,
 *   %2 stopaj 280, borsa tescil 28, net 13.692.
 *
 * Veri: demo ofisine her koşuda yeni bir mükellef; makbuz ona türetilir.
 * Luca'ya hiçbir şey gönderilmez.
 */
test.describe.configure({ mode: "serial" });

const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Müstahsil ${run} A.Ş.` };
const FIXTURE =
  "../backend/internal/modules/invoices/ublmap/testdata/e-mustahsil.xml";
const SAMPLE_VKN = "1288331521";
const SAMPLE_ETTN = "3f2a6b1c-0d4e-4c5f-9a8b-7c6d5e4f3a21";

type Suggestion = {
  uuid: string;
  status: string;
  target_type: string;
  target_field: string;
  proposed_value: unknown;
};
type Invoice = { uuid: string; invoice_number: string };
type DraftLine = { account: string; debit: string; credit: string };

function makbuzXml() {
  const xml = readFileSync(path.join(FIXTURE), "utf8")
    .split(SAMPLE_VKN)
    .join(taxpayer.vkn)
    .split(SAMPLE_ETTN)
    .join(randomUUID());
  return {
    name: "e-mustahsil-makbuz.xml",
    mimeType: "application/xml",
    buffer: Buffer.from(xml, "utf8"),
  };
}

const num = (s: string | undefined) => Number(s ?? 0);

test.describe("e-Müstahsil makbuzu (#1167)", () => {
  let api: Api;
  let engagement = "";
  const base = () => `/v1/tenant/engagements/${engagement}`;

  test.beforeAll(async ({ browser }) => {
    test.setTimeout(300_000);
    api = await Api.login(DEMO.owner);
    engagement = await addConsentedTaxpayer(browser, api, taxpayer, "mustahsil");
  });

  test.afterAll(async () => {
    await api?.dispose();
  });

  test("menüden açılır, XML bırakılır, listede brüt / stopaj / kesinti / net", async ({
    page,
  }) => {
    await uiLogin(page, DEMO.owner);
    await page.goto(officePath(`/engagements/${engagement}`));
    await expect(
      page
        .getByRole("navigation", { name: "Mükellef bölümleri" })
        .getByRole("link", { name: "e-Müstahsil", exact: true }),
    ).toHaveAttribute("href", new RegExp(`/engagements/${engagement}/e-mustahsil$`));
    await page.goto(
      officePath(`/engagements/${engagement}/e-mustahsil?period=2026-11`),
    );
    await expect(
      page.getByRole("heading", { name: "e-Müstahsil makbuzları" }),
    ).toBeVisible();
    await expect(page.getByTestId("mustahsil-empty")).toBeVisible();

    await page.getByTestId("smart-drop-input").setInputFiles(makbuzXml());
    const item = page.getByTestId("smart-drop-item").first();
    await expect(item).toContainText("1 fatura eklendi", { timeout: 120_000 });

    const row = page.getByTestId("mustahsil-row");
    await expect(row).toHaveCount(1);
    await expect(row).toContainText("MM12026000000001");
    await expect(row).toContainText("Deneme Üretici");
    for (const amount of ["14.000,00", "280,00", "28,00", "13.692,00"])
      await expect(row).toContainText(amount);
    await expect(row).toContainText("%2");

    // Makbuz Faturalar'da da alış faturası olarak durur.
    const list = await api.json<{ items: Invoice[] }>(
      await api.get(`${base()}/invoices?document_class=mustahsil&limit=10`),
    );
    expect(list.items.map((i) => i.invoice_number)).toEqual([
      "MM12026000000001",
    ]);
  });

  test("makbuzdan fiş: 153 B brüt, 360 A stopaj + borsa, 320 A net", async ({
    page,
  }) => {
    const makbuz = (
      await api.json<{ items: Invoice[] }>(
        await api.get(`${base()}/invoices?document_class=mustahsil&limit=10`),
      )
    ).items[0];
    // Satır hesapları: öneriler 153.01'e düzeltilir (her alış gibi).
    await api.post(`${base()}/invoices/${makbuz.uuid}/account-suggestions`, {});
    const lines = (
      await api.json<{ items: Suggestion[] }>(
        await api.get(
          `${base()}/suggestions?status=all&kind=account_code&invoice=${makbuz.uuid}&limit=100`,
        ),
      )
    ).items.filter(
      (s) =>
        s.target_type === "invoice_item" &&
        s.target_field === "account_code" &&
        !["superseded", "reverted", "rejected"].includes(s.status),
    );
    expect(lines.length, "line suggestions").toBeGreaterThan(0);
    for (const s of lines) {
      const value: Record<string, unknown> = {
        ...(s.proposed_value as Record<string, unknown>),
        account_code: "153.01",
      };
      delete value.account_name;
      delete value.open_new;
      const res = await api.post(`${base()}/suggestions/${s.uuid}/correct`, {
        value,
        reason: "e2e müstahsil",
      });
      expect(res.status(), await res.text()).toBeLessThan(300);
    }

    await uiLogin(page, DEMO.owner);
    await page.goto(
      officePath(`/engagements/${engagement}/e-mustahsil?period=2026-11`),
    );
    await page
      .getByRole("button", { name: /^Kasım 2026 makbuzlarından fiş oluştur/ })
      .click();
    const result = page.getByTestId("invoice-posting-result");
    await expect(result).toContainText("1 fiş oluşturuldu; 0 fatura fişlenemedi");
    await expect(result).toContainText("MM12026000000001");

    const link = await api.json<{ draft: { uuid: string } | null }>(
      await api.get(`${base()}/invoices/${makbuz.uuid}/journal-draft`),
    );
    expect(link.draft).not.toBeNull();
    const draft = await api.json<{ items: DraftLine[] }>(
      await api.get(`${base()}/journal-drafts/${link.draft!.uuid}`),
    );
    const sums: Record<string, [number, number]> = {};
    for (const l of draft.items) {
      const main = l.account.slice(0, 3);
      const [b, a] = sums[main] ?? [0, 0];
      sums[main] = [
        Math.round((b + num(l.debit)) * 100) / 100,
        Math.round((a + num(l.credit)) * 100) / 100,
      ];
    }
    expect(sums).toEqual({
      "153": [14000, 0],
      "360": [0, 308],
      "320": [0, 13692],
    });
  });
});
