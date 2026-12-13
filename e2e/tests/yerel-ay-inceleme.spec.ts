import { readFileSync } from "node:fs";

import { expect, test, type Page } from "@playwright/test";

import {
  addConsentedTaxpayer,
  Api,
  DEMO,
  deriveUbl,
  engagementOf,
  officePath,
  uiLogin,
  uniqueVkn,
  waitForUploads,
} from "./lib";

/**
 * Ay ekranında ayın kayıtları (#1167): varsayılan görünüm "Kayıtlar";
 * kayıtlar türlerine göre (fişe dönmemiş olanlar da), her satırda hesap
 * kodu ve güven / öneri rozeti, durum, uyarı satırda "!" ile. Satış
 * faturalarının hepsi seçilir, kodları görülür, öneriler toplu onaylanır;
 * Z raporu ve banka hareketi yan panelde incelenir (uyarı, belge, önceki /
 * sonraki, onay); masraf fişinin fotoğrafı satırda küçük, panelde büyük
 * (yakınlaştır / döndür). Kart sayıları listelenen kayıtlarla aynı.
 *
 * Veri: her koşuda yeni bir mükellef; Ekim 2026'ya iki satış faturası
 * (hesap kodu önerileriyle), Z numarası atlayan iki Z raporu ve Ziraat
 * ekstresi (banka eşleştirmesi + karşı hesap önerisi). Fotoğraflı masraf
 * demo verisinden: Atlas Gıda'nın Kasım 2026 fişleri (yalnız okunur).
 */
test.describe.configure({ mode: "serial" });

const PERIOD = "2026-10";
const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Ay Inceleme ${run} Ltd. Şti.` };
const okc = `TR${run}`;

let api: Api;
let office: Page;
let engagement = "";
let uninvoiced = "";

const base = () => `/v1/tenant/engagements/${engagement}`;
const monthUrl = (q = "") => officePath(`/engagements/${engagement}/month?period=${PERIOD}${q}`);
const rows = () => office.getByTestId("month-record");
const row = (key: string) => office.locator(`[data-testid="month-record"][data-record="${key}"]`);

test.beforeAll(async ({ browser }) => {
  test.setTimeout(300_000);
  api = await Api.login(DEMO.owner);
  engagement = await addConsentedTaxpayer(browser, api, taxpayer, "ayinc");

  // İki satış faturası (hesap kodu önerileriyle) ve önerisi istenmemiş bir
  // alış faturası.
  for (const f of ["atlas-02-ticari-satis.xml", "atlas-07-earsiv-satis.xml", "atlas-05-iade-alis.xml"]) {
    const up = await api.upload(`${base()}/ubl-uploads`, deriveUbl(f, taxpayer.vkn, taxpayer.title));
    expect(up.status(), await up.text()).toBeLessThan(300);
  }
  await waitForUploads(api, engagement, 3);
  const invoices = await api.json<{ items: { uuid: string; direction: string }[] }>(
    await api.get(`${base()}/invoices?limit=10`),
  );
  expect(invoices.items).toHaveLength(3);
  for (const inv of invoices.items.filter((i) => i.direction === "outgoing")) {
    const res = await api.post(`${base()}/invoices/${inv.uuid}/account-suggestions`, {});
    expect(res.status(), await res.text()).toBeLessThan(500);
  }

  // Z raporları: aynı ÖKC, Z numarası atlıyor (Z_NUMBER_GAP).
  const imp = await api.upload(`${base()}/retail-sales/import`, {
    name: `z-ay-${run}.csv`,
    mimeType: "text/csv",
    buffer: Buffer.from(
      "Tarih;ÖKC Seri No;Z No;Nakit;Kart;%20 Matrah;%20 KDV;Toplam\n" +
        `10.10.2026;${okc};0101;600,00;600,00;1000,00;200,00;1200,00\n` +
        `11.10.2026;${okc};0103;300,00;300,00;500,00;100,00;600,00\n`,
      "utf8",
    ),
  });
  expect(imp.status(), await imp.text()).toBeLessThan(300);

  // Banka: ekstre, eşleştirme (faturasız tahsilat uyarısı), karşı hesap önerisi.
  await api.json(await api.post(`${base()}/cash-boxes`, { iban: "TR76 0001 0005 1978 6457 8413 26", name: "Ziraat TL" }));
  await api.json(
    await api.upload(`${base()}/bank-statements`, {
      name: "atlas-ziraat-2026-10.sta",
      mimeType: "text/plain",
      buffer: readFileSync("fixtures/atlas-ziraat-2026-10.sta"),
    }),
  );
  await api.json(await api.post(`${base()}/bank-matching?period=${PERIOD}`));
  await api.json(await api.post(`${base()}/bank-postings/suggest`, { period: PERIOD }));
  const warnings = await api.json<{
    items: { code: string; params: { groups?: { transactions?: string[] }[] } }[];
  }>(await api.get(`${base()}/warnings?period=${PERIOD}&status=open&limit=100`));
  uninvoiced =
    warnings.items.find((w) => w.code === "BNK_UNINVOICED_COLLECTION")?.params.groups?.[0]?.transactions?.[0] ?? "";

  office = await (await browser.newContext()).newPage();
  await office.setViewportSize({ width: 1440, height: 900 });
  await uiLogin(office, DEMO.owner);
});

test.afterAll(async () => {
  await office?.context().close();
  await api?.dispose();
});

test("kayıtlar varsayılan görünüm; kart sayıları listeyle aynı", async () => {
  await office.goto(monthUrl());
  await expect(office.getByTestId("month-edit-toggle")).toHaveAttribute("aria-pressed", "false");
  await expect(office.getByTestId("month-records-list")).toBeVisible();
  await expect(office.getByTestId("month-records")).toBeVisible();

  for (const kind of ["sales_invoice", "z_report", "bank"] as const) {
    await office.getByTestId(`month-tab-${kind}`).click();
    await expect(rows().first()).toBeVisible();
    const total = await office.getByTestId(`month-tab-${kind}`).getAttribute("data-total");
    await expect(rows()).toHaveCount(Number(total));
    await expect(office.getByTestId("month-records-shown")).toHaveAttribute("data-shown", total!);
  }
  await expect(office.getByTestId("month-tab-sales_invoice")).toHaveAttribute("data-total", "2");
  await expect(office.getByTestId("month-tab-z_report")).toHaveAttribute("data-total", "2");

  // Tümü: türlerin toplamı.
  await office.getByTestId("month-tab-all").click();
  const all = Number(await office.getByTestId("month-tab-all").getAttribute("data-total"));
  await expect(rows()).toHaveCount(all);
});

test("dikkat süzgeci aramanın yanında; sayısı seçili türden, kartla aynı", async () => {
  await office.goto(monthUrl());
  const filter = office.getByTestId("month-attention-filter");
  for (const kind of ["all", "sales_invoice", "z_report", "bank"] as const) {
    const tab = office.getByTestId(`month-tab-${kind}`);
    await tab.click();
    await expect(rows().first()).toBeVisible();
    await expect(filter).toHaveAttribute("data-count", (await tab.getAttribute("data-problems"))!);
  }
  // Ayrı "Dikkat isteyen" kartı yok; süzgeç yalnız dikkat isteyenleri gösterir.
  await expect(office.getByTestId("month-tab-problems")).toHaveCount(0);
  await office.getByTestId("month-tab-z_report").click();
  const count = Number(await filter.getAttribute("data-count"));
  await filter.click();
  await expect(office).toHaveURL(/sorunlu=1/);
  await expect(filter).toHaveAttribute("aria-pressed", "true");
  await expect(rows()).toHaveCount(count);
  await filter.click();
  await expect(filter).toHaveAttribute("aria-pressed", "false");

  // Türler sabit sırada; kaydı olmayan tür soluk ve 0 der, boş ekranı o
  // türün yüklemesini önerir.
  const order = await office
    .getByTestId("month-tabs")
    .getByRole("tab")
    .evaluateAll((els) => els.map((e) => e.getAttribute("data-testid")));
  expect(order).toEqual([
    "month-tab-all",
    "month-tab-purchase_invoice",
    "month-tab-sales_invoice",
    "month-tab-expense",
    "month-tab-z_report",
    "month-tab-bank",
    "month-tab-other",
  ]);
  await expect(office.getByTestId("month-tab-expense")).toHaveAttribute("data-empty", "true");
  await office.getByTestId("month-tab-expense").click();
  await expect(office.getByTestId("month-kind-empty")).toHaveAttribute("data-kind", "expense");
  await expect(office.getByTestId("month-kind-empty-upload")).toHaveText("Fiş / masraf yükle");
});

test("süre bildirimi bir kez: Anladım sonrası yenileyince görünmez", async ({ browser }) => {
  const page = await (await browser.newContext()).newPage();
  await uiLogin(page, DEMO.owner);
  await page.goto(monthUrl());
  const note = page.getByTestId("effort-privacy");
  await expect(note).toBeVisible();
  // Tek satır, küçük.
  expect((await note.boundingBox())!.height).toBeLessThan(60);
  await note.getByRole("button", { name: "Anladım" }).click();
  await expect(note).toHaveCount(0);
  await page.reload();
  await expect(page.getByTestId("month-actions")).toBeVisible();
  await expect(note).toHaveCount(0);
  await page.context().close();
});

test("satış faturalarının hepsi seçilir, kodları görünür; öneriler toplu onaylanır", async () => {
  await office.goto(monthUrl("&tur=sales_invoice"));
  await expect(rows()).toHaveCount(2);
  // Her faturanın önerilen kodu ve rozeti satırda.
  for (const r of await rows().all()) {
    await expect(r.getByTestId("month-record-code")).toHaveText(/^\d{3}/);
    await expect(r).toHaveAttribute("data-status", /suggested|needs_code|approved/);
  }
  await expect(rows().getByTestId("month-record-confidence").first()).toBeVisible();

  await office.getByTestId("month-records-select-all").click();
  const bar = office.getByTestId("month-selection-bar");
  await expect(bar.getByTestId("month-selected")).toContainText("2 kayıt seçili");
  // Çubuk ekranın altında yapışkan; eylemler tek sırada.
  await office.evaluate(() => window.scrollTo(0, 0));
  await expect(bar).toBeInViewport();
  await expect(bar.getByRole("button").first()).toHaveText(/Seçilenleri aç/);
  await expect(bar.getByTestId("month-records-approve")).toHaveText(/Onayla/);
  await expect(bar.getByTestId("month-clear-selection")).toBeVisible();
  // Luca'ya aktar seçim çubuğunda kalır (yardımcı kapalıysa Fişler bağlantısı).
  await expect(bar.getByTestId("luca-send-month").or(bar.getByTestId("month-to-journals"))).toBeVisible();

  await bar.getByTestId("month-records-approve").click();
  await office.getByRole("alertdialog").or(office.getByRole("dialog")).getByRole("button", { name: "Onayla" }).click();
  await expect(office.getByText(/kayıt onaylandı/)).toBeVisible({ timeout: 30_000 });
  for (const r of await rows().all()) await expect(r).toHaveAttribute("data-status", "approved", { timeout: 30_000 });
});

test("önerisi olmayan alış faturası satırda hesap aramasıyla kodlanır", async () => {
  await office.goto(monthUrl("&tur=purchase_invoice"));
  await expect(rows()).toHaveCount(1);
  const r = rows().first();
  await r.getByTestId("month-record-code-edit").click();
  const search = office.getByPlaceholder("Hesap kodu ya da adı…");
  await search.fill("770.01");
  await expect(office.getByRole("option", { name: "770.01" }).first()).toBeVisible();
  await search.press("Enter");
  await expect(office.getByText(/kodu 770\.01 oldu/)).toBeVisible({ timeout: 30_000 });
  await expect(r).toHaveAttribute("data-code", "770.01", { timeout: 30_000 });
  await expect(r).toHaveAttribute("data-status", "suggested");
});

test("Z raporu yan panelde incelenir: uyarı satırda ve panelde, önceki / sonraki", async () => {
  await office.goto(monthUrl("&tur=z_report"));
  await expect(rows()).toHaveCount(2);
  const gap = rows().filter({ has: office.getByTestId("month-record-warning") });
  await expect(gap).toHaveCount(1);
  await expect(gap.getByTestId("month-record-warning-short")).toHaveText("Z numarası atlanmış");

  // Satıra tıklayınca panel; uyarı panelde de yazar.
  // Tarih hücresine tıklanır (kod hücresi hesap aramasını açar).
  await rows().first().click({ position: { x: 70, y: 12 } });
  const sheet = office.getByTestId("month-record-sheet");
  await expect(sheet).toBeVisible();
  await expect(sheet.getByTestId("month-record-code-section")).toContainText("Hesap kodu");
  // Sonraki kayda geçilir, öncekiyle dönülür.
  await sheet.getByTestId("month-record-next").click();
  await expect(sheet).toContainText("2 / 2");
  await expect(sheet.getByTestId("month-record-warnings")).toContainText("Z numarası");
  await sheet.getByTestId("month-record-prev").click();
  await expect(sheet).toContainText("1 / 2");
  await office.keyboard.press("Escape");

  // İncelemeye işaretle: satırda işaret, kaldırınca gider.
  await rows().first().getByTestId("month-record-select").click();
  const bar = office.getByTestId("month-selection-bar");
  await bar.getByTestId("month-records-flag").click();
  await expect(office.getByText("1 kayıt incelemeye işaretlendi")).toBeVisible();
  await expect(rows().first().getByTestId("month-record-warning")).toBeVisible();
  await bar.getByTestId("month-records-flag").click();
  await expect(office.getByText("1 kaydın işareti kaldırıldı")).toBeVisible();
});

test("banka hareketi: uyarı satırda; panelde eşleştirme, klavye ile onay", async () => {
  await office.goto(monthUrl("&tur=bank"));
  await expect(rows().first()).toBeVisible();
  if (uninvoiced) {
    const w = row(`bank_transaction:${uninvoiced}`);
    // Satırda kısa ad, tam metin ipucunda (ve yan panelde).
    await expect(w.getByTestId("month-record-warning-short")).toHaveText("Faturasız tahsilat");
    await expect(w.getByTestId("month-record-warning")).toHaveAttribute("aria-label", /Faturası olmayan tahsilat/);
  }

  // Süzgeç ("Süz" menüsünde): uyarılı kayıtlar; adreste kalır.
  await office.getByTestId("month-records-filters").click();
  await office.getByTestId("month-records-filter-warnings").click();
  await expect(office).toHaveURL(/suz=warnings/);
  await expect(office.getByTestId("month-records-filters")).toHaveText(/Uyarılı/);
  for (const r of await rows().all()) await expect(r.getByTestId("month-record-warning")).toBeVisible();
  await office.getByTestId("month-records-filters").click();
  await office.getByTestId("month-records-filter-warnings").click();
  await expect(office).not.toHaveURL(/suz=warnings/);

  // Önerili bir hareket: Enter panel, panelde eşleştirme; A onaylar.
  const suggested = rows()
    .filter({ has: office.getByTestId("month-record-confidence"), hasNot: office.getByTestId("month-record-warning") })
    .first();
  await expect(suggested).toBeVisible();
  const key = (await suggested.getAttribute("data-record"))!;
  await suggested.focus();
  await office.keyboard.press("Enter");
  const sheet = office.getByTestId("month-record-sheet");
  await expect(sheet.getByTestId("bank-transaction-matching")).toBeVisible();
  await office.keyboard.press("Escape");
  await expect(sheet).toHaveCount(0);
  await row(key).focus();
  await office.keyboard.press("a");
  await expect(row(key)).toHaveAttribute("data-status", "approved", { timeout: 30_000 });
});

test("masraf fişinin fotoğrafı satırda küçük, panelde büyük (yakınlaştır, döndür)", async () => {
  const atlas = await engagementOf(api, DEMO.atlas.title);
  await office.goto(officePath(`/engagements/${atlas}/month?period=2026-11&tur=expense`));
  const withPhoto = rows().filter({ has: office.getByTestId("month-record-thumb") }).first();
  await expect(withPhoto).toBeVisible();
  await expect(withPhoto.getByTestId("month-record-thumb").locator("img")).toBeVisible();
  await withPhoto.click({ position: { x: 70, y: 12 } });
  const sheet = office.getByTestId("month-record-sheet");
  const img = sheet.getByTestId("month-record-image");
  await expect(img).toBeVisible();
  expect(await img.evaluate((el: HTMLImageElement) => el.naturalWidth)).toBeGreaterThan(0);
  await sheet.getByTestId("month-doc-rotate").click();
  await expect(img).toHaveAttribute("data-rotation", "90");
  await sheet.getByTestId("month-doc-zoom-in").click();
  await expect(sheet.getByTestId("month-record-document")).toContainText("125%");
});
