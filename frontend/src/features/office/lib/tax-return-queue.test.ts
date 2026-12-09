import { describe, expect, it } from "vitest";

import type { PeriodMatrixCell } from "../services/periods.service";

import {
  parseQueue,
  parseStage,
  queueHref,
  queueNeighbors,
  queuePageHref,
  obligation,
  queueRows,
  rowReturnKind,
  stageCounts,
  stageOf,
} from "./tax-return-queue";

type Status = "draft" | "prepared" | "filed";

function cell(
  returns: Partial<Record<"kdv1" | "muhsgk" | "babs", Status>> = {},
  extra: Partial<PeriodMatrixCell> = {},
): PeriodMatrixCell {
  return {
    period: "2026-10",
    ready: false,
    locked: false,
    locked_at: null,
    open_blockers: 0,
    open_warnings: 0,
    open_change_requests: 0,
    returns: Object.entries(returns).map(([kind, status]) => ({
      kind,
      status,
      payable_amount: null,
      filed_on: null,
      paid_on: null,
    })),
    open_document_tasks: 0,
    submitted_documents: 0,
    missing_bank_statements: [],
    missing_z_reports: false,
    missing_expenses: false,
    missing_purchase_invoices: false,
    missing_documents: 0,
    missing_items: [],
    pending: { bank_transactions: 0, expenses: 0, retail_sales: 0 },
    ...extra,
  } as PeriodMatrixCell;
}

describe("stageOf", () => {
  it("verilen ve hazırlanan beyan belgeye bakmadan aşamasını alır", () => {
    expect(stageOf(cell({ kdv1: "filed" }), "kdv1")).toBe("filed");
    expect(
      stageOf(cell({ kdv1: "prepared" }, { open_document_tasks: 2 }), "kdv1"),
    ).toBe("file");
  });

  it("taslak ya da başlanmamış beyan: belge / engel varsa belge bekler", () => {
    expect(stageOf(cell(), "kdv1")).toBe("prepare");
    expect(stageOf(cell({ kdv1: "draft" }), "kdv1")).toBe("prepare");
    expect(stageOf(undefined, "kdv1")).toBe("prepare");
    expect(stageOf(cell({}, { open_document_tasks: 1 }), "kdv1")).toBe(
      "documents",
    );
    expect(stageOf(cell({}, { missing_documents: 1 }), "kdv1")).toBe(
      "documents",
    );
    expect(stageOf(cell({}, { open_blockers: 1 }), "kdv1")).toBe("documents");
    expect(
      stageOf(
        cell(
          {},
          { pending: { bank_transactions: 3, expenses: 0, retail_sales: 0 } },
        ),
        "kdv1",
      ),
    ).toBe("documents");
  });

  it("aşama seçili beyan türüne göredir", () => {
    const c = cell({ kdv1: "filed", muhsgk: "prepared" });
    expect(stageOf(c, "kdv1")).toBe("filed");
    expect(stageOf(c, "muhsgk")).toBe("file");
    expect(stageOf(c, "babs")).toBe("prepare");
  });
});

describe("stageCounts", () => {
  it("her mükellef tek aşamada sayılır", () => {
    const cells = [
      cell({ kdv1: "filed" }),
      cell({ kdv1: "prepared" }),
      cell({ kdv1: "draft" }),
      cell({}, { open_document_tasks: 1 }),
      undefined,
    ];
    expect(stageCounts(cells, "kdv1")).toEqual({
      documents: 1,
      prepare: 2,
      file: 1,
      filed: 1,
    });
  });
});

describe("queueRows", () => {
  const rows = [
    { id: "a", taxpayer_title: "B Ltd", cell: cell({ kdv1: "prepared" }) },
    { id: "b", taxpayer_title: "A Ltd", cell: cell({ kdv1: "prepared" }) },
    { id: "c", taxpayer_title: "C Ltd", cell: cell({ kdv1: "filed" }) },
    {
      id: "d",
      taxpayer_title: "D Ltd",
      cell: cell({ kdv1: "prepared" }, { open_blockers: 1 }),
    },
  ];
  const ids = (q: Parameters<typeof queueRows>[1]) =>
    queueRows(rows, q).map((r) => r.id);

  it("aşamaya süzer; engeli olan öne, sonra ada göre", () => {
    expect(ids({ kind: "kdv1", stage: "file", filter: "all" })).toEqual([
      "d",
      "b",
      "a",
    ]);
    expect(ids({ kind: "kdv1", stage: "filed", filter: "all" })).toEqual(["c"]);
  });

  it("aşama yokken bütün tablo; süzgeç ayrıca uygulanır", () => {
    expect(ids({ kind: "kdv1", stage: null, filter: "all" })).toHaveLength(4);
    expect(ids({ kind: "kdv1", stage: null, filter: "blocked" })).toEqual([
      "d",
    ]);
    expect(ids({ kind: "kdv1", stage: "file", filter: "blocked" })).toEqual([
      "d",
    ]);
  });
});

describe("queueNeighbors", () => {
  const ids = ["a", "b", "c"];
  it("sıradaki önceki ve sonraki", () => {
    expect(queueNeighbors(ids, "b")).toEqual({
      index: 1,
      total: 3,
      prev: "a",
      next: "c",
    });
    expect(queueNeighbors(ids, "a").prev).toBeNull();
    expect(queueNeighbors(ids, "c").next).toBeNull();
  });

  it("sıradan çıkan mükellefin yerine gelen sonraki olur", () => {
    // "b" verildi ve sıradan çıktı; son yeri 1 idi.
    expect(queueNeighbors(["a", "c"], "b", 1)).toEqual({
      index: -1,
      total: 2,
      prev: "a",
      next: "c",
    });
    // Sonuncuydu: sonraki yok.
    expect(queueNeighbors(["a", "b"], "c", 2).next).toBeNull();
    // Yeri bilinmiyorsa sıranın başı önerilir.
    expect(queueNeighbors(ids, "x").next).toBe("a");
    expect(queueNeighbors([], "x")).toEqual({
      index: -1,
      total: 0,
      prev: null,
      next: null,
    });
  });
});

describe("sıra adresleri", () => {
  const base = "/t/demo/engagements/e1/tax-returns";
  it("mükellef ekranı tür, dönem ve sıranın süzgecini taşır", () => {
    expect(
      queueHref("demo", "e1", "muhsgk", "2026-10", {
        stage: "file",
        filter: "all",
      }),
    ).toBe(`${base}?kind=muhsgk&period=2026-10&queue=file`);
    expect(
      queueHref("demo", "e1", "kdv1", null, { stage: null, filter: "blocked" }),
    ).toBe(`${base}?queue=all&queue_filter=blocked`);
  });

  it("adres geri okunur", () => {
    const q = (qs: string) => parseQueue(new URLSearchParams(qs));
    expect(q("kind=muhsgk")).toBeNull();
    expect(q("queue=file")).toEqual({ stage: "file", filter: "all" });
    expect(q("queue=all&queue_filter=open")).toEqual({
      stage: null,
      filter: "open",
    });
    expect(parseStage("x")).toBeNull();
  });

  it("sıraya dönüş aşamayı ve süzgeci korur", () => {
    expect(
      queuePageHref("demo", "muhsgk", "2026-10", {
        stage: "file",
        filter: "open",
      }),
    ).toBe(
      "/t/demo/tax-returns?period=2026-10&kind=muhsgk&stage=file&show=open",
    );
    expect(
      queuePageHref("demo", "kdv1", null, { stage: null, filter: "all" }),
    ).toBe("/t/demo/tax-returns");
  });
});

describe("obligation (#1145)", () => {
  const kinds = {
    return_kinds: [
      { kind: "kdv1", first_period: "2026-06" },
      { kind: "muhsgk", first_period: "2026-01" },
    ],
  };
  it("kaydı olan tür, ilk kaydından sonra verilir", () => {
    expect(obligation(kinds, "kdv1", cell())).toBe("yes");
    expect(obligation(kinds, "muhsgk", cell())).toBe("yes");
  });
  it("başka türde kaydı olan mükellef, kaydı olmayan türü vermez", () => {
    expect(obligation(kinds, "babs", cell())).toBe("no");
  });
  it("hiç kaydı yoksa ya da dönem ilk kayıttan önceyse bilinmiyor", () => {
    expect(obligation({}, "kdv1", cell())).toBe("unknown");
    expect(obligation({ return_kinds: [] }, "babs", cell())).toBe("unknown");
    expect(obligation(kinds, "kdv1", cell({}, { period: "2026-05" }))).toBe(
      "unknown",
    );
  });
  it("dönemde kaydı varsa her zaman verilir", () => {
    expect(obligation(kinds, "babs", cell({ babs: "draft" }))).toBe("yes");
    expect(obligation({}, "kdv1", cell({ kdv1: "filed" }))).toBe("yes");
  });
});

describe("rowReturnKind (#1145)", () => {
  it("seçili türü veriyorsa onu açar", () => {
    expect(rowReturnKind({}, cell(), "babs")).toBe("babs");
  });
  it("vermiyorsa verdiği, verilmemiş ilk türü açar", () => {
    const row = {
      return_kinds: [
        { kind: "kdv1", first_period: "2026-01" },
        { kind: "muhsgk", first_period: "2026-01" },
      ],
    };
    expect(rowReturnKind(row, cell({ kdv1: "filed" }), "babs")).toBe("muhsgk");
    expect(
      rowReturnKind(row, cell({ kdv1: "filed", muhsgk: "filed" }), "babs"),
    ).toBe("kdv1");
  });
});

describe("queueRows yükümlülük (#1145)", () => {
  it("türü vermeyen mükellef o türün sırasında yer almaz", () => {
    const rows = [
      {
        id: "a",
        taxpayer_title: "A",
        return_kinds: [{ kind: "kdv1", first_period: "2026-01" }],
        cell: cell(),
      },
      { id: "b", taxpayer_title: "B", cell: cell() },
    ];
    const ids = (kind: "kdv1" | "muhsgk") =>
      queueRows(rows, { kind, stage: null, filter: "all" }).map((r) => r.id);
    // "b"nin üç türü de açık sayılır, "a"nın yalnız KDV1'i: "b" öne gelir.
    expect(ids("kdv1")).toEqual(["b", "a"]);
    // "a" MUHSGK vermiyor; "b"nin yükümlülüğü bilinmiyor, sırada kalır.
    expect(ids("muhsgk")).toEqual(["b"]);
  });
});
