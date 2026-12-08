import { describe, expect, it } from "vitest";

import {
  allSkipped,
  canStartExport,
  needsInvoiceSkip,
  nothingToExport,
  offersResend,
  preflightGroups,
  shownStatus,
  skipsTaxpayer,
  type PreflightCheckLike,
  type PreflightLike,
} from "./luca-preflight";

const E1 = "00000000-0000-4000-8000-000000000001";
const E2 = "00000000-0000-4000-8000-000000000002";

const row = (
  key: string,
  status: PreflightCheckLike["status"],
  engagement: string | null = null,
  action = "",
): PreflightCheckLike => ({
  key,
  status,
  action,
  message: { tr: key, en: key },
  engagement_uuid: engagement,
  taxpayer_title: engagement === E1 ? "ORNEK FIRMA" : engagement === E2 ? "DENEME LTD" : "",
});

const pf = (checks: PreflightCheckLike[], can_start = true): PreflightLike => ({
  checks,
  can_start,
  skip_invoices: checks.some((c) => c.key === "accounts" && c.status === "warn"),
});

describe("luca ön kontrol", () => {
  it("ofis satırları önce, sonra mükellef başına gruplar", () => {
    const groups = preflightGroups(
      pf([
        row("helper", "ok"),
        row("discovery", "ok"),
        row("accounts", "ok"),
        row("firm", "ok", E1),
        row("doc_types", "ok", E1),
        row("doc_count", "ok", E1),
        row("firm", "ok", E2),
      ]),
    );
    expect(groups.map((g) => [g.engagement, g.title, g.checks.length])).toEqual([
      [null, "", 3],
      [E1, "ORNEK FIRMA", 3],
      [E2, "DENEME LTD", 1],
    ]);
  });

  it("kırmızı satır varken Başlat kapalı", () => {
    const p = pf([row("helper", "error", null, "open_helper"), row("doc_count", "ok", E1)], false);
    expect(canStartExport(p, true)).toBe(false);
  });

  it("hesap planı sarıysa Faturaları atla seçilmeden Başlat kapalı", () => {
    const p = pf([row("helper", "ok"), row("accounts", "warn", null, "skip_invoices"), row("doc_count", "ok", E1)]);
    expect(needsInvoiceSkip(p)).toBe(true);
    expect(canStartExport(p, false)).toBe(false);
    expect(canStartExport(p, true)).toBe(true);
  });

  it("belgesi olmayan tek mükellef sarı; hiçbirinde belge yoksa kırmızı ve mesaj", () => {
    const some = pf([row("doc_count", "error", E1), row("doc_count", "ok", E2)]);
    expect(nothingToExport(some)).toBe(false);
    expect(shownStatus(some.checks[0], some)).toBe("warn");
    expect(canStartExport(some, false)).toBe(true);

    const none = pf([row("doc_count", "error", E1), row("doc_count", "error", E2)], false);
    expect(nothingToExport(none)).toBe(true);
    expect(shownStatus(none.checks[0], none)).toBe("error");
    expect(canStartExport(none, true)).toBe(false);
  });
  it("açık aktarımı olan mükellef atlanır: tek başına sarı, hepsi atlanıyorsa kırmızı", () => {
    const some = pf([
      row("open_task", "error", E1),
      row("doc_count", "ok", E1),
      row("doc_count", "ok", E2),
    ]);
    expect(skipsTaxpayer(some.checks[0])).toBe(true);
    expect(allSkipped(some)).toBe(false);
    expect(shownStatus(some.checks[0], some)).toBe("warn");
    expect(canStartExport(some, false)).toBe(true);

    const all = pf([row("open_task", "error", E1), row("doc_count", "ok", E1)], false);
    expect(allSkipped(all)).toBe(true);
    expect(shownStatus(all.checks[0], all)).toBe("error");
    expect(canStartExport(all, false)).toBe(false);
  });

  it("bazı belgeleri girmeyen mükellef sarıdır ama atlanmaz", () => {
    const p = pf([row("doc_count", "warn", E1), row("plan", "warn", E1), row("new_cari", "warn", E1)]);
    expect(skipsTaxpayer(p.checks[0])).toBe(false);
    expect(shownStatus(p.checks[0], p)).toBe("warn");
    expect(canStartExport(p, false)).toBe(true);
  });

  it("yeniden aktar kutusu: daha önce aktarılan belge varsa ya da kutu seçiliyse görünür", () => {
    const none = pf([row("doc_count", "ok", E1)]);
    expect(offersResend(none, false)).toBe(false);
    expect(offersResend({ ...none, already_exported: 0 }, false)).toBe(false);
    expect(offersResend({ ...none, already_exported: 3 }, false)).toBe(true);
    // Seçiliyken sunucu sayıyı sıfırlar; kutu kaybolmaz, geri alınabilir.
    expect(offersResend({ ...none, already_exported: 0 }, true)).toBe(true);
    // Yeni sorgu yüklenirken (veri yok) seçili kutu yerinde kalır.
    expect(offersResend(null, true)).toBe(true);
    expect(offersResend(null, false)).toBe(false);
  });
});
