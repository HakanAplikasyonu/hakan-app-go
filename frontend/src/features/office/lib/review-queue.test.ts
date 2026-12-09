import { describe, expect, it } from "vitest";

import {
  buildPosting,
  codesByEngagement,
  decidedStatus,
  duplicateDocuments,
  filterMatches,
  mergeCodes,
  patchPage,
  patchTaxpayers,
  rateInName,
  reasonOf,
  shortcutAction,
  suggestionWarnings,
  tierOf,
  type PlanCheck,
  type QueueSuggestion,
} from "./review-queue";

const ENG = "e1";
const INV = "inv-1";

function sug(
  over: Partial<QueueSuggestion> & { inputs?: Record<string, unknown> } = {},
): QueueSuggestion {
  const { inputs, ...rest } = over;
  return {
    uuid: "s1",
    engagement_uuid: ENG,
    kind: "account_code",
    target_type: "invoice_item",
    target_field: "account_code",
    period: "2026-10",
    status: "pending",
    confidence: "0.7000",
    proposed_value: { account_code: "770.01" },
    applied_value: null,
    ...rest,
    provenance: {
      origin: "rule",
      rule_ref: "global:line_goods",
      ...(rest.provenance ?? {}),
      inputs: {
        invoice_uuid: INV,
        line_no: 1,
        tax_rate: "20",
        ...(inputs ?? {}),
      },
    },
  };
}

const check = (over: Partial<PlanCheck> = {}): PlanCheck => ({
  planLoaded: true,
  missing: new Set(),
  nonLeaf: new Set(),
  names: {},
  ...over,
});

describe("shortcutAction", () => {
  it("J/K ve oklar gezinir, Enter onaylar, ⇧Enter kural yapar", () => {
    expect(shortcutAction({ key: "j" })).toBe("next");
    expect(shortcutAction({ key: "ArrowDown" })).toBe("next");
    expect(shortcutAction({ key: "k" })).toBe("prev");
    expect(shortcutAction({ key: "ArrowUp" })).toBe("prev");
    expect(shortcutAction({ key: "Enter" })).toBe("approve");
    expect(shortcutAction({ key: "a" })).toBe("approve");
    expect(shortcutAction({ key: "Enter", shiftKey: true })).toBe(
      "approve_rule",
    );
    expect(shortcutAction({ key: "A", shiftKey: true })).toBe("approve_rule");
    expect(shortcutAction({ key: "E" })).toBe("edit");
    expect(shortcutAction({ key: "r" })).toBe("reject");
    expect(shortcutAction({ key: "s" })).toBe("skip");
    expect(shortcutAction({ key: "z" })).toBe("undo");
    expect(shortcutAction({ key: "x" })).toBe("toggle_select");
    expect(shortcutAction({ key: "d" })).toBe("toggle_document");
    expect(shortcutAction({ key: "?" })).toBe("help");
  });
  it("tarayıcının kısayollarına ve silme tuşuna dokunmaz", () => {
    expect(shortcutAction({ key: "z", ctrlKey: true })).toBeNull();
    expect(shortcutAction({ key: "k", metaKey: true })).toBeNull();
    expect(shortcutAction({ key: "Backspace" })).toBeNull();
    expect(shortcutAction({ key: "R", shiftKey: true })).toBeNull();
  });
});

describe("tierOf / reasonOf", () => {
  it("kademe sınırları %60 ve %90", () => {
    expect(tierOf(0.59)).toBe("low");
    expect(tierOf(0.6)).toBe("mid");
    expect(tierOf(0.9)).toBe("high");
  });
  it("öneren: kural, geçmiş, yapay zekâ", () => {
    expect(reasonOf(sug())).toBe("rule");
    expect(
      reasonOf(
        sug({
          provenance: { origin: "rule", rule_ref: "history:counterparty" },
        }),
      ),
    ).toBe("history");
    expect(
      reasonOf(
        sug({
          provenance: {
            origin: "rule",
            rule_ref: "memory:counterparty_tax_id",
          },
        }),
      ),
    ).toBe("history");
    expect(reasonOf(sug({ provenance: { origin: "model" } }))).toBe("ai");
  });
});

describe("patchPage", () => {
  const s = sug();
  const page = {
    items: [s, sug({ uuid: "s2", confidence: "0.8" })],
    total: 12,
  };

  it("bekleyen listeden düşer, toplam bir azalır", () => {
    const out = patchPage(
      page,
      { status: "pending", engagement: ENG },
      s,
      "pending",
      "accepted",
    );
    expect(out.items.map((x) => x.uuid)).toEqual(["s2"]);
    expect(out.total).toBe(11);
  });
  it("onaylanan sayımı bir artar; uymayan süzgeç aynen döner", () => {
    const counts = { items: [], total: 3 };
    expect(
      patchPage(counts, { status: "accepted" }, s, "pending", "accepted").total,
    ).toBe(4);
    expect(
      patchPage(
        page,
        { status: "pending", engagement: "other" },
        s,
        "pending",
        "accepted",
      ),
    ).toBe(page);
    expect(
      patchPage(
        page,
        { status: "pending", kind: "bank_account" },
        s,
        "pending",
        "accepted",
      ),
    ).toBe(page);
    const other = { items: [sug({ uuid: "s9" })], total: 1 };
    expect(patchPage(other, { status: "all" }, s, "pending", "accepted")).toBe(
      other,
    );
  });
  it("belgenin bütün önerilerinde satırın durumu ve kodu değişir", () => {
    const out = patchPage(
      page,
      { status: "all", invoice: INV },
      s,
      "pending",
      "corrected",
      { account_code: "770.09" },
    );
    expect(out.items[0]).toMatchObject({
      status: "corrected",
      applied_value: { account_code: "770.09" },
    });
    expect(out.total).toBe(12);
    const acc = patchPage(page, { status: "all" }, s, "pending", "accepted");
    expect(acc.items[0].applied_value).toEqual({ account_code: "770.01" });
  });
  it("geri alınan öneri bekleyen ilk sayfaya güven sırasıyla döner", () => {
    const back = sug({ uuid: "s0", confidence: "0.5", status: "accepted" });
    const out = patchPage(
      page,
      { status: "pending", offset: 0 },
      back,
      "accepted",
      "pending",
    );
    expect(out.items.map((x) => x.uuid)).toEqual(["s0", "s1", "s2"]);
    expect(out.items[0].status).toBe("pending");
    expect(out.total).toBe(13);
    const later = patchPage(
      page,
      { status: "pending", offset: 100 },
      back,
      "accepted",
      "pending",
    );
    expect(later.items).toHaveLength(2);
  });
  it("süzgeç: dönem ve fatura", () => {
    expect(filterMatches({ period: "2026-10", invoice: INV }, s)).toBe(true);
    expect(filterMatches({ period: "2026-11" }, s)).toBe(false);
    expect(filterMatches({ invoice: "other" }, s)).toBe(false);
  });
});

describe("patchTaxpayers", () => {
  it("mükellefin sayısı azalır, sıfırlanan düşer", () => {
    const data = {
      items: [
        { engagement_uuid: ENG, total: 1, oldest_created_at: "" },
        { engagement_uuid: "e2", total: 4, oldest_created_at: "" },
      ],
      total: 5,
    };
    const out = patchTaxpayers(data, {}, sug(), -1);
    expect(out.total).toBe(4);
    expect(out.items.map((x) => x.engagement_uuid)).toEqual(["e2"]);
    expect(patchTaxpayers(data, { kind: "bank_account" }, sug(), -1)).toBe(
      data,
    );
  });
  it("karar durumları", () => {
    expect(decidedStatus("accept")).toBe("accepted");
    expect(decidedStatus("correct")).toBe("corrected");
    expect(decidedStatus("reject")).toBe("rejected");
    expect(decidedStatus("reopen")).toBe("pending");
  });
});

describe("suggestionWarnings", () => {
  it("planda olmayan kod; yeni cari açılacaksa bilgi", () => {
    const missing = check({ missing: new Set(["770.01", "320.01.007"]) });
    expect(suggestionWarnings(sug(), missing)).toEqual([
      { code: "not_in_plan", account: "770.01" },
    ]);
    const cari = sug({
      target_type: "customer",
      proposed_value: {
        account_code: "320.01.007",
        account_name: "Yeni Lojistik",
        open_new: true,
      },
    });
    expect(suggestionWarnings(cari, missing)).toEqual([
      { code: "open_new", account: "320.01.007", name: "Yeni Lojistik" },
    ]);
  });
  it("plan yoksa ya da okunamadıysa plan uyarısı yok", () => {
    expect(suggestionWarnings(sug(), undefined)).toEqual([]);
    expect(
      suggestionWarnings(
        sug(),
        check({ planLoaded: false, missing: new Set(["770.01"]) }),
      ),
    ).toEqual([]);
  });
  it("grup hesabı ve geçersiz kod", () => {
    expect(
      suggestionWarnings(sug(), check({ nonLeaf: new Set(["770.01"]) })),
    ).toEqual([{ code: "group_account", account: "770.01" }]);
    expect(
      suggestionWarnings(
        sug({ proposed_value: { account_code: "77" } }),
        check(),
      ),
    ).toEqual([{ code: "invalid_code", account: "77" }]);
  });
  it("KDV hesabının adındaki oran satırın oranından farklı", () => {
    const vat = sug({
      target_field: "vat_account_code",
      proposed_value: { account_code: "191.02" },
      inputs: { tax_rate: "10" },
    });
    expect(
      suggestionWarnings(
        vat,
        check({ names: { "191.02": "İNDİRİLECEK KDV %20" } }),
      ),
    ).toEqual([
      {
        code: "vat_rate_mismatch",
        account: "191.02",
        rate: "10",
        nameRate: "20",
      },
    ]);
    expect(
      suggestionWarnings(
        vat,
        check({ names: { "191.02": "İNDİRİLECEK KDV %10" } }),
      ),
    ).toEqual([]);
    expect(rateInName("KDV % 1,5")).toBe("1.5");
    expect(rateInName("KDV")).toBe("");
  });
  it("aynı numaralı iki fatura olası mükerrer", () => {
    const a = sug({
      uuid: "a",
      inputs: {
        invoice_uuid: "i1",
        invoice_number: "ABC2026",
        counterparty_tax_id: "1234567890",
      },
    });
    const b = sug({
      uuid: "b",
      inputs: {
        invoice_uuid: "i2",
        invoice_number: "ABC2026",
        counterparty_tax_id: "1234567890",
      },
    });
    const c = sug({
      uuid: "c",
      inputs: {
        invoice_uuid: "i3",
        invoice_number: "XYZ",
        counterparty_tax_id: "1234567890",
      },
    });
    const dup = duplicateDocuments([a, b, c]);
    expect([...dup].sort()).toEqual(["invoice:i1", "invoice:i2"]);
    expect(suggestionWarnings(a, undefined, dup)).toEqual([
      { code: "possible_duplicate", number: "ABC2026" },
    ]);
    expect(suggestionWarnings(c, undefined, dup)).toEqual([]);
  });
});

describe("codesByEngagement", () => {
  it("hesap kodu önerilerinin geçerli kodları mükellef başına", () => {
    const out = codesByEngagement([
      sug(),
      sug({ uuid: "2", proposed_value: { account_code: "191.01" } }),
      sug({ uuid: "3", kind: "receipt_field", proposed_value: "7776" }),
      sug({
        uuid: "4",
        engagement_uuid: "e2",
        kind: "bank_account",
        proposed_value: { account_code: "780" },
      }),
      sug({ uuid: "5", proposed_value: { account_code: "x" } }),
    ]);
    expect([...(out.get(ENG) ?? [])].sort()).toEqual(["191.01", "770.01"]);
    expect([...(out.get("e2") ?? [])]).toEqual(["780"]);
  });
});

describe("mergeCodes", () => {
  it("yalnız büyür; yeni kod yoksa aynı nesne", () => {
    const known = { e1: ["770.01"] };
    expect(mergeCodes(known, new Map([["e1", new Set(["770.01"])]]))).toBe(
      known,
    );
    expect(mergeCodes(known, new Map())).toBe(known);
    expect(
      mergeCodes(
        known,
        new Map([
          ["e1", new Set(["191.01"])],
          ["e2", new Set(["780"])],
        ]),
      ),
    ).toEqual({
      e1: ["191.01", "770.01"],
      e2: ["780"],
    });
  });
});

describe("buildPosting", () => {
  const items = [
    {
      line_no: 1,
      name: "Kâğıt",
      tax_rate: "20",
      tax_exclusive_amount: "1000.00",
      tax_amount: "200.00",
    },
    {
      line_no: 2,
      name: "Kargo",
      tax_rate: "0",
      tax_exclusive_amount: "50.00",
      tax_amount: "0.00",
    },
  ];
  const suggestions = [
    sug({ uuid: "l1", inputs: { line_no: 1 } }),
    sug({
      uuid: "v1",
      target_field: "vat_account_code",
      proposed_value: { account_code: "191.01" },
      inputs: { line_no: 1 },
    }),
    sug({
      uuid: "l2-old",
      status: "superseded",
      proposed_value: { account_code: "760" },
      inputs: { line_no: 2 },
    }),
    sug({
      uuid: "l2",
      status: "corrected",
      proposed_value: { account_code: "760" },
      applied_value: { account_code: "760.05" },
      inputs: { line_no: 2 },
    }),
    sug({
      uuid: "c",
      target_type: "customer",
      proposed_value: { account_code: "320.01.001" },
      inputs: {},
    }),
  ];

  it("alış: kalem ve KDV borç, cari alacak; kayıt tutar", () => {
    const p = buildPosting(
      {
        direction: "incoming",
        type: "SATIS",
        currency: "TRY",
        payable_amount: "1250.00",
        withholding_amount: "0",
        items,
      },
      suggestions,
    );
    expect(p.lines.map((l) => [l.role, l.code, l.side, l.amount])).toEqual([
      ["line", "770.01", "debit", "1000.00"],
      ["vat", "191.01", "debit", "200.00"],
      ["line", "760.05", "debit", "50.00"],
      ["counterparty", "320.01.001", "credit", "1250.00"],
    ]);
    expect(p.debit).toBe("1250.00");
    expect(p.credit).toBe("1250.00");
    expect(p.diffMinor).toBe(BigInt(0));
    expect(p.vatMismatchLines).toEqual([]);
  });
  it("satış ve iade yönleri çevirir; tevkifat cari tarafında", () => {
    const sale = buildPosting(
      {
        direction: "outgoing",
        type: "TEVKIFAT",
        currency: "TRY",
        payable_amount: "1110.00",
        withholding_amount: "140.00",
        items,
      },
      suggestions,
    );
    expect(sale.lines.find((l) => l.role === "line")?.side).toBe("credit");
    expect(sale.lines.find((l) => l.role === "withholding")).toMatchObject({
      side: "debit",
      amount: "140.00",
    });
    expect(sale.lines.find((l) => l.role === "counterparty")?.side).toBe(
      "debit",
    );
    expect(sale.diffMinor).toBe(BigInt(0));
    const refund = buildPosting(
      {
        direction: "incoming",
        type: "IADE",
        currency: "TRY",
        payable_amount: "1250.00",
        withholding_amount: "0",
        items,
      },
      suggestions,
    );
    expect(refund.lines[0].side).toBe("credit");
  });
  it("öneri yoksa kod boş; tutmayan kayıt ve oranla uyuşmayan KDV görünür", () => {
    const p = buildPosting(
      {
        direction: "incoming",
        type: "SATIS",
        currency: "USD",
        payable_amount: "1300.00",
        withholding_amount: "0",
        items: [
          {
            line_no: 3,
            name: "X",
            tax_rate: "20",
            tax_exclusive_amount: "1000.00",
            tax_amount: "180.00",
          },
        ],
      },
      [],
    );
    expect(p.lines.every((l) => l.code === "")).toBe(true);
    expect(p.diffMinor).toBe(BigInt(12000));
    expect(p.vatMismatchLines).toEqual([3]);
    expect(p.currency).toBe("USD");
  });
});
