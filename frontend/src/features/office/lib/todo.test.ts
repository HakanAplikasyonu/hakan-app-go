import { describe, expect, it } from "vitest";

import type { PeriodMatrixRow } from "../services/periods.service";
import { todoRows, todoSeverity, todoTotals } from "./todo";

const row = (
  engagement: string,
  title: string,
  cell: Record<string, unknown>,
  ledger = "bilanco",
): PeriodMatrixRow =>
  ({
    engagement_uuid: engagement,
    taxpayer_title: title,
    taxpayer_tax_id: "",
    ledger_type: ledger,
    cells: [
      { period: "2026-10", open_warnings: 9, open_blockers: 9 },
      { period: "2026-11", ...cell },
    ],
  }) as unknown as PeriodMatrixRow;

describe("todoRows", () => {
  it("counts the month's work per taxpayer, blockers first", () => {
    const rows = todoRows(
      [
        row("a", "Alfa", { open_warnings: 1, open_blockers: 0 }),
        row("b", "Beta", {
          open_warnings: 2,
          open_blockers: 1,
          pending: { bank_transactions: 1, expenses: 2, retail_sales: 0 },
          missing_documents: 1,
        }),
        row("c", "Gama", { open_warnings: 0, open_blockers: 0 }),
        row("d", "Delta", { open_warnings: 0 }, "isletme"),
      ],
      [
        { engagement_uuid: "a", total: 4 },
        { engagement_uuid: "d", total: 1 },
        { engagement_uuid: "x", total: 2 },
      ],
      "2026-11",
    );
    expect(rows.map((r) => r.engagement)).toEqual(["b", "a", "x", "d"]);
    expect(rows[0]).toMatchObject({
      review: 0,
      warnings: 2,
      blockers: 1,
      pending: 3,
      missing: 1,
      total: 6,
    });
    expect(rows[1]).toMatchObject({ review: 4, warnings: 1, total: 5 });
    expect(rows[3].singleEntry).toBe(true);
    expect(rows[0].singleEntry).toBe(false);
  });

  it("orders by severity: blocker, warning, suggestion, unprocessed", () => {
    const rows = todoRows(
      [
        row("p", "Pending", {
          pending: { bank_transactions: 9, expenses: 0, retail_sales: 0 },
        }),
        row("r", "Review", {}),
        row("w1", "Warn small", { open_warnings: 1 }),
        row("w2", "Warn big", { open_warnings: 3 }),
        row("b", "Block", { open_warnings: 1, open_blockers: 1 }),
      ],
      [{ engagement_uuid: "r", total: 20 }],
      "2026-11",
    );
    expect(rows.map((r) => r.engagement)).toEqual(["b", "w2", "w1", "r", "p"]);
    expect(rows.map((r) => r.severity)).toEqual([
      "blocker",
      "warning",
      "warning",
      "review",
      "pending",
    ]);
  });

  it("names the heaviest work of a row", () => {
    expect(todoSeverity({ blockers: 0, warnings: 0, review: 0 })).toBe(
      "pending",
    );
    expect(todoSeverity({ blockers: 0, warnings: 0, review: 2 })).toBe(
      "review",
    );
    expect(todoSeverity({ blockers: 1, warnings: 1, review: 2 })).toBe(
      "blocker",
    );
  });

  it("totals the list", () => {
    const rows = todoRows(
      [row("a", "Alfa", { open_warnings: 2, open_blockers: 1 })],
      [{ engagement_uuid: "a", total: 3 }],
      "2026-11",
    );
    expect(todoTotals(rows)).toEqual({
      taxpayers: 1,
      review: 3,
      warnings: 2,
      blockers: 1,
    });
  });
});
