import { describe, expect, it } from "vitest";

import { rowWindow, visibleRange } from "./row-window";

describe("visibleRange", () => {
  it("renders the rows in view plus the overscan", () => {
    expect(visibleRange(0, 400, 40, 1000, 5)).toEqual({ start: 0, end: 15 });
    expect(visibleRange(40 * 100, 400, 40, 1000, 5)).toEqual({
      start: 95,
      end: 115,
    });
  });

  it("stays inside the list", () => {
    expect(visibleRange(40 * 999, 400, 40, 1000, 5).end).toBe(1000);
    expect(visibleRange(40 * 5000, 400, 40, 1000, 5).start).toBeLessThanOrEqual(
      1000,
    );
    expect(visibleRange(-50, 400, 40, 10, 5)).toEqual({ start: 0, end: 10 });
    expect(visibleRange(0, 400, 40, 0)).toEqual({ start: 0, end: 0 });
    expect(visibleRange(0, 400, 0, 10)).toEqual({ start: 0, end: 0 });
  });
});

describe("rowWindow", () => {
  it("adds the spacer heights of the rows not rendered", () => {
    expect(rowWindow(40 * 100, 400, 40, 1000, { overscan: 5 })).toEqual({
      start: 95,
      end: 115,
      padTop: 95 * 40,
      padBottom: (1000 - 115) * 40,
    });
  });

  it("renders every row when turned off", () => {
    expect(rowWindow(4000, 400, 40, 30, { enabled: false })).toEqual({
      start: 0,
      end: 30,
      padTop: 0,
      padBottom: 0,
    });
  });

  it("keeps padTop + rows + padBottom equal to the full height", () => {
    const count = 537;
    for (const top of [0, 1234, 9999, 40 * 536]) {
      const w = rowWindow(top, 600, 40, count);
      expect(w.padTop + (w.end - w.start) * 40 + w.padBottom).toBe(count * 40);
    }
  });
});
