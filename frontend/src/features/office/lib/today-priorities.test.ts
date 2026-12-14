import { describe, expect, it } from "vitest";

import type { AgendaItem } from "./deadline-agenda";
import {
  priorityHref,
  taxpayerHref,
  todayPriorities,
  taxpayerPriorities,
  urgentCount,
} from "./today-priorities";

function deadline(
  engagement: string,
  taxpayer: string,
  daysLeft: number,
  status: AgendaItem["status"] = "not_started",
): AgendaItem {
  return {
    id: `${engagement}:kdv1:${daysLeft}`,
    engagement,
    taxpayer,
    taxId: "",
    kind: "kdv1",
    period: "2026-11",
    due: "2026-12-26",
    rolled: false,
    status,
    payable: null,
    daysLeft,
    group: daysLeft < 0 ? "overdue" : "week",
    assignees: [],
  };
}

const empty = {
  review: 0,
  blockers: 0,
  overdueRequests: 0,
  rows: [],
  deadlines: [],
  attention: [],
};

describe("todayPriorities", () => {
  it("boş günde liste boş", () => {
    expect(todayPriorities(empty)).toEqual([]);
  });

  it("kırmızılar önce, sonra sarılar; sıfırlar yok", () => {
    const list = todayPriorities({
      ...empty,
      review: 21,
      blockers: 2,
      deadlines: [
        deadline("a", "Atlas", -3),
        deadline("b", "Deniz", 5),
        deadline("c", "Emre", 20),
        deadline("d", "Selin", 2, "filed"),
        deadline("e", "Hüseyin", -1, "unknown"),
      ],
      attention: [
        {
          kind: "unreadable_receipt",
          engagement_uuid: "a",
          taxpayer_title: "Atlas",
          count: 2,
        },
        {
          kind: "failed_transfer",
          engagement_uuid: "b",
          taxpayer_title: "Deniz",
          count: 1,
        },
      ],
    });
    expect(list.map((p) => p.kind)).toEqual([
      "deadline_overdue",
      "blockers",
      "failed_transfer",
      "deadline_soon",
      "review",
      "unreadable_receipt",
    ]);
    expect(list[0]).toMatchObject({
      count: 1,
      taxpayerCount: 1,
      taxpayers: [{ title: "Atlas" }],
    });
    // 20 gün sonraki ve verilmiş beyan "yakında" sayılmaz.
    expect(list.find((p) => p.kind === "deadline_soon")?.count).toBe(1);
    expect(urgentCount(list)).toBe(3);
  });

  it("eksik belge: yalnız istenmemişler, çok olan mükellef önce, üç ad", () => {
    const cell = (open: number, requested: number) => ({
      open_blockers: 0,
      missing_items: [
        ...Array.from({ length: open }, () => ({ requested: false })),
        ...Array.from({ length: requested }, () => ({ requested: true })),
      ],
    });
    const list = todayPriorities({
      ...empty,
      rows: [
        { engagement_uuid: "a", taxpayer_title: "Atlas", cell: cell(1, 0) },
        { engagement_uuid: "b", taxpayer_title: "Deniz", cell: cell(3, 1) },
        { engagement_uuid: "c", taxpayer_title: "Emre", cell: cell(0, 2) },
        { engagement_uuid: "d", taxpayer_title: "Selin", cell: cell(1, 0) },
        { engagement_uuid: "e", taxpayer_title: "Ziya", cell: cell(1, 0) },
      ],
    });
    expect(list).toHaveLength(1);
    expect(list[0]).toMatchObject({
      kind: "missing_docs",
      count: 6,
      taxpayerCount: 4,
    });
    expect(list[0].taxpayers.map((t) => t.title)).toEqual([
      "Deniz",
      "Atlas",
      "Selin",
    ]);
  });

  it("izni olmayan sayı (null) listelenmez", () => {
    const list = todayPriorities({
      ...empty,
      review: null,
      blockers: null,
      overdueRequests: null,
    });
    expect(list).toEqual([]);
  });

  it("onay bekleyenler mükellef adlarıyla; matriste olmayan mükellef ad vermez", () => {
    const list = todayPriorities({
      ...empty,
      review: 7,
      rows: [
        { engagement_uuid: "a", taxpayer_title: "Atlas", cell: undefined },
        { engagement_uuid: "b", taxpayer_title: "Deniz", cell: undefined },
      ],
      reviewTaxpayers: [
        { engagement_uuid: "b", total: 5 },
        { engagement_uuid: "a", total: 2 },
        { engagement_uuid: "x", total: 9 },
      ],
    });
    expect(list[0]).toMatchObject({
      kind: "review",
      count: 7,
      taxpayerCount: 2,
    });
    expect(list[0].taxpayers.map((t) => t.title)).toEqual(["Deniz", "Atlas"]);
  });
});

describe("priorityHref", () => {
  const slug = "ofis";
  it("tek mükellef: işin tam yeri", () => {
    const [overdue] = todayPriorities({
      ...empty,
      deadlines: [deadline("a", "Atlas", -3)],
    });
    expect(priorityHref(overdue, slug, "2026-11")).toBe(
      "/t/ofis/engagements/a/tax-returns?period=2026-11",
    );
    const [blockers] = todayPriorities({
      ...empty,
      blockers: 2,
      rows: [
        {
          engagement_uuid: "a",
          taxpayer_title: "Atlas",
          cell: { open_blockers: 2, missing_items: [] },
        },
      ],
    });
    expect(priorityHref(blockers, slug, "2026-11")).toBe(
      "/t/ofis/engagements/a/month?period=2026-11&sorunlu=1",
    );
  });

  it("çok mükellef: ofis geneli liste", () => {
    const [soon] = todayPriorities({
      ...empty,
      deadlines: [deadline("a", "Atlas", 2), deadline("b", "Deniz", 4)],
    });
    expect(priorityHref(soon, slug, "2026-11")).toBe(
      "/t/ofis/tax-returns?view=calendar&cstatus=open",
    );
    const [failed] = todayPriorities({
      ...empty,
      attention: [
        {
          kind: "failed_transfer",
          engagement_uuid: "a",
          taxpayer_title: "Atlas",
          count: 1,
        },
        {
          kind: "failed_transfer",
          engagement_uuid: "b",
          taxpayer_title: "Deniz",
          count: 2,
        },
      ],
    });
    expect(priorityHref(failed, slug, "2026-11")).toBe("/t/ofis/transfers");
    expect(taxpayerHref("failed_transfer", "a", slug, "2026-11")).toBe(
      "/t/ofis/engagements/a/month?period=2026-11",
    );
  });
});

describe("missing statements", () => {
  it("yalnız istenmemiş ekstreler sayılır; mükellef adları ve banka sayfası", () => {
    const list = todayPriorities({
      ...empty,
      statementGaps: [
        { engagement_uuid: "a", taxpayer_title: "Atlas", requested: false },
        { engagement_uuid: "a", taxpayer_title: "Atlas", requested: false },
        { engagement_uuid: "b", taxpayer_title: "Deniz", requested: false },
        { engagement_uuid: "c", taxpayer_title: "Emre", requested: true },
      ],
    });
    expect(list).toHaveLength(1);
    expect(list[0]).toMatchObject({
      kind: "missing_statements",
      tone: "warn",
      count: 3,
      taxpayerCount: 2,
    });
    expect(list[0].taxpayers[0].title).toBe("Atlas");
    expect(taxpayerHref("missing_statements", "b", "ofis", "2026-11")).toBe(
      "/t/ofis/engagements/b/bank",
    );
  });

  it("hepsi istenmişse satır yok", () => {
    expect(
      todayPriorities({
        ...empty,
        statementGaps: [
          { engagement_uuid: "a", taxpayer_title: "Atlas", requested: true },
        ],
      }),
    ).toEqual([]);
  });
});

describe("taxpayerPriorities", () => {
  it("yalnız mükellefin işleri; ofis sayıları mükellefinkiyle değişir", () => {
    const rows = [
      {
        engagement_uuid: "a",
        taxpayer_title: "Atlas",
        cell: { open_blockers: 1, missing_items: [{ requested: false }] },
      },
      {
        engagement_uuid: "b",
        taxpayer_title: "Deniz",
        cell: { open_blockers: 4, missing_items: [{ requested: false }] },
      },
    ];
    const list = taxpayerPriorities(
      {
        ...empty,
        review: 30,
        blockers: 5,
        overdueRequests: 9,
        rows,
        deadlines: [deadline("a", "Atlas", -2), deadline("b", "Deniz", -1)],
        attention: [
          {
            kind: "unreadable_receipt",
            engagement_uuid: "b",
            taxpayer_title: "Deniz",
            count: 3,
          },
        ],
        reviewTaxpayers: [
          { engagement_uuid: "a", total: 7 },
          { engagement_uuid: "b", total: 23 },
        ],
      },
      "a",
      { blockers: 1, overdueRequests: 0 },
    );
    expect(list.map((p) => [p.kind, p.count])).toEqual([
      ["deadline_overdue", 1],
      ["blockers", 1],
      ["review", 7],
      ["missing_docs", 1],
    ]);
    expect(list.every((p) => p.taxpayerCount === 1)).toBe(true);
  });

  it("izin yoksa onay satırı yok", () => {
    const list = taxpayerPriorities({ ...empty, review: null }, "a", {
      blockers: null,
      overdueRequests: null,
    });
    expect(list).toEqual([]);
  });
});
