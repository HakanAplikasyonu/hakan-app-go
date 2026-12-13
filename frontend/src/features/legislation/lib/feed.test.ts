import { describe, expect, it } from "vitest";

import type { LegislationItem } from "../services/legislation.service";
import {
  audienceKeys,
  formatIssueDate,
  groupByIssue,
  importance,
  istanbulToday,
  kindLabel,
  parseSummary,
  rangeFrom,
  relativeDay,
  shiftDay,
  summaryAsNote,
  summaryLead,
} from "./feed";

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

describe("tarih grupları", () => {
  it("bugünü İstanbul saatiyle bulur", () => {
    // UTC 22:30 İstanbul'da ertesi gün 01:30.
    expect(istanbulToday(new Date("2026-12-12T22:30:00Z"))).toBe("2026-12-13");
    expect(istanbulToday(new Date("2026-12-13T09:00:00Z"))).toBe("2026-12-13");
  });
  it("bugün / dün / tarih", () => {
    expect(relativeDay("2026-12-13", "2026-12-13")).toBe("today");
    expect(relativeDay("2026-12-12", "2026-12-13")).toBe("yesterday");
    expect(relativeDay("2026-12-11", "2026-12-13")).toBeNull();
    // Ay ve yıl dönümü.
    expect(relativeDay("2026-12-31", "2027-01-01")).toBe("yesterday");
  });
  it("son n gün süzgecinin başlangıcı", () => {
    expect(rangeFrom("7", "2026-12-13")).toBe("2026-12-07");
    expect(rangeFrom("30", "2026-03-01")).toBe("2026-01-31");
    expect(rangeFrom("", "2026-12-13")).toBe("");
    expect(shiftDay("2028-02-28", 1)).toBe("2028-02-29");
  });
});

describe("önem", () => {
  it("beyan ve bordro konuları yüksek, diğer ilgili orta, ilgisiz düşük", () => {
    expect(importance(["KDV"])).toBe("high");
    expect(importance(["Vergi", "e-Defter"])).toBe("high");
    expect(importance(["Gümrük"])).toBe("medium");
    expect(importance(["Teşvik"], "CUMHURBAŞKANI KARARLARI")).toBe("high");
    expect(importance([], "KANUNLAR")).toBe("low");
  });
});

describe("kısa not", () => {
  const structured =
    "Kimi ilgilendirir: KDV iadesi alan mükellefler.\nNe değişti: Belgeler sadeleşti\nNe yapmalı: Yeni listeye bakın.";

  it("üç satırı bölümlere ayırır", () => {
    expect(parseSummary(structured)).toEqual({
      sections: [
        { key: "who", text: "KDV iadesi alan mükellefler." },
        { key: "what", text: "Belgeler sadeleşti" },
        { key: "todo", text: "Yeni listeye bakın." },
      ],
      plain: null,
    });
    // Büyük harf ve sıra farkı.
    expect(
      parseSummary("NE DEĞİŞTİ: a\nKimi ilgilendirir: b").sections.map(
        (s) => s.key,
      ),
    ).toEqual(["who", "what"]);
  });
  it("eski tek paragraflık not düz kalır", () => {
    expect(parseSummary("Not: KDV oranları\nhakkında.")).toEqual({
      sections: [],
      plain: "Not: KDV oranları hakkında.",
    });
    expect(parseSummary(null)).toEqual({ sections: [], plain: null });
  });
  it("listede ne değiştiği, paylaşımda düz cümleler", () => {
    expect(summaryLead(structured)).toBe("Belgeler sadeleşti");
    expect(summaryLead("Tek paragraf.")).toBe("Tek paragraf.");
    expect(summaryAsNote(structured)).toBe(
      "Belgeler sadeleşti. KDV iadesi alan mükellefler. Yeni listeye bakın.",
    );
  });
});
