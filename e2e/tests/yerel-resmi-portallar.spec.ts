import { expect, test } from "@playwright/test";

import { Api, DEMO, engagementOf, officePath, uiLogin } from "./lib";

/**
 * Resmi portallar (#957): mükellef ana sayfasında resmi sitelere bağlantı.
 * Bağlantı yalnız resmi adresi taşır; ofis Ayarlar → Mükellef paneli'nden
 * site ekler, hepsini kapatınca kart görünmez.
 */
type Settings = { settings: Record<string, unknown> };
const KEY = "taxpayer_official_portals";

async function setPortals(api: Api, keys: string[] | null) {
  const res = await api.patch("/v1/tenant/settings", { settings: { [KEY]: keys } });
  expect(res.status(), await res.text()).toBeLessThan(300);
}

test("resmi portallar kartı yalnız resmi adresi açar; ofis seçer, kapatır", async ({ browser, page }) => {
  test.setTimeout(120_000);
  const api = await Api.login(DEMO.owner);
  const atlas = await engagementOf(api, DEMO.atlas.title);
  const tp = await api.json<{ uuid: string }>(await api.get(`/v1/tenant/engagements/${atlas}/taxpayer`));
  const office = await (await browser.newContext()).newPage();
  try {
    await setPortals(api, null);

    await uiLogin(page, DEMO.taxpayerUser);
    await page.goto(`/m/${tp.uuid}`);
    const card = page.getByRole("region", { name: "Resmi portallar" });
    await expect(card).toBeVisible({ timeout: 30_000 });
    await expect(card.getByText("şifre yöneticisinde")).toBeVisible();
    await expect(card.getByRole("link")).toHaveCount(2);
    for (const link of await card.getByRole("link").all()) {
      const href = (await link.getAttribute("href"))!;
      const url = new URL(href);
      expect(url.protocol).toBe("https:");
      expect(url.hostname).toMatch(/\.gov\.tr$/);
      expect(href).toBe(url.origin + url.pathname);
      await expect(link).toHaveAttribute("target", "_blank");
      await expect(link).toHaveAttribute("rel", /noreferrer/);
    }

    // Ofis e-Devlet'i açar, diğer ikisini kapatır.
    await uiLogin(office, DEMO.owner);
    await office.goto(officePath("/settings"));
    for (const [name, on] of [
      ["e-Devlet Kapısı", true],
      ["Dijital Vergi Dairesi", false],
      ["e-Arşiv Portal", false],
    ] as const) {
      const toggle = office.getByRole("switch", { name });
      await expect(toggle).toBeChecked({ checked: !on });
      await expect(toggle).toBeEnabled();
      await toggle.click();
      await expect(toggle).toBeChecked({ checked: on });
    }
    await page.reload();
    await expect(card.getByRole("link")).toHaveCount(1, { timeout: 30_000 });
    await expect(card.getByRole("link", { name: /e-Devlet Kapısı/ })).toHaveAttribute("href", "https://www.turkiye.gov.tr/");

    // Hepsi kapalı: kart yok.
    const last = office.getByRole("switch", { name: "e-Devlet Kapısı" });
    await expect(last).toBeEnabled();
    await last.click();
    await expect.poll(async () => (await api.json<Settings>(await api.get("/v1/tenant/settings"))).settings[KEY]).toEqual([]);
    await page.reload();
    await expect(page.getByRole("heading", { name: "Müşavirinin istedikleri" })).toBeVisible({ timeout: 30_000 });
    await expect(card).toHaveCount(0);
  } finally {
    await setPortals(api, null);
    await office.context().close();
    await api.dispose();
  }
});
