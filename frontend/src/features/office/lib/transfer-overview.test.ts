import { describe, expect, it } from "vitest";

import { overviewRows } from "./transfer-overview";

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
    });
    expect(rows[0]).toMatchObject({ open: 1, sent: 1 });
    // Başka ayın aktarımı bu ayı etkilemez.
    expect(rows[1]).toMatchObject({ open: 1, sent: 0 });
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
