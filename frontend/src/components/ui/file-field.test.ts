import { describe, expect, it } from "vitest";

import { matchesAccept } from "./file-field";

const f = (name: string, type = "") => ({ name, type });

describe("matchesAccept", () => {
  it("accept yoksa her dosya uyar", () => {
    expect(matchesAccept(f("a.exe"), undefined)).toBe(true);
  });

  it("uzantıya büyük/küçük harf ayırmadan bakar", () => {
    expect(matchesAccept(f("Defter.XLSX"), ".xlsx,.csv")).toBe(true);
    expect(matchesAccept(f("defter.pdf"), ".xlsx, .csv")).toBe(false);
  });

  it("MIME türüne ve joker türe bakar", () => {
    expect(matchesAccept(f("x", "application/pdf"), "application/pdf")).toBe(
      true,
    );
    expect(matchesAccept(f("x", "image/png"), "image/*")).toBe(true);
    expect(matchesAccept(f("x", "text/plain"), "image/*,.pdf")).toBe(false);
  });
});
