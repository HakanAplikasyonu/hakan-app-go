// "Raporu kopyala" (#1036): panoya giden metin ekrandan okunan yazı taşımaz.
// Durdurulan bir gösterinin durumu adımda "görülen" yazıyı, hata iletisini ve
// onay özetini taşır (firma, vergi no, tutar, hesap adı); rapor bunların
// hiçbirini almaz. Değerler uydurmadır (örnek Luca).
//
//   node --test tests/ui-react/guide-report.test.mjs
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { guideReport } from "../../ui-react/src/live/guideReport.ts";

const here = path.dirname(fileURLToPath(import.meta.url));
const locales = path.resolve(here, "../../ui-react/src/locales");

// Ekranda görülebilen uydurma değerler (sidecar/sampleluca).
const FIRM = "Örnek Zeytin Gıda Ltd. Şti.";
const OTHER_FIRM = "Deneme Kırtasiye A.Ş.";
const VKN = "1111111111";
const TCKN = "12345678950";
const AMOUNT = "1.200,00";
const ACCOUNT = "Uydurma satıcı";
const PASSWORD = "ornek-luca";
const seen = `Başlıkta ${OTHER_FIRM} ${VKN} görüldü; ${ACCOUNT} ${AMOUNT} ${TCKN} ${PASSWORD}`;

async function translator(lang) {
  const guide = JSON.parse(await readFile(path.join(locales, lang, "guide.json"), "utf8"));
  return (key, values) => {
    const [section, name] = key.split(".");
    assert.equal(section, "guide", `beklenmeyen bölüm: ${key}`);
    assert.ok(guide[name], `metni yok: ${key}`);
    return guide[name].replace(/\{\{(\w+)\}\}/g, (_, n) => String(values?.[n] ?? ""));
  };
}

function stoppedStatus() {
  return {
    active: false,
    mode: "demo",
    scenario: "yanlis_firma",
    must_stop: true,
    title: "Yanlış firmada dur",
    speed: "normal",
    paused: false,
    plan: [],
    window_open: true,
    review: { task_uuid: "ornek-is", kind: "bulk_export", taxpayer: FIRM, period: "2026-10", files: 1, entries: 6, documents: 0, accounts: 0, writes: true },
    result: {
      outcome: "stopped",
      message: seen,
      written: "",
      at: "2026-10-05T09:30:00Z",
      items: [
        { field: "company.select", kind: "choose", title: "Firmayı seç", state: "stopped", reason: seen, count: 1 },
        { field: "company.header", kind: "see", title: "Firma başlığı", state: "done", reason: `${FIRM} ${VKN}`, count: 1 },
        { field: "guide.nothing_written", kind: "guide", title: "Hiçbir şey yazılmadı", state: "skipped", reason: AMOUNT, count: 1 },
      ],
    },
  };
}

for (const lang of ["tr", "en"]) {
  test(`${lang}: kopyalanan rapor ekran yazısı taşımaz`, async () => {
    const t = await translator(lang);
    for (const outcome of ["stopped", "ok", "cancelled", "closed"]) {
      for (const mode of ["demo", "check", "real"]) {
        const status = stoppedStatus();
        status.mode = mode;
        status.result.outcome = outcome;
        const report = guideReport(status, t, () => "05.10.2026 12:30");
        for (const value of [FIRM, OTHER_FIRM, VKN, TCKN, AMOUNT, ACCOUNT, PASSWORD]) {
          assert.ok(!report.includes(value), `${mode}/${outcome}: raporda "${value}" var:\n${report}`);
        }
        assert.doesNotMatch(report, /\d{10,11}/, "vergi no biçiminde sayı");
        assert.doesNotMatch(report, /\d{1,3}(\.\d{3})*,\d{2}/, "tutar biçiminde sayı");
        // Yapı yerinde: her adımın adı ve sonucu bir satır.
        for (const item of status.result.items) assert.ok(report.includes(item.title), `adım yok: ${item.title}`);
        assert.ok(!report.includes("undefined"), report);
      }
    }
  });
}

test("yanlış firmada durmak raporda doğru sonuç olarak yazılır", async () => {
  const t = await translator("tr");
  const status = stoppedStatus();
  status.result.outcome = "ok";
  assert.match(guideReport(status, t, () => ""), /Durdu, hiçbir şey yazılmadı/);
});
