import { describe, expect, it } from "vitest";

import { cariExample, cariOpeningError } from "./cari-opening";

describe("cariExample", () => {
  it("mirrors the backend examples", () => {
    const d = { prefix: "", fixedCode: "" };
    expect(cariExample("120", { ...d, method: "sequential" })).toBe(
      "120.01.001",
    );
    expect(
      cariExample("120", { ...d, method: "sequential", prefix: "120.10" }),
    ).toBe("120.10.001");
    expect(
      cariExample("320", { ...d, method: "tax_id", prefix: "320.10" }),
    ).toBe("320.10.<VKN/TCKN>");
    expect(
      cariExample("120", { ...d, method: "first_letter", prefix: "120.10" }),
    ).toBe("120.10.A.01");
    expect(
      cariExample("320", { ...d, method: "fixed", fixedCode: "320.01.999" }),
    ).toBe("320.01.999");
  });
});

describe("cariOpeningError", () => {
  it("checks the prefix and the fixed account", () => {
    const d = { method: "sequential" as const, prefix: "", fixedCode: "" };
    expect(cariOpeningError("120", d)).toBeNull();
    expect(cariOpeningError("120", { ...d, prefix: "320.10" })).toBe("prefix");
    expect(cariOpeningError("120", { ...d, prefix: "120.A" })).toBe("prefix");
    expect(cariOpeningError("120", { ...d, method: "fixed" })).toBe("fixed");
    expect(
      cariOpeningError("120", {
        ...d,
        method: "fixed",
        fixedCode: "120.01.999",
      }),
    ).toBeNull();
  });
});
