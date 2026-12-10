import { describe, expect, it } from "vitest";

import { remainingOffsets } from "./paging";

describe("remainingOffsets", () => {
  it("asks nothing more when the first page holds every row", () => {
    expect(remainingOffsets(0, 200)).toEqual([]);
    expect(remainingOffsets(200, 200)).toEqual([]);
  });

  it("follows the server's total", () => {
    expect(remainingOffsets(201, 200)).toEqual([200]);
    expect(remainingOffsets(650, 200)).toEqual([200, 400, 600]);
  });

  it("is bounded", () => {
    expect(remainingOffsets(1_000_000, 200, 5)).toEqual([200, 400, 600, 800]);
    expect(remainingOffsets(500, 0)).toEqual([]);
  });
});
