import { expect, test } from "@playwright/test";

import { Api, DEMO, DEMO_PERIOD, officePath, setOfficePeriod, uiLogin } from "./lib";

/**
 * Mükellefler arası geçiş ve ay adımı (#1167 Faz 5):
 *
 *   bir mükellefin Faturalar sekmesi → başlıkta "‹ liste › 1 / N" →
 *   "›" ile sıradaki mükellefin yine Faturalar sekmesi, aynı dönem →
 *   Alt+← ile geri → üst çubukta « ile bir önceki ay → Fişler sekmesinde
 *   "Ekranda N kayıt" ve açık fişten sonraki fişe J ile geçiş.
 *
 * Veri: demo ofisinin mükellefleri; yalnız okur, hiçbir kayıt değişmez.
 */

type EngagementPage = { items: { uuid: string }[]; total: number };

const prevMonth = (p: string) => {
  const [y, m] = p.split("-").map(Number);
  return new Date(Date.UTC(y, m - 2, 1)).toISOString().slice(0, 7);
};

test("mükellef değişir, sekme ve dönem kalır", async ({ page }) => {
  test.setTimeout(120_000);
  const api = await Api.login(DEMO.owner);
  const list = await api.json<EngagementPage>(
    await api.get("/v1/tenant/engagements?status=active&limit=5"),
  );
  await api.dispose();
  test.skip(list.total < 2, "geçiş için en az iki mükellef gerekir");
  const start = list.items[0].uuid;

  await uiLogin(page, DEMO.owner);
  await setOfficePeriod(page, DEMO_PERIOD);
  await page.goto(officePath(`/engagements/${start}/invoices`));

  const switcher = page.getByTestId("engagement-switcher");
  await expect(switcher).toBeVisible();
  const position = page.getByTestId("engagement-switcher-position");
  // Paralel senaryolar demo ofisine mükellef ekliyor (yeni VKN hemen
  // eklenir, #1167): toplam API'deki sayıdan büyük olabilir, küçük olamaz.
  await expect(position).toContainText(/^\d+ \/ \d+/);
  const before = (await position.textContent()) ?? "";
  expect(Number(before.match(/^\d+ \/ (\d+)/)![1])).toBeGreaterThanOrEqual(list.total);

  // Sondaysa geri, değilse ileri: her iki durumda aynı sekmede kalınır.
  const next = page.getByTestId("engagement-switcher-next");
  const forward = await next.isEnabled();
  await (forward ? next : page.getByTestId("engagement-switcher-prev")).click();
  await expect(page).not.toHaveURL(new RegExp(`/engagements/${start}/`));
  await expect(page).toHaveURL(/\/engagements\/[^/]+\/invoices/);
  await expect(position).not.toHaveText(before);
  // Dönem değişmedi.
  await expect(page.locator(`[data-period="${DEMO_PERIOD}"]`).first()).toBeAttached();

  // Kısayolla geri dönülür.
  await page.locator("body").click({ position: { x: 1, y: 1 } });
  await page.keyboard.press(forward ? "Alt+ArrowLeft" : "Alt+ArrowRight");
  await expect(page).toHaveURL(new RegExp(`/engagements/${start}/invoices`));

  // Üst çubukta « bir önceki aya geçer.
  const stepPrev = page.getByTestId("period-step-prev").filter({ visible: true }).first();
  await stepPrev.click();
  await expect(
    page.locator(`[data-period="${prevMonth(DEMO_PERIOD)}"]`).filter({ visible: true }).first(),
  ).toBeVisible();
});

test("Fişler: ekrandaki kayıt sayısı ve sonraki fişe geçiş", async ({ page }) => {
  test.setTimeout(120_000);
  const api = await Api.login(DEMO.owner);
  const list = await api.json<EngagementPage>(
    await api.get("/v1/tenant/engagements?status=active&limit=20"),
  );
  // Bu dönemde en az iki fişi olan ilk mükellef.
  let engagement = "";
  let count = 0;
  for (const e of list.items) {
    const res = await api.get(`/v1/tenant/engagements/${e.uuid}/journal-drafts?period=${DEMO_PERIOD}`);
    if (res.status() !== 200) continue;
    const body = (await res.json()).data as { items?: unknown[] } | undefined;
    const n = body?.items?.length ?? 0;
    if (n >= 2) {
      engagement = e.uuid;
      count = n;
      break;
    }
  }
  await api.dispose();
  test.skip(!engagement, "demo verisinde iki fişli mükellef yok");

  await uiLogin(page, DEMO.owner);
  await setOfficePeriod(page, DEMO_PERIOD);
  await page.goto(officePath(`/engagements/${engagement}/journals?period=${DEMO_PERIOD}`));
  await expect(page.getByTestId("journals-on-screen")).toHaveText(`Ekranda ${count} kayıt`);

  await page.getByRole("button", { name: /^Kalemler/ }).first().click();
  const pos = page.getByTestId("journal-lines-position");
  await expect(pos).toHaveText(`1 / ${count}`);
  await page.getByTestId("journal-lines-next").focus();
  await page.keyboard.press("j");
  await expect(pos).toHaveText(`2 / ${count}`);
  await page.getByTestId("journal-lines-prev").click();
  await expect(pos).toHaveText(`1 / ${count}`);
});
