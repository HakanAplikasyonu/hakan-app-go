import { describe, expect, it } from "vitest";

import {
  isHexColor,
  kindTitle,
  readableOn,
  turkishDate,
  websiteLabel,
} from "./brand";
import {
  bulkShareText,
  publicPostPath,
  shareText,
  whatsappHref,
} from "./share-text";
import { initials, wrapLines } from "./square-card";

describe("brand", () => {
  it("picks a readable text color like the PDF", () => {
    expect(readableOn("#ffffff")).toBe("#111827");
    expect(readableOn("#1f4e79")).toBe("#ffffff");
    expect(readableOn("#e0a526")).toBe("#111827");
  });
  it("checks colors and formats labels", () => {
    expect(isHexColor("#0f766e")).toBe(true);
    expect(isHexColor("mavi")).toBe(false);
    expect(websiteLabel("https://www.ornek.example/")).toBe(
      "www.ornek.example",
    );
    expect(turkishDate("2026-12-11")).toBe("11 Aralık 2026");
    expect(kindTitle("TEBLİĞLER")).toBe("Tebliğler");
    expect(kindTitle(" ")).toBe("Mevzuat");
  });
});

describe("share text", () => {
  const post = {
    title: "KDV tebliği",
    note: "Kısa not.",
    url: "https://app.example/mevzuat/ornek/1",
  };
  it("builds one share", () => {
    expect(shareText(post, "Örnek Mali Müşavirlik")).toBe(
      "*KDV tebliği*\n\nKısa not.\n\nhttps://app.example/mevzuat/ornek/1\n\n— Örnek Mali Müşavirlik",
    );
    expect(
      shareText({ ...post, note: "a ".repeat(500) }, "").endsWith(
        "…\n\nhttps://app.example/mevzuat/ornek/1",
      ),
    ).toBe(true);
  });
  it("builds a bulk share and links", () => {
    const text = bulkShareText(
      [post, { ...post, title: "SGK" }],
      "Ofis",
      "Mevzuat özeti",
    );
    expect(text).toContain("1. KDV tebliği");
    expect(text).toContain("2. SGK");
    expect(text.endsWith("— Ofis")).toBe(true);
    expect(whatsappHref("a b")).toBe("https://wa.me/?text=a%20b");
    expect(publicPostPath("ornek", "x")).toBe("/mevzuat/ornek/x");
  });
});

describe("square card", () => {
  const measure = (t: string) => t.length * 10;
  it("wraps and clips lines", () => {
    expect(wrapLines(measure, "bir iki üç dört", 80, 3)).toEqual([
      "bir iki",
      "üç dört",
    ]);
    const clipped = wrapLines(measure, "bir iki üç dört beş altı yedi", 80, 2);
    expect(clipped).toHaveLength(2);
    expect(clipped[1].endsWith("…")).toBe(true);
  });
  it("makes initials", () => {
    expect(initials("örnek şirin güneş")).toBe("ÖŞ");
  });
});
