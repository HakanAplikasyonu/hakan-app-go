import { describe, expect, it } from "vitest";

import {
  matchesTab,
  neighborAfterClose,
  normalizePinned,
  PINNED_TABS_MAX,
  pinnedTabsKey,
  pinTab,
  readPinned,
  tabId,
  unpinTab,
  writePinned,
} from "./pinned-tabs";

function memoryStorage() {
  const data = new Map<string, string>();
  return {
    data,
    getItem: (k: string) => data.get(k) ?? null,
    setItem: (k: string, v: string) => void data.set(k, v),
  };
}

const base = "/t/demo/engagements/e1";

describe("tabId", () => {
  it("genel bakıştan sonraki parça", () => {
    expect(tabId(base, `${base}/ledgers`)).toBe("ledgers");
    expect(tabId(`${base}/`, `${base}/ledgers?x=1`)).toBe("ledgers");
  });
  it("başka mükellefte aynı kimlik", () => {
    expect(tabId("/t/demo/engagements/e2", "/t/demo/engagements/e2/sgk")).toBe(
      tabId(base, `${base}/sgk`),
    );
  });
});

describe("pinTab", () => {
  it("yeni sekme sona eklenir", () => {
    expect(pinTab(["a"], "b")).toEqual(["a", "b"]);
  });
  it("açık sekmenin yeri değişmez", () => {
    expect(pinTab(["a", "b", "c"], "a")).toEqual(["a", "b", "c"]);
  });
  it("sınır aşılınca en eski düşer", () => {
    const full = Array.from({ length: PINNED_TABS_MAX }, (_, i) => `t${i}`);
    const next = pinTab(full, "yeni");
    expect(next).toHaveLength(PINNED_TABS_MAX);
    expect(next[0]).toBe("t1");
    expect(next.at(-1)).toBe("yeni");
  });
  it("girdi değişmez", () => {
    const list = ["a"];
    pinTab(list, "b");
    expect(list).toEqual(["a"]);
  });
});

describe("unpinTab ve neighborAfterClose", () => {
  it("kapatır", () => {
    expect(unpinTab(["a", "b", "c"], "b")).toEqual(["a", "c"]);
  });
  it("soldaki, yoksa sağdaki, yoksa null", () => {
    expect(neighborAfterClose(["a", "b", "c"], "b")).toBe("a");
    expect(neighborAfterClose(["a", "b"], "a")).toBe("b");
    expect(neighborAfterClose(["a"], "a")).toBeNull();
    expect(neighborAfterClose(["a"], "x")).toBeNull();
  });
});

describe("normalizePinned", () => {
  it("bozuk değer boş liste", () => {
    expect(normalizePinned(null)).toEqual([]);
    expect(normalizePinned({ a: 1 })).toEqual([]);
  });
  it("yinelenen ve metin olmayanı ayıklar", () => {
    expect(normalizePinned(["a", 1, "a", "", "b"])).toEqual(["a", "b"]);
  });
  it("fazlasında en yeniler kalır", () => {
    expect(normalizePinned(["a", "b", "c"], 2)).toEqual(["b", "c"]);
  });
});

describe("localStorage", () => {
  it("kullanıcı başına ayrı anahtar", () => {
    const s = memoryStorage();
    writePinned(s, "u1", ["ledgers", "sgk"]);
    writePinned(s, "u2", ["archive"]);
    expect(readPinned(s, "u1")).toEqual(["ledgers", "sgk"]);
    expect(readPinned(s, "u2")).toEqual(["archive"]);
    expect(s.data.has(pinnedTabsKey("u1"))).toBe(true);
    expect(pinnedTabsKey("u1")).not.toBe(pinnedTabsKey("u2"));
  });
  it("bozuk kayıt ve depolama yokken boş", () => {
    const s = memoryStorage();
    s.setItem(pinnedTabsKey("u1"), "{bozuk");
    expect(readPinned(s, "u1")).toEqual([]);
    expect(readPinned(null, "u1")).toEqual([]);
  });
  it("yazarken sınır uygulanır", () => {
    const s = memoryStorage();
    const many = Array.from({ length: PINNED_TABS_MAX + 3 }, (_, i) => `t${i}`);
    writePinned(s, "u1", many);
    expect(readPinned(s, "u1")).toHaveLength(PINNED_TABS_MAX);
  });
  it("yazamayan depolama hata atmaz", () => {
    const s = {
      getItem: () => null,
      setItem: () => {
        throw new Error("quota");
      },
    };
    expect(() => writePinned(s, "u1", ["a"])).not.toThrow();
  });
});

describe("matchesTab", () => {
  it("Türkçe harf ve büyük/küçük harf duyarsız", () => {
    expect(matchesTab("İletişim geçmişi", "iletisim")).toBe(true);
    expect(matchesTab("Dilekçeler", "DILEK")).toBe(true);
    expect(matchesTab("Arşiv", "arsiv")).toBe(true);
    expect(matchesTab("Arşiv", "sgk")).toBe(false);
  });
  it("boş arama hepsini gösterir", () => {
    expect(matchesTab("Defterler", "  ")).toBe(true);
  });
});
