import { mkdirSync, writeFileSync } from "node:fs";
import path from "node:path";

import { expect, test, type Page } from "@playwright/test";

import {
  addNewTaxpayer,
  Api,
  DEMO,
  DEMO_PERIOD,
  engagementOf,
  officePath,
  RAW_TEXT,
  setOfficePeriod,
  uniqueEmail,
  uniqueVkn,
} from "./lib";

/**
 * Demo turu (#1167): ofis panelinin sunumda gezilecek ekranlarını iki
 * genişlikte (1440 ve 390) açar, tam sayfa görüntü alır ve bulguları
 * (konsol hatası, 4xx/5xx yanıt, ham metin, yatay taşma) bulgular.json'a
 * yazar. Görüntüler bir adım düşse de alınır; sonda yalnız sunucu hatası
 * (5xx), yakalanmamış sayfa hatası ve düşen adım testi düşürür. "son_gun"
 * gibi şablon değişkenleri ham metin sayılmaz.
 *
 * Görüntüler e2e/demo-luca/demo-turu/ altına yazılır (CI "demo-luca"
 * artefaktı). Mükellef ekleme yeni bir VKN ile yapılır; Luca'ya bir şey
 * gönderilmez.
 *
 *   npx playwright test --grep @demo demo-turu
 */
test.describe.configure({ mode: "serial" });

const OUT = path.resolve(__dirname, "..", "demo-luca", "demo-turu");

/** İletişim şablonlarının değişkenleri (:son_gun): ekranda bilerek görünür. */
const TEMPLATE_VARS = new Set(["son_gun"]);

type Finding = { screen: string; width: number; kind: string; detail: string };
const findings: Finding[] = [];

function watch(page: Page, width: number) {
  const state = { screen: "login", loggedIn: false };
  const push = (kind: string, detail: string) =>
    findings.push({ screen: state.screen, width, kind, detail: detail.slice(0, 400) });
  page.on("response", (res) => {
    if (res.status() < 400) return;
    if (!state.loggedIn && res.status() === 401) return;
    const u = new URL(res.url());
    push("http", `${res.status()} ${res.request().method()} ${u.pathname}${u.search}`);
  });
  page.on("console", (msg) => {
    if (msg.type() !== "error" && msg.type() !== "warning") return;
    if (msg.text().startsWith("Failed to load resource")) return;
    push(`console-${msg.type()}`, msg.text());
  });
  page.on("pageerror", (err) => push("pageerror", err.message));
  return state;
}

async function settle(page: Page) {
  await page.waitForLoadState("networkidle").catch(() => undefined);
  await expect
    .poll(async () => page.locator('[data-slot="skeleton"], .animate-pulse').count(), { timeout: 15_000 })
    .toBe(0)
    .catch(() => undefined);
  await page.waitForTimeout(800);
}

async function inspect(page: Page, state: { screen: string }, width: number) {
  const text = (await page.locator("body").innerText().catch(() => ""))
    .replace(/\S+@\S+/g, " ")
    .replace(/https?:\/\/\S+/g, " ");
  const raw = [...new Set(text.match(RAW_TEXT) ?? [])];
  const rawReal = raw.filter((x) => !TEMPLATE_VARS.has(x));
  if (rawReal.length) findings.push({ screen: state.screen, width, kind: "raw-text", detail: rawReal.join(", ") });
  const overflow = await page.evaluate(() => {
    const doc = document.documentElement;
    const over: string[] = [];
    if (doc.scrollWidth > doc.clientWidth + 1) over.push(`page ${doc.scrollWidth}>${doc.clientWidth}`);
    for (const el of Array.from(document.querySelectorAll("body *"))) {
      const r = el.getBoundingClientRect();
      if (r.width === 0 || r.height === 0) continue;
      if (r.right > doc.clientWidth + 2 && getComputedStyle(el).position !== "fixed") {
        // Yatay kaydırılan bir kabın içindeyse taşma sayılmaz.
        let p = el.parentElement;
        let scrolls = false;
        while (p && p !== document.body) {
          const ox = getComputedStyle(p).overflowX;
          if (ox === "auto" || ox === "scroll" || ox === "hidden") {
            scrolls = true;
            break;
          }
          p = p.parentElement;
        }
        if (!scrolls) {
          const label = `${el.tagName.toLowerCase()}${el.getAttribute("data-testid") ? `[${el.getAttribute("data-testid")}]` : ""} "${(el.textContent ?? "").trim().slice(0, 40)}"`;
          over.push(label);
          if (over.length > 5) break;
        }
      }
    }
    return over;
  });
  if (overflow.length) findings.push({ screen: state.screen, width, kind: "overflow", detail: overflow.join(" | ") });
}

async function shot(page: Page, state: { screen: string }, width: number, name: string) {
  state.screen = name;
  await settle(page);
  await inspect(page, state, width);
  mkdirSync(path.join(OUT, String(width)), { recursive: true });
  await page.screenshot({ path: path.join(OUT, String(width), `${name}.png`), fullPage: true });
}

let current = 0;

async function step(name: string, fn: () => Promise<void>) {
  await test.step(name, async () => {
    try {
      await fn();
    } catch (e) {
      findings.push({ screen: name, width: current, kind: "step-failed", detail: String(e).slice(0, 400) });
    }
  });
}

let atlas = "";
let fresh = "";

test.beforeAll(async () => {
  const api = await Api.login(DEMO.owner);
  atlas = await engagementOf(api, DEMO.atlas.title);
  await api.dispose();
});

test.afterAll(() => {
  mkdirSync(OUT, { recursive: true });
  writeFileSync(path.join(OUT, "bulgular.json"), JSON.stringify(findings, null, 2));
});

for (const width of [1440, 390]) {
  test(`@demo demo turu ${width}`, async ({ page }) => {
    test.setTimeout(600_000);
    current = width;
    await page.setViewportSize({ width, height: width > 500 ? 900 : 844 });
    const state = watch(page, width);
    const go = async (name: string, p: string, after?: () => Promise<void>) =>
      step(name, async () => {
        state.screen = name;
        await page.goto(p);
        await settle(page);
        if (after) await after();
        await shot(page, state, width, name);
      });

    await step("giris", async () => {
      await page.goto("/login");
      await shot(page, state, width, "01-giris");
      await page.locator('input[name="email"], input[type="email"]').first().fill(DEMO.owner);
      await page.locator('input[type="password"]').first().fill(DEMO.password);
      const remember = page.getByLabel("Beni hatırla");
      if ((await remember.count()) && !(await remember.isChecked())) await remember.check();
      await page.locator('button[type="submit"]').first().click();
      await page.waitForURL((u) => !u.pathname.startsWith("/login"), { timeout: 60_000 });
      state.loggedIn = true;
      await setOfficePeriod(page, DEMO_PERIOD);
    });

    await go("02-ana-sayfa", officePath());
    await go("03-mukellefler", officePath("/taxpayers"));
    await go("04-mukellef-ekle", officePath("/taxpayer-requests"));
    if (width === 1440) {
      await step("05-mukellef-ekle-gonder", async () => {
        state.screen = "05-mukellef-ekle-gonder";
        const run = `${Date.now()}`.slice(-6);
        const tp = { vkn: uniqueVkn(), title: `Demo Turu ${run} Ltd. Şti.` };
        await addNewTaxpayer(page, tp, uniqueEmail("demoturu"));
        await shot(page, state, width, "05-mukellef-ekle-gonder");
        const api = await Api.login(DEMO.owner);
        fresh = await engagementOf(api, tp.title);
        await api.dispose();
      });
    }

    const eng = (p = "") => officePath(`/engagements/${atlas}${p}`);
    await go("06-mukellef-sayfasi", eng());
    await go("07-ay-kayitlar", eng(`/month?period=${DEMO_PERIOD}`));
    await step("08-ay-kayit-paneli", async () => {
      state.screen = "08-ay-kayit-paneli";
      await page.goto(eng(`/month?period=${DEMO_PERIOD}`));
      await settle(page);
      const row = page.getByTestId("month-record").first();
      // Kayıt hücresine tıklanır (kod hücresi hesap aramasını açar).
      await row.getByRole("gridcell").nth(2).click();
      await expect(page.getByTestId("month-record-sheet")).toBeVisible();
      await shot(page, state, width, "08-ay-kayit-paneli");
      await page.keyboard.press("Escape");
    });
    // Tek çalışma alanı: satırın fişi yerinde açılır; düzenleme modu tablo.
    await step("08b-ay-fis-acik", async () => {
      state.screen = "08b-ay-fis-acik";
      await page.goto(eng(`/month?period=${DEMO_PERIOD}`));
      await settle(page);
      await page.getByTestId("month-record-expand").first().click();
      await expect(page.getByTestId("month-record-voucher").first()).toBeVisible();
      await shot(page, state, width, "08b-ay-fis-acik");
    });
    await go("08c-ay-duzenleme-modu", eng(`/month?period=${DEMO_PERIOD}&duzen=1`));
    await go("09-ay-kayitlar-kasim", eng(`/month?period=2026-11`));
    await go("10-faturalar", eng("/invoices"));
    await go("11-masraflar", eng("/expenses"));
    await go("12-banka", eng("/bank"));
    await go("13-beyanname-mukellef", eng("/tax-returns"));
    await go("14-beyanname-ofis", officePath("/tax-returns"));
    await go("15-faturalar-ofis", officePath("/invoices"));
    if (fresh) {
      await go("16-yeni-mukellef-sayfasi", officePath(`/engagements/${fresh}`));
      await go("17-yeni-mukellef-ay", officePath(`/engagements/${fresh}/month`));
      await go("18-yeni-mukellef-faturalar", officePath(`/engagements/${fresh}/invoices`));
      await go("19-yeni-mukellef-banka", officePath(`/engagements/${fresh}/bank`));
    }
    await go("20-mevzuat", officePath("/mevzuat"));
    await step("21-mevzuat-onizleme", async () => {
      state.screen = "21-mevzuat-onizleme";
      await page.goto(officePath("/mevzuat"));
      await settle(page);
      await page.getByTestId("legislation-item").first().getByRole("button").first().click();
      await expect(page.getByTestId("legislation-preview")).toBeVisible();
      await shot(page, state, width, "21-mevzuat-onizleme");
      await page.keyboard.press("Escape");
    });
    if (width === 1440) {
      await step("22-mevzuat-pdf", async () => {
        state.screen = "22-mevzuat-pdf";
        await page.goto(officePath("/mevzuat"));
        await settle(page);
        const row = page
          .getByTestId("legislation-item")
          .filter({ has: page.getByTestId("legislation-approve") })
          .first();
        await row.getByTestId("legislation-approve").click();
        const dialog = page.getByRole("dialog");
        await dialog.getByLabel("Başlık").fill(`Duyuru ${Date.now().toString().slice(-5)}`);
        await shot(page, state, width, "22a-mevzuat-onay");
        await dialog.getByTestId("legislation-approve-submit").click();
        await expect(page.getByTestId("legislation-share-dialog")).toBeVisible();
        await shot(page, state, width, "22b-mevzuat-paylas");
        const dl = page.waitForEvent("download");
        await page.getByTestId("legislation-share-pdf").click();
        const file = await dl;
        mkdirSync(OUT, { recursive: true });
        await file.saveAs(path.join(OUT, "mevzuat-antetli.pdf"));
        await page.keyboard.press("Escape");
      });
    }
    await go("23-ayarlar", officePath("/settings"));
    await go("24-kurumsal-kimlik", officePath("/kurumsal-kimlik"));
    await go("25-iletisim-merkezi", officePath("/communication"));
    await go("26-rehber", officePath("/guide"));
    await step("27-rehber-turu", async () => {
      state.screen = "27-rehber-turu";
      await page.goto(officePath("/guide"));
      await settle(page);
      await page.getByTestId("guide-start-tour").click();
      await expect(page.getByRole("dialog")).toBeVisible();
      await shot(page, state, width, "27a-rehber-turu");
      await page.getByTestId("guide-tour-next").click();
      await shot(page, state, width, "27b-rehber-turu");
      await page.keyboard.press("Escape");
    });
    await go("28-yardim", "/yardim");
    await go("29-komuta", officePath("/command"));
    await go("30-uyarilar", officePath("/warnings"));
    await go("31-profil", officePath("/profil"));

    const serious = findings.filter(
      (f) =>
        f.width === width &&
        (f.kind === "pageerror" || f.kind === "step-failed" || (f.kind === "http" && /^5\d\d /.test(f.detail))),
    );
    expect(serious, JSON.stringify(serious, null, 2)).toEqual([]);
  });
}
