import { readFileSync } from "node:fs";

import { expect, test, type Download, type Page } from "@playwright/test";

import { Api, DEMO, DEMO_PERIOD, engagementOf, officePath, uiLogin } from "./lib";

/**
 * Beyannameler ekranı (#390, #452): KDV1, MUHSGK ve Ba/Bs önizlemesi, kontrol
 * listesi, düzeltme, hazırlama, Excel çıktısı ve verildi kaydı.
 *
 * Veri: demo ofisi, Atlas Gıda; demonun sabit ayı (DEMO_PERIOD).
 * Dosya bu aydaki KDV1 ve MUHSGK kayıtlarını
 * değiştirir; başka akış dosyası bu kayıtları okumaz.
 */
test.describe.configure({ mode: "serial" });

let engagement = "";

test.beforeAll(async () => {
  const api = await Api.login(DEMO.owner);
  engagement = await engagementOf(api, DEMO.atlas.title);
  await api.dispose();
});

async function openTaxReturns(page: Page, kind?: "KDV1" | "MUHSGK" | "Ba / Bs") {
  await uiLogin(page, DEMO.owner);
  await page.goto(officePath(`/engagements/${engagement}/tax-returns?period=${DEMO_PERIOD}`));
  const kinds = page.getByRole("group", { name: "Beyan türü" });
  await expect(kinds).toBeVisible();
  if (kind) {
    await kinds.getByRole("button", { name: kind, exact: true }).click();
    await expect(kinds.getByRole("button", { name: kind, exact: true })).toHaveAttribute("aria-pressed", "true");
  }
  return page.getByRole("region", { name: "Beyan durumu" });
}

/** İndirilen dosya bir .xlsx (ZIP) olmalı. */
async function expectXlsx(download: Download) {
  expect(download.suggestedFilename()).toMatch(/\.xlsx$/);
  const file = await download.path();
  expect(readFileSync(file).subarray(0, 2).toString("latin1")).toBe("PK");
}

/** "₺ 16.369,18" → 16369.18 */
const money = (text: string) => Number(text.replace(/[^\d,-]/g, "").replace(",", "."));

test.describe("beyanname", () => {
  test("KDV1: kontrol listesi, düzeltme, hazırla, Excel ve verildi", async ({ page }) => {
    const status = await openTaxReturns(page, "KDV1");
    await expect(status).toContainText("1 No.lu KDV beyannamesi");
    // Yerelde yeniden koşu: önceki koşu hazırladıysa taslağa dön.
    const reopen = status.getByRole("button", { name: "Taslağa geri al" });
    if (await reopen.isVisible()) await reopen.click();
    await expect(status).toContainText("Taslak");
    await expect(page.getByRole("heading", { name: "Matrah — teslim ve hizmetler" })).toBeVisible();

    // Düzeltme: "Diğer indirimler" ödenecek KDV'yi o kadar azaltır.
    const payable = page.getByRole("term").filter({ hasText: /^Ödenecek KDV$/ }).locator("xpath=following-sibling::*[1]");
    const before = money(await payable.innerText());
    expect(before).toBeGreaterThan(100);
    const other = page.getByRole("textbox", { name: "Diğer indirimler" });
    const current = (await other.inputValue()).trim();
    await other.fill(String((current ? money(current) : 0) + 100).replace(".", ","));
    await page.getByRole("button", { name: "Düzeltmeleri kaydet" }).click();
    await expect.poll(async () => money(await payable.innerText())).toBeCloseTo(before - 100, 2);

    // Sayfa yenilenip form değiştirilmeden yeniden kaydedilince tutar aynı
    // kalır (kayıtlı "100.00" binlik ayırıcı sayılıp 100 katına çıkıyordu).
    await page.reload();
    await expect(other).not.toHaveValue("");
    await page.getByRole("button", { name: "Düzeltmeleri kaydet" }).click();
    await page.waitForLoadState("networkidle");
    await expect.poll(async () => money(await payable.innerText())).toBeCloseTo(before - 100, 2);

    // Kontrol listesi: uyarılar onaylanmadan hazırlanamaz.
    const prepare = status.getByRole("button", { name: "Hazırla" });
    const warnings = page.getByRole("listitem").filter({ hasText: /^Uyarı:/ });
    const count = await warnings.count();
    if (count > 0) {
      await expect(prepare).toBeDisabled();
      // #757: durum kartı kontrol listesini işaret eder, madde kutusu "Kontrol ettim".
      await expect(status).toContainText(
        `Hazırlamak için kontrol listesindeki ${count} uyarıyı inceleyip "Kontrol ettim" ile işaretleyin.`,
      );
      for (let i = 0; i < count; i++) {
        // Onay sunucuya yazılınca işaretlenir (iyimser güncelleme yok).
        const box = warnings.nth(i).getByRole("checkbox", { name: "Kontrol ettim" });
        await box.click();
        await expect(box).toBeChecked();
      }
    }
    await expect(prepare).toBeEnabled();
    await prepare.click();
    await expect(status).toContainText("Hazırlandı");

    // Excel çıktısı.
    const [download] = await Promise.all([
      page.waitForEvent("download"),
      page.getByRole("button", { name: "Excel indir" }).click(),
    ]);
    await expectXlsx(download);

    // Verildi kaydı: tarih ve tahakkuk fiş numarası.
    const accrual = `KDV1-E2E-${Date.now()}`;
    await status.getByRole("button", { name: "Verildi olarak işaretle" }).click();
    await page.getByLabel("Tahakkuk fiş no").fill(accrual);
    await page.getByRole("button", { name: "Kaydet", exact: true }).click();
    await expect(status).toContainText("Verildi");

    const saved = page.getByRole("table").last().getByRole("row").filter({ hasText: accrual });
    await expect(saved).toContainText("KDV1");
    await expect(saved).toContainText("Verildi");
  });

  test("MUHSGK: bordro toplamları, hazırla, Excel ve taslağa geri al", async ({ page }) => {
    const status = await openTaxReturns(page, "MUHSGK");
    await expect(status).toContainText("Muhtasar ve prim hizmet beyannamesi");
    await expect(page.getByRole("heading", { name: "Vergi bildirimi" })).toBeVisible();
    await expect(page.getByRole("row").filter({ hasText: "Ücret ödemeleri" })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Bordro toplamları" })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Personel (e-bildirge eki)" })).toBeVisible();

    // #757: uyarılar "Kontrol ettim" ile işaretlenmeden hazırlanamaz (KDV1 ile aynı).
    const prepare = status.getByRole("button", { name: "Hazırla" });
    const warnings = page.getByRole("listitem").filter({ hasText: /^Uyarı:/ });
    const count = await warnings.count();
    if (count > 0) {
      await expect(prepare).toBeDisabled();
      for (let i = 0; i < count; i++) {
        const box = warnings.nth(i).getByRole("checkbox", { name: "Kontrol ettim" });
        await box.click();
        await expect(box).toBeChecked();
      }
    }
    await expect(prepare).toBeEnabled();
    await prepare.click();
    await expect(status).toContainText("Hazırlandı");
    const [download] = await Promise.all([
      page.waitForEvent("download"),
      page.getByRole("button", { name: "Excel indir" }).click(),
    ]);
    await expectXlsx(download);

    await status.getByRole("button", { name: "Taslağa geri al" }).click();
    await expect(status).toContainText("Taslak");
  });

  test("Ba / Bs: formlar ve kayıtlı beyanlar", async ({ page }) => {
    const status = await openTaxReturns(page, "Ba / Bs");
    await expect(status).toContainText("Form Ba ve Form Bs");
    await expect(page.getByRole("heading", { name: /^Form Ba \(alışlar\)/ })).toBeVisible();
    await expect(page.getByRole("heading", { name: /^Form Bs \(satışlar\)/ })).toBeVisible();

    // Kayıtlı beyanlar: demo verisinde önceki dönemin beyanları verilmiş.
    await expect(page.getByRole("heading", { name: "Kayıtlı beyanlar" })).toBeVisible();
    const saved = page.getByRole("table").last();
    await expect(saved.getByRole("row").filter({ hasText: "MUHSGK" }).filter({ hasText: "Verildi" }).first()).toBeVisible();
  });

  test("ofis beyan sırası: hücre o beyanı açar, sıra çubuğu sıraya döndürür", async ({ page }) => {
    await uiLogin(page, DEMO.owner);
    await page.goto(officePath(`/tax-returns?period=${DEMO_PERIOD}`));
    // Aşama çipleri: seçim adreste durur.
    const stages = page.getByRole("group", { name: "Aşama" });
    await expect(stages).toBeVisible();
    await stages.getByRole("button", { name: /^Verildi/ }).click();
    await expect(page).toHaveURL(/[?&]stage=filed/);
    await stages.getByRole("button", { name: /^Verildi/ }).click();
    await expect(page).not.toHaveURL(/[?&]stage=/);

    // MUHSGK hücresi mükellefin MUHSGK beyanını açar (satır KDV1'i açardı).
    const row = page.getByRole("row", { name: new RegExp(DEMO.atlas.title) });
    await row.getByTestId("tax-returns-cell-muhsgk").click();
    await page.waitForURL(
      (u) =>
        u.pathname.endsWith(`/engagements/${engagement}/tax-returns`) &&
        u.searchParams.get("kind") === "muhsgk" &&
        u.searchParams.get("queue") === "all",
    );
    const kinds = page.getByRole("group", { name: "Beyan türü" });
    await expect(kinds.getByRole("button", { name: "MUHSGK", exact: true })).toHaveAttribute("aria-pressed", "true");

    // Sıradan gelindi: sıra çubuğu görünür ve tabloya geri götürür.
    const nav = page.getByRole("navigation", { name: "Beyan sırası" });
    await expect(nav).toBeVisible();

    // Önceki / sonraki mükellef: aynı beyan türünde sıradaki mükellefe geçer,
    // geri dönünce yine bu mükellef. Demo ofisinde birden çok mükellef var;
    // bu mükellef sıranın sonundaysa yön tersine çevrilir.
    const next = nav.getByTestId("tax-return-queue-next");
    const forward = (await next.count()) > 0;
    const [go, back] = forward
      ? [next, nav.getByTestId("tax-return-queue-prev")]
      : [nav.getByTestId("tax-return-queue-prev"), nav.getByTestId("tax-return-queue-next")];
    await go.click();
    await page.waitForURL(
      (u) =>
        !u.pathname.includes(`/engagements/${engagement}/`) &&
        u.pathname.endsWith("/tax-returns") &&
        u.searchParams.get("kind") === "muhsgk" &&
        u.searchParams.get("queue") === "all",
    );
    await expect(kinds.getByRole("button", { name: "MUHSGK", exact: true })).toHaveAttribute("aria-pressed", "true");
    await back.click();
    await page.waitForURL((u) => u.pathname.endsWith(`/engagements/${engagement}/tax-returns`));

    await nav.getByRole("link", { name: "Sıraya dön" }).click();
    await page.waitForURL((u) => u.pathname.endsWith("/tax-returns") && !u.pathname.includes("/engagements/"));
    await expect(stages).toBeVisible();
  });
});
