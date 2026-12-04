import { describe, expect, it } from "vitest";

import type { OfficePortal } from "@/features/tenant/services/official-portals.service";

import { shownPortals } from "./official-portals-setting";

const portal = (key: string, shown: boolean) =>
  ({ key, shown }) as OfficePortal;

describe("shownPortals", () => {
  const list = [portal("a", true), portal("b", false)];

  it("uses the defaults until the office chooses", () => {
    expect(shownPortals(list, undefined)).toEqual(["a"]);
    expect(shownPortals(list, "a")).toEqual(["a"]);
  });

  it("uses the saved list, also when it is empty", () => {
    expect(shownPortals(list, ["b", "gone"])).toEqual(["b"]);
    expect(shownPortals(list, [])).toEqual([]);
  });
});
