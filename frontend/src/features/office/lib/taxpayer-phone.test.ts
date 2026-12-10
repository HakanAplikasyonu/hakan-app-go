import { describe, expect, it } from "vitest";

import {
  displayPhone,
  formatPhoneInput,
  normalizePhoneE164,
  telHref,
} from "./taxpayer-phone";

// Numaralar uydurmadır (555 000 00 xx).

describe("normalizePhoneE164", () => {
  it("accepts the Turkish forms the server accepts", () => {
    for (const raw of [
      "0555 000 00 01",
      "05550000001",
      "5550000001",
      "+90 555 000 00 01",
      "+90 (555) 000-0001",
      "905550000001",
      "0555.000.00.01",
    ]) {
      expect(normalizePhoneE164(raw)).toBe("+905550000001");
    }
    expect(normalizePhoneE164("0212 000 00 01")).toBe("+902120000001");
    expect(normalizePhoneE164("0850 000 00 01")).toBe("+908500000001");
  });

  it("keeps a foreign number written with +", () => {
    expect(normalizePhoneE164("+49 151 0000 0001")).toBe("+4915100000001");
  });

  it("rejects the rest", () => {
    for (const raw of [
      "",
      "12345",
      "0655 000 00 01",
      "0555 000 00 0x",
      "+0 123 456 789",
      "0555 000 00 01 +",
      "tel: 0555 000 00 01",
    ]) {
      expect(normalizePhoneE164(raw)).toBeNull();
    }
  });
});

describe("displayPhone / telHref", () => {
  it("groups a Turkish number and leaves a foreign one", () => {
    expect(displayPhone("+905550000001")).toBe("+90 555 000 00 01");
    expect(displayPhone("+4915100000001")).toBe("+4915100000001");
    expect(telHref("+905550000001")).toBe("tel:+905550000001");
  });

  it("round-trips through the normalizer", () => {
    expect(normalizePhoneE164(displayPhone("+905550000001"))).toBe(
      "+905550000001",
    );
  });
});

describe("formatPhoneInput", () => {
  it("formats as you type", () => {
    expect(formatPhoneInput("5")).toBe("+90 5");
    expect(formatPhoneInput("0555")).toBe("+90 555");
    expect(formatPhoneInput("+90 5550")).toBe("+90 555 0");
    expect(formatPhoneInput("05550000001")).toBe("+90 555 000 00 01");
    expect(formatPhoneInput("+90 (555) 000-00-01")).toBe("+90 555 000 00 01");
  });

  it("caps at ten national digits", () => {
    expect(formatPhoneInput("+90 555 000 00 0123")).toBe("+90 555 000 00 01");
  });

  it("lets the user delete the prefix", () => {
    expect(formatPhoneInput("+9")).toBe("+9");
    expect(formatPhoneInput("+")).toBe("+");
    expect(formatPhoneInput("")).toBe("");
  });

  it("leaves foreign numbers and odd input alone", () => {
    expect(formatPhoneInput("+49 151")).toBe("+49 151");
    expect(formatPhoneInput("abc")).toBe("abc");
    expect(formatPhoneInput("9055")).toBe("9055");
  });
});
