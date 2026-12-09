import { describe, expect, it } from "vitest";

import type { PeriodMatrix } from "../services/periods.service";

import {
  agendaItems,
  agendaSheet,
  daysToWeekEnd,
  filterAgenda,
  groupAgenda,
  type AgendaQuery,
} from "./deadline-agenda";

const TODAY = "2026-12-09"; // Çarşamba

function cellOf(period: string, returns: [string, string][] = []) {
  return {
    period,
    returns: returns.map(([kind, status]) => ({
      kind,
      status,
      payable_amount: status === "filed" ? "10.00" : null,
      filed_on: null,
      paid_on: null,
    })),
  };
}

const matrix = {
  periods: ["2026-10", "2026-11"],
  deadlines: [
    {
      period: "2026-10",
      kind: "kdv1",
      due_date: "2026-11-26",
      rolled_forward: false,
    },
    {
      period: "2026-10",
      kind: "muhsgk",
      due_date: "2026-11-26",
      rolled_forward: false,
    },
    {
      period: "2026-10",
      kind: "babs",
      due_date: "2026-12-01",
      rolled_forward: false,
    },
    {
      period: "2026-11",
      kind: "kdv1",
      due_date: "2026-12-09",
      rolled_forward: false,
    },
    {
      period: "2026-11",
      kind: "muhsgk",
      due_date: "2026-12-11",
      rolled_forward: false,
    },
    {
      period: "2026-11",
      kind: "babs",
      due_date: "2026-12-31",
      rolled_forward: true,
    },
  ],
  items: [
    {
      engagement_uuid: "e-a",
      taxpayer_title: "Örnek Gıda",
      taxpayer_tax_id: "1",
      return_kinds: [
        { kind: "kdv1", first_period: "2026-01" },
        { kind: "muhsgk", first_period: "2026-01" },
      ],
      cells: [cellOf("2026-10", [["kdv1", "filed"]]), cellOf("2026-11")],
    },
    {
      engagement_uuid: "e-b",
      taxpayer_title: "Deneme Isı",
      taxpayer_tax_id: "2",
      return_kinds: [],
      cells: [],
    },
  ],
  total: 2,
  limit: 2,
  offset: 0,
} as unknown as PeriodMatrix;

const q = (patch: Partial<AgendaQuery> = {}): AgendaQuery => ({
  search: "",
  kind: "all",
  status: "all",
  sort: "due",
  ...patch,
});

describe("daysToWeekEnd", () => {
  it("haftanın son gününe (Pazar) kalan gün", () => {
    expect(daysToWeekEnd("2026-12-09")).toBe(4);
    expect(daysToWeekEnd("2026-12-13")).toBe(0);
    expect(daysToWeekEnd("2026-12-07")).toBe(6);
  });
});

describe("agendaItems", () => {
  const items = agendaItems(matrix, TODAY);
  const byId = new Map(items.map((i) => [i.id, i]));

  it("yalnız mükellefin verdiği türler; vermediği tür yok", () => {
    expect([...byId.keys()].filter((id) => id.startsWith("e-a"))).toEqual([
      "e-a:kdv1:2026-10",
      "e-a:muhsgk:2026-10",
      "e-a:kdv1:2026-11",
      "e-a:muhsgk:2026-11",
    ]);
  });

  it("gruplar: verildi, gecikmiş, bugün, bu hafta", () => {
    expect(byId.get("e-a:kdv1:2026-10")).toMatchObject({
      status: "filed",
      group: "filed",
      payable: "10.00",
    });
    expect(byId.get("e-a:muhsgk:2026-10")).toMatchObject({
      status: "not_started",
      group: "overdue",
      daysLeft: -13,
    });
    expect(byId.get("e-a:kdv1:2026-11")?.group).toBe("today");
    expect(byId.get("e-a:muhsgk:2026-11")?.group).toBe("week");
  });

  it("kaydı olmayan mükellef: geçmiş son gün yok, gelecekler nötr", () => {
    const b = items.filter((i) => i.engagement === "e-b");
    expect(b.map((i) => [i.kind, i.period, i.status, i.group])).toEqual([
      ["kdv1", "2026-11", "unknown", "today"],
      ["muhsgk", "2026-11", "unknown", "week"],
      ["babs", "2026-11", "unknown", "later"],
    ]);
    expect(b.some((i) => i.group === "overdue")).toBe(false);
  });
});

describe("filterAgenda", () => {
  const items = agendaItems(matrix, TODAY);
  const ids = (patch: Partial<AgendaQuery>) =>
    filterAgenda(items, q(patch)).map((i) => i.id);

  it("durum süzgeci", () => {
    expect(ids({ status: "open" })).toHaveLength(6);
    expect(ids({ status: "late" })).toEqual(["e-a:muhsgk:2026-10"]);
    expect(ids({ status: "filed" })).toEqual(["e-a:kdv1:2026-10"]);
    expect(ids({ status: "unknown" })).toHaveLength(3);
  });

  it("tür süzgeci ve Türkçe harf duyarsız arama", () => {
    expect(ids({ kind: "babs" })).toEqual(["e-b:babs:2026-11"]);
    expect(ids({ search: "ISI" })).toHaveLength(3);
    expect(ids({ search: "ornek" })).toHaveLength(4);
    expect(ids({ search: "2" })).toHaveLength(3);
  });

  it("son güne ya da mükellefe göre sıralar", () => {
    expect(ids({ status: "open" })[0]).toBe("e-a:muhsgk:2026-10");
    const byTaxpayer = ids({ status: "open", sort: "taxpayer" });
    expect(byTaxpayer.slice(0, 3).every((id) => id.startsWith("e-b"))).toBe(
      true,
    );
  });
});

describe("groupAgenda", () => {
  it("gruplar ekrandaki sırayla, boşlar yok", () => {
    const groups = groupAgenda(filterAgenda(agendaItems(matrix, TODAY), q()));
    expect(groups.map((g) => g.group)).toEqual([
      "overdue",
      "today",
      "week",
      "later",
      "filed",
    ]);
    expect(groups[1].items).toHaveLength(2);
  });
});

describe("agendaSheet", () => {
  it("başlık ve satır", () => {
    const t = (key: string) => key;
    const items = filterAgenda(
      agendaItems(matrix, TODAY),
      q({ status: "late" }),
    );
    const [head, line] = agendaSheet(items, t);
    expect(head).toHaveLength(8);
    expect(line).toEqual([
      "Örnek Gıda",
      "1",
      "office.tax_returns.kind_muhsgk",
      "2026-10",
      "2026-11-26",
      -13,
      "office.tax_returns.office.not_started (office.tax_returns.office.late)",
      "",
    ]);
  });
});
