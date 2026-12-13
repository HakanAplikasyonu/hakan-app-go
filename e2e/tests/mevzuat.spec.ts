import { readFileSync } from "node:fs";

import { expect, test } from "@playwright/test";

import { DEMO, officePath, uiLogin } from "./lib";

/**
 * Mevzuat akışı (#1167): ofis Resmî Gazete maddelerini görür (varsayılan
 * "İlgili"), "Tümü"ne geçer, bir maddeyi kendi başlığı ve notuyla onaylar.
 * Sayfa açılınca ziyaret kaydedilir: yeniden açınca "yeni" kalmaz.
 *
 * Veri: demo seed'in uydurma maddeleri (cmd/demo-seed/legislation.go, kaynak
 * "demo"); ağa çıkılmaz (e2e-up.sh: LEGISLATION_FETCH=false). Onaylanmamış
 * ilk ilgili madde onaylanır. Başlığa tıklayınca yan panelde antetli
 * önizleme açılır; özgün metin ayrı bağlantıyla Resmî Gazete'de açılır.
 */
test("mevzuat: ilgili / tümü, onayla ve hazırla", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await uiLogin(page, DEMO.owner);
  await page.goto(officePath("/mevzuat"));
  await expect(
    page.getByRole("heading", { level: 1, name: "Mevzuat" }),
  ).toBeVisible();

  const kdv = page.getByRole("button", {
    name: /Katma Değer Vergisi Genel Uygulama Tebliğinde Değişiklik/,
  });
  const unrelated = page.getByRole("button", {
    name: /Örnek Üniversitesi Önlisans ve Lisans/,
  });
  await expect(kdv).toBeVisible();
  const kdvRow = page.getByTestId("legislation-item").filter({ has: kdv });
  const original = kdvRow.getByRole("link", { name: "Resmî Gazete'de aç" });
  await expect(original).toHaveAttribute(
    "href",
    /^https:\/\/www\.resmigazete\.gov\.tr\//,
  );
  await expect(original).toHaveAttribute("target", "_blank");
  await expect(unrelated).toHaveCount(0);
  await expect(kdvRow).toContainText("KDV");
  // Kısa özet ya da kimi ilgilendirdiği satırı.
  await expect(
    kdvRow
      .getByTestId("legislation-summary")
      .or(kdvRow.getByTestId("legislation-audience")),
  ).toBeVisible();

  // Başlığa tıklayınca antetli önizleme yan panelde açılır.
  await kdv.click();
  const preview = page.getByTestId("legislation-preview");
  await expect(preview).toBeVisible();
  await expect(preview.getByTestId("brand-preview-letterhead")).toContainText(
    /Katma Değer Vergisi|Resmî Gazete/,
  );
  await page.keyboard.press("Escape");
  await expect(preview).toHaveCount(0);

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

/**
 * Süzgeçler ve okuma görünümü: arama, konu çipleri (SGK, Ticaret), durum
 * (yayındakiler / onay bekleyen), boş sonuç ve temizle; madde yan panelde
 * "Kimi ilgilendirir / Ne değişti / Ne yapmalı" bölümleriyle açılır,
 * oradan onaylanır; yayındaki maddenin antetli PDF'i iner ve gerçekten
 * PDF'tir. Gün başlıkları "Bugün" / "Dün" der.
 */
test("mevzuat: süzgeçler, okuma görünümü, antetli PDF", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await uiLogin(page, DEMO.owner);
  await page.goto(officePath("/mevzuat"));
  const rows = page.getByTestId("legislation-item");
  const row = (title: RegExp) =>
    rows.filter({ has: page.getByRole("button", { name: title }) });
  const kdv = row(/Katma Değer Vergisi Genel Uygulama Tebliğinde/);
  const sgk = row(/Sosyal Sigorta İşlemleri Yönetmeliğinde/);
  const gumruk = row(/Gümrük Genel Tebliği/);
  const sicil = row(/Ticaret Sicili Yönetmeliğinde/);
  await expect(kdv).toBeVisible();

  // Demo maddeleri bugün, dün ve önceki günlerde: gün başlıkları.
  const days = page.getByTestId("legislation-day");
  await expect(days.first().getByRole("heading")).toContainText("Bugün");
  await expect(days.nth(1).getByRole("heading")).toContainText("Dün");
  // Beyan konuları öncelikli işaretlenir.
  await expect(kdv.getByTestId("legislation-priority")).toBeVisible();
  await expect(gumruk.getByTestId("legislation-priority")).toHaveCount(0);

  // Arama (başlıkta).
  const search = page.getByTestId("legislation-search");
  await search.fill("katma değer");
  await expect(sgk).toHaveCount(0);
  await expect(kdv).toBeVisible();
  await expect(page.getByTestId("legislation-result-count")).toContainText(
    "1 düzenleme",
  );
  await search.fill("");
  await expect(sgk).toBeVisible();

  // Konu çipleri.
  await page.getByTestId("legislation-category-sgk").click();
  await expect(sgk).toBeVisible();
  await expect(kdv).toHaveCount(0);
  await page.getByTestId("legislation-category-ticaret").click();
  await expect(gumruk).toBeVisible();
  await expect(sicil).toBeVisible();
  await expect(sgk).toHaveCount(0);
  await page.getByTestId("legislation-category-all").click();
  await expect(kdv).toBeVisible();

  // Durum: yayındakilerin hepsi onaylı, onay bekleyenlerin hiçbiri.
  const approved = page.getByTestId("legislation-approved");
  const status = async (label: string) => {
    await page.getByTestId("legislation-status").click();
    await page.getByRole("option", { name: label }).click();
  };
  await status("Yayındakiler");
  await expect(rows.first()).toBeVisible();
  await expect(rows.filter({ hasNot: approved })).toHaveCount(0);
  // Onaylanan / yayındaki maddede "Yeni" rozeti durmaz.
  await expect(rows.getByTestId("legislation-new")).toHaveCount(0);
  await status("Onay bekleyen");
  await expect(rows.first()).toBeVisible();
  await expect(rows.filter({ has: approved })).toHaveCount(0);

  // Hiçbir şey bulunmayınca boş durum ve temizle.
  await search.fill("bulunmayan düzenleme xyz");
  await expect(page.getByText("Bu süzgeçlere uyan düzenleme yok")).toBeVisible();
  await page.getByTestId("legislation-clear-filters").click();
  await expect(search).toHaveValue("");
  await expect(kdv).toBeVisible();

  // Seçim kutusu olan ve olmayan satırların başlıkları aynı hizada.
  const titleX = await rows
    .getByTestId("legislation-preview-open")
    .evaluateAll((els) =>
      els.map((el) => Math.round(el.getBoundingClientRect().left)),
    );
  expect(titleX.length).toBeGreaterThan(1);
  expect(new Set(titleX).size).toBe(1);

  // Okuma görünümü: kısa notun bölümleri, özgün metin, antetli hali.
  await kdv.getByTestId("legislation-preview-open").click();
  const preview = page.getByTestId("legislation-preview");
  const sections = preview.getByTestId("legislation-detail-sections");
  await expect(sections).toContainText("Kimi ilgilendirir");
  await expect(sections).toContainText("Ne değişti");
  await expect(sections).toContainText("Ne yapmalı");
  await expect(preview.getByTestId("legislation-detail-original")).toHaveAttribute(
    "href",
    /^https:\/\/www\.resmigazete\.gov\.tr\//,
  );
  await expect(preview.getByTestId("brand-preview-letterhead")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(preview).toHaveCount(0);

  // Onay bekleyen bir madde okuma görünümünden onaylanır; not, bölüm
  // etiketleri olmadan düz cümlelerdir.
  await status("Onay bekleyen");
  const pending = rows.first();
  const pendingTitle = (
    await pending.getByTestId("legislation-preview-open").innerText()
  ).trim();
  await pending.getByTestId("legislation-preview-open").click();
  await preview.getByTestId("legislation-preview-approve").click();
  const dialog = page.getByRole("dialog", { name: "Onayla ve hazırla" });
  await expect(dialog.getByLabel("Ofisinizin notu")).not.toHaveValue(
    /Kimi ilgilendirir:/,
  );
  await dialog.getByTestId("legislation-approve-submit").click();
  await expect(page.getByTestId("legislation-share-dialog")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toHaveCount(0);

  // Yayındaki madde: sitede gör bağlantısı ve antetli PDF.
  await status("Yayındakiler");
  const published = rows.filter({
    has: page.getByRole("button", { name: pendingTitle, exact: true }),
  });
  await published.getByTestId("legislation-preview-open").click();
  await expect(preview.getByTestId("legislation-detail-site")).toHaveAttribute(
    "href",
    new RegExp(`^/mevzuat/${DEMO.org}/[0-9a-f-]{36}$`),
  );
  const download = page.waitForEvent("download");
  await preview.getByTestId("legislation-detail-pdf").click();
  const file = await download;
  expect(file.suggestedFilename()).toMatch(/^mevzuat-\d{4}-\d{2}-\d{2}\.pdf$/);
  const bytes = readFileSync((await file.path()) as string);
  expect(bytes.subarray(0, 5).toString("latin1")).toBe("%PDF-");
  expect(bytes.length).toBeGreaterThan(2000);
});

/**
 * Dar ekran (390): süzgeç çubuğu ve satırlar yatay taşmaz, okuma görünümü
 * tam genişlikte açılır.
 */
test("mevzuat: 390 genişlikte taşma yok", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await uiLogin(page, DEMO.owner);
  await page.goto(officePath("/mevzuat"));
  await expect(page.getByTestId("legislation-item").first()).toBeVisible();
  await expect(page.getByTestId("legislation-toolbar")).toBeVisible();
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - window.innerWidth,
  );
  expect(overflow).toBeLessThanOrEqual(1);
  await page
    .getByTestId("legislation-item")
    .first()
    .getByTestId("legislation-preview-open")
    .click();
  const preview = page.getByTestId("legislation-preview");
  await expect(preview).toBeVisible();
  const box = await preview.boundingBox();
  expect(box?.width ?? 0).toBeGreaterThanOrEqual(380);
});
