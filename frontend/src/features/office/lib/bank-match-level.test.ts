import { describe, expect, it } from "vitest";

import enOffice from "@/locales/en/office.json";
import trOffice from "@/locales/tr/office.json";

import {
  EVIDENCE,
  amountOnly,
  evidenceOf,
  kindKeyword,
  lowConfidence,
  matchLevel,
} from "./bank-match-level";

describe("banka eşleştirme düzeyi ve kanıtları (#1167)", () => {
  it("puan eşleştiricinin eşikleriyle düzeye çevrilir", () => {
    expect(matchLevel(100)).toBe("strong");
    expect(matchLevel(80)).toBe("strong");
    expect(matchLevel(79)).toBe("likely");
    expect(matchLevel(50)).toBe("likely");
    expect(matchLevel(49)).toBe("weak");
    expect(matchLevel(0)).toBe("weak");
  });

  it("kanıtlar sırayla gelir, bilinmeyen parça atlanır", () => {
    expect(
      evidenceOf({ date: 6, amount_exact: 40, name: 10, other: 1 }),
    ).toEqual(["name", "amount_exact", "date"]);
    expect(evidenceOf({})).toEqual([]);
  });

  it("yalnız tutar tutan aday ayırt edilir; elle eşleşme uyarı almaz", () => {
    expect(amountOnly({ amount_exact: 40, date: 10 })).toBe(true);
    expect(amountOnly({ amount_less_fee: 25 })).toBe(true);
    expect(amountOnly({ amount_exact: 40, alias: 25 })).toBe(false);
    expect(amountOnly({ name: 10 })).toBe(false);
    expect(amountOnly({})).toBe(false);
    expect(amountOnly({ manual: 100 })).toBe(false);
  });

  it("kelime adımının anahtar kelimesi okunur", () => {
    expect(kindKeyword("keyword", "kelime MASRAF")).toBe("MASRAF");
    expect(kindKeyword("keyword", "kelime EFT UCRETI")).toBe("EFT UCRETI");
    expect(kindKeyword("bank_code", "kelime MASRAF")).toBeNull();
    expect(kindKeyword("keyword", null)).toBeNull();
    expect(kindKeyword("keyword", "cari supplier")).toBeNull();
  });

  it("güven 0,70'in altında uyarıdır", () => {
    expect(lowConfidence("0.40")).toBe(true);
    expect(lowConfidence("0.69")).toBe(true);
    expect(lowConfidence("0.70")).toBe(false);
    expect(lowConfidence("0.95")).toBe(false);
    expect(lowConfidence(null)).toBe(false);
  });

  it("her kanıt ve düzeyin Türkçe ve İngilizce metni var", () => {
    for (const messages of [trOffice, enOffice] as Record<string, string>[]) {
      for (const k of EVIDENCE) {
        expect(messages[`bank.matching.reason_${k}`], k).toBeTruthy();
      }
      for (const l of ["strong", "likely", "weak"]) {
        expect(messages[`bank.matching.level_${l}`], l).toBeTruthy();
      }
    }
  });
});
