import { describe, expect, it } from "vitest";

import { alreadyExported } from "./luca-already-exported";

describe("alreadyExported", () => {
  it("reads when and how many from a second download's 422", () => {
    expect(
      alreadyExported({
        status: 422,
        code: "NOTHING_TO_EXPORT",
        details: [
          {
            field: "exported_at",
            code: "DOCUMENT_ALREADY_EXPORTED",
            message: "2026-11-05T09:30:00Z",
          },
          { field: "count", code: "DOCUMENT_ALREADY_EXPORTED", message: "2" },
        ],
      }),
    ).toEqual({ at: "2026-11-05T09:30:00Z", count: 2 });
  });
  it("is null for an empty period and other errors", () => {
    expect(
      alreadyExported({ status: 422, code: "NOTHING_TO_EXPORT", details: [] }),
    ).toBe(null);
    expect(
      alreadyExported({
        status: 409,
        code: "LUCA_DOC_TYPE_MISSING",
        details: [{ field: "kind", code: "dekont" }],
      }),
    ).toBe(null);
    expect(alreadyExported(new Error("x"))).toBe(null);
  });
});
