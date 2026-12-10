import { describe, expect, it } from "vitest";

import { tenantQueryKeys } from "../services/tenant.service";
import { tenantSlugFromPath } from "./slug-from-path";

describe("tenantSlugFromPath", () => {
  it("reads the office of a tenant page", () => {
    expect(tenantSlugFromPath("/t/demo-ofis")).toBe("demo-ofis");
    expect(tenantSlugFromPath("/t/demo-ofis/command?x=1")).toBe("demo-ofis");
    expect(tenantSlugFromPath("/t/%C3%B6rnek/taxpayers")).toBe("örnek");
  });

  it("is null elsewhere", () => {
    expect(tenantSlugFromPath("/t")).toBeNull();
    expect(tenantSlugFromPath("/login")).toBeNull();
    expect(tenantSlugFromPath(null)).toBeNull();
  });

  it("keeps a malformed escape as it is", () => {
    expect(tenantSlugFromPath("/t/%E0%A4%A/x")).toBe("%E0%A4%A");
  });
});

describe("tenantQueryKeys.context", () => {
  it("is keyed by the office only (not the user), case-insensitive", () => {
    expect(tenantQueryKeys.context("Demo")).toEqual([
      "tenant",
      "demo",
      "context",
    ]);
  });
});
