import { describe, expect, it } from "vitest";

import { runnerOnline, seenAgo } from "./last-seen";

const now = Date.parse("2026-12-02T10:00:00Z");
const ago = (sec: number) => new Date(now - sec * 1000).toISOString();

describe("seenAgo", () => {
  it("saniye, dakika, saat; bir günden eskiyse tarih", () => {
    expect(seenAgo(ago(20), now)).toEqual({ unit: "sec", count: 20 });
    expect(seenAgo(ago(150), now)).toEqual({ unit: "min", count: 2 });
    expect(seenAgo(ago(3 * 3600 + 5), now)).toEqual({ unit: "hour", count: 3 });
    expect(seenAgo(ago(2 * 86400), now)).toEqual({ unit: "date" });
    expect(seenAgo("bozuk", now)).toEqual({ unit: "date" });
  });

  it("çevrimiçi: sunucu öyle diyor ve son görülme 2 dakikadan yeni", () => {
    expect(runnerOnline({ online: true, last_seen_at: ago(30) }, now)).toBe(true);
    expect(runnerOnline({ online: true, last_seen_at: ago(200) }, now)).toBe(false);
    expect(runnerOnline({ online: false, last_seen_at: ago(5) }, now)).toBe(false);
    expect(runnerOnline({ online: true, last_seen_at: null }, now)).toBe(false);
  });
});
