import { describe, expect, it } from "vitest";

import { queueReason } from "./luca-queue";

const now = Date.parse("2026-12-02T10:00:00Z");
const seen = (secAgo: number) => new Date(now - secAgo * 1000).toISOString();
const helper = (
  over: Partial<{
    enabled: boolean;
    discovery_active: boolean;
    login_wait: boolean;
    map_placeholder: boolean;
    browser_open: boolean;
    last_error: string;
  }> = {},
) => ({
  enabled: true,
  discovery_active: false,
  login_wait: false,
  map_placeholder: false,
  ...over,
});
const queued = { kind: "luca_bulk_export", status: "queued", approved: true };

describe("queueReason", () => {
  it("yalnız sıradaki görevde neden verir", () => {
    expect(queueReason({ ...queued, status: "running" }, null, now)).toBeNull();
  });

  it("onay bekleyen görev önce onay ister", () => {
    expect(queueReason({ ...queued, approved: false }, null, now)).toBe("approval");
  });

  it("aktarıcı yok, çevrimdışı ya da 2 dakikadan uzun sessiz", () => {
    expect(queueReason(queued, { luca_runner: null }, now)).toBe("offline");
    expect(queueReason(queued, { luca_runner: { online: false, last_seen_at: seen(10) } }, now)).toBe("offline");
    expect(queueReason(queued, { luca_runner: { online: true, last_seen_at: seen(180) } }, now)).toBe("offline");
  });

  it("heartbeat'teki yardımcı durumu sırasıyla", () => {
    const r = (h: ReturnType<typeof helper>) => ({ luca_runner: { online: true, last_seen_at: seen(20), helper: h } });
    expect(queueReason(queued, r(helper({ enabled: false, discovery_active: true })), now)).toBe("helper_off");
    expect(
      queueReason(queued, r(helper({ browser_open: false, last_error: "Edge kapandı.", discovery_active: true })), now),
    ).toBe("browser_closed");
    expect(queueReason(queued, r(helper({ browser_open: false })), now)).toBeNull();
    expect(queueReason(queued, r(helper({ discovery_active: true, login_wait: true })), now)).toBe("discovery");
    expect(queueReason(queued, r(helper({ login_wait: true })), now)).toBe("login");
    expect(queueReason(queued, r(helper({ map_placeholder: true })), now)).toBe("map_placeholder");
    expect(queueReason(queued, r(helper()), now)).toBeNull();
  });

  it("eski masaüstü (helper yok): sunucunun yer tutucu haritası", () => {
    const runner = { online: true, last_seen_at: seen(20) };
    expect(queueReason(queued, { luca_runner: runner, luca_map: { placeholder: true } }, now)).toBe("map_placeholder");
    expect(queueReason(queued, { luca_runner: runner, luca_map: { placeholder: false } }, now)).toBeNull();
  });
});
