import { expect, test } from "@playwright/test";

import { addConsentedTaxpayer, Api, DEMO, officePath, uiLogin, uniqueVkn } from "./lib";

/**
 * Mükellefin birden çok telefonu (#1145): ofis mükellef sayfasındaki
 * "Telefon numaraları" bölümünde ikinci numarayı ekler (yazarken
 * +90 5xx xxx xx xx biçimine girer), birincil yapar; sayfa yenilenince liste
 * ve birincil işaret yerinde kalır, iletişim bilgilerindeki telefon birincil
 * numara olur.
 *
 * Veri: her koşuda yeni mükellef; numaralar uydurmadır (+90 555 000 00 4x).
 */
test.describe.configure({ mode: "serial" });

const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Telefon Deneme ${run} Ltd. Şti.` };

type PhoneRow = { uuid: string; number: string; is_primary: boolean; role: string; label: string };

let office: Api;
let engagement = "";

test.beforeAll(async ({ browser }) => {
  test.setTimeout(240_000);
  office = await Api.login(DEMO.owner);
  engagement = await addConsentedTaxpayer(browser, office, taxpayer, "telefon");
});

test.afterAll(async () => {
  await office?.dispose();
});

test("ikinci numara eklenir, birincil yapılır, yenilemeden sonra listede kalır", async ({ page }) => {
  const phones = `/v1/tenant/engagements/${engagement}/phones`;
  const first = await office.post(phones, { number: "+90 555 000 00 41", role: "sahip" });
  expect(first.status(), await first.text()).toBe(201);

  await uiLogin(page, DEMO.owner);
  await page.goto(officePath(`/engagements/${engagement}`));
  const section = page.getByRole("region", { name: "Telefon numaraları" });
  const rows = section.getByTestId("taxpayer-phone");
  await expect(rows).toHaveCount(1);
  await expect(rows.first()).toContainText("+90 555 000 00 41");
  await expect(rows.first().getByText("Birincil", { exact: true })).toBeVisible();

  // Ekle: numara yazarken biçimlenir; geçersiz numara Türkçe uyarı verir.
  await section.getByRole("button", { name: "Numara ekle" }).click();
  const number = section.getByLabel("Numara", { exact: true });
  await number.fill("12");
  await section.getByRole("button", { name: "Kaydet" }).click();
  await expect(section.getByRole("alert")).toContainText("Telefon numarası geçersiz");
  await number.fill("05550000042");
  await expect(number).toHaveValue("+90 555 000 00 42");
  await section.getByLabel("Etiket", { exact: true }).fill("Muhasebe sorumlusu");
  await section.getByRole("button", { name: "Kaydet" }).click();

  const second = rows.filter({ hasText: "+90 555 000 00 42" });
  await expect(rows).toHaveCount(2);
  await expect(second).toContainText("Muhasebe sorumlusu");
  await expect(second.getByText("Birincil", { exact: true })).toHaveCount(0);

  // Birincil yap.
  await second.getByRole("button", { name: "Birincil yap" }).click();
  await expect(second.getByText("Birincil", { exact: true })).toBeVisible();

  await page.reload();
  await expect(rows).toHaveCount(2);
  await expect(rows.filter({ hasText: "+90 555 000 00 42" }).getByText("Birincil", { exact: true })).toBeVisible();
  await expect(rows.filter({ hasText: "+90 555 000 00 41" }).getByText("Birincil", { exact: true })).toHaveCount(0);
  // Birincil numara iletişim bilgilerindeki telefondur.
  const contact = page.getByRole("region", { name: "İletişim bilgileri" });
  await expect(contact.getByRole("link", { name: "0555 000 00 42" })).toBeVisible();

  const list = await office.json<{ items: PhoneRow[] }>(await office.get(phones));
  expect(list.items.map((p) => [p.number, p.is_primary])).toEqual([
    ["+905550000042", true],
    ["+905550000041", false],
  ]);
});
