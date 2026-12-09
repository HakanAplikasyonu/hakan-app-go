import { describe, expect, it } from "vitest";

import en from "@/locales/en/tenant.json";
import tr from "@/locales/tr/tenant.json";

import { MONTHLY_DOC_AUTO_REQUEST_KINDS } from "./monthly-doc-auto-request-setting";

describe("MONTHLY_DOC_AUTO_REQUEST_KINDS", () => {
  it("uses the backend's settings keys", () => {
    expect(MONTHLY_DOC_AUTO_REQUEST_KINDS.map((k) => k.key)).toEqual([
      "z_reports_auto_request",
      "expenses_auto_request",
      "purchase_invoices_auto_request",
    ]);
  });

  it("has Turkish and English texts for every switch", () => {
    for (const kind of MONTHLY_DOC_AUTO_REQUEST_KINDS) {
      for (const key of [kind.labelKey, kind.hintKey]) {
        const name = key.replace("tenant.", "");
        expect(tr).toHaveProperty(name);
        expect(en).toHaveProperty(name);
      }
    }
  });
});
