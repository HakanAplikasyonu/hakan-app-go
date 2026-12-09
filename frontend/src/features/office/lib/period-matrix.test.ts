import { describe, expect, it } from "vitest";

import type { PeriodMatrix } from "../services/periods.service";

import {
  directoryFromRows,
  lastPeriods,
  matrixPageOffsets,
  sliceMatrix,
} from "./period-matrix";

type Row = PeriodMatrix["items"][number];

const row = (uuid: string, title: string, periods: string[]) =>
  ({
    engagement_uuid: uuid,
    taxpayer_uuid: `t-${uuid}`,
    taxpayer_title: title,
    taxpayer_tax_id: `vkn-${uuid}`,
    cells: periods.map((period) => ({ period, open_blockers: 0 })),
  }) as unknown as Row;

const periods = ["2026-07", "2026-08", "2026-09"];
const matrix = {
  periods,
  deadlines: periods.map((p) => ({
    period: p,
    kind: "kdv1",
    due_date: `${p}-28`,
  })),
  items: [row("b", "Zeytin Ltd", periods), row("a", "Çınar A.Ş.", periods)],
  total: 2,
  limit: 2,
  offset: 0,
} as unknown as PeriodMatrix;

describe("matrixPageOffsets", () => {
  it("lists the pages after the first", () => {
    expect(matrixPageOffsets(250, 100)).toEqual([100, 200]);
  });
  it("is empty when one page holds everything", () => {
    expect(matrixPageOffsets(100, 100)).toEqual([]);
    expect(matrixPageOffsets(0, 100)).toEqual([]);
  });
  it("guards against a zero page size", () => {
    expect(matrixPageOffsets(10, 0)).toEqual([]);
  });
});

describe("sliceMatrix", () => {
  it("keeps only the given periods in periods, deadlines and cells", () => {
    const one = sliceMatrix(matrix, ["2026-08"]);
    expect(one.periods).toEqual(["2026-08"]);
    expect(one.deadlines.map((d) => d.period)).toEqual(["2026-08"]);
    expect(one.items.map((r) => r.cells.map((c) => c.period))).toEqual([
      ["2026-08"],
      ["2026-08"],
    ]);
    expect(one.total).toBe(2);
  });
  it("does not change the source matrix", () => {
    sliceMatrix(matrix, ["2026-08"]);
    expect(matrix.items[0].cells).toHaveLength(3);
  });
});

describe("lastPeriods", () => {
  it("keeps the newest n periods in their order", () => {
    const two = lastPeriods(matrix, 2);
    expect(two.periods).toEqual(["2026-08", "2026-09"]);
    expect(two.items[0].cells.map((c) => c.period)).toEqual([
      "2026-08",
      "2026-09",
    ]);
  });
  it("returns the same matrix when n covers every period", () => {
    expect(lastPeriods(matrix, 6)).toBe(matrix);
  });
});

describe("directoryFromRows", () => {
  it("maps engagements to taxpayers and sorts by Turkish title", () => {
    const d = directoryFromRows(matrix.items);
    expect(d.entries.get("a")).toEqual({
      engagementUuid: "a",
      taxpayerUuid: "t-a",
      title: "Çınar A.Ş.",
      taxId: "vkn-a",
    });
    expect(d.list.map((e) => e.title)).toEqual(["Çınar A.Ş.", "Zeytin Ltd"]);
  });
});
