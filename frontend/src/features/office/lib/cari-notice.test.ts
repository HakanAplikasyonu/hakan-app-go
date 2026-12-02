import { describe, expect, it } from "vitest";

import { cariNoticeLine, cariNoticeManyTaxpayers } from "./cari-notice";

const doc = (over: Partial<Parameters<typeof cariNoticeLine>[0]> = {}) => ({
  taxpayer_title: "ORNEK FIRMA",
  document_no: "ORN2026000000001",
  date: "2026-10-05",
  counterparty: "Tedarikçi A",
  ...over,
});

describe("cariNoticeLine", () => {
  it("belge no, tarih ve karşı tarafı yazar", () => {
    expect(cariNoticeLine(doc(), false)).toBe("ORN2026000000001 · 2026-10-05 · Tedarikçi A");
  });
  it("birden çok mükellefte mükellef adı başa gelir", () => {
    expect(cariNoticeLine(doc(), true)).toBe("ORNEK FIRMA: ORN2026000000001 · 2026-10-05 · Tedarikçi A");
  });
  it("eksik alanları atlar", () => {
    expect(cariNoticeLine(doc({ document_no: "", date: "", counterparty: "" }), false)).toBe("—");
  });
});

describe("cariNoticeManyTaxpayers", () => {
  it("tek mükellefte false", () => {
    expect(cariNoticeManyTaxpayers([doc(), doc({ document_no: "2" })])).toBe(false);
  });
  it("iki mükellefte true", () => {
    expect(cariNoticeManyTaxpayers([doc(), doc({ taxpayer_title: "DIGER FIRMA" })])).toBe(true);
  });
});
