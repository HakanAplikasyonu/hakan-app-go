import { describe, expect, it } from "vitest";

import {
  applyEdit,
  cellIssues,
  cellRaw,
  cellRef,
  cellText,
  columnLetter,
  editField,
  editValue,
  lockReason,
  moveCell,
  plainNumber,
  validateEdit,
  type Sheet,
  type SheetRow,
} from "./luca-sheet";

const columns = [
  { key: "entry_no", header: "Fiş No" },
  { key: "entry_date", header: "Fiş Tarihi" },
  { key: "account", header: "Hesap Kodu" },
  { key: "description_source", header: "Detay Açıklama" },
  { key: "debit", header: "Borç" },
  { key: "credit", header: "Alacak" },
];

const sheet: Pick<Sheet, "columns" | "editable_columns"> = {
  columns,
  editable_columns: ["account", "description_source"],
};

const row = (extra: Partial<SheetRow> = {}): SheetRow => ({
  file: 0,
  row: 2,
  draft: "00000000-0000-0000-0000-000000000001",
  entry_no: "1",
  line_no: 1,
  status: "draft",
  editable: true,
  cells: [
    { kind: "text", value: "1" },
    { kind: "date", value: "2026-10-15", format: "dd.mm.yyyy" },
    { kind: "text", value: "770.01" },
    { kind: "text", value: "test gider ETTN:test-ettn" },
    { kind: "number", value: "1234.5", format: "0.00" },
    null,
  ],
  account: "770.01",
  description: "test gider",
  issues: [],
  ...extra,
});

describe("columnLetter / cellRef", () => {
  it("names columns like Excel", () => {
    expect([0, 1, 25, 26, 27, 51, 52, 701, 702].map(columnLetter)).toEqual([
      "A",
      "B",
      "Z",
      "AA",
      "AB",
      "AZ",
      "BA",
      "ZZ",
      "AAA",
    ]);
    expect(cellRef(2, 5)).toBe("C5");
  });
});

describe("cellText", () => {
  it("shows numbers in Turkish format, dates as dd.mm.yyyy, empty as blank", () => {
    const r = row();
    expect(cellText(r.cells[4])).toBe("1.234,50");
    expect(cellText(r.cells[1])).toBe("15.10.2026");
    expect(cellText(r.cells[5])).toBe("");
    expect(cellText(r.cells[2])).toBe("770.01");
    expect(cellRaw(r.cells[4])).toBe("1234.5");
  });

  it("shows Miktar (a number without format) with its own decimals (#1160)", () => {
    expect(cellText({ kind: "number", value: "1" })).toBe("1");
    expect(cellText({ kind: "number", value: "2.5" })).toBe("2,5");
    expect(cellText({ kind: "number", value: "0.1250" })).toBe("0,125");
    expect(cellText({ kind: "number", value: "3.00" })).toBe("3");
    expect(plainNumber("abc")).toBe("abc");
  });
});

describe("cellIssues", () => {
  it("puts each check on its column", () => {
    const r = row({
      issues: [
        { code: "unknown_account", blocking: false, line_no: 1 },
        { code: "unbalanced", blocking: true },
        { code: "already_exported", blocking: false },
        { code: "missing_document", blocking: false },
      ],
    });
    expect(cellIssues(r, columns, 2).map((i) => i.code)).toEqual([
      "unknown_account",
    ]);
    expect(cellIssues(r, columns, 4).map((i) => i.code)).toEqual([
      "unbalanced",
    ]);
    expect(cellIssues(r, columns, 5).map((i) => i.code)).toEqual([
      "unbalanced",
    ]);
    // No Evrak No column: the check falls back to the first column.
    expect(cellIssues(r, columns, 0).map((i) => i.code)).toEqual([
      "already_exported",
      "missing_document",
    ]);
    expect(cellIssues(r, columns, 3)).toEqual([]);
  });
});

describe("lockReason", () => {
  it("opens only the account and description of a draft", () => {
    expect(lockReason(sheet, row(), 2, true)).toBeNull();
    expect(lockReason(sheet, row(), 3, true)).toBeNull();
    expect(lockReason(sheet, row(), 4, true)).toBe("column");
    expect(lockReason(sheet, row(), 2, false)).toBe("no_permission");
    expect(
      lockReason(sheet, row({ status: "approved", editable: false }), 2, true),
    ).toBe("approved");
    expect(lockReason(sheet, row({ editable: false }), 2, true)).toBe("locked");
  });
});

describe("editing", () => {
  it("opens with the line's own value and validates", () => {
    expect(editField("account")).toBe("account");
    expect(editField("description_source")).toBe("description");
    expect(editField("debit")).toBeNull();
    expect(editValue(row(), "description")).toBe("test gider");
    expect(validateEdit("account", "770.02")).toBeNull();
    expect(validateEdit("account", "yedi")).toBe("account_format");
    expect(validateEdit("description", "iki\nsatır")).toBe("description_line");
    expect(validateEdit("description", "a".repeat(501))).toBe(
      "description_long",
    );
  });

  it("shows the edit at once, keeping the ETTN suffix", () => {
    const a = applyEdit(row(), 2, "account", " 770.02 ");
    expect(a.account).toBe("770.02");
    expect(a.cells[2]).toEqual({ kind: "text", value: "770.02" });
    const d = applyEdit(row(), 3, "description", "yeni açıklama");
    expect(d.description).toBe("yeni açıklama");
    expect(d.cells[3]?.value).toBe("yeni açıklama ETTN:test-ettn");
    // The original row is not changed.
    expect(row().cells[2]?.value).toBe("770.01");
  });
});

describe("moveCell", () => {
  const p = { r: 1, c: 1 };
  it("moves with arrows and stays inside", () => {
    expect(moveCell(p, "ArrowUp", 3, 6, 10)).toEqual({ r: 0, c: 1 });
    expect(moveCell({ r: 0, c: 0 }, "ArrowUp", 3, 6, 10)).toEqual({
      r: 0,
      c: 0,
    });
    expect(moveCell(p, "ArrowRight", 3, 6, 10)).toEqual({ r: 1, c: 2 });
    expect(moveCell({ r: 2, c: 5 }, "ArrowDown", 3, 6, 10)).toEqual({
      r: 2,
      c: 5,
    });
    expect(moveCell(p, "Enter", 3, 6, 10)).toEqual({ r: 2, c: 1 });
    expect(moveCell(p, "PageDown", 30, 6, 10)).toEqual({ r: 11, c: 1 });
    expect(moveCell(p, "CtrlEnd", 30, 6, 10)).toEqual({ r: 29, c: 5 });
  });
  it("wraps Tab and Shift+Tab across rows", () => {
    expect(moveCell({ r: 0, c: 5 }, "Tab", 3, 6, 10)).toEqual({ r: 1, c: 0 });
    expect(moveCell({ r: 1, c: 0 }, "ShiftTab", 3, 6, 10)).toEqual({
      r: 0,
      c: 5,
    });
    expect(moveCell({ r: 2, c: 5 }, "Tab", 3, 6, 10)).toEqual({ r: 2, c: 5 });
  });
});
