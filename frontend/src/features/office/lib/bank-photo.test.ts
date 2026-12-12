import { describe, expect, it } from "vitest";

import {
  balanceBreakOf,
  columnCount,
  movePage,
  PHOTO_TABLE_KIND,
  photoTableFile,
  setCell,
  trAmount,
  trDate,
} from "./bank-photo";

// Uydurma sayfalar (#1167).
const pages = [
  [
    ["Tarih", "Açıklama", "Tutar", "Bakiye"],
    ["01.10.2026", "EFT GELEN", "500,00", "1.500,00"],
  ],
  [
    ["Tarih", "Açıklama", "Tutar", "Bakiye"],
    ["02.10.2026", "KIRA", "-200,00"],
  ],
];

describe("bank photo review", () => {
  it("writes the reviewed pages as a statement file", async () => {
    const f = photoTableFile(pages);
    expect(f.name).toBe("ekstre-foto.json");
    expect(f.type).toBe("application/json");
    const doc = JSON.parse(await f.text());
    expect(doc.kind).toBe(PHOTO_TABLE_KIND);
    expect(doc.pages).toEqual(pages);
  });

  it("edits a cell without touching the input", () => {
    const next = setCell(pages, 1, 1, 3, "1.300,00");
    expect(next[1][1]).toEqual(["02.10.2026", "KIRA", "-200,00", "1.300,00"]);
    expect(pages[1][1]).toHaveLength(3);
    expect(next[0]).toBe(pages[0]);
    expect(columnCount(next[1])).toBe(4);
    expect(columnCount([])).toBe(0);
  });

  it("moves pages within bounds", () => {
    expect(movePage(pages, 0, 1)[0]).toBe(pages[1]);
    expect(movePage(pages, 0, -1)).toBe(pages);
    expect(movePage(pages, 1, 1)).toBe(pages);
  });

  it("reads the balance break details", () => {
    const b = balanceBreakOf([
      {
        field: "check",
        message: "RUNNING_BALANCE_BREAK",
        code: "BALANCE_BREAK",
      },
      { field: "page", message: "2", code: "BALANCE_BREAK" },
      { field: "row", message: "3", code: "BALANCE_BREAK" },
      { field: "expected", message: "1220.00", code: "BALANCE_BREAK" },
      { field: "actual", message: "1250.00", code: "BALANCE_BREAK" },
      { field: "iban", message: "x", code: "ADD_ACCOUNT" },
    ]);
    expect(b).toMatchObject({
      check: "RUNNING_BALANCE_BREAK",
      page: 2,
      row: 3,
      expected: "1220.00",
      actual: "1250.00",
      date: "",
    });
    expect(balanceBreakOf([{ field: "iban", code: "ADD_ACCOUNT" }])).toBeNull();
    expect(balanceBreakOf(undefined)).toBeNull();
  });

  it("formats dates and amounts the Turkish way", () => {
    expect(trDate("2026-10-03")).toBe("03.10.2026");
    expect(trDate("bilinmiyor")).toBe("bilinmiyor");
    expect(trAmount("1250.5")).toBe("1.250,50");
    expect(trAmount("")).toBe("");
    expect(trAmount("x")).toBe("x");
  });
});
