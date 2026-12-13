import { expect, test, type BrowserContext, type Page } from "@playwright/test";

import { DEMO, officePath } from "./lib";

/**
 * "Beni hatırla" (#1167):
 * - işaretli (varsayılan): çıkıştan sonra e-posta giriş formunda dolu gelir,
 *   "Bu siz değil misiniz?" onu unutturur; oturum işaretçisi çerezi yok;
 * - işaretsiz: tarayıcı kapanınca (oturum çerezleri silinir) oturum biter,
 *   korumalı sayfa girişe yönlenir ve e-posta hatırlanmaz.
 * Demo ofis sahibiyle yalnız kendi oturumunu açıp kapatır.
 */

const MARKER = "hakan.session-alive";

async function logout(page: Page) {
  await page.getByRole("banner").getByRole("button", { name: /^Profil/ }).click();
  await page.getByRole("menuitem", { name: "Çıkış yap" }).click();
  await page.waitForURL((u) => u.pathname === "/login");
}

async function login(page: Page, remember: boolean) {
  await page.goto("/login");
  const box = page.getByRole("checkbox", { name: "Beni hatırla" });
  await expect(box).toBeChecked();
  if (!remember) {
    await box.click();
    await expect(box).not.toBeChecked();
  }
  await page.locator('input[name="email"]').first().fill(DEMO.owner);
  await page.locator('input[type="password"]').first().fill(DEMO.password);
  await page.locator('button[type="submit"]').first().click();
  await page.waitForURL((u) => u.pathname === officePath(), { timeout: 60_000 });
}

/** Tarayıcıyı kapatıp açmak: süresiz (oturum) çerezler gider. */
async function closeBrowser(context: BrowserContext) {
  const sessionOnly = (await context.cookies()).filter((c) => c.expires === -1);
  for (const cookie of sessionOnly) {
    await context.clearCookies({ name: cookie.name, domain: cookie.domain, path: cookie.path });
  }
  return sessionOnly.map((c) => c.name);
}

test.beforeEach(async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
});

test("işaretli: çıkıştan sonra e-posta dolu, oturum tarayıcı kapanınca sürer", async ({ page, context }) => {
  await login(page, true);
  const names = (await context.cookies()).map((c) => c.name);
  expect(names).not.toContain(MARKER);

  // Tarayıcı kapanıp açılsa da oturum sürer.
  await closeBrowser(context);
  await page.goto(officePath());
  await page.waitForURL((u) => u.pathname === officePath());
  await expect(page.getByRole("banner").getByRole("button", { name: /^Profil/ })).toBeVisible();

  await logout(page);
  const email = page.locator('input[name="email"]').first();
  await expect(email).toHaveValue(DEMO.owner);
  // Şifre asla hatırlanmaz.
  await expect(page.locator('input[type="password"]').first()).toHaveValue("");
  expect(await page.evaluate(() => JSON.stringify(window.localStorage))).not.toContain(DEMO.password);

  await page.getByRole("button", { name: "Bu siz değil misiniz?" }).click();
  await expect(email).toHaveValue("");
  await page.reload();
  await expect(page.locator('input[name="email"]').first()).toHaveValue("");
});

test("işaretsiz: tarayıcı kapanınca oturum biter, giriş açılır", async ({ page, context }) => {
  await login(page, false);
  const marker = (await context.cookies()).find((c) => c.name === MARKER);
  expect(marker, "oturum işaretçisi çerezi").toBeTruthy();
  expect(marker!.expires, "işaretçi tarayıcı kapanınca silinmeli").toBe(-1);
  expect(marker!.httpOnly).toBe(true);

  // Tarayıcı açıkken oturum sürer.
  await page.goto(officePath());
  await page.waitForURL((u) => u.pathname === officePath());

  const cleared = await closeBrowser(context);
  expect(cleared).toContain(MARKER);
  await page.goto(officePath());
  await page.waitForURL((u) => u.pathname === "/login");
  await expect(page.locator('input[type="password"]').first()).toBeVisible();
  // E-posta hatırlanmadı.
  await expect(page.locator('input[name="email"]').first()).toHaveValue("");

  // BFF de oturumu tanımaz.
  const res = await page.request.get("/api/v1/auth/me");
  expect(res.status()).toBe(401);
});
