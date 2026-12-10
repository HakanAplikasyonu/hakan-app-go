import { describe, expect, it } from "vitest";

import { LUCA_INVOICE_LINE_MODES, lineModeOf } from "./luca-line-mode";

describe("lineModeOf (#1160)", () => {
  it("lists the default first", () => {
    expect(LUCA_INVOICE_LINE_MODES).toEqual(["vat_rate", "item"]);
  });

  it("keeps a known mode and falls back to vat_rate", () => {
    expect(lineModeOf("item")).toBe("item");
    expect(lineModeOf("vat_rate")).toBe("vat_rate");
    expect(lineModeOf(undefined)).toBe("vat_rate");
    expect(lineModeOf(null)).toBe("vat_rate");
    expect(lineModeOf("kalem")).toBe("vat_rate");
  });
});
