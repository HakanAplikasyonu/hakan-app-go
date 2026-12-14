import { expect, test } from "@playwright/test";

import { addConsentedTaxpayer, Api, DEMO, officePath, uiLogin, uniqueVkn } from "./lib";

/**
 * Ekstre kapsama tablosu (#1145): ofis genel bakışında mükellef × son altı
 * kapanmış ay. Yeni eklenen banka hesabının geçen ayki ekstresi beklenir
 * (gelmedi: "eksik"), daha önceki aylarda hesap yok ("hesap yok").
 *
 * Veri: demo ofisine her koşuda yeni mükellef (başlığı başa sıralansın diye
 * "0" ile başlar); IBAN'sız Akbank TRY hesabı. Değerler uydurmadır. Ofis
 * ayarı (bank_statement_tracking) açılır, sonunda eski haline döner.
 */
const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `0 Kapsama ${run} A.Ş.` };

type Coverage = {
  enabled: boolean;
  periods: string[];
  total: number;
  items: { engagement_uuid: string; months: { period: string; status: string; expected: number; missing: number }[] }[];
};

test("ekstre kapsama: geçen ay eksik, öncesi hesap yok; hücre banka sayfasını açar", async ({ browser, page }) => {
  test.setTimeout(240_000);
  const api = await Api.login(DEMO.owner);
  const engagement = await addConsentedTaxpayer(browser, api, taxpayer, "kapsama");
  const { settings } = await api.json<{ settings: Record<string, unknown> }>(await api.get("/v1/tenant/settings"));
  try {
    const res = await api.patch("/v1/tenant/settings", { settings: { bank_statement_tracking: true } });
    expect(res.status(), await res.text()).toBe(200);
    await api.json(
      await api.post(`/v1/tenant/engagements/${engagement}/cash-boxes`, {
        type: "bank_account",
        bank_id: "akbank",
        currency: "TRY",
        name: `Akbank TL ${run}`,
      }),
    );

    // API: sayfalı (limit uyulur), mükellefin satırı altı ayı taşır.
    const one = await api.json<Coverage>(await api.get("/v1/tenant/bank-statement-coverage?limit=1"));
    expect(one.enabled).toBe(true);
    expect(one.items.length).toBeLessThanOrEqual(1);
    expect(one.periods).toHaveLength(6);
    let row: Coverage["items"][number] | undefined;
    for (let offset = 0; !row && offset < one.total; offset += 200) {
      const page = await api.json<Coverage>(await api.get(`/v1/tenant/bank-statement-coverage?limit=200&offset=${offset}`));
      row = page.items.find((r) => r.engagement_uuid === engagement);
    }
    expect(row, "taxpayer row").toBeTruthy();
    const last = one.periods[one.periods.length - 1];
    const first = one.periods[0];
    expect(row!.months.find((m) => m.period === last)).toMatchObject({ status: "missing", expected: 1, missing: 1 });
    expect(row!.months.find((m) => m.period === first)).toMatchObject({ status: "no_account", expected: 0 });

    // Arayüz: genel bakışta tablo, hücre durumu ve banka sayfasına bağlantı.
    await uiLogin(page, DEMO.owner);
    await page.goto(officePath());
    // #1167 UX: eksik ekstreler "Bugün"de tek satır; "Hepsini iste" önce
    // kimden ne isteneceğini gösterir (burada gönderilmez).
    const statements = page.locator('[data-testid="today-priority"][data-kind="missing_statements"]');
    await expect(statements).toBeVisible();
    await statements.getByTestId("today-priority-action").click();
    const dialog = page.getByTestId("bulk-statement-request");
    await expect(dialog).toContainText(taxpayer.title);
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    // #1167 UX: tablo ana sayfada "Ayrıntılar" altında, açılınca yüklenir.
    await page.getByTestId("home-details-toggle").click();
    const grid = page.getByTestId("bank-coverage-grid");
    await expect(grid).toBeVisible();
    const gridRow = grid.getByTestId("bank-coverage-row").filter({ hasText: taxpayer.title });
    await expect(gridRow).toBeVisible();
    await expect(gridRow.locator(`[data-testid="bank-coverage-cell"][data-period="${last}"]`)).toHaveAttribute(
      "data-status",
      "missing",
    );
    await expect(gridRow.locator(`[data-testid="bank-coverage-cell"][data-period="${first}"]`)).toHaveAttribute(
      "data-status",
      "no_account",
    );
    // Ad bağlantısı; hücre bağlantılarının adı "mükellef · ay: durum" (benzersiz).
    await gridRow.getByRole("link", { name: taxpayer.title, exact: true }).click();
    await expect(page).toHaveURL(new RegExp(`/engagements/${engagement}/bank`));
  } finally {
    const back = await api.patch("/v1/tenant/settings", {
      settings: { bank_statement_tracking: settings.bank_statement_tracking ?? null },
    });
    expect(back.status(), await back.text()).toBe(200);
    await api.dispose();
  }
});
