import { describe, expect, it } from "vitest";

import { routes } from "@/config/routes";

import {
  checklistHref,
  panelTarget,
  parseFocus,
  reconciliationItemHref,
  relatedHref,
  taxReturnBackHref,
  taxReturnHref,
  warningRecordHref,
} from "./related-href";

const U = "0b5e2c1a-8f0e-4c3b-9d2a-1e2f3a4b5c6d";
const base = "/t/demo/engagements/e1";

describe("relatedHref", () => {
  it("fatura kendi detayına, diğerleri sekmede seçili", () => {
    expect(
      relatedHref("demo", "e1", { kind: "invoice", uuid: U, label: "" }),
    ).toBe(`${base}/invoices/${U}`);
    expect(
      relatedHref("demo", "e1", {
        kind: "bank_transaction",
        uuid: U,
        label: "",
      }),
    ).toBe(`${base}/bank?kayit=bank_transaction%3A${U}`);
    expect(
      relatedHref("demo", "e1", { kind: "journal_draft", uuid: U, label: "" }),
    ).toBe(`${base}/journals?kayit=journal_draft%3A${U}`);
  });

  it("kural Uyarılar sekmesinde koda süzülür; cari hesabın bağlantısı yok", () => {
    expect(
      relatedHref("demo", "e1", { kind: "rule", uuid: null, label: "VAT_X" }),
    ).toBe(`${base}/warnings?code=VAT_X`);
    expect(
      relatedHref("demo", "e1", {
        kind: "account",
        uuid: null,
        label: "120.01",
      }),
    ).toBeNull();
  });
});

describe("parseFocus", () => {
  it("geçerli değer", () => {
    expect(parseFocus(`warning:${U}`)).toEqual({ kind: "warning", uuid: U });
  });
  it("bilinmeyen tür ya da bozuk uuid", () => {
    expect(parseFocus(`rule:${U}`)).toBeNull();
    expect(parseFocus("invoice:x")).toBeNull();
    expect(parseFocus(null)).toBeNull();
  });
});

describe("reconciliationItemHref", () => {
  it("fark kalemi kaynağına; elle girilen kalemin bağlantısı yok", () => {
    expect(
      reconciliationItemHref("demo", "e1", { kind: "bank", id: U, label: "" }),
    ).toBe(`${base}/bank?kayit=bank_transaction%3A${U}`);
    expect(
      reconciliationItemHref("demo", "e1", {
        kind: "zreport",
        id: U,
        label: "",
      }),
    ).toBe(`${base}/z-reports?kayit=retail_sale%3A${U}`);
    expect(
      reconciliationItemHref("demo", "e1", {
        kind: "manual",
        id: U,
        label: "",
      }),
    ).toBeNull();
  });
});

describe("checklistHref", () => {
  it("madde kodu ilgili sekmeye", () => {
    expect(checklistHref("demo", "e1", "DRAFT_INVOICES")).toBe(
      `${base}/invoices`,
    );
    expect(checklistHref("demo", "e1", "OPEN_DOCUMENT_TASKS")).toBe(
      routes.tenant.engagementDocTasks("demo", "e1"),
    );
    expect(checklistHref("demo", "e1", "MISSING_COUNTERPARTY_VKN")).toBe(
      `${base}/invoices`,
    );
    expect(checklistHref("demo", "e1", "PENDING_EXPENSES")).toBe(
      `${base}/expenses`,
    );
    expect(checklistHref("demo", "e1", "PENDING_Z_REPORTS")).toBe(
      `${base}/z-reports`,
    );
    expect(checklistHref("demo", "e1", "SGK_ACCRUAL_MISMATCH")).toBe(
      `${base}/payroll`,
    );
    expect(checklistHref("demo", "e1", "NO_DATA")).toBeNull();
  });

  it("beyan ekranından gidince dönüş parametrelerini taşır", () => {
    expect(checklistHref("demo", "e1", "PAYROLL_ISSUES", "muhsgk")).toBe(
      `${base}/payroll?from=tax-returns&kind=muhsgk`,
    );
    // KDV1 varsayılan türdür: adrese yazılmaz.
    expect(checklistHref("demo", "e1", "DRAFT_INVOICES", "kdv1")).toBe(
      `${base}/invoices?from=tax-returns`,
    );
    expect(checklistHref("demo", "e1", "NO_DATA", "kdv1")).toBeNull();
  });
});

describe("taxReturnHref", () => {
  it("tür ve dönem adreste; KDV1 ve bilinmeyen tür yazılmaz", () => {
    expect(taxReturnHref("demo", "e1")).toBe(`${base}/tax-returns`);
    expect(taxReturnHref("demo", "e1", "kdv1")).toBe(`${base}/tax-returns`);
    expect(taxReturnHref("demo", "e1", "muhsgk")).toBe(
      `${base}/tax-returns?kind=muhsgk`,
    );
    expect(taxReturnHref("demo", "e1", "babs", "2026-10")).toBe(
      `${base}/tax-returns?kind=babs&period=2026-10`,
    );
    expect(taxReturnHref("demo", "e1", "kdv1", "2026-10")).toBe(
      `${base}/tax-returns?period=2026-10`,
    );
    expect(taxReturnHref("demo", "e1", "x", "2026-13")).toBe(
      `${base}/tax-returns`,
    );
  });
});

describe("taxReturnBackHref", () => {
  const params = (qs: string) => new URLSearchParams(qs);
  it("beyan ekranından gelinmediyse bağlantı yok", () => {
    expect(taxReturnBackHref("demo", "e1", params(""))).toBeNull();
    expect(taxReturnBackHref("demo", "e1", params("kind=muhsgk"))).toBeNull();
    expect(taxReturnBackHref("demo", "e1", params("from=home"))).toBeNull();
  });
  it("gelinen beyan türüne ve döneme geri döner", () => {
    expect(taxReturnBackHref("demo", "e1", params("from=tax-returns"))).toBe(
      `${base}/tax-returns`,
    );
    expect(
      taxReturnBackHref(
        "demo",
        "e1",
        params("from=tax-returns&kind=muhsgk&period=2026-10"),
      ),
    ).toBe(`${base}/tax-returns?kind=muhsgk&period=2026-10`);
  });
});

describe("warningRecordHref", () => {
  const w = (entity_type: string, entity_uuid: string | null = U) => ({
    engagement_uuid: "e1",
    entity_type,
    entity_uuid,
  });
  it("her kayıt türü kendi yerine açılır (#528)", () => {
    expect(warningRecordHref("demo", w("bank_transaction"))).toBe(
      `${base}/bank?kayit=bank_transaction%3A${U}`,
    );
    expect(warningRecordHref("demo", w("invoice_item"))).toBe(
      `${base}/invoices/${U}`,
    );
    expect(warningRecordHref("demo", w("receipt_capture"))).toMatch(
      /\/engagements\/e1\//,
    );
  });
  it("kaydı olmayan ya da bilinmeyen türde bağlantı yok", () => {
    expect(warningRecordHref("demo", w("period", null))).toBeNull();
    expect(warningRecordHref("demo", w("unknown"))).toBeNull();
  });
});

describe("panelTarget", () => {
  it("panelin gösterebildiği türler panelde açılır (#564)", () => {
    for (const kind of [
      "bank_transaction",
      "invoice",
      "retail_sale",
      "expense",
    ] as const)
      expect(panelTarget({ kind, uuid: U })).toEqual({ kind, uuid: U });
  });
  it("diğer türler ve kimliksiz kayıt bağlantı olarak kalır", () => {
    expect(panelTarget({ kind: "journal_draft", uuid: U })).toBeNull();
    expect(panelTarget({ kind: "warning", uuid: U })).toBeNull();
    expect(panelTarget({ kind: "rule", uuid: null })).toBeNull();
    expect(panelTarget({ kind: "invoice", uuid: null })).toBeNull();
  });
});
