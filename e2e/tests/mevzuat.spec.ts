import { expect, test } from "@playwright/test";

import { DEMO, officePath, uiLogin } from "./lib";

/**
 * Mevzuat akışı (#1167): ofis Resmî Gazete maddelerini görür (varsayılan
 * "İlgili"), "Tümü"ne geçer, bir maddeyi kendi başlığı ve notuyla onaylar.
 * Sayfa açılınca ziyaret kaydedilir: yeniden açınca "yeni" kalmaz.
 *
 * Veri: demo seed'in uydurma maddeleri (cmd/demo-seed/legislation.go, kaynak
 * "demo"); ağa çıkılmaz (e2e-up.sh: LEGISLATION_FETCH=false). Onaylanmamış
 * ilk ilgili madde onaylanır.
 */
test("mevzuat: ilgili / tümü, onayla ve hazırla", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await uiLogin(page, DEMO.owner);
  await page.goto(officePath("/mevzuat"));
  await expect(
    page.getByRole("heading", { level: 1, name: "Mevzuat" }),
  ).toBeVisible();

  const kdv = page.getByRole("link", {
    name: /Katma Değer Vergisi Genel Uygulama Tebliğinde Değişiklik/,
  });
  const unrelated = page.getByRole("link", {
    name: /Örnek Üniversitesi Önlisans ve Lisans/,
  });
  await expect(kdv).toBeVisible();
  await expect(kdv).toHaveAttribute(
    "href",
    /^https:\/\/www\.resmigazete\.gov\.tr\//,
  );
  await expect(kdv).toHaveAttribute("target", "_blank");
  await expect(unrelated).toHaveCount(0);
  await expect(
    page.getByTestId("legislation-item").filter({ has: kdv }),
  ).toContainText("KDV");

  await page.getByTestId("legislation-filter-all").click();
  await expect(unrelated).toBeVisible();
  await page.getByTestId("legislation-filter-relevant").click();
  await expect(unrelated).toHaveCount(0);

  // Onaylanmamış ilk ilgili madde.
  const row = page
    .getByTestId("legislation-item")
    .filter({ has: page.getByTestId("legislation-approve") })
    .first();
  await row.getByTestId("legislation-approve").click();
  const dialog = page.getByRole("dialog");
  await expect(
    dialog.getByRole("heading", { name: "Onayla ve hazırla" }),
  ).toBeVisible();
  const title = `Müşterilerimiz için duyuru ${Date.now().toString().slice(-5)}`;
  await dialog.getByLabel("Başlık").fill(title);
  await expect(dialog.getByLabel("Ofisinizin notu")).toHaveValue(
    /Resmî Gazete/,
  );
  await dialog.getByTestId("legislation-approve-submit").click();
  await expect(page.getByText("Düzenleme onaylandı.")).toBeVisible();
  // Onaydan sonra paylaşım penceresi açılır; kapatılır.
  await expect(page.getByTestId("legislation-share-dialog")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.getByTestId("legislation-approved").first()).toBeVisible();

  // Yeniden açınca önceki ziyaretten önceki maddeler yeni değil.
  await page.reload();
  await expect(kdv).toBeVisible();
  await expect(page.getByTestId("legislation-new-count")).toHaveCount(0);
});
