import { describe, expect, it } from "vitest";

import { isCancellable, SILENT_AGENT_MS } from "./agent-task-cancel";

const now = Date.parse("2026-11-29T10:00:00Z");
const at = (msAgo: number) => new Date(now - msAgo).toISOString();
const running = (msAgo: number) => ({
  status: "running",
  updated_at: at(msAgo),
});

describe("isCancellable (denetim K5)", () => {
  it("yüklemeye başlamamış görev iptal edilir", () => {
    for (const status of ["queued", "claimed", "waiting_user"]) {
      expect(isCancellable({ status, updated_at: at(0) }, now)).toBe(true);
    }
  });

  it("haber veren çalışan görev iptal edilmez, sessiz kalan edilir", () => {
    expect(isCancellable(running(20_000), now)).toBe(false);
    expect(isCancellable(running(SILENT_AGENT_MS + 1000), now)).toBe(true);
    const unknown = { status: "running", updated_at: "" };
    expect(isCancellable(unknown, now)).toBe(false);
  });

  it("biten görev iptal edilmez", () => {
    const old = at(SILENT_AGENT_MS * 10);
    for (const status of ["done", "partial", "failed", "needs_check"]) {
      expect(isCancellable({ status, updated_at: old }, now)).toBe(false);
    }
  });
});
