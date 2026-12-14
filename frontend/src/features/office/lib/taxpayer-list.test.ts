import { describe, expect, it } from "vitest";

import type { AgendaItem } from "./deadline-agenda";
import {
  attentionScore,
  foldTr,
  matchesTaxpayer,
  needsAttention,
  rowSignals,
} from "./taxpayer-list";

const atlas = {
  taxpayer_title: "Atlas Gıda Ticaret A.Ş.",
  taxpayer_tax_id: "9000000017",
};
const selin = {
  taxpayer_title: "Selin Yılmaz",
  taxpayer_tax_id: "10000000146",
};

describe("matchesTaxpayer", () => {
  it("boş arama hepsini getirir", () => {
    expect(matchesTaxpayer(atlas, "  ")).toBe(true);
  });
  it("VKN parçası", () => {
    expect(matchesTaxpayer(atlas, "900000")).toBe(true);
    expect(matchesTaxpayer(selin, "900000")).toBe(false);
  });
  it("Türkçe harf duyarsız unvan", () => {
    expect(foldTr("Gıda A.Ş.")).toBe("gida as");
    expect(matchesTaxpayer(atlas, "gida")).toBe(true);
    expect(matchesTaxpayer(selin, "YILMAZ")).toBe(true);
    expect(matchesTaxpayer(atlas, atlas.taxpayer_title)).toBe(true);
    expect(matchesTaxpayer(selin, atlas.taxpayer_title)).toBe(false);
  });
  it("sözcük başları ve kısa ad", () => {
    expect(matchesTaxpayer(atlas, "atl tic")).toBe(true);
    expect(matchesTaxpayer(atlas, "agt")).toBe(true);
    expect(matchesTaxpayer(selin, "sy")).toBe(true);
    expect(matchesTaxpayer(selin, "agt")).toBe(false);
  });
});

function agenda(
  daysLeft: number,
  status: AgendaItem["status"] = "not_started",
): AgendaItem {
  return {
    id: String(daysLeft),
    engagement: "a",
    taxpayer: "Atlas",
    taxId: "",
    kind: "kdv1",
    period: "2026-11",
    due: "2026-12-26",
    rolled: false,
    status,
    payable: null,
    daysLeft,
    group: "week",
    assignees: [],
  };
}

const cell = {
  open_blockers: 1,
  open_warnings: 4,
  open_change_requests: 0,
  missing_items: [{ requested: false }, { requested: true }],
};

describe("rowSignals", () => {
  it("sayılar ve en yakın açık son gün", () => {
    const s = rowSignals({
      cell,
      review: 3,
      attention: [
        { kind: "unreadable_receipt", count: 2 },
        { kind: "failed_transfer", count: 1 },
      ],
      deadlines: [agenda(5), agenda(2), agenda(-1, "filed"), agenda(20)],
    });
    expect(s).toEqual({
      blockers: 1,
      warnings: 3,
      changeRequests: 0,
      missing: 1,
      review: 3,
      unreadable: 2,
      failedTransfers: 1,
      deadline: { kind: "kdv1", period: "2026-11", daysLeft: 2 },
    });
    expect(needsAttention(s)).toBe(true);
  });

  it("yalnız onay bekleyen dikkat istemez ama sırada öne geçer", () => {
    const calm = rowSignals({ cell: undefined, review: 5 });
    expect(needsAttention(calm)).toBe(false);
    expect(attentionScore(calm)).toBeGreaterThan(
      attentionScore(rowSignals({ cell: undefined })),
    );
  });

  it("geçen son gün engelden önce", () => {
    const late = rowSignals({ cell: undefined, deadlines: [agenda(-2)] });
    const blocked = rowSignals({ cell });
    expect(attentionScore(late)).toBeGreaterThan(attentionScore(blocked));
  });
});
