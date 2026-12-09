import { describe, expect, it } from "vitest";

import {
  engagementLabel,
  pickEngagement,
  sortEngagementOptions,
  type EngagementOption,
} from "./engagement-options";

const o = (engagement: string, title = "", taxId = ""): EngagementOption => ({
  engagement,
  title,
  taxId,
});

// API sırası: en yeni önce.
const options = [
  o("e3", "Zeytin Ltd", "333"),
  o("e2", "", ""),
  o("e1", "Çınar A.Ş.", "111"),
  o("e4", "", "4444"),
];

describe("engagementLabel", () => {
  it("prefers the title, then the tax id, never the raw uuid", () => {
    expect(engagementLabel(o("x", "Atlas", "1"))).toBe("Atlas");
    expect(engagementLabel(o("x", "", "1"))).toBe("1");
    expect(engagementLabel(o("x"))).toBe("…");
  });
});

describe("sortEngagementOptions", () => {
  it("sorts by Turkish title (tax id when no title), unnamed last", () => {
    expect(sortEngagementOptions(options).map((x) => x.engagement)).toEqual([
      "e4",
      "e1",
      "e3",
      "e2",
    ]);
  });
  it("does not change the given list", () => {
    sortEngagementOptions(options);
    expect(options[0].engagement).toBe("e3");
  });
});

describe("pickEngagement", () => {
  const sorted = sortEngagementOptions([options[0], options[2]]);
  it("defaults to the first of the list as shown (alphabetical)", () => {
    expect(pickEngagement(sorted, "")?.engagement).toBe("e1");
  });
  it("takes the address, then the preferred one", () => {
    expect(pickEngagement(sorted, "e3")?.engagement).toBe("e3");
    expect(pickEngagement(sorted, "", "e3")?.engagement).toBe("e3");
    expect(pickEngagement(sorted, "e1", "e3")?.engagement).toBe("e1");
  });
  it("falls back to the first when the address names an unknown one", () => {
    expect(pickEngagement(sorted, "gone")?.engagement).toBe("e1");
  });
  it("is null while the list is empty", () => {
    expect(pickEngagement([], "")).toBeNull();
  });
});
