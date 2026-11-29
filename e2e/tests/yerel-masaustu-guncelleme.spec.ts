import { expect, test } from "@playwright/test";

import { DEMO, expectNoRawText, officePath, uiLogin } from "./lib";

/**
 * Masaüstü ajanı indirme bağlantısı en yeni sürümü verir (Oğuz: panel
 * "beta.8" derken beta.6 indi). Sürümler SemVer'e göre sıralanır (beta.10 >
 * beta.8; yayın tarihine bakılmaz), "Yenile" GitHub'a yeniden sorar ve yeni
 * yayımlanan sürümü hemen gösterir; GitHub hata verirse eski bir bağlantı
 * yerine açık hata ve "Yeniden dene" çıkar. Kurulumdan önce Mac'te
 * uygulamadan çıkma adımı yazılıdır.
 *
 * GitHub API yanıtı page.route ile taklit edilir. Yalnız okur.
 */
const RELEASES_API = "https://api.github.com/repos/HakanAplikasyonu/hakan-app-go/releases**";
const DL = "https://github.com/HakanAplikasyonu/hakan-app-go/releases/download";

const beta = (n: number, publishedAt: string) => ({
  tag_name: `desktop-v0.1.0-beta.${n}`,
  prerelease: true,
  published_at: publishedAt,
  assets: [
    {
      name: `Hakan_0.1.0-beta.${n}_universal.dmg`,
      browser_download_url: `${DL}/desktop-v0.1.0-beta.${n}/Hakan_0.1.0-beta.${n}_universal.dmg`,
    },
    {
      name: `Hakan_0.1.0-beta.${n}_x64_en-US.msi`,
      browser_download_url: `${DL}/desktop-v0.1.0-beta.${n}/Hakan_0.1.0-beta.${n}_x64_en-US.msi`,
    },
  ],
});

test("Masaüstü ajanları: indirme düğmesi SemVer'e göre en yeni sürümü verir, Yenile yeni sürümü getirir", async ({
  page,
}) => {
  // beta.6 en son yayımlanmış gibi görünse de en yeni sürüm beta.8'dir.
  let releases: unknown[] = [
    beta(6, "2026-11-29T18:00:00Z"),
    beta(8, "2026-11-29T15:46:37Z"),
    beta(7, "2026-11-29T15:03:16Z"),
  ];
  let fail = false;
  await page.route(RELEASES_API, (route) =>
    fail
      ? route.fulfill({ status: 403, contentType: "application/json", body: "{}" })
      : route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify(releases),
        }),
  );
  await uiLogin(page, DEMO.owner);
  await page.goto(officePath("/agents"));

  const panel = page.getByTestId("desktop-download");
  await expect(panel).toContainText("Sürüm 0.1.0-beta.8");
  await expect(panel.getByTestId("desktop-download-mac")).toHaveAttribute(
    "href",
    `${DL}/desktop-v0.1.0-beta.8/Hakan_0.1.0-beta.8_universal.dmg`,
  );
  await expect(panel.getByTestId("desktop-download-windows")).toHaveAttribute(
    "href",
    `${DL}/desktop-v0.1.0-beta.8/Hakan_0.1.0-beta.8_x64_en-US.msi`,
  );

  // Kurulumdan önce Mac'te uygulamadan çıkma adımı.
  const update = panel.getByTestId("desktop-download-update");
  await expect(update).toContainText("Yeni sürümü kurmadan önce");
  await expect(update).toContainText("HAKAN simgesine tıklayıp “Çıkış”ı seçin");
  await expect(update).toContainText("Kurulum programı açık uygulamayı kendisi kapatır");

  // Yeni sürüm yayımlandı: Yenile hemen gösterir (dizgi sıralaması beta.10'u
  // beta.8'in altına koyardı).
  releases = [beta(10, "2026-11-30T09:00:00Z"), ...releases];
  await panel.getByTestId("desktop-download-refresh").click();
  await expect(panel).toContainText("Sürüm 0.1.0-beta.10");
  await expect(panel.getByTestId("desktop-download-mac")).toHaveAttribute(
    "href",
    `${DL}/desktop-v0.1.0-beta.10/Hakan_0.1.0-beta.10_universal.dmg`,
  );
  await expectNoRawText(page.locator("main"));

  // GitHub sınırı aşıldı: eski bağlantı yerine açık hata ve Yeniden dene.
  fail = true;
  await page.reload();
  await expect(panel).toContainText("İndirme bilgisi şu an alınamadı", { timeout: 15_000 });
  await expect(panel.getByTestId("desktop-download-mac")).toHaveCount(0);
  fail = false;
  await panel.getByRole("button", { name: "Yeniden dene" }).click();
  await expect(panel).toContainText("Sürüm 0.1.0-beta.10");
});
