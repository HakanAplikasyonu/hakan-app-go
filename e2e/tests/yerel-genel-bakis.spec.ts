import { expect, test } from "@playwright/test";

import { DEMO, officePath, uiLogin } from "./lib";

/**
 * Genel bakış, yeni müşavir gözüyle (#710): "Bugün olanlar"daki yükleme
 * dökümü toplamı tutar (fatura + fiş + belge); dönem kartının başlığı ne
 * olduğunu söyler ("Dönem durumu"); akışta teknik kısaltma (UBL) görünmez.
 * #1167 UX: sayaç kartları kalktı, iş sayıları yalnız "Bugün" listesinde.
 *
 * Veri: demo ofisi; yalnız okur. Sayılar paralel testlerle değişebilir, bu
 * yüzden yalnız ekranda yazanların kendi içinde tutarlılığına bakılır.
 */
test("genel bakış: bugünkü yükleme dökümü toplamı tutar, başlıklar sade (#710)", async ({
  page,
}) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await uiLogin(page, DEMO.owner);
  await page.goto(officePath());

  const today = page.getByTestId("home-today-uploads");
  await expect(today).toHaveAttribute("href", /\/upload$/);
  await expect(today).toContainText(/\d+ fatura · \d+ fiş · \d+ belge/);
  const text = (await today.innerText()).replace(/\s+/g, " ");
  const m = text.match(
    /Bugün (\d+) yükleme: (\d+) fatura · (\d+) fiş · (\d+) belge/,
  );
  expect(m, text).toBeTruthy();
  const [total, inv, rec, doc] = m!.slice(1).map(Number);
  expect(inv + rec + doc).toBe(total);

  await expect(page.getByText(/^Dönem durumu · /)).toBeVisible();
  await expect(page.getByText("Dönem tacı")).toHaveCount(0);
  await expect(page.getByText(/UBL/)).toHaveCount(0);
});
