/**
 * Excel görünümü of the Luca önizleme: the sheet the Luca driver writes
 * (columns, typed cells) shown like a spreadsheet. Pure helpers: column
 * letters, cell text, which cell an issue belongs to, what may be edited,
 * keyboard moves and the optimistic edit. The screen is luca-sheet-view.tsx.
 */
import type { components } from "@/generated/api";

import { formatAmount } from "./decimal";
import { ACCOUNT_CODE, type PreviewIssue } from "./luca-preview";

export type Sheet = components["schemas"]["JournalPreviewSheet"];
export type SheetRow = components["schemas"]["JournalSheetRow"];
export type SheetCell = components["schemas"]["JournalSheetCell"];
export type SheetColumn = components["schemas"]["JournalSheetColumn"];

/** A, B … Z, AA, AB … (0-based index). */
export function columnLetter(index: number): string {
  let n = index + 1;
  let out = "";
  while (n > 0) {
    const r = (n - 1) % 26;
    out = String.fromCharCode(65 + r) + out;
    n = Math.floor((n - 1) / 26);
  }
  return out;
}

/** "B5": the cell's address in its file. */
export function cellRef(col: number, fileRow: number): string {
  return `${columnLetter(col)}${fileRow}`;
}

/** "2026-10-15" → "15.10.2026" (Excel's dd.mm.yyyy). */
export function sheetDate(value: string): string {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value);
  return m ? `${m[3]}.${m[2]}.${m[1]}` : value;
}

/**
 * A number without a cell format (Miktar, #1160) in Turkish: decimal comma
 * with the decimals it has, no grouping ("2", "2,5", "0,125").
 */
export function plainNumber(value: string): string {
  if (!/^[-+]?\d+(\.\d+)?$/.test(value.trim())) return value;
  const [int, frac] = value.trim().split(".");
  const tail = (frac ?? "").replace(/0+$/, "");
  return tail ? `${int},${tail}` : (int ?? value);
}

/**
 * What the cell shows: text as is, an amount (0.00 format) in Turkish
 * format with two decimals, a plain number (Miktar) with the decimals it
 * has, a date as dd.mm.yyyy; "" for an empty cell.
 */
export function cellText(cell: SheetCell | null | undefined): string {
  if (!cell) return "";
  switch (cell.kind) {
    case "number":
      return cell.format ? formatAmount(cell.value) : plainNumber(cell.value);
    case "date":
      return sheetDate(cell.value);
  }
  return cell.value;
}

/** The raw value of the formula bar (a number unrounded, "1234.5"). */
export function cellRaw(cell: SheetCell | null | undefined): string {
  if (!cell) return "";
  return cell.kind === "date" ? sheetDate(cell.value) : cell.value;
}

/** The column an issue marks, by its code (falls back to the Fiş No). */
const ISSUE_COLUMNS: Record<PreviewIssue["code"], string[]> = {
  unknown_account: ["account"],
  parent_account: ["account"],
  cari_missing: ["account"],
  cari_conflict: ["account"],
  unbalanced: ["debit", "credit"],
  vat_mismatch: ["debit", "credit"],
  period_locked: ["entry_date"],
  missing_document: ["doc_no"],
  possible_duplicate: ["doc_no"],
  already_exported: ["entry_no"],
};

/** Issues of one cell: the row's issues that point at its column. */
export function cellIssues(
  row: SheetRow,
  columns: SheetColumn[],
  col: number,
): PreviewIssue[] {
  if (!row.issues.length) return [];
  const keys = new Set(columns.map((c) => c.key));
  const key = columns[col]?.key;
  return row.issues.filter((is) => {
    const targets = (ISSUE_COLUMNS[is.code] ?? []).filter((k) => keys.has(k));
    return targets.length ? targets.includes(key) : col === 0;
  });
}

/** Why a cell is locked; null = it may be edited. */
export type LockReason =
  "no_permission" | "column" | "approved" | "exported" | "locked";

export function lockReason(
  sheet: Pick<Sheet, "columns" | "editable_columns">,
  row: SheetRow,
  col: number,
  canEdit: boolean,
): LockReason | null {
  const key = sheet.columns[col]?.key;
  if (!key || !sheet.editable_columns.includes(key)) return "column";
  if (!canEdit) return "no_permission";
  if (row.status === "approved") return "approved";
  if (row.status === "exported") return "exported";
  if (!row.editable) return "locked";
  return null;
}

/** What an edit changes in the draft line. */
export type EditField = "account" | "description";

export function editField(key: string | undefined): EditField | null {
  if (key === "account") return "account";
  if (key === "description" || key === "description_source")
    return "description";
  return null;
}

/** The value the editor opens with (the line's own value, not the ETTN). */
export function editValue(row: SheetRow, field: EditField): string {
  return field === "account" ? row.account : row.description;
}

/** A typed value's problem, or null when it may be saved. */
export function validateEdit(
  field: EditField,
  value: string,
): "account_format" | "description_long" | "description_line" | null {
  const v = value.trim();
  if (field === "account")
    return ACCOUNT_CODE.test(v) ? null : "account_format";
  for (const ch of value) {
    const code = ch.charCodeAt(0);
    if (code < 32 || code === 127) return "description_line";
  }
  return [...v].length > 500 ? "description_long" : null;
}

/**
 * The row after an edit, before the server answers: the line's value and
 * the cell. A Detay Açıklama that adds the ETTN keeps its suffix.
 */
export function applyEdit(
  row: SheetRow,
  col: number,
  field: EditField,
  value: string,
): SheetRow {
  const v = value.trim();
  const cells = [...row.cells];
  const old = cells[col];
  let shown = v;
  if (field === "description" && old?.value && row.description) {
    if (old.value.startsWith(row.description))
      shown = `${v}${old.value.slice(row.description.length)}`.trim();
  }
  cells[col] = shown ? { kind: "text", value: shown } : null;
  return field === "account"
    ? { ...row, account: v, cells }
    : { ...row, description: v, cells };
}

export type Pos = { r: number; c: number };

export type MoveKey =
  | "ArrowUp"
  | "ArrowDown"
  | "ArrowLeft"
  | "ArrowRight"
  | "Tab"
  | "ShiftTab"
  | "Enter"
  | "PageUp"
  | "PageDown"
  | "Home"
  | "End"
  | "CtrlHome"
  | "CtrlEnd";

/** The active cell after a key; stays inside the sheet. Tab wraps rows. */
export function moveCell(
  p: Pos,
  key: MoveKey,
  rows: number,
  cols: number,
  page: number,
): Pos {
  if (rows <= 0 || cols <= 0) return { r: 0, c: 0 };
  const clampR = (r: number) => Math.min(rows - 1, Math.max(0, r));
  const clampC = (c: number) => Math.min(cols - 1, Math.max(0, c));
  const step = Math.max(1, page);
  switch (key) {
    case "ArrowUp":
      return { r: clampR(p.r - 1), c: p.c };
    case "ArrowDown":
    case "Enter":
      return { r: clampR(p.r + 1), c: p.c };
    case "ArrowLeft":
      return { r: p.r, c: clampC(p.c - 1) };
    case "ArrowRight":
      return { r: p.r, c: clampC(p.c + 1) };
    case "Tab":
      if (p.c < cols - 1) return { r: p.r, c: p.c + 1 };
      return p.r < rows - 1 ? { r: p.r + 1, c: 0 } : p;
    case "ShiftTab":
      if (p.c > 0) return { r: p.r, c: p.c - 1 };
      return p.r > 0 ? { r: p.r - 1, c: cols - 1 } : p;
    case "PageUp":
      return { r: clampR(p.r - step), c: p.c };
    case "PageDown":
      return { r: clampR(p.r + step), c: p.c };
    case "Home":
      return { r: p.r, c: 0 };
    case "End":
      return { r: p.r, c: cols - 1 };
    case "CtrlHome":
      return { r: 0, c: 0 };
    case "CtrlEnd":
      return { r: rows - 1, c: cols - 1 };
  }
}

/** Column width (px) by key; Luca's long texts get room. */
export function columnWidth(key: string): number {
  switch (key) {
    case "entry_no":
      return 76;
    case "entry_date":
    case "doc_date":
      return 96;
    case "account":
      return 124;
    case "entry_description":
      return 220;
    case "description":
    case "description_source":
      return 300;
    case "debit":
    case "credit":
    case "foreign_amount":
      return 124;
    case "doc_no":
    case "tax_id":
      return 132;
    case "quantity":
    case "exchange_rate":
    case "document_type":
    case "currency":
    case "entry_type":
      return 88;
  }
  return 140;
}

/** Numbers sit on the right, as in Excel. */
export function alignRight(cell: SheetCell | null | undefined): boolean {
  return cell?.kind === "number";
}
