import { describe, expect, it } from "vitest";

import type { ApiDataWarningPage } from "../services/warnings.service";

import { decideInPage, isPendingDecision } from "./warning-decision";

const page = {
  items: [
    {
      uuid: "w1",
      status: "open",
      resolution_note: null,
      resolved_at: null,
      resolved_by_name: null,
    },
    {
      uuid: "w2",
      status: "acknowledged",
      resolution_note: "eski",
      resolved_at: "2026-01-01T00:00:00Z",
      resolved_by_name: "Ayşe",
    },
  ],
  total: 2,
  limit: 50,
  offset: 0,
} as unknown as ApiDataWarningPage;

const at = "2026-12-09T10:00:00Z";

describe("decideInPage", () => {
  it("shows the decision on the open warning at once", () => {
    const next = decideInPage(page, {
      uuid: "w1",
      action: "resolve",
      note: "düzeltildi",
      by: "Mehmet",
      at,
    });
    expect(next.items[0]).toMatchObject({
      status: "resolved",
      resolution_note: "düzeltildi",
      resolved_at: at,
      resolved_by_name: "Mehmet",
    });
    expect(isPendingDecision(next.items[0])).toBe(true);
    expect(isPendingDecision(next.items[1])).toBe(false);
    expect(next.items[1]).toBe(page.items[1]);
    expect(next.total).toBe(2);
  });

  it("maps acknowledge to acknowledged", () => {
    const next = decideInPage(page, {
      uuid: "w1",
      action: "acknowledge",
      note: "kalsın",
      by: null,
      at,
    });
    expect(next.items[0].status).toBe("acknowledged");
    expect(next.items[0].resolved_by_name).toBeNull();
  });

  it("leaves the page alone when the warning is absent or already decided", () => {
    const d = { action: "resolve", note: "n", by: null, at } as const;
    expect(decideInPage(page, { ...d, uuid: "x" })).toBe(page);
    expect(decideInPage(page, { ...d, uuid: "w2" })).toBe(page);
  });
});
