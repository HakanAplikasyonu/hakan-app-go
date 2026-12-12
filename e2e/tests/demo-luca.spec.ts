import { mkdirSync } from "node:fs";
import path from "node:path";

import { expect, test, type Page, type Route } from "@playwright/test";

import { Api, DEMO, engagementOf, officePath, uiLogin } from "./lib";

/**
 * "Luca'ya aktar" akışının demo görüntüleri (tasarım: Luca aktarım akışı):
 * ön kontrol penceresi (kırmızı / yeşil / belge yok) ve sade görev listesi
 * (hazırlanıyor, yardımcı bekleniyor, yükleniyor adım x/y, tamamlandı N fiş,
 * kontrol gerekli, başarısız + Tekrar dene / Elle yap), otomatik aktarım
 * ayarı (mükellef bağlantıları) ve listedeki "Otomatik" / askı / "Yapılacak"
 * satırları.
 *
 * Veri tamamen sahtedir: yardımcı ayarı, görev listesi, ön kontrol ve
 * mükellef listesi page.route ile taklit edilir (ORNEK FIRMA, VKN
 * 1111111111). Sunucuya görev yazılmaz; yalnız giriş gerçek demo
 * kullanıcısıyla yapılır.
 *
 * Görüntüler e2e/demo-luca/ altına yazılır; CI bunları "demo-luca"
 * artefaktı olarak yükler.
 *
 *   npx playwright test --grep @demo
 */
test.describe.configure({ mode: "serial" });

const OUT = path.resolve(__dirname, "..", "demo-luca");
const ENG = "11111111-1111-4111-8111-111111111111";
const RUN = "22222222-2222-4222-8222-222222222222";
const AGENT = "33333333-3333-4333-8333-333333333333";
const PERIOD = "2026-11";
const TITLE = "ORNEK FIRMA";
const VKN = "1111111111";
const ENG2 = "77777777-7777-4777-8777-777777777777";
const TITLE2 = "ORNEK TICARET";

type Json = Record<string, unknown>;

const iso = (secAgo = 0) => new Date(Date.now() - secAgo * 1000).toISOString();

function envelope(data: unknown) {
  return JSON.stringify({ success: true, data, meta: { request_id: "demo" } });
}

function settings(loginRequired = false): Json {
  return {
    luca_enabled: true,
    sgk_enabled: false,
    updated_at: iso(3600),
    luca_consent: {
      given_at: iso(86400),
      given_by_name: "Demo Müşavir",
      agent_name: "Ofis bilgisayarı",
      text_version: "1",
    },
    luca_runner: {
      agent_uuid: AGENT,
      name: "Ofis bilgisayarı",
      last_seen_at: iso(20),
      online: true,
      helper: {
        enabled: true,
        discovery_active: false,
        login_wait: false,
        map_placeholder: false,
        browser_open: true,
        ...(loginRequired ? { login_required: true } : {}),
      },
    },
    luca_map: { version: "demo-1", placeholder: false },
  };
}

let seq = 0;
function task(over: Json): Json {
  seq += 1;
  const id = `44444444-4444-4444-8444-${String(seq).padStart(12, "0")}`;
  return {
    uuid: id,
    run_uuid: RUN,
    sequence: seq,
    kind: "luca_bulk_export",
    engagement_uuid: ENG,
    taxpayer: { title: TITLE, tax_id: VKN },
    period: PERIOD,
    period_start: `${PERIOD}-01`,
    kinds: ["bank", "z", "expenses"],
    status: "queued",
    approved: true,
    agent: null,
    progress: null,
    files: [],
    counterparties: [],
    server_report: null,
    resolution: null,
    result_uuid: null,
    created_at: iso(600 - seq * 10),
    updated_at: iso(60),
    uncompliant_count: 0,
    ...over,
  };
}

function file(over: Json): Json {
  seq += 1;
  return {
    uuid: `55555555-5555-4555-8555-${String(seq).padStart(12, "0")}`,
    sequence: 1,
    kind: "expenses",
    name: "masraf.xlsx",
    content_type: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
    size: 4096,
    entries: 5,
    documents: [],
    status: "pending",
    entry_results: [],
    ...over,
  };
}

const agent = { uuid: AGENT, name: "Ofis bilgisayarı" };

const TASKS = {
  preparing: () =>
    task({ status: "claimed", agent, display_status: "preparing", display_reason: "Dosyalar hazırlanıyor; yardımcı Luca'yı açıyor." }),
  waiting: () =>
    task({ status: "queued", display_status: "waiting_helper", display_reason: "Yardımcının görevi alması bekleniyor." }),
  uploading: () =>
    task({
      status: "running",
      agent,
      progress: { step: 2, steps: 4, message: "Z raporları" },
      display_status: "uploading",
      display_reason: "Luca'ya yükleniyor (adım 2/4: Z raporları)",
    }),
  done: () =>
    task({
      status: "done",
      agent,
      files: [file({ status: "ok", entries: 5 }), file({ kind: "z", name: "z.xlsx", status: "ok", entries: 3 })],
      display_status: "done",
      display_reason: "8 fiş aktarıldı.",
      finished_at: iso(120),
    }),
  needsCheck: () =>
    task({
      status: "needs_check",
      agent,
      files: [file({ status: "unknown" })],
      display_status: "needs_check",
      display_reason: "Luca'da fişlere bakıp onaylayın.",
      error_code: "RESULT_UNKNOWN",
      error_message: "Yükle'ye basıldı ama sonuç okunamadı.",
    }),
  failed: () =>
    task({
      status: "failed",
      agent,
      files: [file({ status: "failed", luca_message: "Evrak tarihi dönem dışında." })],
      display_status: "failed",
      display_reason: "Luca dosyayı almadı: Evrak tarihi dönem dışında.",
      error_code: "LUCA_REJECTED",
      error_message: "Luca dosyayı almadı: Evrak tarihi dönem dışında.",
      finished_at: iso(300),
    }),
};

type Check = {
  key: string;
  status: "ok" | "warn" | "error";
  action?: string;
  tr: string;
  en?: string;
  taxpayer?: boolean;
};

function preflight(rows: Check[], canStart: boolean): Json {
  return {
    period: PERIOD,
    can_start: canStart,
    skip_invoices: rows.some((r) => r.key === "accounts" && r.status === "warn"),
    checks: rows.map((r) => ({
      key: r.key,
      status: r.status,
      action: r.action ?? "",
      message: { tr: r.tr, en: r.en ?? r.tr },
      engagement_uuid: r.taxpayer ? ENG : null,
      taxpayer_title: r.taxpayer ? TITLE : "",
    })),
  };
}

const PREFLIGHT = {
  red: preflight(
    [
      {
        key: "helper",
        status: "error",
        action: "open_helper",
        tr: "Yardımcı çalışmıyor (son görülme 14 dk önce). Müşavirin bilgisayarında HAKAN'ı açıp “Yardımcıyı aç”a basın. Son bilinen sebep: Edge kapandı.",
      },
      {
        key: "discovery",
        status: "error",
        action: "finish_discovery",
        tr: "Ekran tanıtma açık. Masaüstünde ekran tanıtmada “Bitir”e basın.",
      },
      {
        key: "accounts",
        status: "warn",
        action: "skip_invoices",
        tr: "Hesap planı tanıtılmadı. Faturalar atlanır; masraf, Z ve banka aktarılır.",
      },
      { key: "firm", status: "ok", taxpayer: true, tr: "Luca firması: ORNEK FIRMA (VKN daha önce doğrulandı)." },
      {
        key: "doc_types",
        status: "error",
        action: "set_doc_types",
        taxpayer: true,
        tr: "2 belgenin Luca belge türü kodu eksik (Z raporu). Ofis ayarlarında tamamlayın.",
      },
      { key: "doc_count", status: "ok", taxpayer: true, tr: "Dönemdeki belgeler: 5 masraf, 3 Z raporu." },
    ],
    false,
  ),
  green: preflight(
    [
      { key: "helper", status: "ok", tr: "Yardımcı çalışıyor (son görülme 20 sn önce)." },
      { key: "discovery", status: "ok", tr: "Ekran tanıtma kapalı." },
      {
        key: "accounts",
        status: "warn",
        action: "skip_invoices",
        tr: "Hesap planı tanıtılmadı. Faturalar atlanır; masraf, Z ve banka aktarılır.",
      },
      { key: "firm", status: "ok", taxpayer: true, tr: "Luca firması: ORNEK FIRMA (VKN daha önce doğrulandı)." },
      { key: "doc_types", status: "ok", taxpayer: true, tr: "Belge türü kodları tamam." },
      { key: "doc_count", status: "ok", taxpayer: true, tr: "Dönemdeki belgeler: 5 masraf, 3 Z raporu." },
    ],
    true,
  ),
  empty: preflight(
    [
      { key: "helper", status: "ok", tr: "Yardımcı çalışıyor (son görülme 20 sn önce)." },
      { key: "discovery", status: "ok", tr: "Ekran tanıtma kapalı." },
      { key: "accounts", status: "ok", tr: "Hesap planı okunabiliyor." },
      { key: "firm", status: "ok", taxpayer: true, tr: "Luca firması: ORNEK FIRMA (VKN daha önce doğrulandı)." },
      { key: "doc_types", status: "ok", taxpayer: true, tr: "Belge türü kodları tamam." },
      { key: "doc_count", status: "error", taxpayer: true, tr: "Bu dönemde aktarılacak onaylı belge yok." },
    ],
    false,
  ),
};

function autoExport(over: Json): Json {
  return {
    engagement_uuid: ENG,
    enabled: true,
    changed_at: iso(86400),
    paused: false,
    paused_at: null,
    paused_reason: "",
    paused_task_uuid: null,
    display_reason: "",
    todo_action: "",
    checked_at: iso(60),
    ...over,
  };
}

const state: {
  tasks: Json[];
  preflight: Json;
  started: Json[];
  auto: Json[];
  autoPut: Json[];
  loginRequired: boolean;
} = {
  tasks: [],
  preflight: PREFLIGHT.red,
  started: [],
  auto: [],
  autoPut: [],
  loginRequired: false,
};

const matrix = {
  periods: [],
  deadlines: [],
  items: [
    {
      engagement_uuid: ENG,
      taxpayer_uuid: "66666666-6666-4666-8666-666666666666",
      taxpayer_title: TITLE,
      taxpayer_tax_id: VKN,
      ledger_type: "bilanco",
      taxpayer_phone: null,
      taxpayer_email: null,
      cells: [],
    },
    {
      engagement_uuid: ENG2,
      taxpayer_uuid: "88888888-8888-4888-8888-888888888888",
      taxpayer_title: TITLE2,
      taxpayer_tax_id: "2222222222",
      ledger_type: "bilanco",
      taxpayer_phone: null,
      taxpayer_email: null,
      cells: [],
    },
  ],
  total: 2,
  limit: 200,
  offset: 0,
};

const MATRIX = /\/api\/v1\/tenant\/periods\/matrix(\?|$)/;

async function mock(page: Page) {
  const json = (route: Route, data: unknown, status = 200) =>
    route.fulfill({ status, contentType: "application/json", body: envelope(data) });
  await page.route(/\/api\/v1\/tenant\/desktop-helper-settings(\?|$)/, (route) =>
    json(route, settings(state.loginRequired)),
  );
  await page.route(/\/api\/v1\/tenant\/luca-auto-exports(\/[^/?]+)?(\?|$)/, (route) => {
    const req = route.request();
    if (req.method() === "PUT") {
      const engagement = new URL(req.url()).pathname.split("/").pop() ?? "";
      const body = req.postDataJSON() as { enabled: boolean };
      state.autoPut.push({ engagement, ...body });
      const item = autoExport({ engagement_uuid: engagement, enabled: body.enabled, checked_at: null });
      state.auto = [...state.auto.filter((i) => i.engagement_uuid !== engagement), item];
      return json(route, item);
    }
    return json(route, { items: state.auto, locked_reason: "" });
  });
  await page.route(/\/api\/v1\/tenant\/agent-tasks\/luca-export\/preflight/, (route) => json(route, state.preflight));
  await page.route(/\/api\/v1\/tenant\/agent-tasks\/luca-export$/, (route) => {
    const run = { run_uuid: RUN, items: [TASKS.waiting()], cari_notice: null };
    state.started.push(route.request().postDataJSON() as Json);
    state.tasks = run.items;
    return json(route, run, 201);
  });
  await page.route(/\/api\/v1\/tenant\/agent-tasks(\?|$)/, (route) =>
    json(route, { items: state.tasks, total: state.tasks.length, limit: 100, offset: 0 }),
  );
  await page.route(MATRIX, (route) => json(route, matrix));
}

async function shot(page: Page, name: string) {
  mkdirSync(OUT, { recursive: true });
  // Animasyonlar ve geç gelen sorgular otursun.
  await page.waitForTimeout(400);
  await page.screenshot({ path: path.join(OUT, `${name}.png`), fullPage: true });
}

async function openTransfers(page: Page) {
  await page.goto(officePath("/transfers"));
  // Luca yardımcısı "Ayarlar ve kurulum" bölümünde (#1167).
  await page.getByTestId("setup-section-toggle").click();
  await expect(page.getByTestId("luca-helper-start")).toBeEnabled();
}

async function openPreflight(page: Page) {
  await page.getByTestId("luca-helper-start").click();
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("checkbox").first().check();
  await dialog.getByTestId("luca-helper-check").click();
  await expect(dialog.getByTestId("luca-preflight")).toBeVisible();
  return dialog;
}

test.beforeEach(async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 900 });
  await mock(page);
  await uiLogin(page, DEMO.owner);
});

test("@demo Luca ön kontrolü: kırmızı satırda Başlat kapalı, yeşilde açık", async ({ page }) => {
  state.tasks = [];
  state.preflight = PREFLIGHT.red;
  await openTransfers(page);
  const dialog = await openPreflight(page);
  await expect(dialog.getByTestId("luca-preflight-helper")).toHaveAttribute("data-status", "error");
  await expect(dialog.getByTestId("luca-helper-submit")).toBeDisabled();
  await shot(page, "01-on-kontrol-kirmizi");

  state.preflight = PREFLIGHT.green;
  await dialog.getByRole("button", { name: "Yeniden kontrol et" }).click();
  await expect(dialog.getByTestId("luca-preflight-helper")).toHaveAttribute("data-status", "ok");
  // Hesap planı sarı: seçilmeden Başlat kapalı.
  await expect(dialog.getByTestId("luca-helper-submit")).toBeDisabled();
  await dialog.getByTestId("luca-preflight-skip").click();
  await expect(dialog.getByTestId("luca-helper-submit")).toBeEnabled();
  await shot(page, "02-on-kontrol-yesil");

  await dialog.getByTestId("luca-helper-submit").click();
  await expect(dialog).toBeHidden();
  expect(state.started.at(-1)).toMatchObject({ engagement_uuids: [ENG], skip_invoices: true });
});

test("@demo Luca görev listesi: sade durumlar", async ({ page }) => {
  state.tasks = [
    TASKS.preparing(),
    TASKS.waiting(),
    TASKS.uploading(),
    TASKS.done(),
    TASKS.needsCheck(),
    TASKS.failed(),
  ];
  await openTransfers(page);
  await expect(page.getByText("Luca'ya yükleniyor (adım 2/4: Z raporları)").first()).toBeVisible();
  await shot(page, "03-liste-durumlar");

  state.tasks = [TASKS.uploading()];
  await openTransfers(page);
  await expect(page.getByText("Luca'ya yükleniyor (adım 2/4: Z raporları)").first()).toBeVisible();
  await shot(page, "04-yukleniyor-x-y");

  state.tasks = [TASKS.done()];
  await openTransfers(page);
  await expect(page.getByText("8 fiş aktarıldı.").first()).toBeVisible();
  await shot(page, "05-tamamlandi-n-fis");

  state.tasks = [TASKS.failed()];
  await openTransfers(page);
  await expect(page.getByTestId("luca-row-retry").first()).toBeVisible();
  await expect(page.getByTestId("luca-row-manual").first()).toBeVisible();
  await shot(page, "06-basarisiz-tekrar-dene-elle-yap");
});

test("@demo Luca ön kontrolü: dönemde belge yoksa görev oluşmaz", async ({ page }) => {
  state.tasks = [];
  state.preflight = PREFLIGHT.empty;
  state.started = [];
  await openTransfers(page);
  const dialog = await openPreflight(page);
  await expect(dialog.getByTestId("luca-preflight-empty")).toHaveText(
    "Bu dönemde aktarılacak onaylı belge yok.",
  );
  await expect(dialog.getByTestId("luca-helper-submit")).toBeDisabled();
  await shot(page, "07-aktarilacak-belge-yok");
  expect(state.started).toEqual([]);
});

test("@demo Otomatik aktarım ayarı: açarken uyarı onaylanır", async ({ page }) => {
  const api = await Api.login(DEMO.owner);
  const engagement = await engagementOf(api, DEMO.atlas.title);
  state.auto = [];
  state.autoPut = [];
  // Mükellef sayfası başlığı matristen gelir: gerçek Atlas için sahte matris kalkar.
  await page.unroute(MATRIX);
  await page.goto(officePath(`/engagements/${engagement}/connections`));
  const section = page.getByTestId("luca-auto-section");
  await expect(section).toBeVisible();
  await section.scrollIntoViewIfNeeded();
  await section.getByTestId("luca-auto-switch").click();
  const confirm = page.getByRole("alertdialog").or(page.getByRole("dialog"));
  await expect(confirm).toBeVisible();
  await shot(page, "09-otomatik-ayar");

  await confirm.getByRole("button", { name: "Aç", exact: true }).click();
  await expect(section.getByTestId("luca-auto-switch")).toHaveAttribute("data-state", "checked");
  expect(state.autoPut).toEqual([{ engagement, enabled: true }]);
});

test("@demo Otomatik aktarım listesi: etiket, askı nedeni, Yapılacak ve giriş uyarısı", async ({ page }) => {
  state.preflight = PREFLIGHT.red;
  state.loginRequired = true;
  state.tasks = [{ ...TASKS.done(), auto: true }, { ...TASKS.waiting(), auto: true }];
  state.auto = [
    autoExport({
      paused: true,
      paused_at: iso(900),
      paused_reason: "Luca 2 belgeyi almadı: Evrak tarihi dönem dışında.",
    }),
    autoExport({
      engagement_uuid: ENG2,
      display_reason: "Yapılacak: Belge türü kodlarını tamamlayın",
      todo_action: "set_doc_types",
    }),
  ];
  try {
    await openTransfers(page);
    await expect(page.getByTestId("luca-login-required")).toBeVisible();
    const list = page.getByTestId("luca-auto-list");
    await expect(list.getByTestId("luca-auto-paused")).toContainText("Evrak tarihi dönem dışında.");
    await expect(list.getByTestId("luca-auto-resume")).toBeVisible();
    await expect(page.getByTestId("luca-auto-badge").first()).toBeVisible();
    await shot(page, "10-otomatik-liste");

    // "Yapılacak": ön kontrol o mükellef için açılır, ilgili adım vurgulanır.
    await list.getByTestId("luca-auto-todo").click();
    const dialog = page.getByRole("dialog");
    await expect(dialog.getByTestId("luca-preflight-doc_types")).toHaveAttribute("data-focus", "true");
  } finally {
    state.loginRequired = false;
    state.auto = [];
  }
});
