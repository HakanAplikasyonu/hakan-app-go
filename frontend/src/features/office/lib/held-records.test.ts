import { describe, expect, it } from "vitest";

import office from "@/locales/tr/office.json";

import {
  heldFromExcel,
  heldFromReport,
  heldText,
  heldTotal,
} from "./held-records";

const dict: Record<string, Record<string, string>> = { office };

/** Gerçek Türkçe sözlükle t; {{x}} değişkenleri yerine konur. */
const t = (key: string, vars?: Record<string, string | number>) => {
  const [ns, ...rest] = key.split(".");
  const v = dict[ns]?.[rest.join(".")];
  if (v === undefined) return key;
  return v.replace(/\{\{(\w+)\}\}/g, (_, k) => String(vars?.[k] ?? ""));
};

describe("kilitli döneme düşen kayıtlar (#1130)", () => {
  it("senkron raporundan sayılar", () => {
    const c = heldFromReport({
      invoices_held: 0,
      expenses_held: 2,
      z_reports_held: 1,
      financial_held: 3,
      invoices_created: 9,
    });
    expect(c).toEqual({ invoices: 0, expenses: 2, z_reports: 1, financial: 3 });
    expect(heldTotal(c)).toBe(6);
    expect(heldText(c, t)).toBe(
      "2 masraf, 1 Z raporu, 3 finansal hareket kilitli dönem nedeniyle onaya düştü; değişiklik talebinde karar verilince yazılır.",
    );
  });

  it("bekleyen yoksa metin yok", () => {
    expect(heldText(heldFromReport(null), t)).toBeNull();
    expect(heldText(heldFromReport({ expenses_held: -1 }), t)).toBeNull();
  });

  it("Excel: veri türü kaydı söyler", () => {
    expect(heldFromExcel("expenses", 4)).toEqual({ expenses: 4 });
    expect(heldFromExcel("retail_sales", 1)).toEqual({ z_reports: 1 });
    expect(heldFromExcel("invoices", 2)).toEqual({ invoices: 2 });
    expect(heldText(heldFromExcel("retail_sales", 1), t)).toBe(
      "1 Z raporu kilitli dönem nedeniyle onaya düştü; değişiklik talebinde karar verilince yazılır.",
    );
    expect(heldText(heldFromExcel("expenses", undefined), t)).toBeNull();
  });
});
