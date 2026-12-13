import { describe, expect, it } from "vitest";

import type { LegislationItem } from "../services/legislation.service";
import { audienceKeys, formatIssueDate, groupByIssue, kindLabel } from "./feed";

function item(over: Partial<LegislationItem>): LegislationItem {
  return {
    uuid: "00000000-0000-4000-8000-000000000001",
    issue_date: "2026-12-11",
    repeated: false,
    section: "YÜRÜTME VE İDARE BÖLÜMÜ",
    kind: "TEBLİĞLER",
    title: "Örnek Tebliğ",
    url: "https://www.resmigazete.gov.tr/11.12.2026",
    relevant: true,
    tags: ["KDV"],
    summary: null,
    fetched_at: "2026-12-11T00:30:00Z",
    new: false,
    post: null,
    ...over,
  };
}

describe("mevzuat akışı", () => {
  it("formats the issue day without a time zone shift", () => {
    expect(formatIssueDate("2026-12-11")).toBe("11 Aralık 2026");
    expect(formatIssueDate("2027-01-01", "en")).toBe("January 1, 2027");
    expect(formatIssueDate("bozuk")).toBe("bozuk");
  });

  it("groups by issue and keeps the order", () => {
    const groups = groupByIssue([
      item({ issue_date: "2026-12-12", title: "a" }),
      item({ issue_date: "2026-12-12", title: "b" }),
      item({ issue_date: "2026-12-12", repeated: true, title: "c" }),
      item({ issue_date: "2026-12-11", title: "d" }),
    ]);
    expect(
      groups.map((g) => [g.date, g.repeated, g.items.map((i) => i.title)]),
    ).toEqual([
      ["2026-12-12", false, ["a", "b"]],
      ["2026-12-12", true, ["c"]],
      ["2026-12-11", false, ["d"]],
    ]);
  });

  it("writes kinds in Turkish sentence case", () => {
    expect(kindLabel("TEBLİĞLER")).toBe("Tebliğler");
    expect(kindLabel("CUMHURBAŞKANI KARARLARI")).toBe(
      "Cumhurbaşkanı kararları",
    );
    expect(kindLabel("")).toBe("");
  });
});

describe("audienceKeys", () => {
  it("etiketlerden kimi ilgilendirdiği, tekrarsız ve sınırlı", () => {
    expect(audienceKeys(["KDV", "e-Fatura"])).toEqual(["vat", "einvoice"]);
    expect(audienceKeys(["SGK", "Asgari ücret", "Muhasebe", "KDV"])).toEqual([
      "employers",
      "payroll",
      "accountants",
    ]);
  });
  it("genel etiket yalnız başkası yoksa", () => {
    expect(audienceKeys(["Vergi"])).toEqual(["taxpayers"]);
    expect(audienceKeys(["Vergi", "e-Fatura"])).toEqual(["einvoice"]);
    expect(audienceKeys([])).toEqual([]);
  });
});
