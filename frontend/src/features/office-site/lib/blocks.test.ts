import { describe, expect, it } from "vitest";

import {
  move,
  newBlock,
  paragraphs,
  safeHref,
  telLink,
  textOn,
  whatsappLink,
} from "./blocks";

describe("office site blocks", () => {
  it("gives a new block a free id and its kind's fields", () => {
    const a = newBlock("services", "Hizmetler", []);
    expect(a).toEqual({
      id: "services",
      kind: "services",
      hidden: false,
      title: "Hizmetler",
      items: [],
    });
    expect(newBlock("services", "x", [a]).id).toBe("services-2");
    expect(newBlock("contact", "İletişim", []).contact).toEqual({});
    expect(newBlock("about", "Hakkımızda", []).items).toBeUndefined();
  });
  it("moves within bounds", () => {
    expect(move([1, 2, 3], 0, 1)).toEqual([2, 1, 3]);
    expect(move([1, 2, 3], 0, -1)).toEqual([1, 2, 3]);
    expect(move([1, 2, 3], 2, 1)).toEqual([1, 2, 3]);
  });
  it("splits paragraphs on blank lines", () => {
    expect(paragraphs("a\nb\n\n  \nc ")).toEqual(["a\nb", "c"]);
    expect(paragraphs(undefined)).toEqual([]);
  });
  it("builds contact links", () => {
    expect(whatsappLink("+90 532 123 45 67")).toBe(
      "https://wa.me/905321234567",
    );
    expect(telLink("0 (212) 555-00-00")).toBe("tel:02125550000");
  });
  it("keeps only safe links", () => {
    expect(safeHref("#iletisim")).toBe("#iletisim");
    expect(safeHref("https://example.com")).toBe("https://example.com");
    expect(safeHref("javascript:alert(1)")).toBeUndefined();
    expect(safeHref("http://example.com")).toBeUndefined();
  });
  it("picks a readable text color", () => {
    expect(textOn("#1f6f5c")).toBe("#ffffff");
    expect(textOn("#ffeb3b")).toBe("#111827");
    expect(textOn("bad")).toBe("#ffffff");
  });
});
