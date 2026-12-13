import { describe, expect, it } from "vitest";

import tr from "@/locales/tr/office.json";

import { warningLabel } from "../components/month-record-parts";
import type { RecordWarning } from "./month-records";

const dict = tr as Record<string, string>;
const t = (key: string) => dict[key.replace(/^office\./, "")] ?? key;

const check = (code: string): RecordWarning => ({
  kind: "check",
  key: `c:${code}`,
  code,
  severity: "warning",
});

// #1167 UX: masraf fişinin okuma kontrolü Z raporu metni yazmaz.
describe("read check texts", () => {
  const codes = [
    "READ_VAT_SUM_MISMATCH",
    "READ_VAT_TOTAL_MISMATCH",
    "READ_VAT_RATE_MISMATCH",
    "READ_PAYMENT_MISMATCH",
    "READ_VAT_RATE_NOT_LEGAL",
    "READ_DATE_IN_FUTURE",
    "READ_TAX_ID_INVALID",
    "READ_OKC_SERIAL_MISSING",
  ];

  it("an expense never reads as a Z report", () => {
    for (const code of codes) {
      const text = warningLabel(t, check(code), "tr", "expense");
      expect(text, code).not.toBe(code);
      expect(text, code).not.toMatch(/Z sürekliliği|raporun|Z rapor/);
    }
  });

  it("a Z report keeps its own texts", () => {
    expect(
      warningLabel(t, check("READ_OKC_SERIAL_MISSING"), "tr", "z_report"),
    ).toMatch(/Z sürekliliği/);
  });
});
