import { expect, test } from "@playwright/test";

import {
  addConsentedTaxpayer,
  Api,
  DEMO,
  officePath,
  uiLogin,
  uniqueVkn,
} from "./lib";

/**
 * e-Defter beyan takibi ve saklama (#1167): ofis entegratörden indirdiği
 * yevmiye ve berat dosyalarını mükellefin Defterler sayfasına bırakır.
 * Dönem ve vergi numarası dosyadan okunur; başka mükellefin dosyası
 * alınmaz. Dönem tablosu tamam / berat bekleniyor gösterir; ofis geneli
 * e-Defter sayfası mükellefi listeler.
 *
 * Veri: demo ofisine her koşuda yeni bir mükellef.
 */
test.describe.configure({ mode: "serial" });

const run = `${Date.now()}`.slice(-6);
const taxpayer = { vkn: uniqueVkn(), title: `eDefter ${run} Ltd.` };

const lastDay = (period: string) => {
  const [y, m] = period.split("-").map(Number);
  return new Date(Date.UTC(y, m, 0)).toISOString().slice(0, 10);
};

const docInfo = (entries: string, period: string, vkn: string) =>
  `<gl-cor:documentInfo><gl-cor:entriesType>${entries}</gl-cor:entriesType>` +
  `<gl-cor:uniqueID>TEST${period.replace("-", "")}${run}</gl-cor:uniqueID>` +
  `<gl-cor:periodCoveredStart>${period}-01</gl-cor:periodCoveredStart>` +
  `<gl-cor:periodCoveredEnd>${lastDay(period)}</gl-cor:periodCoveredEnd></gl-cor:documentInfo>` +
  `<gl-cor:entityInformation><gl-bus:organizationIdentifiers><gl-bus:organizationIdentifier>${vkn}</gl-bus:organizationIdentifier></gl-bus:organizationIdentifiers></gl-cor:entityInformation>`;

const NS =
  'xmlns:edefter="http://www.edefter.gov.tr" xmlns:xbrli="http://www.xbrl.org/2003/instance" xmlns:gl-cor="http://www.xbrl.org/int/gl/cor/2006-10-25" xmlns:gl-bus="http://www.xbrl.org/int/gl/bus/2006-10-25"';

const yevmiye = (period: string, vkn = taxpayer.vkn) => ({
  name: `yevmiye-${period}-${run}.xml`,
  mimeType: "application/xml",
  buffer: Buffer.from(
    `<?xml version="1.0" encoding="UTF-8"?><edefter:defter ${NS}><xbrli:xbrl><gl-cor:accountingEntries>` +
      docInfo("journal", period, vkn) +
      `<gl-cor:entryHeader><gl-cor:entryDetail><gl-cor:account><gl-cor:accountMainID>100</gl-cor:accountMainID></gl-cor:account><gl-cor:amount>10.00</gl-cor:amount><gl-cor:debitCreditCode>D</gl-cor:debitCreditCode></gl-cor:entryDetail></gl-cor:entryHeader>` +
      `</gl-cor:accountingEntries></xbrli:xbrl></edefter:defter>`,
    "utf8",
  ),
});

const berat = (period: string, of: "journal" | "ledger") => ({
  name: `berat-${of}-${period}-${run}.xml`,
  mimeType: "application/xml",
  buffer: Buffer.from(
    `<?xml version="1.0" encoding="UTF-8"?><edefter:berat ${NS}><xbrli:xbrl><gl-cor:accountingEntries>` +
      docInfo(of, period, taxpayer.vkn) +
      `</gl-cor:accountingEntries></xbrli:xbrl></edefter:berat>`,
    "utf8",
  ),
});

const monthsBack = (period: string, n: number) => {
  const [y, m] = period.split("-").map(Number);
  return new Date(Date.UTC(y, m - 1 - n, 1)).toISOString().slice(0, 7);
};

type ImportResult = {
  created: number;
  replayed: number;
  rejected: number;
  files: { file_name: string; status: string; reason?: string }[];
};
type View = {
  year: number;
  periods: { period: string; status: string; yevmiye_berat: boolean }[];
};

test.describe("e-Defter beyan takibi (#1167)", () => {
  let engagement = "";
  let api: Api;
  let last = "";
  let older = "";
  const base = () => `/v1/tenant/engagements/${engagement}/ledgers`;
  const importOne = async (file: {
    name: string;
    mimeType: string;
    buffer: Buffer;
  }) => {
    const res = await api.postForm(`${base()}/e-defter/import`, {
      files: file,
    });
    expect(res.status(), await res.text()).toBe(200);
    return (await res.json()).data as ImportResult;
  };

  test.beforeAll(async ({ browser }) => {
    test.setTimeout(240_000);
    api = await Api.login(DEMO.owner);
    engagement = await addConsentedTaxpayer(browser, api, taxpayer, "edefter");
    last = (await api.json<{ last_completed: string }>(await api.get(base())))
      .last_completed;
    older = monthsBack(last, 1);
  });

  test.afterAll(async () => {
    await api?.dispose();
  });

  test("uçlar: içe aktar, VKN kontrolü, aynı dosya, dönem durumu", async () => {
    // Son biten ay: yevmiye + iki berat → tamam.
    expect((await importOne(yevmiye(last))).created).toBe(1);
    expect((await importOne(berat(last, "journal"))).created).toBe(1);
    expect((await importOne(berat(last, "ledger"))).created).toBe(1);
    // Aynı dosya ikinci kez: yeni kayıt yok.
    expect((await importOne(yevmiye(last))).replayed).toBe(1);
    // Önceki ay: yalnız yevmiye; berat bekleniyor.
    expect((await importOne(yevmiye(older))).created).toBe(1);
    // Başka mükellefin dosyası alınmaz.
    const other = await importOne({
      ...yevmiye(older, uniqueVkn()),
      name: `baska-${run}.xml`,
    });
    expect(other.rejected).toBe(1);
    expect(other.files[0].reason).toBe("vkn_mismatch");

    const year = Number(last.slice(0, 4));
    const view = await api.json<View>(
      await api.get(`${base()}/e-defter?year=${year}`),
    );
    expect(view.periods.find((p) => p.period === last)?.status).toBe(
      "complete",
    );
    if (older.startsWith(String(year))) {
      expect(view.periods.find((p) => p.period === older)?.status).toBe(
        "berat_waiting",
      );
    }

    // Yılın ZIP'i iner.
    const zip = await api.get(`${base()}/e-defter/archive?year=${year}`);
    expect(zip.status()).toBe(200);
    expect(zip.headers()["content-type"]).toContain("zip");
  });

  test("ekran: dönem tablosu ve ofis e-Defter sayfası", async ({ page }) => {
    await uiLogin(page, DEMO.owner);
    await page.goto(officePath(`/engagements/${engagement}/ledgers`));
    const grid = page.getByTestId("edefter-grid");
    await expect(grid).toBeVisible();
    await expect(grid.locator(`tr[data-status="complete"]`)).toHaveCount(1);
    await expect(grid).toContainText("Tamam");

    await page.goto(officePath("/e-defter"));
    await expect(
      page.getByRole("heading", { name: "e-Defter takibi" }),
    ).toBeVisible();
    await expect(page.getByTestId("edefter-office-table")).toContainText(
      taxpayer.title,
    );
    // Renk lejantı; kural "?" ipucunda; süre uzatması "Ayarlar"da kapalı.
    await expect(page.getByTestId("edefter-legend")).toContainText(
      "Berat bekleniyor",
    );
    await expect(
      page.getByRole("button", { name: /Berat yükleme son günü/ }),
    ).toBeVisible();
    await expect(page.locator("#edefter-ov-due")).toHaveCount(0);
    await page.getByTestId("edefter-settings-toggle").click();
    await expect(page.getByTestId("edefter-settings")).toContainText(
      "Berat son günü (süre uzatması)",
    );
    await expect(page.locator("#edefter-ov-due")).toBeVisible();
  });
});
