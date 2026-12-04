import { expect, test, type Page } from "@playwright/test";

import { Api, DEMO, engagementOf, officePath, uiLogin } from "./lib";

/**
 * e-Tebligat takibi (#955): mükellef tebligatı girer, ofis görür ve kapatır.
 * Tebliğ günü ulaştığı gün + 5; son günü giren kişi yazar ya da yazıdaki gün
 * sayısından hesaplatır. Ofis ayarı kapalıyken ekran ve sekme yok.
 */
const KEY = "official_notices";
const DAY = 86_400_000;

type Notice = { uuid: string; served_on: string; due_on: string | null; days_left: number | null; closed_at: string | null };

const istanbulDay = (d: Date) => new Intl.DateTimeFormat("en-CA", { timeZone: "Europe/Istanbul" }).format(d);
const plus = (day: string, n: number) => new Date(Date.parse(`${day}T00:00:00Z`) + n * DAY).toISOString().slice(0, 10);
const tr = (day: string) => day.split("-").reverse().join(".");

async function setEnabled(api: Api, on: boolean) {
  const res = await api.patch("/v1/tenant/settings", { settings: { [KEY]: on } });
  expect(res.status(), await res.text()).toBeLessThan(300);
}

/** Takvimden bugünü seçer. */
async function pickToday(page: Page, label: string) {
  await page.getByLabel(label, { exact: true }).click();
  await page.locator('[data-slot="calendar"] [data-today="true"] button, [data-slot="calendar"] button[data-today="true"]').first().click();
  await page.keyboard.press("Escape");
}

test("tebligat: mükellef girer, ofis açar, indirir, kapatır; ayar kapatır", async ({ browser, page }) => {
  test.setTimeout(180_000);
  const api = await Api.login(DEMO.owner);
  const atlas = await engagementOf(api, DEMO.atlas.title);
  const tp = await api.json<{ uuid: string }>(await api.get(`/v1/tenant/engagements/${atlas}/taxpayer`));
  const subject = `Ödeme emri ${Date.now()}`;
  const today = istanbulDay(new Date());
  const office = await (await browser.newContext({ acceptDownloads: true })).newPage();
  try {
    await setEnabled(api, true);

    // Mükellef: telefon genişliğinde, sekmeden girip kaydeder.
    await page.setViewportSize({ width: 375, height: 812 });
    await uiLogin(page, DEMO.taxpayerUser);
    await page.goto(`/m/${tp.uuid}`);
    await page.getByRole("navigation", { name: "Mükellef paneli bölümleri" }).getByRole("link", { name: /e-Tebligat takibi/ }).click();
    await expect(page.getByText("Tebligatı takip etmek mükellefin sorumluluğundadır")).toBeVisible({ timeout: 30_000 });
    await page.getByTestId("notice-new").click();
    const dialog = page.getByRole("dialog", { name: "Tebligat ekle" });
    await dialog.getByRole("button", { name: "Kaydet" }).click();
    await expect(dialog.getByRole("alert")).toHaveText("Gönderen kurumu yazın.");
    await dialog.getByLabel("Gönderen kurum").fill("Örnek Vergi Dairesi");
    await dialog.getByLabel("Konu").fill(subject);
    await pickToday(page, "Kutuya ulaştığı gün");
    await expect(dialog.getByTestId("notice-served")).toContainText(tr(plus(today, 5)));
    await dialog.getByLabel("Yazıda gün sayısı varsa").fill("15");
    await dialog.getByRole("button", { name: "Son günü hesapla" }).click();
    await dialog.getByLabel("Tebligatın belgesi").setInputFiles({
      name: "tebligat örneği.pdf",
      mimeType: "application/pdf",
      buffer: Buffer.from("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n"),
    });
    await expect(dialog.getByTestId("file-field-name")).toHaveText("tebligat örneği.pdf");
    await dialog.getByRole("button", { name: "Kaydet" }).click();
    await expect(dialog).toBeHidden({ timeout: 30_000 });
    const mine = page.getByTestId("notice-row").filter({ hasText: subject });
    await expect(mine).toContainText(`Tebliğ günü ${tr(plus(today, 5))}`);
    await expect(mine).toContainText("20 gün kaldı");

    // Ofise bildirim gider; bağlantısı tebligatı açar.
    const list = await api.json<{ items: (Notice & { subject: string })[] }>(
      await api.get(`/v1/tenant/official-notices?engagement=${atlas}&limit=200`),
    );
    const notice = list.items.find((n) => n.subject === subject)!;
    expect(notice).toMatchObject({ served_on: plus(today, 5), due_on: plus(today, 20), days_left: 20, closed_at: null });

    await uiLogin(office, DEMO.owner);
    await office.goto(officePath(`/official-notices?engagement=${atlas}&notice=${notice.uuid}`));
    const detail = office.getByRole("dialog", { name: subject });
    await expect(detail.getByTestId("notice-detail")).toContainText("Örnek Vergi Dairesi", { timeout: 30_000 });
    const download = office.waitForEvent("download");
    await detail.getByRole("button", { name: /İndir: tebligat örneği\.pdf/ }).click();
    expect((await download).suggestedFilename()).toBe("tebligat örneği.pdf");

    // Düzeltme: son gün kalkınca hatırlatma da kalkar.
    await detail.getByRole("button", { name: "Düzelt" }).click();
    const edit = office.getByRole("dialog", { name: "Tebligatı düzelt" });
    await edit.getByRole("button", { name: "Son günü kaldır" }).click();
    await edit.getByRole("button", { name: "Kaydet" }).click();
    await expect(detail.getByText("Son gün girilmedi").first()).toBeVisible();
    await detail.getByRole("button", { name: "Kapat: cevaplandı" }).click();
    await expect(detail).toBeHidden();
    await expect(office.getByTestId("notice-row").filter({ hasText: subject })).toHaveCount(0);
    await office.getByRole("button", { name: "Kapanan" }).click();
    await expect(office.getByTestId("notice-row").filter({ hasText: subject })).toContainText("Kapandı");

    // Ofiste yeni kayıt mükellef ister.
    await office.goto(officePath("/official-notices"));
    await office.getByTestId("notice-new").click();
    const fresh = office.getByRole("dialog", { name: "Tebligat ekle" });
    await fresh.getByRole("button", { name: "Kaydet" }).click();
    await expect(fresh.getByRole("alert")).toHaveText("Mükellefi seçin.");
    await fresh.getByRole("combobox", { name: /Mükellef/ }).click();
    await office.getByPlaceholder("Unvan ya da VKN ara").or(office.locator("[cmdk-input]")).first().fill(DEMO.atlas.title.slice(0, 6));
    await office.getByRole("option").first().click();
    await fresh.getByRole("button", { name: "Kaydet" }).click();
    await expect(fresh.getByRole("alert")).toHaveText("Gönderen kurumu yazın.");

    // Ayar kapalı: ofis ekranı söyler, mükellefte sekme yok.
    await office.goto(officePath("/settings"));
    const toggle = office.getByRole("switch", { name: /resmi tebligatların kaydı/ });
    await expect(toggle).toBeChecked();
    await expect(toggle).toBeEnabled();
    await toggle.click();
    await expect(toggle).not.toBeChecked();
    await expect
      .poll(async () => (await api.json<{ enabled: boolean }>(await api.get("/v1/tenant/official-notices"))).enabled)
      .toBe(false);
    await office.goto(officePath("/official-notices"));
    await expect(office.getByTestId("notices-off")).toBeVisible({ timeout: 30_000 });
    await page.goto(`/m/${tp.uuid}`);
    await expect(page.getByRole("heading", { name: "Müşavirinin istedikleri" })).toBeVisible({ timeout: 30_000 });
    await expect(page.getByRole("link", { name: /e-Tebligat takibi/ })).toHaveCount(0);
  } finally {
    await setEnabled(api, true);
    await office.context().close();
    await api.dispose();
  }
});
