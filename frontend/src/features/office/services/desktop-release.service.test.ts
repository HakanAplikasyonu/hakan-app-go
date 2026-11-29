import { afterEach, describe, expect, it, vi } from "vitest";

import {
  compareSemver,
  fetchLatestDesktopRelease,
  pickDesktopRelease,
} from "./desktop-release.service";

const asset = (name: string) => ({
  name,
  browser_download_url: `https://github.com/x/releases/download/${name}`,
});

const beta = (n: number, publishedAt: string) => ({
  tag_name: `desktop-v0.1.0-beta.${n}`,
  prerelease: true,
  published_at: publishedAt,
  assets: [
    asset(`Hakan_0.1.0-beta.${n}_universal.dmg`),
    asset(`Hakan_0.1.0-beta.${n}_x64_en-US.msi`),
  ],
});

describe("compareSemver", () => {
  it("orders numeric prerelease parts as numbers, not strings", () => {
    const sorted = ["0.1.0-beta.8", "0.1.0-beta.10", "0.1.0-beta.6", "0.1.0", "0.1.0-beta.9"].sort(
      compareSemver,
    );
    expect(sorted).toEqual([
      "0.1.0",
      "0.1.0-beta.10",
      "0.1.0-beta.9",
      "0.1.0-beta.8",
      "0.1.0-beta.6",
    ]);
    expect(compareSemver("0.2.0-beta.1", "0.1.0")).toBeLessThan(0);
    expect(compareSemver("1.0.0-alpha", "1.0.0-beta")).toBeGreaterThan(0);
    expect(compareSemver("1.0.0", "1.0.0")).toBe(0);
  });
});

describe("pickDesktopRelease", () => {
  it("returns null without desktop releases", () => {
    expect(pickDesktopRelease([])).toBeNull();
    expect(
      pickDesktopRelease([
        { tag_name: "v1.0.0", assets: [asset("a.dmg")] },
        { tag_name: "desktop-v0.1.0", draft: true, assets: [asset("b.dmg")] },
        { tag_name: "desktop-v0.2.0", assets: [asset("latest.json")] },
        { tag_name: "desktop-beta-latest", assets: [asset("c.dmg")] },
      ]),
    ).toBeNull();
  });

  it("picks the highest version even when an older one was published later", () => {
    // Yayın tarihi ya da GitHub'ın liste sırası sürüm sırası değildir.
    const r = pickDesktopRelease([
      beta(6, "2026-11-29T18:00:00Z"),
      beta(10, "2026-11-29T10:00:00Z"),
      beta(8, "2026-11-29T15:46:37Z"),
      beta(7, "2026-11-29T15:03:16Z"),
    ]);
    expect(r?.version).toBe("0.1.0-beta.10");
    expect(r?.prerelease).toBe(true);
    expect(r?.mac?.name).toBe("Hakan_0.1.0-beta.10_universal.dmg");
    expect(r?.stable).toBeUndefined();
  });

  it("offers the newest stable next to a newer beta", () => {
    const r = pickDesktopRelease([
      {
        tag_name: "desktop-v0.3.0-beta.1",
        prerelease: true,
        published_at: "2026-11-20T00:00:00Z",
        assets: [asset("Hakan_0.3.0-beta.1_universal.dmg")],
      },
      {
        tag_name: "desktop-v0.2.0",
        published_at: "2026-11-10T00:00:00Z",
        assets: [
          asset("Hakan_0.2.0_universal.dmg"),
          asset("Hakan_0.2.0_x64-setup.exe"),
          asset("Hakan_0.2.0_x64_en-US.msi"),
          asset("Hakan_0.2.0_x64_en-US.msi.sig"),
        ],
      },
      {
        tag_name: "desktop-v0.1.0",
        published_at: "2026-11-12T00:00:00Z",
        assets: [asset("Hakan_0.1.0_universal.dmg")],
      },
    ]);
    expect(r?.version).toBe("0.3.0-beta.1");
    expect(r?.stable?.version).toBe("0.2.0");
    expect(r?.stable?.mac?.name).toBe("Hakan_0.2.0_universal.dmg");
    expect(r?.stable?.windows?.name).toBe("Hakan_0.2.0_x64_en-US.msi");
  });

  it("a stable release beats its own betas", () => {
    const r = pickDesktopRelease([
      beta(9, "2026-12-02T00:00:00Z"),
      { tag_name: "desktop-v0.1.0", published_at: "2026-12-01T00:00:00Z", assets: [asset("Hakan_0.1.0_universal.dmg")] },
    ]);
    expect(r?.version).toBe("0.1.0");
    expect(r?.prerelease).toBe(false);
  });

  it("falls back to exe when there is no msi", () => {
    const r = pickDesktopRelease([
      {
        tag_name: "desktop-v0.1.0-beta.2",
        prerelease: true,
        published_at: "2026-11-20T00:00:00Z",
        assets: [asset("Hakan_0.1.0_x64-setup.exe.sig"), asset("Hakan_0.1.0_x64-setup.exe")],
      },
    ]);
    expect(r?.prerelease).toBe(true);
    expect(r?.mac).toBeUndefined();
    expect(r?.windows?.name).toBe("Hakan_0.1.0_x64-setup.exe");
  });
});

describe("fetchLatestDesktopRelease", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("bypasses the browser cache", async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify([beta(8, "2026-11-29T15:46:37Z")]), { status: 200 }),
    );
    vi.stubGlobal("fetch", fetchMock);
    const r = await fetchLatestDesktopRelease();
    expect(r?.version).toBe("0.1.0-beta.8");
    expect(fetchMock.mock.calls[0][1]).toMatchObject({ cache: "no-store" });
  });

  it("throws on rate limit instead of returning an old link", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("{}", { status: 403 })));
    await expect(fetchLatestDesktopRelease()).rejects.toThrow("GitHub 403");
  });
});
