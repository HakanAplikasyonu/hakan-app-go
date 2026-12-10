import { describe, expect, it } from "vitest";

import type { OfficeDeadline } from "../services/deadlines.service";

import {
  addDays,
  agendaRange,
  agendaSheet,
  daysToWeekEnd,
  deadlineItems,
  filterAgenda,
  groupAgenda,
  kindCounts,
  parseAgendaKind,
  parseAgendaWindow,
  type AgendaQuery,
} from "./deadline-agenda";

const TODAY = "2026-12-09"; // Çarşamba
const STAFF = { user_uuid: "u-1", name: "Deneme Personel" };

function row(
  engagement: string,
  title: string,
  kind: OfficeDeadline["kind"],
  period: string,
  due: string,
  status: OfficeDeadline["status"],
  patch: Partial<OfficeDeadline> = {},
): OfficeDeadline {
  return {
    engagement_uuid: engagement,
    taxpayer_uuid: `t-${engagement}`,
    taxpayer_title: title,
    taxpayer_tax_id: engagement === "e-a" ? "1" : "2",
    kind,
    period,
    due_date: due,
    rolled_forward: false,
    days_left: 0,
    status,
    return_status: status === "filed" ? "filed" : null,
    payable_amount: status === "filed" ? "10.00" : null,
    obligation: status === "unknown" ? "unknown" : "yes",
    assignees: engagement === "e-a" ? [STAFF] : [],
    ...patch,
  };
}

const rows: OfficeDeadline[] = [
  row("e-a", "Örnek Gıda", "muhsgk", "2026-10", "2026-11-26", "not_filed"),
  row("e-a", "Örnek Gıda", "kdv1", "2026-10", "2026-11-26", "filed"),
  // Kaydı olmayan, geçmiş: listede yer almaz.
  row("e-b", "Deneme Isı", "kdv1", "2026-10", "2026-11-26", "unknown"),
  row("e-a", "Örnek Gıda", "kdv1", "2026-11", "2026-12-09", "not_filed", {
    return_status: "prepared",
    payable_amount: "250.00",
  }),
  row("e-b", "Deneme Isı", "kdv1", "2026-11", "2026-12-09", "unknown"),
  row("e-a", "Örnek Gıda", "muhsgk", "2026-11", "2026-12-11", "not_filed", {
    return_status: "draft",
  }),
  row("e-b", "Deneme Isı", "gecici", "2026-09", "2026-12-17", "unknown", {
    rolled_forward: true,
  }),
  row("e-a", "Örnek Gıda", "gecici", "2026-09", "2026-12-17", "unknown"),
];

const q = (patch: Partial<AgendaQuery> = {}): AgendaQuery => ({
  search: "",
  kind: "all",
  status: "all",
  sort: "due",
  ...patch,
});

describe("tarih yardımcıları", () => {
  it("haftanın son gününe (Pazar) kalan gün", () => {
    expect(daysToWeekEnd("2026-12-09")).toBe(4);
    expect(daysToWeekEnd("2026-12-13")).toBe(0);
    expect(daysToWeekEnd("2026-12-07")).toBe(6);
  });

  it("gün ekler, ay ve yıl geçer", () => {
    expect(addDays("2026-12-25", 10)).toBe("2027-01-04");
    expect(addDays("2026-03-01", -1)).toBe("2026-02-28");
  });

  it("pencere: 90 gün geri, 30 / 60 / 90 gün ileri", () => {
    expect(agendaRange(TODAY, 30)).toEqual({
      from: "2026-09-10",
      to: "2027-01-08",
    });
    expect(agendaRange(TODAY, 90).to).toBe("2027-03-09");
    expect(parseAgendaWindow("60")).toBe(60);
    expect(parseAgendaWindow("45")).toBe(30);
    expect(parseAgendaWindow(null)).toBe(30);
  });

  it("tür süzgeci geçici vergiyi tanır", () => {
    expect(parseAgendaKind("gecici")).toBe("gecici");
    expect(parseAgendaKind("yillik")).toBe("all");
  });
});

describe("deadlineItems", () => {
  const items = deadlineItems(rows, TODAY);
  const byId = new Map(items.map((i) => [i.id, i]));

  it("kaydı olmayan geçmiş son gün yok, gelecekler nötr", () => {
    expect(byId.has("e-b:kdv1:2026-10")).toBe(false);
    expect(byId.get("e-b:kdv1:2026-11")).toMatchObject({
      status: "unknown",
      group: "today",
    });
    expect(byId.get("e-b:gecici:2026-09")).toMatchObject({
      status: "unknown",
      group: "later",
      daysLeft: 8,
      rolled: true,
    });
  });

  it("gruplar ve durumlar: verildi, gecikmiş, bugün, bu hafta", () => {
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
    expect(byId.get("e-a:kdv1:2026-11")).toMatchObject({
      status: "prepared",
      group: "today",
      payable: "250.00",
    });
    expect(byId.get("e-a:muhsgk:2026-11")).toMatchObject({
      status: "draft",
      group: "week",
    });
  });

  it("sorumlular satırda", () => {
    expect(byId.get("e-a:kdv1:2026-11")?.assignees).toEqual([STAFF]);
    expect(byId.get("e-b:kdv1:2026-11")?.assignees).toEqual([]);
  });
});

describe("filterAgenda", () => {
  const items = deadlineItems(rows, TODAY);
  const ids = (patch: Partial<AgendaQuery>) =>
    filterAgenda(items, q(patch)).map((i) => i.id);

  it("durum süzgeci", () => {
    expect(ids({ status: "open" })).toHaveLength(6);
    expect(ids({ status: "late" })).toEqual(["e-a:muhsgk:2026-10"]);
    expect(ids({ status: "filed" })).toEqual(["e-a:kdv1:2026-10"]);
    expect(ids({ status: "unknown" })).toHaveLength(3);
  });

  it("tür süzgeci ve Türkçe harf duyarsız arama", () => {
    expect(ids({ kind: "gecici" })).toEqual([
      "e-b:gecici:2026-09",
      "e-a:gecici:2026-09",
    ]);
    expect(ids({ search: "ISI" })).toHaveLength(2);
    expect(ids({ search: "ornek" })).toHaveLength(5);
    expect(ids({ search: "2" })).toHaveLength(2);
  });

  it("sorumlu süzgeci: bana, kimseye, bir üyeye", () => {
    expect(ids({ assignee: "me", self: "u-1" })).toHaveLength(5);
    expect(ids({ assignee: "me", self: null })).toHaveLength(0);
    expect(ids({ assignee: "none" })).toHaveLength(2);
    expect(ids({ assignee: "u-1" })).toHaveLength(5);
    expect(ids({ assignee: "all" })).toHaveLength(7);
  });

  it("son güne ya da mükellefe göre sıralar", () => {
    expect(ids({ status: "open" })[0]).toBe("e-a:muhsgk:2026-10");
    const byTaxpayer = ids({ status: "open", sort: "taxpayer" });
    expect(byTaxpayer.slice(0, 2).every((id) => id.startsWith("e-b"))).toBe(
      true,
    );
  });
});

describe("groupAgenda ve kindCounts", () => {
  it("gruplar ekrandaki sırayla, boşlar yok", () => {
    const groups = groupAgenda(filterAgenda(deadlineItems(rows, TODAY), q()));
    expect(groups.map((g) => g.group)).toEqual([
      "overdue",
      "today",
      "week",
      "later",
      "filed",
    ]);
    expect(groups[1].items).toHaveLength(2);
  });

  it("tür sayıları ekrandaki tür sırasıyla", () => {
    expect(kindCounts(deadlineItems(rows, TODAY))).toEqual([
      { kind: "kdv1", count: 3 },
      { kind: "muhsgk", count: 2 },
      { kind: "gecici", count: 2 },
    ]);
  });
});

describe("agendaSheet", () => {
  it("başlık ve satır, sorumlular dahil", () => {
    const t = (key: string) => key;
    const items = filterAgenda(
      deadlineItems(rows, TODAY),
      q({ status: "late" }),
    );
    const [head, line] = agendaSheet(items, t);
    expect(head).toHaveLength(9);
    expect(line).toEqual([
      "Örnek Gıda",
      "1",
      "office.tax_returns.kind_muhsgk",
      "2026-10",
      "2026-11-26",
      -13,
      "office.tax_returns.office.not_started (office.tax_returns.office.late)",
      "",
      "Deneme Personel",
    ]);
  });
});
