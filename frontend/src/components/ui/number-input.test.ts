import { describe, expect, it } from "vitest";

import { cleanNumberText } from "./number-input";

describe("cleanNumberText", () => {
  it("tam sayı alanında yalnız rakam kalır", () => {
    expect(cleanNumberText("12a3,5")).toBe("1235");
    expect(cleanNumberText("-4")).toBe("4");
  });

  it("ondalık alanda virgül ve nokta kalır", () => {
    expect(cleanNumberText("₺ 1.250,50 TL", { decimal: true })).toBe(
      "1.250,50",
    );
    expect(cleanNumberText("-5", { decimal: true })).toBe("5");
  });

  it("eksi yalnız izinliyse ve başta kalır", () => {
    const o = { decimal: true, negative: true };
    expect(cleanNumberText("-1.250,5", o)).toBe("-1.250,5");
    expect(cleanNumberText("12-5", o)).toBe("125");
  });
});
