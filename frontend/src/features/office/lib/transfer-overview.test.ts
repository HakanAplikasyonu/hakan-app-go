import { describe, expect, it } from "vitest";

import { overviewCells, overviewRows } from "./transfer-overview";

const tp = (engagement: string, title: string, ledger = "bilanco") => ({
  engagement_uuid: engagement,
  taxpayer_title: title,
  taxpayer_tax_id: `${engagement}00`,
  ledger_type: ledger,
});

const task = (
  engagement: string,
  kinds: string[],
  status: string,
  period = "2026-11",
) => ({
  kind: "luca_bulk_export",
  engagement_uuid: engagement,
  period,
  kinds,
  status,
  created_at: "2026-12-01T10:00:00Z",
  finished_at: status === "done" ? "2026-12-02T10:00:00Z" : null,
});

describe("overviewRows", () => {
  it("shows each kind's state per taxpayer for the month", () => {
    const rows = overviewRows(
      [tp("b", "Beta"), tp("a", "Alfa"), tp("c", "Gama", "isletme")],
      [
        task("a", ["expenses"], "running"),
        task("a", ["bank"], "done"),
        task("b", ["z"], "queued"),
        task("b", ["bank"], "done", "2026-10"),
      ],
      "2026-11",
    );
    // İşletme defterli mükellef listelenmez; unvan sırası.
    expect(rows.map((r) => r.engagement)).toEqual(["a", "b"]);
    const a = Object.fromEntries(rows[0].states.map((s) => [s.kind, s.state]));
    expect(a).toEqual({
      incoming_invoices: "none",
      outgoing_invoices: "none",
      expenses: "running",
      z: "none",
      bank: "sent",
      journals: "none",
    });
    expect(rows[0]).toMatchObject({ open: 1, sent: 1 });
    // Başka ayın aktarımı bu ayı etkilemez.
    expect(rows[1]).toMatchObject({ open: 1, sent: 0 });
  });

  it("uses the month's vouchers: waiting, partly and fully sent", () => {
    const cells = overviewCells(
      [task("a", ["z"], "queued")],
      [
        {
          engagement_uuid: "a",
          kind: "purchase_invoice",
          total: 3,
          exported: 0,
        },
        { engagement_uuid: "a", kind: "sales_invoice", total: 4, exported: 1 },
        { engagement_uuid: "a", kind: "expense", total: 2, exported: 2 },
        { engagement_uuid: "a", kind: "z_report", total: 5, exported: 0 },
        { engagement_uuid: "a", kind: "other", total: 1, exported: 0 },
      ],
      "2026-11",
    );
    const by = Object.fromEntries(cells.map((c) => [c.kind, c]));
    expect(by.incoming_invoices).toMatchObject({
      state: "waiting",
      total: 3,
      waiting: 3,
    });
    expect(by.outgoing_invoices).toMatchObject({
      state: "partial",
      exported: 1,
      waiting: 3,
    });
    expect(by.expenses).toMatchObject({ state: "sent", total: 2 });
    // Yardımcının açık aktarımı fişlerin durumundan önce gelir.
    expect(by.z).toMatchObject({ state: "open", total: 5 });
    expect(by.bank).toMatchObject({ state: "none", total: 0 });
    expect(by.journals).toMatchObject({ state: "waiting", total: 1 });
  });

  it("never says not sent for a kind the helper sent", () => {
    const [row] = overviewRows(
      [tp("a", "Alfa")],
      [task("a", ["bank"], "done")],
      "2026-11",
      "",
      [{ engagement_uuid: "a", kind: "bank", total: 2, exported: 0 }],
    );
    const bank = row.states.find((s) => s.kind === "bank");
    expect(bank).toMatchObject({ state: "sent", total: 2 });
    expect(row.waiting).toBe(0);
  });

  it("searches by title and tax id", () => {
    const list = [tp("a", "Alfa"), tp("b", "Beta")];
    expect(
      overviewRows(list, [], "2026-11", "bet").map((r) => r.engagement),
    ).toEqual(["b"]);
    expect(
      overviewRows(list, [], "2026-11", "a0").map((r) => r.engagement),
    ).toEqual(["a"]);
  });
});
