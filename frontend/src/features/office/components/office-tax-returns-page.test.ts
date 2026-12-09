import { describe, expect, it } from "vitest";

import { daysLeft, taxReturnsSheet } from "./office-tax-returns-page";

describe("daysLeft", () => {
  const today = new Date("2026-11-20T12:30:00Z"); // 20 Kasım 2026, öğleden sonra
  it("son güne kalan gün", () => {
    expect(daysLeft("2026-11-30", today)).toBe(10);
    expect(daysLeft("2026-11-20", today)).toBe(0);
    expect(daysLeft("2026-11-18", today)).toBe(-2);
  });

  it("gün ofis saatiyle (Europe/Istanbul) döner, tarayıcınınkiyle değil", () => {
    // UTC 22:30 = İstanbul'da ertesi gün 01:30.
    const night = new Date("2026-11-20T22:30:00Z");
    expect(daysLeft("2026-11-21", night)).toBe(0);
    expect(daysLeft("2026-11-20", night)).toBe(-1);
  });
});

describe("taxReturnsSheet", () => {
  const t = (key: string, vars?: Record<string, string | number>) =>
    vars ? `${key}(${Object.values(vars).join(",")})` : key;
  const row = {
    engagement_uuid: "e1",
    taxpayer_title: "Atlas Gıda",
    taxpayer_tax_id: "9000000017",
    cells: [],
    cell: {
      period: "2026-10",
      returns: [
        {
          kind: "kdv1",
          status: "filed",
          payable_amount: "1234.50",
          filed_on: "2026-11-26",
        },
        {
          kind: "muhsgk",
          status: "draft",
          payable_amount: "99.00",
          filed_on: null,
        },
      ],
      open_blockers: 2,
      open_document_tasks: 1,
      submitted_documents: 0,
      missing_bank_statements: ["Ziraat TL"],
      pending: { bank_transactions: 9, expenses: 0, retail_sales: 8 },
    },
  } as unknown as Parameters<typeof taxReturnsSheet>[0][number];

  it("başlık ve satır: durum, ödenecek (sayı), belgeler, engeller", () => {
    const [head, line] = taxReturnsSheet([row], t, ["muhsgk", "babs"]);
    expect(head).toHaveLength(2 + 3 * 2 + 2);
    expect(line).toEqual([
      "Atlas Gıda",
      "9000000017",
      "office.tax_returns.status_filed",
      1234.5,
      "office.tax_returns.status_draft (office.tax_returns.office.late)",
      "",
      // Ba/Bs kaydı hiç yok: yükümlülük bilinmiyor, "gecikti" denmez.
      "office.tax_returns.office.no_record",
      "",
      "office.tax_returns.office.statement_missing(Ziraat TL); office.tax_returns.office.documents_open(1)",
      "office.tax_returns.office.blockers(2); office.tax_returns.office.pending_bank(9); office.tax_returns.office.pending_retail(8)",
    ]);
  });

  it("verdiği türde gecikme yazar, vermediği türü ayırır (#1145)", () => {
    const filer = {
      ...row,
      return_kinds: [
        { kind: "kdv1", first_period: "2026-01" },
        { kind: "babs", first_period: "2026-01" },
      ],
      cell: { ...row.cell!, returns: [] },
    } as typeof row;
    const [, line] = taxReturnsSheet([filer], t, ["kdv1", "muhsgk", "babs"]);
    expect(line.slice(2, 8)).toEqual([
      "office.tax_returns.office.not_started (office.tax_returns.office.late)",
      "",
      "office.tax_returns.office.untracked",
      "",
      "office.tax_returns.office.not_started (office.tax_returns.office.late)",
      "",
    ]);
  });
});
