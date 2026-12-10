import { describe, expect, it } from "vitest";

import { parseTaxIds } from "./office-rules";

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
