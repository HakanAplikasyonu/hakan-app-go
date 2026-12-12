import { describe, expect, it } from "vitest";

import type { Brand } from "@/features/brand-kit/services/brand-kit.service";

import type { OfficeSite } from "../services/office-site.service";
import {
  BLOCK_KINDS,
  defaultConsent,
  hasDate,
  hasImage,
  hasItems,
  longDate,
  newBlock,
  SECTION_ANCHOR,
  siteTheme,
} from "./blocks";

const site: OfficeSite = {
  title: "Örnek Ofis",
  description: "",
  color: "#1f6f5c",
  index: true,
  blocks: [],
};

const brand = {
  primary_color: "#7a1f2b",
  secondary_color: "#f4ece6",
  accent_color: null,
  font: "klasik",
  slogan: "Güvenilir danışmanlık",
  phone: "",
  email: "",
  website: "",
  address: "",
  public_index: false,
  name: "Örnek Ofis",
  slug: "ornek-ofis",
  logo_light_url: null,
  logo_dark_url: null,
  contact_line: "",
} satisfies Brand;

describe("office site theme (#1167)", () => {
  it("uses the site color without a brand kit", () => {
    const th = siteTheme(site);
    expect(th.template).toBe("klasik");
    expect(th.primary).toBe("#1f6f5c");
    expect(th.onPrimary).toBe("#ffffff");
    expect(th.slogan).toBeUndefined();
  });
  it("takes colors, font and slogan from a saved kit", () => {
    const th = siteTheme({ ...site, template: "modern" }, brand);
    expect(th.template).toBe("modern");
    expect(th.primary).toBe("#7a1f2b");
    expect(th.secondary).toBe("#f4ece6");
    expect(th.font).toContain("Georgia");
    expect(th.slogan).toBe("Güvenilir danışmanlık");
  });
  it("falls back on a broken color", () => {
    expect(siteTheme({ ...site, color: "kırmızı" }).primary).toBe("#1f6f5c");
  });
});

describe("new blocks (#1167)", () => {
  it("knows every kind's anchor and fields", () => {
    for (const k of BLOCK_KINDS) expect(SECTION_ANCHOR[k]).toBeTruthy();
    expect(hasItems("articles")).toBe(true);
    expect(hasDate("articles")).toBe(true);
    expect(hasDate("services")).toBe(false);
    expect(hasImage("banner")).toBe(true);
    expect(hasImage("about")).toBe(true);
    expect(hasImage("services")).toBe(false);
  });
  it("starts the signup block with the consent notice", () => {
    const b = newBlock("signup", "Mükellefimiz olun", []);
    expect(b.text).toBe(defaultConsent);
    expect(b.items).toBeUndefined();
  });
  it("writes dates in Turkish", () => {
    expect(longDate("2026-12-03", "tr")).toBe("3 Aralık 2026");
    expect(longDate("bozuk", "tr")).toBe("");
  });
});
