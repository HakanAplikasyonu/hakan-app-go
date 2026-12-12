import { randomUUID } from "node:crypto";
import { readFileSync } from "node:fs";
import path from "node:path";
import { crc32 } from "node:zlib";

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

/** Sıkıştırmasız ZIP (yalnız test dosyası için; .xlsx bir ZIP'tir). */
function storedZip(files: Record<string, string>): Buffer {
  const parts: Buffer[] = [];
  const central: Buffer[] = [];
  let offset = 0;
  for (const [name, text] of Object.entries(files)) {
    const n = Buffer.from(name, "utf8");
    const data = Buffer.from(text, "utf8");
    const crc = crc32(data);
    const local = Buffer.alloc(30);
    local.writeUInt32LE(0x04034b50, 0);
    local.writeUInt16LE(20, 4);
    local.writeUInt32LE(crc, 14);
    local.writeUInt32LE(data.length, 18);
    local.writeUInt32LE(data.length, 22);
    local.writeUInt16LE(n.length, 26);
    parts.push(local, n, data);
    const entry = Buffer.alloc(46);
    entry.writeUInt32LE(0x02014b50, 0);
    entry.writeUInt16LE(20, 4);
    entry.writeUInt16LE(20, 6);
    entry.writeUInt32LE(crc, 16);
    entry.writeUInt32LE(data.length, 20);
    entry.writeUInt32LE(data.length, 24);
    entry.writeUInt16LE(n.length, 28);
    entry.writeUInt32LE(offset, 42);
    central.push(entry, n);
    offset += local.length + n.length + data.length;
  }
  const dir = Buffer.concat(central);
  const end = Buffer.alloc(22);
  end.writeUInt32LE(0x06054b50, 0);
  end.writeUInt16LE(Object.keys(files).length, 8);
  end.writeUInt16LE(Object.keys(files).length, 10);
  end.writeUInt32LE(dir.length, 12);
  end.writeUInt32LE(offset, 16);
  return Buffer.concat([...parts, dir, end]);
}

const xmlEscape = (s: string) =>
  s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");

/** Tek sayfalık .xlsx: metinler satır içi, sayılar sayı hücresi. */
function xlsx(rows: (string | number)[][]) {
  const sheetRows = rows
    .map((row, i) => {
      const cells = row
        .map((v, j) => {
          const ref = `${String.fromCharCode(65 + j)}${i + 1}`;
          return typeof v === "number"
            ? `<c r="${ref}"><v>${v}</v></c>`
            : `<c r="${ref}" t="inlineStr"><is><t>${xmlEscape(v)}</t></is></c>`;
        })
        .join("");
      return `<row r="${i + 1}">${cells}</row>`;
    })
    .join("");
  const ns = "http://schemas.openxmlformats.org";
  return storedZip({
    "[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="${ns}/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/></Types>`,
    "_rels/.rels": `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="${ns}/package/2006/relationships"><Relationship Id="rId1" Type="${ns}/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
    "xl/workbook.xml": `<?xml version="1.0" encoding="UTF-8"?><workbook xmlns="${ns}/spreadsheetml/2006/main" xmlns:r="${ns}/officeDocument/2006/relationships"><sheets><sheet name="Makbuzlar" sheetId="1" r:id="rId1"/></sheets></workbook>`,
    "xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="${ns}/package/2006/relationships"><Relationship Id="rId1" Type="${ns}/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`,
    "xl/worksheets/sheet1.xml": `<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="${ns}/spreadsheetml/2006/main"><sheetData>${sheetRows}</sheetData></worksheet>`,
  });
}

/**
 * GİB portalının makbuz listesi gibi (uydurma değerler): ilk satır XML'den
 * yüklenen makbuz (zaten var), ikincisi yeni, üçüncüsünün tarihi bozuk.
 */
function makbuzListesi() {
  return {
    name: "e-mustahsil-makbuz-listesi.xlsx",
    mimeType:
      "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
    buffer: xlsx([
      [
        "Makbuz No",
        "Makbuz Tarihi",
        "Satıcı Adı Soyadı",
        "Satıcı TCKN/VKN",
        "Malın Cinsi",
        "Brüt Tutar",
        "Gelir Vergisi Stopajı",
        "Borsa Tescil Ücreti",
        "Net Ödenen Tutar",
      ],
      ["MM12026000000001", "05.11.2026", "Deneme Üretici", "10000000146", "Buğday", 14000, 280, 28, 13692],
      ["MM12026000000301", "12.11.2026", "Deneme Üretici", "10000000146", "Arpa", 5000, 100, 10, 4890],
      ["MM12026000000302", "32.11.2026", "Deneme Üretici", "10000000146", "Arpa", 1000, 20, 2, 978],
    ]),
  };
}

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
    // e-Müstahsil sekmesi "Diğer" menüsünde (#1167).
    await page.getByTestId("engagement-tabs-more").click();
    await expect(
      page
        .getByTestId("engagement-tabs-menu")
        .getByRole("option", { name: "e-Müstahsil", exact: true }),
    ).toBeVisible();
    await page.keyboard.press("Escape");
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

  test("makbuz listesi Excel'i: yeni makbuz eklenir, olan atlanır, bozuk satır söylenir", async ({
    page,
  }) => {
    await uiLogin(page, DEMO.owner);
    await page.goto(
      officePath(`/engagements/${engagement}/e-mustahsil?period=2026-11`),
    );
    await expect(page.getByTestId("mustahsil-row")).toHaveCount(1);

    await page.getByTestId("smart-drop-input").setInputFiles(makbuzListesi());
    const item = page.getByTestId("smart-drop-item").first();
    await expect(item).toContainText(
      "1 makbuz eklendi, 1 zaten vardı, 1 makbuz okunamadı",
      { timeout: 120_000 },
    );
    await expect(item).toContainText("Satır 4: tarih okunamadı");

    const row = page.getByTestId("mustahsil-row");
    await expect(row).toHaveCount(2);
    const added = row.filter({ hasText: "MM12026000000301" });
    for (const amount of ["5.000,00", "100,00", "10,00", "4.890,00"])
      await expect(added).toContainText(amount);

    const list = await api.json<{ items: Invoice[] }>(
      await api.get(`${base()}/invoices?document_class=mustahsil&limit=10`),
    );
    expect(list.items.map((i) => i.invoice_number).sort()).toEqual([
      "MM12026000000001",
      "MM12026000000301",
    ]);
  });
});
