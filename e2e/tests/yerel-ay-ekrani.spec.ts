import { expect, test, type Page, type Route } from "@playwright/test";

import { addConsentedTaxpayer, Api, deriveUbl, DEMO, officePath, uiLogin, uniqueVkn } from "./lib";

/**
 * Mükellefin ay ekranı (#1167): ayın kayıtları tür kartlarında (bütün
 * türler sabit sırada, boş tür 0), her kartta kaç kayıt ve kaçı dikkat
 * istiyor; "Dikkat isteyenler" süzgeci, sorunlu kayıt renkli ve sorunu
 * satırda yazar; satır açılınca fişin satırları, yan panelde sorun
 * açıklaması. Kayıt seçilince altta yapışkan çubuk: seçilen kayıtların türü
 * "Luca'ya aktar" penceresine seçili gelir; türlerin bu ayki aktarım durumu
 * kartta yazar. Ekrana bırakılan e-Fatura XML'i mevcut yükleme yoluna gider.
 *
 * Luca'ya bir şey gönderilmez: yardımcı ayarı ve ayın aktarım görevleri
 * page.route ile taklit edilir, pencere başlatılmadan kapatılır.
 *
 * Veri: her koşuda yeni bir mükellef; Ekim 2026'ya API ile üç taslak fiş
 * (iki masraf, biri borç / alacak tutmuyor; bir banka) ve bir türetilmiş
 * e-Fatura (ekrandan bırakılır).
 */
test.describe.configure({ mode: "serial" });

const PERIOD = "2026-10";
const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Ay Ekrani ${run} Ltd. Şti.` };

let api: Api;
let office: Page;
let engagement = "";
const drafts: Record<string, string> = {};

async function draft(key: string, documentType: string, debit: string, credit: string) {
  const created = await api.json<{ uuid: string; period: string }>(
    await api.post(`/v1/tenant/engagements/${engagement}/journal-drafts`, {
      entry_type: "mahsup",
      entry_date: `${PERIOD}-15T00:00:00Z`,
      description: `E2E ay ekranı ${key} ${run}`,
      document_type: documentType,
      lines: [
        { account: "770.01", description: "Test gideri", debit, credit: "0" },
        { account: "102.01", description: "Test karşı hesap", debit: "0", credit },
      ],
    }),
  );
  expect(created.period).toBe(PERIOD);
  drafts[key] = created.uuid;
}

test.beforeAll(async ({ browser }) => {
  test.setTimeout(180_000);
  api = await Api.login(DEMO.owner);
  engagement = await addConsentedTaxpayer(browser, api, taxpayer, "ayekrani");
  await draft("masraf-temiz", "receipt", "100.00", "100.00");
  await draft("masraf-sorunlu", "receipt", "150.00", "100.00");
  await draft("banka", "bank_transaction", "80.00", "80.00");

  office = await (await browser.newContext()).newPage();
  await uiLogin(office, DEMO.owner);
});

test.afterAll(async () => {
  await office?.context().close();
  await api?.dispose();
});

// Tek çalışma alanı (#1167 UX): kayıt ve fişi aynı satırda; elle girilen
// fiş kaynak kaydı olmadığından kendi satırıdır (`journal_draft:<uuid>`).
const monthUrl = (q = "") => officePath(`/engagements/${engagement}/month?period=${PERIOD}${q}`);
const entryRow = (uuid: string) =>
  office.locator(`[data-testid="month-record"][data-record="journal_draft:${uuid}"]`);

test("sekmeler kayıt ve dikkat sayısını gösterir; Dikkat isteyenler süzgeci", async () => {
  await office.goto(monthUrl());
  const all = office.getByTestId("month-tab-all");
  await expect(all).toHaveAttribute("data-total", "3");
  await expect(all).toHaveAttribute("data-problems", "1");
  await expect(all).toContainText("Tümü 3");
  await expect(all).toContainText("1 dikkat");

  const expense = office.getByTestId("month-tab-expense");
  await expect(expense).toContainText("Masraf 2");
  await expect(expense).toContainText("1 dikkat");
  const bank = office.getByTestId("month-tab-bank");
  await expect(bank).toContainText("Banka 1");
  await expect(bank).toContainText("Sorun yok");
  // Bütün türler tek satırda, sabit sırada (sekme yerinden kaymaz); kaydı
  // olmayan tür soluk ve 0 der. Sayı bir kez yazar; dikkat sarı noktadır
  // (adı ekran okuyucuda).
  const kinds = office.getByTestId("month-tabs").getByRole("tab");
  await expect(kinds).toHaveText([/^Tümü/, /^Alış/, /^Satış/, /^Masraf/, /^Z raporu/, /^Banka/, /^Diğer/]);
  await expect(office.getByTestId("month-actions").getByTestId("month-tabs")).toBeVisible();
  await expect(office.getByTestId("month-tab-sales_invoice")).toHaveAttribute("data-total", "0");
  await expect(office.getByTestId("month-tab-sales_invoice")).toHaveAttribute("data-empty", "true");
  await expect(office.getByTestId("month-tab-bank")).not.toHaveAttribute("data-empty", /.*/);
  await expect(office.getByTestId("month-tab-sales_invoice")).toContainText("Kayıt yok");

  // Dönem tek kaynaktan: sayfada ayrı dönem seçici ve "Ay ekranı" başlığı yok.
  await expect(office.getByTestId("month-page").getByRole("combobox", { name: "Dönem" })).toHaveCount(0);
  await expect(office.getByRole("heading", { name: "Ay ekranı", exact: true })).toHaveCount(0);
  await expect(office.getByTestId("period-strip-compact")).toBeVisible();

  // Satırın durumu: dengesiz fiş kırmızı ve sorunu satırda yazar; temiz
  // fişin uyarısı yok. Fişi kurulu (taslak).
  await expect(entryRow(drafts["masraf-sorunlu"])).toHaveAttribute("data-warnings", /^[1-9]/);
  await expect(entryRow(drafts["masraf-sorunlu"]).getByTestId("month-record-warning")).toHaveAttribute(
    "data-codes",
    /\bunbalanced\b/,
  );
  await expect(entryRow(drafts["masraf-sorunlu"]).getByTestId("month-record-warning")).toHaveAttribute(
    "aria-label",
    /Borç ve alacak tutmuyor/,
  );
  await expect(entryRow(drafts["masraf-sorunlu"])).toHaveAttribute("data-voucher", "draft");
  await expect(entryRow(drafts["masraf-temiz"])).toHaveAttribute("data-warnings", "0");
  await expect(entryRow(drafts["masraf-temiz"]).getByTestId("month-record-warning")).toHaveCount(0);

  // Dikkat süzgeci (sayısı seçili türden): yalnız dikkat isteyen kayıt;
  // adreste kalır.
  await expect(office.getByTestId("month-attention-filter")).toHaveAttribute("data-count", "1");
  await office.getByTestId("month-attention-filter").click();
  await expect(office).toHaveURL(/sorunlu=1/);
  await expect(office.getByTestId("month-record")).toHaveCount(1);
  await expect(entryRow(drafts["masraf-sorunlu"])).toBeVisible();

  // Banka sekmesinde dikkat isteyen kayıt yok.
  await office.getByTestId("month-tab-bank").click();
  await expect(office).toHaveURL(/tur=bank/);
  await expect(office.getByTestId("month-record")).toHaveCount(0);
  await expect(office.getByText("Süzgece uyan kayıt yok")).toBeVisible();

  // Kaydı olmayan tür: boş ekran o türün yükleme eylemini önerir.
  await office.getByTestId("month-tab-z_report").click();
  await expect(office).toHaveURL(/tur=z_report/);
  await expect(office.getByTestId("month-kind-empty")).toHaveAttribute("data-kind", "z_report");
  await expect(office.getByTestId("month-kind-empty-upload")).toHaveText("Z raporu yükle");
  await office.getByTestId("month-tab-bank").click();
  await expect(office).toHaveURL(/tur=bank/);
  await expect(office.getByText("Süzgece uyan kayıt yok")).toBeVisible();

  // Yenileyince süzgeç yerinde; süzgeç kapanınca banka kaydı görünür.
  await office.reload();
  await expect(office.getByTestId("month-attention-filter")).toHaveAttribute("aria-pressed", "true");
  await expect(office.getByTestId("month-attention-filter")).toHaveAttribute("data-count", "0");
  await office.getByTestId("month-attention-filter").click();
  await expect(office.getByTestId("month-record")).toHaveCount(1);
  await expect(entryRow(drafts.banka)).toBeVisible();
});

test("satır açılınca fişin satırları ve sorunu; yan panelde açıklama", async () => {
  await office.goto(monthUrl("&sorunlu=1"));
  const row = entryRow(drafts["masraf-sorunlu"]);
  // Satırın içinde: fişin satırları (hesap, borç / alacak), toplam tutmuyor.
  await row.getByTestId("month-record-expand").click();
  await expect(row.getByTestId("month-record-expand")).toHaveAttribute("aria-expanded", "true");
  const panel = office.locator(
    `[data-testid="month-record-panel"][data-record="journal_draft:${drafts["masraf-sorunlu"]}"]`,
  );
  const voucher = panel.getByTestId("month-record-voucher");
  await expect(voucher).toHaveAttribute("data-state", "draft");
  const lines = voucher.getByTestId("month-record-voucher-line");
  await expect(lines).toHaveCount(2);
  await expect(lines.first()).toHaveAttribute("data-account", "770.01");
  await expect(voucher.getByTestId("month-record-voucher-lines")).toContainText("borç ve alacak tutmuyor");
  await expect(voucher.getByTestId("month-record-voucher-warnings")).toContainText("Borç ve alacak tutmuyor");
  // Engelleyen sorunlu kayıt satırdan onaylanmaz.
  await expect(voucher.getByTestId("month-record-voucher-approve")).toHaveCount(0);
  // Klavye: ← kapatır.
  await row.focus();
  await office.keyboard.press("ArrowLeft");
  await expect(panel).toHaveCount(0);

  // Yan panel (satırın kayıt hücresine tıklanır): sorunun açıklaması; onay
  // düğmesi yok.
  await row.getByRole("gridcell").nth(2).click();
  const sheet = office.getByTestId("month-record-sheet");
  await expect(sheet).toBeVisible();
  await expect(sheet.getByTestId("month-record-warnings")).toContainText("Borç ve alacak tutmuyor");
  await expect(sheet.getByTestId("month-record-lines")).toBeVisible();
  await expect(sheet.getByTestId("month-record-approve")).toHaveCount(0);
  await office.keyboard.press("Escape");
  await expect(sheet).toBeHidden();
});

type Json = Record<string, unknown>;
const iso = (secAgo = 0) => new Date(Date.now() - secAgo * 1000).toISOString();
const envelope = (data: unknown) => JSON.stringify({ success: true, data, meta: { request_id: "e2e" } });
const json = (route: Route, data: unknown) =>
  route.fulfill({ status: 200, contentType: "application/json", body: envelope(data) });

function task(over: Json): Json {
  return {
    uuid: `44444444-4444-4444-8444-${String(Math.floor(Math.random() * 1e12)).padStart(12, "0")}`,
    run_uuid: "22222222-2222-4222-8222-222222222222",
    sequence: 1,
    kind: "luca_bulk_export",
    engagement_uuid: engagement,
    taxpayer: { title: taxpayer.title, tax_id: taxpayer.vkn },
    period: PERIOD,
    period_start: `${PERIOD}-01`,
    kinds: ["expenses"],
    status: "queued",
    approved: true,
    agent: null,
    progress: null,
    files: [],
    counterparties: [],
    server_report: null,
    resolution: null,
    result_uuid: null,
    created_at: iso(600),
    updated_at: iso(60),
    uncompliant_count: 0,
    ...over,
  };
}

test("türün aktarım durumu sekmede; seçilen türler aktarım penceresine gelir", async () => {
  // Sahte: Luca yardımcısı açık; ayın masrafları aktarılıyor, bankası gitti.
  await office.route(/\/api\/v1\/tenant\/desktop-helper-settings(\?|$)/, (route) =>
    json(route, {
      luca_enabled: true,
      sgk_enabled: false,
      updated_at: iso(3600),
      luca_runner: {
        agent_uuid: "33333333-3333-4333-8333-333333333333",
        name: "Ofis bilgisayarı",
        last_seen_at: iso(20),
        online: true,
      },
    }),
  );
  await office.route(/\/api\/v1\/tenant\/agent-tasks(\?|$)/, (route) => {
    if (route.request().method() !== "GET") return route.abort();
    return json(route, {
      items: [
        task({ kinds: ["expenses"], status: "running" }),
        task({
          kinds: ["bank"],
          status: "done",
          finished_at: iso(3600),
          summary: [{ kind: "bank", sent: 1, cut: 0, unknown: 0 }],
        }),
      ],
      total: 2,
      limit: 50,
      offset: 0,
    });
  });

  await office.goto(monthUrl());
  const expenseState = office.getByTestId("month-tab-transfer-expense");
  await expect(expenseState).toHaveAttribute("data-state", "running");
  await expect(expenseState).toContainText("Luca: aktarılıyor");
  const bankState = office.getByTestId("month-tab-transfer-bank");
  await expect(bankState).toHaveAttribute("data-state", "sent");
  await expect(bankState).toContainText("Luca'ya aktarıldı");

  // Banka kaydını seç: altta yapışkan seçim çubuğu; düğme banka türünü
  // söyler, pencerede banka seçili.
  await expect(office.getByTestId("month-selection-bar")).toHaveCount(0);
  await entryRow(drafts.banka).getByTestId("month-record-select").click();
  const bar = office.getByTestId("month-selection-bar");
  await expect(bar).toBeVisible();
  await expect(bar.getByTestId("month-selected")).toContainText("1 kayıt seçili");
  const send = bar.getByTestId("luca-send-month");
  await expect(send).toContainText("Banka hareketleri");
  await send.click();
  await expect(office.getByTestId("luca-send-kind-bank")).toBeChecked();
  await expect(office.getByTestId("luca-send-kind-expenses")).not.toBeChecked();
  // Masrafların aktarımı sürüyor: o tür yeniden seçilemez.
  await expect(office.getByTestId("luca-send-kind-expenses")).toBeDisabled();
  await office.getByRole("button", { name: "Vazgeç" }).click();
  // Seçim kalkınca çubuk gider.
  await bar.getByTestId("month-clear-selection").click();
  await expect(office.getByTestId("month-selection-bar")).toHaveCount(0);

  await office.unroute(/\/api\/v1\/tenant\/desktop-helper-settings(\?|$)/);
  await office.unroute(/\/api\/v1\/tenant\/agent-tasks(\?|$)/);
});

test("tek araç satırı: türler, Yükle, asıl eylem ve ⋯; Liste | Düzenle listenin üstünde", async () => {
  await office.goto(monthUrl());
  const bar = office.getByTestId("month-actions");
  await expect(bar).toHaveCount(1);
  // Ayrı Kayıtlar / Fişler / Excel görünümleri yok: tek liste ve düzenleme modu.
  await expect(bar.getByTestId("month-view-records")).toHaveCount(0);
  await expect(bar.getByTestId("month-view-excel")).toHaveCount(0);
  // Görünüm seçimi listenin araç satırında: Liste seçili.
  const view = office.getByTestId("month-records").getByTestId("month-view");
  await expect(view.getByTestId("month-view-list")).toHaveAttribute("aria-pressed", "true");
  await expect(view.getByTestId("month-edit-toggle")).toHaveAttribute("aria-pressed", "false");
  // Luca Excel'i ⋯ menüsünde.
  await expect(bar.getByTestId("month-excel-download")).toHaveCount(0);
  await expect(bar.getByTestId("month-upload")).toBeVisible();
  await expect(bar.getByTestId("month-more")).toBeVisible();
  // Ekstre yükleme "Yükle"nin içinde; ayrı düğme, bırakma satırı ve sarı
  // dikkat şeridi yok.
  await expect(bar.locator("button:visible", { hasText: "Ekstre yükle" })).toHaveCount(0);
  await expect(office.getByTestId("smart-drop-area")).toHaveCount(0);
  await expect(office.getByTestId("month-attention")).toHaveCount(0);
  await expect(office.getByTestId("month-tab-problems")).toHaveCount(0);
  // Ay ekranında "… dönemine süzüldü · temizle" notu yok (dönem üst çubukta).
  await expect(office.getByTestId("period-filter-note")).toHaveCount(0);

  // Yükle: türü otomatik bulan seçici ve türüyle yükleme.
  await bar.getByTestId("month-upload").click();
  await expect(office.getByTestId("month-upload-auto")).toBeVisible();
  await expect(office.getByTestId("month-upload-bank")).toHaveText("Banka ekstresi");
  await office.keyboard.press("Escape");

  // ⋯: toplu hesap değişikliği ve ayarlar.
  await bar.getByTestId("month-more").click();
  const menu = office.getByTestId("month-more-menu");
  await expect(menu.getByTestId("month-excel-download")).toContainText("Luca Excel'i indir");
  await expect(menu.getByTestId("month-account-change")).toBeVisible();
  await menu.getByTestId("month-settings-toggle").click();
  await expect(office.getByTestId("month-settings")).toBeVisible();

  // Sürüklerken bütün sayfa bırakma alanı: "Bırakın" örtüsü.
  const dt = await office.evaluateHandle(() => {
    const d = new DataTransfer();
    d.items.add(new File(["x"], "fatura.xml", { type: "text/xml" }));
    return d;
  });
  await office.dispatchEvent('[data-testid="month-page"]', "dragover", { dataTransfer: dt });
  const overlay = office.getByTestId("month-drop-overlay");
  await expect(overlay).toBeVisible();
  await expect(overlay).toContainText("Dosyaları bırakın");
  await overlay.dispatchEvent("dragleave", { dataTransfer: dt });
  await expect(overlay).toHaveCount(0);
});

test("ekrana bırakılan e-Fatura XML'i yükleme yoluna gider", async () => {
  await office.goto(monthUrl());
  const ubl = deriveUbl("atlas-02-ticari-satis.xml", taxpayer.vkn, taxpayer.title);
  await office.getByTestId("smart-drop-input").setInputFiles(ubl);
  const item = office.getByTestId("smart-drop-item").first();
  await expect(item).toHaveAttribute("data-state", "done", { timeout: 150_000 });
  await expect(item.getByTestId("smart-drop-message")).toContainText("1 fatura eklendi");

  // Fatura mükellefin kaydında.
  await expect
    .poll(async () => {
      const page = await api.json<{ total: number }>(
        await api.get(`/v1/tenant/engagements/${engagement}/invoices?limit=1`),
      );
      return page.total;
    })
    .toBeGreaterThan(0);
});
