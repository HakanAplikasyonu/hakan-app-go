import { expect, test, type Page } from "@playwright/test";

import {
  addConsentedTaxpayer,
  Api,
  DEMO,
  officePath,
  uiLogin,
  uniqueVkn,
} from "./lib";

/**
 * Bağlantıyı kaldırma: ofis mükellefin e-fatura entegratör ve banka web
 * servisi bağlantısını "Bağlantıyı kaldır" ile kaldırır. Onay penceresi
 * çekilmiş kayıtların kaldığını söyler; onaydan sonra kart kaybolur, API
 * listesinde de bağlantı yoktur ve aynı entegratör/banka yeniden eklenir.
 *
 * Bağlantılar taslak (kimlik girilmemiş) açılır: işçi dış servise hiç
 * gitmez. Kimlik kasadan silinir, zamanlayıcı kaldırılmış bağlantıyı seçmez,
 * çekilmiş kayıtlar kalır: Go testlerinde (entegrator/remove_db_test.go,
 * banking/webservice/remove_db_test.go).
 */
test.describe.configure({ mode: "serial" });

const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Bağlantı Kaldırma ${run} A.Ş.` };

type Item = { uuid: string };

test.describe("Bağlantıyı kaldır", () => {
  let engagement = "";
  let api: Api;
  const einvoice = () =>
    `/v1/tenant/engagements/${engagement}/einvoice-connections`;
  const bank = () => `/v1/tenant/engagements/${engagement}/bank-connections`;

  test.beforeAll(async ({ browser }) => {
    test.setTimeout(240_000);
    api = await Api.login(DEMO.owner);
    engagement = await addConsentedTaxpayer(browser, api, taxpayer, "kaldir");
    const e = await api.post(einvoice(), {
      integrator_id: "izibiz",
      environment: "test",
    });
    expect(e.status(), await e.text()).toBe(201);
    const b = await api.post(bank(), { bank_id: "vakifbank", environment: "test" });
    expect(b.status(), await b.text()).toBe(201);
  });

  test.afterAll(async () => {
    await api?.dispose();
  });

  async function removeCard(page: Page, name: string, kept: RegExp) {
    const card = page.locator("article").filter({ hasText: name });
    await expect(card).toBeVisible();
    await card.getByRole("button", { name: "Bağlantıyı kaldır" }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toContainText(kept);
    await dialog.getByRole("button", { name: "Bağlantıyı kaldır" }).click();
    await expect(dialog).toBeHidden();
    await expect(card).toHaveCount(0);
  }

  test("e-fatura ve banka bağlantısı kaldırılır, kayıtlar kalır", async ({
    page,
  }) => {
    test.setTimeout(120_000);
    await uiLogin(page, DEMO.owner);
    await page.goto(officePath(`/engagements/${engagement}/connections`));

    await removeCard(page, "İzibiz", /çekilen faturalar olduğu gibi kalır/);
    await removeCard(page, "Vakıfbank", /çekilen hesap hareketleri/);

    const e = await api.json<{ items: Item[] }>(await api.get(einvoice()));
    expect(e.items).toHaveLength(0);
    const b = await api.json<{ items: Item[] }>(await api.get(bank()));
    expect(b.items).toHaveLength(0);
  });

  test("kaldırılan entegratör ve banka yeniden eklenir", async () => {
    const e = await api.post(einvoice(), {
      integrator_id: "izibiz",
      environment: "test",
    });
    expect(e.status(), await e.text()).toBe(201);
    const b = await api.post(bank(), { bank_id: "vakifbank", environment: "test" });
    expect(b.status(), await b.text()).toBe(201);
    const list = await api.json<{ items: Item[] }>(await api.get(einvoice()));
    expect(list.items).toHaveLength(1);
  });
});
