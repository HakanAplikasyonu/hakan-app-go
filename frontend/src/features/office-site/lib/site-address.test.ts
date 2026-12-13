import { describe, expect, it } from "vitest";

import { siteAddress } from "./site-address";

describe("siteAddress", () => {
  it("yol biçiminde yazılan alt alan adını koyar", () => {
    expect(
      siteAddress("https://app.example.com/site/ornek", "ornek", "yeni"),
    ).toBe("https://app.example.com/site/yeni");
  });
  it("alt alan adı biçiminde de", () => {
    expect(siteAddress("https://ornek.ofis.example.com", "ornek", "yeni")).toBe(
      "https://yeni.ofis.example.com",
    );
  });
  it("boşsa kayıtlı ad kalır", () => {
    expect(
      siteAddress("https://app.example.com/site/ornek", "ornek", "  "),
    ).toBe("https://app.example.com/site/ornek");
  });
  it("sunucu localhost diyorsa açık olan adres kullanılır", () => {
    expect(
      siteAddress(
        "http://localhost:3000/site/ornek",
        "ornek",
        "ornek",
        "https://app.example.com",
      ),
    ).toBe("https://app.example.com/site/ornek");
    // Yerelde geliştirirken localhost kalır.
    expect(
      siteAddress(
        "http://localhost:3000/site/ornek",
        "ornek",
        "ornek",
        "http://localhost:3000",
      ),
    ).toBe("http://localhost:3000/site/ornek");
  });
});
