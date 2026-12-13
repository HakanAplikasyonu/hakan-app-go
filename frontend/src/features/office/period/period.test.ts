import { describe, expect, it } from "vitest";

import { pageUsesPeriod } from "./period";

describe("pageUsesPeriod", () => {
  it("hides the period picker on pages without a period", () => {
    expect(pageUsesPeriod("/t/demo/mevzuat")).toBe(false);
    expect(pageUsesPeriod("/t/demo/kurumsal-kimlik")).toBe(false);
    expect(pageUsesPeriod("/t/demo/site")).toBe(false);
    expect(pageUsesPeriod("/t/demo/site/posts")).toBe(false);
    expect(pageUsesPeriod("/t/demo/effort")).toBe(false);
  });

  it("keeps it everywhere else", () => {
    expect(pageUsesPeriod("/t/demo")).toBe(true);
    expect(pageUsesPeriod("/t/demo/todo")).toBe(true);
    expect(pageUsesPeriod("/t/demo/transfers")).toBe(true);
    expect(pageUsesPeriod("/t/demo/engagements/x/month")).toBe(true);
    expect(pageUsesPeriod("/t/demo/sites")).toBe(true);
  });
});
