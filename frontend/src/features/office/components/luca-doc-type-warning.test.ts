import { describe, expect, it } from "vitest";

import { missingDocTypes } from "./luca-doc-type-warning";

describe("missingDocTypes", () => {
  it("reads the kinds of LUCA_DOC_TYPE_MISSING", () => {
    expect(
      missingDocTypes({
        status: 409,
        code: "LUCA_DOC_TYPE_MISSING",
        details: [{ field: "kind", code: "dekont" }, { code: "z_raporu" }],
      }),
    ).toEqual(["dekont", "z_raporu"]);
  });
  it("is null for other errors", () => {
    expect(missingDocTypes({ status: 422, code: "NOTHING_TO_EXPORT" })).toBe(
      null,
    );
    expect(missingDocTypes(new Error("x"))).toBe(null);
  });
});
