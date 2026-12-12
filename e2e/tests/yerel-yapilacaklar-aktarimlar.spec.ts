import { expect, test, type Page, type Route } from "@playwright/test";

import { Api, DEMO, engagementOf, officePath, uiLogin } from "./lib";

/**
 * Ofis menüsü sadeleşti (#1167):
 * - Yapılacaklar: onay bekleyen öneriler ve açık uyarılar mükellef
 *   mükellef; satır mükellefin Ay ekranını "Sorunlu" süzgeciyle açar.
 * - Aktarımlar: mükellefler × ay, her türün Luca durumu; "Gönder" Ay
 *   ekranını açar. Kurulum panelleri "Ayarlar ve kurulum" altında kapalı.
 * - Menüde İnceleme kuyruğu, Uyarılar, Fişler ve e-Fatura yükle yok; eski
 *   adresler açılır.
 *
 * Sayılar belirli olsun diye dönem matrisi, kuyruğun mükellef sayıları ve
 * ayın aktarım görevleri page.route ile Atlas satırına yazılır (gerçek
 * yanıt alınıp yalnız o satır değişir). Luca'ya bir şey gönderilmez.
 *
 * Veri: demo ofisi; yalnız okur.
 */

/** Ofisin varsayılan dönemi: beyan dönemi (geçen ay). */
function focusPeriod() {
  const d = new Date();
  d.setDate(1);
  d.setMonth(d.getMonth() - 1);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
}

const PERIOD = focusPeriod();
let atlas = "";

test.beforeAll(async () => {
  const api = await Api.login(DEMO.owner);
  atlas = await engagementOf(api, DEMO.atlas.title);
  await api.dispose();
});

type Json = Record<string, unknown>;

async function patchJson(route: Route, patch: (body: Json) => void) {
  const res = await route.fetch();
  const body = (await res.json()) as Json;
  patch(body);
  await route.fulfill({ response: res, json: body });
}

async function fakeTodo(page: Page) {
  await page.route(/\/v1\/tenant\/periods\/matrix(\?|$)/, (route) =>
    patchJson(route, (body) => {
      const data = body.data as { items: Json[] };
      const row = data.items.find((r) => r.engagement_uuid === atlas);
      if (!row) return;
      const cells = row.cells as Json[];
      let cell = cells.find((c) => c.period === PERIOD);
      if (!cell) {
        cell = { ...cells[0], period: PERIOD };
        cells.push(cell);
      }
      Object.assign(cell, {
        open_warnings: 4,
        open_blockers: 2,
        missing_documents: 0,
        pending: { bank_transactions: 1, expenses: 0, retail_sales: 0 },
      });
    }),
  );
  await page.route(/\/v1\/tenant\/review\/taxpayers(\?|$)/, (route) =>
    patchJson(route, (body) => {
      body.data = {
        items: [
          {
            engagement_uuid: atlas,
            total: 3,
            oldest_created_at: `${PERIOD}-02T09:00:00Z`,
          },
        ],
        total: 3,
      };
    }),
  );
}

test("menü: Yapılacaklar ve Aktarımlar; eski ekranlar adresle açılır", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await uiLogin(page, DEMO.owner);
  await page.goto(officePath());
  const menu = page.locator('[data-tour="todo"]');
  await expect(menu).toBeVisible();
  await expect(page.locator('[data-tour="transfers"]')).toBeVisible();
  for (const gone of ["review", "warnings", "journals", "upload"]) {
    await expect(page.locator(`[data-tour="${gone}"]`)).toHaveCount(0);
  }
  // Eski adresler yerinde; kırıntıda kendi adları.
  await page.goto(officePath("/journals"));
  await expect(page.getByRole("heading", { level: 1, name: "Fişler ve aktarım" })).toBeVisible();
  await page.goto(officePath("/upload"));
  await expect(page.getByRole("heading", { level: 1, name: "e-Fatura yükle" })).toBeVisible();
});

test("Yapılacaklar: mükellef satırı sayıları ve Ay ekranını sorunlularla açar", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await fakeTodo(page);
  await uiLogin(page, DEMO.owner);
  await page.goto(officePath("/todo"));
  await expect(page.getByRole("heading", { level: 1, name: "Yapılacaklar" })).toBeVisible();
  await expect(page.getByTestId("todo-open-review")).toHaveAttribute("href", /\/review$/);
  await expect(page.getByTestId("todo-open-warnings")).toHaveAttribute("href", /\/warnings$/);

  const row = page.locator(`[data-testid="todo-row"][data-engagement="${atlas}"]`);
  await expect(row).toContainText(DEMO.atlas.title);
  await expect(row.getByTestId("todo-review")).toHaveText("3");
  await expect(row.getByTestId("todo-warnings")).toHaveText("4");
  await expect(row.getByTestId("todo-blockers")).toHaveText("2");
  // Engelleyicisi olan satır listenin başında.
  await expect(page.getByTestId("todo-row").first()).toHaveAttribute("data-engagement", atlas);

  await row.getByTestId("todo-open-month").click();
  await page.waitForURL(
    (u) =>
      u.pathname.endsWith(`/engagements/${atlas}/month`) &&
      u.searchParams.get("sorunlu") === "1" &&
      u.searchParams.get("period") === PERIOD,
  );
  await expect(page.getByTestId("month-tab-problems")).toHaveAttribute("aria-pressed", "true");
});

test("Aktarımlar: tür tür Luca durumu, Gönder Ay ekranını açar; kurulum kapalı", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.route(/\/v1\/tenant\/agent-tasks(\?|$)/, async (route) => {
    const url = new URL(route.request().url());
    if (
      route.request().method() !== "GET" ||
      url.searchParams.get("kind") !== "luca_bulk_export" ||
      url.searchParams.get("period") !== PERIOD ||
      url.searchParams.has("engagement_uuid")
    ) {
      return route.fallback();
    }
    const task = (id: string, kinds: string[], status: string) => ({
      uuid: id,
      kind: "luca_bulk_export",
      engagement_uuid: atlas,
      period: PERIOD,
      kinds,
      status,
      created_at: `${PERIOD}-20T10:00:00Z`,
      finished_at: status === "done" ? `${PERIOD}-20T10:05:00Z` : null,
    });
    await route.fulfill({
      json: {
        success: true,
        data: {
          items: [
            task("00000000-0000-4000-8000-000000000001", ["expenses"], "running"),
            task("00000000-0000-4000-8000-000000000002", ["bank"], "done"),
          ],
          total: 2,
          limit: 200,
          offset: 0,
        },
        meta: {},
      },
    });
  });
  await uiLogin(page, DEMO.owner);
  await page.goto(officePath("/transfers"));
  await expect(page.getByRole("heading", { level: 1, name: "Aktarımlar" })).toBeVisible();

  const row = page.locator(`[data-testid="transfer-overview-row"][data-engagement="${atlas}"]`);
  await expect(row.locator('[data-kind="expenses"]')).toHaveAttribute("data-state", "running");
  await expect(row.locator('[data-kind="bank"]')).toHaveAttribute("data-state", "sent");
  await expect(row.locator('[data-kind="incoming_invoices"]')).toHaveAttribute("data-state", "none");
  await expect(row.locator('[data-kind="bank"]')).toContainText("Aktarıldı");

  // Kurulum panelleri kapalı; açılınca Luca yardımcısı görünür.
  await expect(page.getByTestId("luca-helper-start")).toHaveCount(0);
  await page.getByTestId("setup-section-toggle").click();
  await expect(page.getByTestId("luca-helper-start")).toBeVisible();

  await row.getByTestId("transfer-overview-send").click();
  await page.waitForURL(
    (u) =>
      u.pathname.endsWith(`/engagements/${atlas}/month`) &&
      u.searchParams.get("period") === PERIOD,
  );
  await expect(page.getByTestId("month-actions")).toBeVisible();
});
