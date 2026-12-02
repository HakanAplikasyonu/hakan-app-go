import { describe, expect, it } from "vitest";

import { runnerReason } from "./runner-reason";

describe("runnerReason", () => {
  it("aktarıcı yoksa ya da sorun yoksa boş", () => {
    expect(runnerReason(null)).toBeNull();
    expect(runnerReason({ online: true, helper: null })).toBeNull();
    expect(
      runnerReason({ online: true, helper: { enabled: true, browser_open: true } }),
    ).toBeNull();
  });

  it("çevrimdışıyken son bildirilen sorunu taşır", () => {
    expect(runnerReason({ online: false })).toEqual({ kind: "offline" });
    expect(
      runnerReason({
        online: false,
        helper: { enabled: true, browser_open: false, last_error: "Edge kapandı." },
      }),
    ).toEqual({ kind: "offline", detail: "Edge kapandı." });
  });

  it("yardımcı kapalı, Edge kapandı ve diğer sorun", () => {
    expect(runnerReason({ online: true, helper: { enabled: false } })).toEqual({
      kind: "helper_off",
    });
    expect(
      runnerReason({
        online: true,
        helper: { enabled: true, browser_open: false, last_error: "Edge kapandı." },
      }),
    ).toEqual({ kind: "browser_closed" });
    expect(
      runnerReason({
        online: true,
        helper: { enabled: true, browser_open: true, last_error: "Ofis ayarı okunamadı." },
      }),
    ).toEqual({ kind: "error", detail: "Ofis ayarı okunamadı." });
  });

  it("eski masaüstü browser_open göndermezse Edge kapandı denmez", () => {
    expect(runnerReason({ online: true, helper: { enabled: true } })).toBeNull();
  });
});
