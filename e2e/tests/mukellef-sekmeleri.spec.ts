import { expect, test, type Page } from "@playwright/test";

import { scan } from "./a11y";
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
 * Mükellef detayında sekme yapısı (#468): her sekme ve sekme içinden açılan
 * detay mükellef rotasında kalır; başlık, sekme çubuğu ve dönem şeridi
 * kaybolmaz; detaydan geri dönüş listenin süzgecini korur.
 *
 * Veri: demo ofisine her koşuda yeni bir mükellef eklenir ve demo UBL'lerinden
 * türetilen üç fatura yüklenir (Atlas'ın faturası smoke testinin sayımına
 * girdiği için ona dokunulmaz). Sekme gezintisi Atlas Gıda'da, yalnızca okur.
 */
test.describe.configure({ mode: "serial" });

const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `Sekme Ticaret ${run} A.Ş.` };
const UBL = ["atlas-01-temel-satis.xml", "atlas-02-ticari-satis.xml", "atlas-05-iade-alis.xml"];

test.describe("mükellef sekmeleri", () => {
  let atlas = "";
  let engagement = "";

  test.beforeAll(async ({ browser }) => {
    test.setTimeout(180_000);
    const api = await Api.login(DEMO.owner);
    try {
      atlas = await engagementOf(api, DEMO.atlas.title);

      // Yeni mükellef: hemen eklenir, sahibi davetle kaydolur.
      engagement = await addConsentedTaxpayer(browser, api, taxpayer, "sekme");

      for (const f of UBL) {
        const res = await api.upload(`/v1/tenant/engagements/${engagement}/ubl-uploads`, deriveUbl(f, taxpayer.vkn, taxpayer.title));
        expect(res.status(), `${f}: ${await res.text()}`).toBeLessThan(300);
      }
      await waitForUploads(api, engagement, UBL.length);
    } finally {
      await api.dispose();
    }
  });

  const tabs = (page: Page) => page.getByRole("navigation", { name: "Mükellef bölümleri" });

  // Seyrek sekmeler (#1167: Uyarılar, İnceleme, Fişler, Yüklemeler) "Diğer"
  // menüsünde; açılan sekme çubukta kalır.
  async function openTab(page: Page, name: string) {
    const link = tabs(page).getByRole("link", { name, exact: true });
    if (await link.isVisible()) return link.click();
    await page.getByTestId("engagement-tabs-more").click();
    await page.getByTestId("engagement-tabs-menu").getByRole("option", { name, exact: true }).click();
  }

  async function expectShell(page: Page, title: string = DEMO.atlas.title) {
    await expect(page.getByRole("heading", { level: 1, name: title })).toBeVisible();
    await expect(tabs(page)).toBeVisible();
    await expect(page.getByRole("heading", { name: "Dönem şeridi" })).toBeVisible();
  }

  test("Faturalar sekmesi → fatura detayı → geri; sekme çubuğu kaybolmaz", async ({ page }) => {
    await uiLogin(page, DEMO.owner);
    await page.goto(officePath(`/engagements/${engagement}`));
    await expectShell(page, taxpayer.title);

    await tabs(page).getByRole("link", { name: "Faturalar", exact: true }).click();
    await page.waitForURL((u) => u.pathname.endsWith(`/engagements/${engagement}/invoices`));
    await expectShell(page, taxpayer.title);
    await expect(tabs(page).getByRole("link", { name: "Faturalar", exact: true })).toHaveAttribute("aria-current", "page");
    // Mükellef sabit: seçici yok, URL'de ?taxpayer= yok.
    expect(new URL(page.url()).searchParams.get("taxpayer")).toBeNull();

    await expect(page.locator('a[href*="/invoices/"]')).toHaveCount(UBL.length);

    // Süzgeç (giden faturalar) URL'de; detaya ve geri taşınır.
    await page.goto(officePath(`/engagements/${engagement}/invoices?direction=outgoing`));
    await expectShell(page, taxpayer.title);
    const first = page.locator('a[href*="/invoices/"]').first();
    await expect(first).toBeVisible();
    await first.click();
    await page.waitForURL((u) => /\/engagements\/[^/]+\/invoices\/[^/]+$/.test(u.pathname));
    await expectShell(page, taxpayer.title);
    await expect(tabs(page).getByRole("link", { name: "Faturalar", exact: true })).toHaveAttribute("aria-current", "true");
    expect(new URL(page.url()).searchParams.get("direction")).toBe("outgoing");

    await page.getByRole("link", { name: "Faturalara dön" }).first().click();
    await page.waitForURL((u) => u.pathname.endsWith(`/engagements/${engagement}/invoices`));
    expect(new URL(page.url()).searchParams.get("direction")).toBe("outgoing");
    await expectShell(page, taxpayer.title);

    // Tarayıcının geri tuşu da sekme içinde kalır.
    await page.goBack();
    await page.waitForURL((u) => /\/engagements\/[^/]+\/invoices\/[^/]+$/.test(u.pathname));
    await expectShell(page, taxpayer.title);
  });

  test("sekme içi bağlantılar mükellef rotasında kalır: uyarılar, yüklemeler, inceleme, fişler", async ({ page }) => {
    await uiLogin(page, DEMO.owner);
    const base = `/engagements/${engagement}`;

    // Özet'teki ayın durumu ("N açık uyarı", uyarı varsa) ya da sekme
    // Uyarılar'a gider (#1167 UX: sayaç listesi kalktı).
    await page.goto(officePath(base));
    await expectShell(page, taxpayer.title);
    const warningsLink = page.getByTestId("engagement-month-status").getByRole("link", { name: /açık uyarı/ });
    if (await warningsLink.isVisible()) await warningsLink.click();
    else await openTab(page, "Uyarılar");
    await page.waitForURL((u) => u.pathname.endsWith(`${base}/warnings`));
    await expectShell(page, taxpayer.title);
    await expect(tabs(page).getByRole("link", { name: "Uyarılar" })).toHaveAttribute("aria-current", "page");
    // Mükellef sabit: sayfanın mükellef seçicisi yok (üst çubuktaki
    // "Mükellef değiştir" başka mükellefin aynı sekmesine götürür).
    await expect(page.getByRole("combobox", { name: /^Mükellef:/ })).toHaveCount(0);

    // Yüklemeler: bu mükellefin işleri; "Faturalar" bağlantısı sekmede kalır.
    await openTab(page, "Yüklemeler");
    await page.waitForURL((u) => u.pathname.endsWith(`${base}/upload`));
    await expectShell(page, taxpayer.title);
    await expect(page.getByRole("combobox", { name: /^Mükellef:/ })).toHaveCount(0);
    await page.locator("main p a", { hasText: "Faturalar" }).click();
    await page.waitForURL((u) => u.pathname.endsWith(`${base}/invoices`));
    await expectShell(page, taxpayer.title);

    // İnceleme: kuyruk bu mükellefe süzülü, sekme çubuğu yerinde.
    await openTab(page, "İnceleme");
    await page.waitForURL((u) => u.pathname.endsWith(`${base}/review`));
    await expectShell(page, taxpayer.title);
    await expect(page.getByRole("heading", { level: 2, name: "İnceleme kuyruğu" })).toBeVisible();
    await expect(page.getByRole("combobox", { name: /^Mükellef:/ })).toHaveCount(0);

    // Fişler: yevmiye taslakları bu mükellefin.
    await openTab(page, "Fişler");
    await page.waitForURL((u) => u.pathname.endsWith(`${base}/journals`));
    await expectShell(page, taxpayer.title);
    await expect(page.getByRole("heading", { level: 2, name: "Fişler ve aktarım" })).toBeVisible();
    expect(new URL(page.url()).searchParams.get("taxpayer")).toBeNull();

    // Geri tuşu sekmeler arasında da çalışır.
    await page.goBack();
    await page.waitForURL((u) => u.pathname.endsWith(`${base}/review`));
    await expectShell(page, taxpayer.title);
  });

  test("her sekme aynı başlık ve sekme çubuğuyla açılır", async ({ page }) => {
    await uiLogin(page, DEMO.owner);
    await page.goto(officePath(`/engagements/${atlas}`));
    await expectShell(page);
    const names = await tabs(page).getByRole("link").allInnerTexts();
    expect(names.length).toBeGreaterThan(5);
    for (const name of names) {
      await test.step(name, async () => {
        await tabs(page).getByRole("link", { name, exact: true }).click();
        await expect(tabs(page).getByRole("link", { name, exact: true })).toHaveAttribute("aria-current", "page");
        await expect(page).toHaveURL(new RegExp(`/engagements/${atlas}`));
        await expectShell(page);
      });
    }
  });

  test("klavye: ok tuşları sekmeler arasında gezer; erişilebilirlik", async ({ page }) => {
    await uiLogin(page, DEMO.owner);
    await page.goto(officePath(`/engagements/${atlas}/invoices`));
    await expectShell(page);
    const links = tabs(page).getByRole("link");
    await links.first().focus();
    await page.keyboard.press("ArrowRight");
    await expect(links.nth(1)).toBeFocused();
    await page.keyboard.press("End");
    await expect(links.last()).toBeFocused();
    await page.keyboard.press("Home");
    await expect(links.first()).toBeFocused();

    await scan(page, "mükellef sekmeleri");
  });

  test("Diğer menüsü: klavyeyle seçilen sekme açılır, yenilemede kalır, × ile kapanır", async ({ page }) => {
    await uiLogin(page, DEMO.owner);
    await page.goto(officePath(`/engagements/${atlas}`));
    await expectShell(page);
    // Seyrek sekme çubukta yok; "Diğer" menüsünde.
    await expect(tabs(page).getByRole("link", { name: "Defterler", exact: true })).toHaveCount(0);

    // Klavye: menüyü aç, yazarak süz, Enter ile seç.
    const more = page.getByTestId("engagement-tabs-more");
    await more.focus();
    await page.keyboard.press("Enter");
    const menu = page.getByTestId("engagement-tabs-menu");
    await expect(menu).toBeVisible();
    await page.keyboard.type("defterle");
    await expect(menu.getByRole("option")).toHaveCount(1);
    await page.keyboard.press("Enter");
    await page.waitForURL((u) => u.pathname.endsWith(`/engagements/${atlas}/ledgers`));
    await expect(menu).toBeHidden();
    const opened = tabs(page).getByRole("link", { name: "Defterler", exact: true });
    await expect(opened).toHaveAttribute("aria-current", "page");

    // Esc menüyü kapatır, odak düğmeye döner.
    await more.click();
    await expect(menu).toBeVisible();
    await expect(menu.getByRole("option", { name: "Defterler", exact: true })).toHaveCount(0);
    await page.keyboard.press("Escape");
    await expect(menu).toBeHidden();
    await expect(more).toBeFocused();

    // Açılan sekme yenilemede ve başka sekmede de çubukta kalır.
    await page.goto(officePath(`/engagements/${atlas}`));
    await expectShell(page);
    await expect(opened).toBeVisible();
    await expect(opened).not.toHaveAttribute("aria-current", /.+/);

    // × ile kapanır; yenilemede de kapalı.
    await page.getByRole("button", { name: "Defterler sekmesini kapat" }).click();
    await expect(opened).toHaveCount(0);
    await page.reload();
    await expectShell(page);
    await expect(tabs(page).getByRole("link").first()).toBeVisible();
    await expect(opened).toHaveCount(0);
  });
});
