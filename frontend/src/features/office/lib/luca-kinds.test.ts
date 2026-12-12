import { describe, expect, it } from "vitest";

import {
  isOpenState,
  monthKindStates,
  orderKinds,
  readKinds,
  rememberedKinds,
  rememberedPageKinds,
  rememberKinds,
  rememberPageKinds,
  type KindStore,
  type MonthTaskLike,
} from "./luca-kinds";

function memoryStore(): KindStore & { data: Map<string, string> } {
  const data = new Map<string, string>();
  return {
    data,
    getItem: (k) => data.get(k) ?? null,
    setItem: (k, v) => void data.set(k, v),
  };
}

const DEFAULT = [
  "bank",
  "z",
  "incoming_invoices",
  "outgoing_invoices",
  "expenses",
] as const;

describe("orderKinds", () => {
  it("keeps upload order, drops repeats and unknown kinds", () => {
    expect(orderKinds(["expenses", "bank", "bank", "sales"])).toEqual([
      "bank",
      "expenses",
    ]);
  });
  it("keeps only the allowed kinds", () => {
    expect(
      orderKinds(
        ["bank", "outgoing_invoices"],
        ["incoming_invoices", "outgoing_invoices"],
      ),
    ).toEqual(["outgoing_invoices"]);
  });
});

describe("remembered kinds", () => {
  it("falls back to the default without a stored choice", () => {
    expect(rememberedKinds(memoryStore(), "ofis", [], DEFAULT)).toEqual([
      ...DEFAULT,
    ]);
    expect(rememberedKinds(null, "ofis", ["e1"], DEFAULT)).toEqual([
      ...DEFAULT,
    ]);
  });

  it("remembers a single kind per taxpayer and for the office", () => {
    const s = memoryStore();
    rememberKinds(s, "Ofis", ["e1"], ["outgoing_invoices"]);
    rememberKinds(s, "ofis", ["e2"], ["bank", "z"]);
    // Mükellefin kendi son seçimi önce gelir.
    expect(rememberedKinds(s, "ofis", ["e1"], DEFAULT)).toEqual([
      "outgoing_invoices",
    ]);
    expect(rememberedKinds(s, "ofis", ["e2"], DEFAULT)).toEqual(["bank", "z"]);
    // Seçimi olmayan mükellef ve çoklu seçim: ofisin son seçimi.
    expect(rememberedKinds(s, "ofis", ["e3"], DEFAULT)).toEqual(["bank", "z"]);
    expect(rememberedKinds(s, "ofis", ["e1", "e2"], DEFAULT)).toEqual([
      "bank",
      "z",
    ]);
  });

  it("ignores a broken or empty stored value", () => {
    const s = memoryStore();
    s.data.set("office.luca.kinds:ofis:office", "{not json");
    expect(readKinds(s, "ofis", "office")).toBeNull();
    s.data.set("office.luca.kinds:ofis:office", JSON.stringify(["payroll"]));
    expect(rememberedKinds(s, "ofis", [], DEFAULT)).toEqual([...DEFAULT]);
    rememberKinds(s, "ofis", [], []);
    expect(s.data.get("office.luca.kinds:ofis:office")).toBe(
      JSON.stringify(["payroll"]),
    );
  });

  it("keeps a page's choice apart from the main window", () => {
    const s = memoryStore();
    expect(rememberedPageKinds(s, "ofis", "invoices", "e1")).toEqual([
      "incoming_invoices",
      "outgoing_invoices",
    ]);
    rememberPageKinds(s, "ofis", "invoices", "e1", [
      "incoming_invoices",
      "bank",
    ]);
    expect(rememberedPageKinds(s, "ofis", "invoices", "e1")).toEqual([
      "incoming_invoices",
    ]);
    expect(rememberedPageKinds(s, "ofis", "invoices", "e2")).toEqual([
      "incoming_invoices",
      "outgoing_invoices",
    ]);
    expect(rememberedKinds(s, "ofis", ["e1"], DEFAULT)).toEqual([...DEFAULT]);
  });

  it("sends the e-Müstahsil makbuzlar with the purchase invoices", () => {
    const s = memoryStore();
    expect(rememberedPageKinds(s, "ofis", "mustahsil", "e1")).toEqual([
      "incoming_invoices",
    ]);
    rememberPageKinds(s, "ofis", "mustahsil", "e1", [
      "outgoing_invoices",
      "incoming_invoices",
    ]);
    expect(rememberedPageKinds(s, "ofis", "mustahsil", "e1")).toEqual([
      "incoming_invoices",
    ]);
  });
});

describe("monthKindStates", () => {
  const task = (over: Partial<MonthTaskLike>): MonthTaskLike => ({
    kind: "luca_bulk_export",
    period: "2026-11",
    kinds: ["incoming_invoices"],
    status: "done",
    created_at: "2026-12-01T09:00:00Z",
    finished_at: "2026-12-01T09:30:00Z",
    summary: [{ kind: "incoming_invoices", sent: 3, cut: 3, unknown: 0 }],
    ...over,
  });

  it("says which kind of the month already went", () => {
    const got = monthKindStates([task({})], "2026-11", [
      "incoming_invoices",
      "outgoing_invoices",
    ]);
    expect(got).toEqual([
      { kind: "incoming_invoices", state: "sent", at: "2026-12-01T09:30:00Z" },
      { kind: "outgoing_invoices", state: "none" },
    ]);
  });

  it("shows an open transfer before an earlier send", () => {
    const got = monthKindStates(
      [task({}), task({ status: "running", finished_at: null, summary: [] })],
      "2026-11",
      ["incoming_invoices"],
    );
    expect(got).toEqual([{ kind: "incoming_invoices", state: "running" }]);
  });

  it("tells a queued transfer from a running one, per kind", () => {
    const got = monthKindStates(
      [
        task({ kinds: ["bank"], status: "queued", finished_at: null }),
        task({
          kinds: ["incoming_invoices", "outgoing_invoices"],
          status: "waiting_user",
          finished_at: null,
          summary: [],
        }),
        task({ kinds: ["z"] }),
      ],
      "2026-11",
      ["bank", "z", "incoming_invoices", "outgoing_invoices", "expenses"],
    );
    expect(got).toEqual([
      { kind: "bank", state: "open" },
      { kind: "z", state: "none" },
      { kind: "incoming_invoices", state: "running" },
      { kind: "outgoing_invoices", state: "running" },
      { kind: "expenses", state: "none" },
    ]);
    expect(got.filter(isOpenState).map((s) => s.kind)).toEqual([
      "bank",
      "incoming_invoices",
      "outgoing_invoices",
    ]);
  });

  it("ignores other months, cancelled and empty transfers", () => {
    const got = monthKindStates(
      [
        task({ period: "2026-10" }),
        task({ status: "cancelled" }),
        task({
          summary: [{ kind: "incoming_invoices", sent: 0, cut: 0, unknown: 0 }],
        }),
        task({ kind: "luca_trial_balance_export" }),
      ],
      "2026-11",
      ["incoming_invoices"],
    );
    expect(got).toEqual([{ kind: "incoming_invoices", state: "none" }]);
  });

  it("takes the latest send and counts an older task without a summary", () => {
    const got = monthKindStates(
      [
        task({
          kinds: ["bank"],
          summary: undefined,
          finished_at: "2026-12-02T10:00:00Z",
        }),
        task({
          kinds: ["bank"],
          summary: [{ kind: "bank", sent: 2, cut: 1, unknown: 1 }],
          finished_at: "2026-12-05T10:00:00Z",
        }),
      ],
      "2026-11",
      ["bank"],
    );
    expect(got).toEqual([
      { kind: "bank", state: "sent", at: "2026-12-05T10:00:00Z" },
    ]);
  });
});
