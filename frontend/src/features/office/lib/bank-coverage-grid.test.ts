import { describe, expect, it } from "vitest";

import {
  cellsFor,
  coverageCounts,
  shortMonth,
  type BankCoverageRow,
} from "./bank-coverage-grid";

const row: BankCoverageRow = {
  engagement_uuid: "11111111-2222-4333-8444-555555555555",
  taxpayer_title: "Örnek Ticaret",
  months: [
    { period: "2026-09", status: "no_account", expected: 0, missing: 0 },
    { period: "2026-10", status: "missing", expected: 2, missing: 1 },
    { period: "2026-11", status: "received", expected: 2, missing: 0 },
  ],
};

describe("cellsFor", () => {
  it("lines the months up under the periods", () => {
    const cells = cellsFor(row, ["2026-08", "2026-09", "2026-10", "2026-11"]);
    expect(cells.map((c) => c?.status ?? null)).toEqual([
      null,
      "no_account",
      "missing",
      "received",
    ]);
  });
});

describe("coverageCounts", () => {
  it("counts the cells of a page by status", () => {
    expect(coverageCounts([row, row])).toEqual({
      received: 2,
      missing: 2,
      no_account: 2,
    });
    expect(coverageCounts([])).toEqual({
      received: 0,
      missing: 0,
      no_account: 0,
    });
  });
});

describe("shortMonth", () => {
  it("formats a period in the locale", () => {
    expect(shortMonth("2026-10", "en")).toMatch(/Oct/);
    expect(shortMonth("2026-10", "tr")).toMatch(/Eki/);
    expect(shortMonth("bad", "tr")).toBe("bad");
  });
});
