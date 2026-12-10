import { describe, expect, it } from "vitest";

import { keywordFieldOf, parseKeywords, parseTaxIds } from "./office-rules";

describe("parseKeywords / keywordFieldOf", () => {
  it("splits on commas and new lines", () => {
    expect(parseKeywords(" kargo, ,nakliye\nkurye ")).toEqual([
      "kargo",
      "nakliye",
      "kurye",
    ]);
  });

  it("defaults to the item name for old rules", () => {
    expect(keywordFieldOf(undefined)).toBe("item_name");
    expect(keywordFieldOf("note")).toBe("note");
    expect(keywordFieldOf("body")).toBe("item_name");
  });
});

describe("parseTaxIds", () => {
  it("splits on commas, semicolons, spaces and new lines", () => {
    const out = parseTaxIds("1111111111, 2222222222\n33333333333;\t1111111111");
    expect(out.ids).toEqual(["1111111111", "2222222222", "33333333333"]);
    expect(out.duplicates).toBe(1);
    expect(out.invalid).toEqual([]);
  });

  it("drops separators inside a number and reports bad parts", () => {
    const out = parseTaxIds("111-111-1111\nabc 12345");
    expect(out.ids).toEqual(["1111111111"]);
    expect(out.invalid).toEqual(["abc", "12345"]);
  });

  it("is empty for blank text", () => {
    expect(parseTaxIds("  \n ")).toEqual({
      ids: [],
      invalid: [],
      duplicates: 0,
    });
  });
});
