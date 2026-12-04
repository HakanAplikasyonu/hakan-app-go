import { expect, test } from "@playwright/test";

import { addConsentedTaxpayer, Api, DEMO, officePath, uiLogin, uniqueVkn } from "./lib";

/**
 * Web ofis panelinde mükellefin SGK bölümü: mobil ofisteki "SGK borcu yoktur
 * yazısı" akışının web karşılığı. İşyeri sicilin son haneleriyle görünür,
 * istek açılınca düğme pasifleşir, masaüstü yardımcısı (burada API ile
 * taklit edilir) güvenlik kodu resmini yükleyince resim ve kod kutusu webde
 * de görünür; yanlış kodda yeni resim gelir, şifre hatası Türkçe ve açık
 * yazılır. 375 px genişlikte sayfa yana kaymaz.
 *
 * Veri: kendi açtığı mükellef, ajan ve SGK işyeri. Ofisin SGK anahtarı
 * sonunda eski hâline döner.
 */
test.describe.configure({ mode: "serial" });

const stamp = Date.now();
const vkn = uniqueVkn();
const title = `SGK Web ${stamp % 100000} Ltd. Şti.`;
// 1×1 PNG: sunucu PNG / JPEG / GIF imzası arar.
const PNG =
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==";

let api: Api;
let engagement = "";
let agent = "";
let before: { luca_enabled: boolean; sgk_enabled: boolean } | null = null;

test.beforeAll(async () => {
  test.setTimeout(180_000);
  api = await Api.login(DEMO.owner);
});

test.afterAll(async () => {
  if (before) await api.put("/v1/tenant/desktop-helper-settings", before);
  await api?.dispose();
});

test("SGK bölümü: işyeri, istek, güvenlik kodu ve şifre hatası", async ({ browser, page }) => {
  test.setTimeout(240_000);
  engagement = await addConsentedTaxpayer(browser, api, { vkn, title }, "sgk-web");
  agent = (
    await api.json<{ uuid: string }>(
      await api.post("/v1/tenant/agents", {
        machine_id: `e2e-sgk-web-${stamp}`,
        name: "E2E SGK bilgisayarı",
        platform: "windows",
        version: "1.0.0",
      }),
    )
  ).uuid;
  before = await api.json<{ luca_enabled: boolean; sgk_enabled: boolean }>(
    await api.get("/v1/tenant/desktop-helper-settings"),
  );
  await api.json(
    await api.put("/v1/tenant/desktop-helper-settings", { luca_enabled: before.luca_enabled, sgk_enabled: true }),
  );
  await api.json(
    await api.post("/v1/tenant/sgk-workplaces", {
      engagement_uuid: engagement,
      sicil_suffix: "4821",
      label: "Merkez işyeri",
      agent_uuid: agent,
      text_version: "1",
      authorized: true,
    }),
  );

  await page.setViewportSize({ width: 375, height: 812 });
  await uiLogin(page, DEMO.owner);
  await page.goto(officePath(`/engagements/${engagement}/sgk`));

  const card = page.getByTestId("sgk-workplace");
  await expect(card).toContainText("Merkez işyeri");
  await expect(card).toContainText("•••• 4821");
  await expect(card.getByTestId("sgk-login-registered")).toContainText("E2E SGK bilgisayarı");
  await expect(page.getByTestId("sgk-last-document")).toContainText("henüz alınmış");

  // 375 px: sayfa yana kaymaz.
  const extra = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
  expect(extra).toBeLessThanOrEqual(1);

  // İstek: düğme pasifleşir, durum "Bekliyor".
  await card.getByTestId("sgk-request").click();
  await expect(card.getByTestId("sgk-status")).toHaveText("Bekliyor");
  await expect(card.getByTestId("sgk-request")).toBeDisabled();
  await expect(card).toContainText("Bu işyeri için açık istek var.");

  const tasks = await api.json<{ items: { uuid: string }[] }>(
    await api.get(`/v1/tenant/agent-tasks?kind=sgk_debt_clearance&engagement_uuid=${engagement}`),
  );
  const task = tasks.items[0]?.uuid;
  expect(task).toBeTruthy();
  const base = `/v1/tenant/agent-tasks/${task}`;

  // Masaüstü yardımcısı görevi alır ve kod resmini yükler.
  await api.json(await api.post(`${base}/claim`, { agent_uuid: agent }));
  await expect(card.getByTestId("sgk-status")).toHaveText("Ofis bilgisayarında çalışıyor");
  const first = await api.json<{ uuid: string }>(
    await api.post(`${base}/captcha`, { agent_uuid: agent, image_base64: PNG }),
  );
  await expect(card.getByTestId("sgk-status")).toHaveText("Güvenlik kodu bekleniyor");
  await expect(card.getByTestId("sgk-captcha-image")).toBeVisible();

  // Geçersiz kod sunucuya gitmez. Enter ile gönderilir: gece koşusunda öbür
  // testlerin canlı bildirimleri dar ekranda düğmenin üstünde durabilir.
  await card.getByTestId("sgk-captcha-code").fill("a");
  await card.getByTestId("sgk-captcha-code").press("Enter");
  await expect(card.getByTestId("sgk-captcha")).toContainText("3–12 harf ya da rakam");

  await card.getByTestId("sgk-captcha-code").fill("ab 12");
  await card.getByTestId("sgk-captcha-code").press("Enter");
  await expect(card.getByTestId("sgk-status")).toHaveText("Ofis bilgisayarında çalışıyor");
  const took = await api.json<{ status: string; code?: string }>(
    await api.post(`${base}/captcha/${first.uuid}/take`, { agent_uuid: agent }),
  );
  expect(took).toMatchObject({ status: "answered", code: "ab12" });

  // Yanlış kod: yardımcı yeni resim yükler, kutu boş ve yeni resimle gelir.
  const second = await api.json<{ uuid: string; attempt: number }>(
    await api.post(`${base}/captcha`, { agent_uuid: agent, image_base64: PNG }),
  );
  expect(second.uuid).not.toBe(first.uuid);
  await expect(card.getByTestId("sgk-captcha")).toContainText("Önceki kod kabul edilmedi");
  await expect(card.getByTestId("sgk-captcha-code")).toHaveValue("");
  await expect(card.getByTestId("sgk-captcha-image")).toBeVisible();

  // Şifre hatası: açık Türkçe metin, düğme yeniden açılır.
  await api.json(
    await api.post(`${base}/result`, { agent_uuid: agent, outcome: "failed", error_code: "SGK_WRONG_PASSWORD" }),
  );
  await expect(card.getByTestId("sgk-status")).toHaveText("Hata");
  await expect(card.getByTestId("sgk-error")).toContainText(
    "Masaüstü yardımcısında SGK şifresini güncelleyin",
  );
  await expect(card.getByTestId("sgk-request")).toBeEnabled();
});
