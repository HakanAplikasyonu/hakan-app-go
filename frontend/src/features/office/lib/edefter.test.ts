import { describe, expect, it } from "vitest";

import {
  chipTone,
  dayLabel,
  daysBetween,
  importCounts,
  isIncomplete,
  missingParts,
  shortPeriod,
  statusTone,
  yearOptions,
} from "./edefter";

describe("e-Defter yardımcıları", () => {
  it("durumun rengi", () => {
    expect(statusTone("complete")).toBe("ok");
    expect(statusTone("overdue")).toBe("danger");
    expect(statusTone("berat_waiting")).toBe("warn");
    expect(statusTone("missing")).toBe("warn");
    expect(statusTone("open")).toBe("info");
    expect(statusTone("not_expected")).toBe("neutral");
  });

  it("ay çipinin rengi: lejanttaki dört durum ayrı renkte", () => {
    expect(chipTone("complete")).toBe("ok");
    expect(chipTone("missing")).toBe("warn");
    expect(chipTone("berat_waiting")).toBe("info");
    expect(chipTone("overdue")).toBe("danger");
    expect(chipTone("open")).toBe("neutral");
    expect(chipTone("not_expected")).toBe("neutral");
  });

  it("eksik sayılan durumlar", () => {
    expect(isIncomplete({ status: "overdue" })).toBe(true);
    expect(isIncomplete({ status: "berat_waiting" })).toBe(true);
    expect(isIncomplete({ status: "complete" })).toBe(false);
    expect(isIncomplete({ status: "open" })).toBe(false);
  });

  it("kebir dosyası şart değil, kebir beratı şart", () => {
    expect(
      missingParts({ yevmiye: true, yevmiye_berat: true, kebir_berat: false }),
    ).toEqual(["kebir_berat"]);
    expect(
      missingParts({ yevmiye: false, yevmiye_berat: false, kebir_berat: true }),
    ).toEqual(["yevmiye", "yevmiye_berat"]);
  });

  it("tarih ve gün farkı", () => {
    expect(dayLabel("2026-05-14")).toBe("14.05.2026");
    expect(dayLabel(null)).toBe("—");
    expect(daysBetween("2026-05-10", "2026-05-14")).toBe(4);
    expect(daysBetween("2026-05-14", "2026-05-10")).toBe(-4);
  });

  it("kısa dönem adı", () => {
    expect(shortPeriod("2026-09", true, "tr")).toBe("3. Ç");
    expect(shortPeriod("2026-01", false, "tr").toLowerCase()).toContain("oca");
  });

  it("içe aktarma özeti ve yıl listesi", () => {
    expect(
      importCounts([
        { file_name: "a.xml", status: "created" },
        { file_name: "b.xml", status: "replayed" },
        { file_name: "c.xml", status: "rejected", reason: "vkn_mismatch" },
        { file_name: "d.xml", status: "created" },
      ]),
    ).toEqual({ created: 2, replayed: 1, rejected: 1 });
    expect(yearOptions(2026, 3)).toEqual([2026, 2025, 2024]);
  });
});
