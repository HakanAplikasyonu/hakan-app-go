import { describe, expect, it } from "vitest";

import {
  QUICK_PREFIXES,
  quickGroups,
  recentCodes,
  rememberCode,
} from "./quick-codes";

const acc = (code: string, name: string, is_leaf = true) => ({
  code,
  name,
  is_leaf,
});

describe("quickGroups", () => {
  const plan = [
    acc("770", "Genel yönetim giderleri", false),
    acc("770.01", "Kırtasiye"),
    acc("770.02", "Yemek"),
    acc("760", "Pazarlama satış dağıtım giderleri", false),
    acc("760.01", "Reklam"),
    acc("740", "Hizmet üretim maliyeti"),
    acc("600.01", "Yurt içi satışlar"),
  ];

  it("groups expense accounts by main account, leaves only", () => {
    const g = quickGroups(plan, QUICK_PREFIXES.expense);
    expect(g.map((x) => x.main)).toEqual(["740", "760", "770"]);
    expect(g[2]).toEqual({
      main: "770",
      title: "Genel yönetim giderleri",
      items: [acc("770.01", "Kırtasiye"), acc("770.02", "Yemek")],
    });
    // Alt hesabı olmayan ana hesap kendisi seçilir.
    expect(g[0].items.map((x) => x.code)).toEqual(["740"]);
  });

  it("sales show revenue accounts; bank has no ready list", () => {
    expect(
      quickGroups(plan, QUICK_PREFIXES.sales_invoice).map((x) => x.main),
    ).toEqual(["600"]);
    expect(quickGroups(plan, QUICK_PREFIXES.bank)).toEqual([]);
  });
});

describe("recent codes", () => {
  const mem = () => {
    const m = new Map<string, string>();
    return {
      getItem: (k: string) => m.get(k) ?? null,
      setItem: (k: string, v: string) => void m.set(k, v),
    };
  };

  it("keeps the newest first, once, per taxpayer", () => {
    const s = mem();
    rememberCode("a", "770.01", "Kırtasiye", s);
    rememberCode("a", "760.01", "Reklam", s);
    rememberCode("a", "770.01", "Kırtasiye", s);
    rememberCode("b", "600.01", "", s);
    expect(recentCodes("a", s).map((x) => x.code)).toEqual([
      "770.01",
      "760.01",
    ]);
    expect(recentCodes("b", s)).toEqual([{ code: "600.01", name: "" }]);
  });

  it("survives a broken store", () => {
    const s = { getItem: () => "{bozuk", setItem: () => undefined };
    expect(recentCodes("a", s)).toEqual([]);
  });
});
