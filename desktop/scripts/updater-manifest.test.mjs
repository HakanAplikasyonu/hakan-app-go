import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { test } from "node:test";

import {
  buildManifest,
  channelFor,
  channelTag,
  collectSigned,
  compareVersions,
  endpointFor,
  publishChannels,
} from "./updater-manifest.mjs";

test("channel from version: prerelease → beta", () => {
  assert.equal(channelFor("1.2.3"), "stable");
  assert.equal(channelFor("1.3.0-beta.1"), "beta");
  assert.throws(() => channelFor("v1.2"));
});

test("endpoint: GitHub by default, base URL per channel when set", () => {
  assert.equal(
    endpointFor("stable"),
    "https://github.com/HakanAplikasyonu/hakan-app-go/releases/download/desktop-stable-latest/latest.json",
  );
  assert.equal(
    endpointFor("beta"),
    "https://github.com/HakanAplikasyonu/hakan-app-go/releases/download/desktop-beta-latest/latest.json",
  );
  // Sabit kanal etiketi desktop-v* değil: ofis panelinin indirme listesine girmez.
  assert.ok(!channelTag("beta").startsWith("desktop-v"));
  assert.equal(endpointFor("beta", "https://cdn.example.com/hakan/"), "https://cdn.example.com/hakan/beta/latest.json");
  assert.throws(() => endpointFor("nightly"));
});

test("manifest: universal mac bundle serves both arches, windows NSIS", () => {
  const m = buildManifest({
    version: "1.2.3",
    channel: "stable",
    tag: "desktop-v1.2.3",
    notes: "Düzeltmeler",
    pubDate: "2026-11-16T00:00:00Z",
    files: [
      { name: "Hakan.app.tar.gz", signature: "SIGMAC\n" },
      { name: "Hakan_1.2.3_x64-setup.exe", signature: "SIGWIN" },
    ],
  });
  assert.equal(m.version, "1.2.3");
  assert.equal(m.pub_date, "2026-11-16T00:00:00Z");
  assert.deepEqual(Object.keys(m.platforms).sort(), [
    "darwin-aarch64",
    "darwin-x86_64",
    "windows-x86_64",
    "windows-x86_64-nsis",
  ]);
  assert.equal(m.platforms["darwin-aarch64"].signature, "SIGMAC");
  assert.equal(
    m.platforms["windows-x86_64"].url,
    "https://github.com/HakanAplikasyonu/hakan-app-go/releases/download/desktop-v1.2.3/Hakan_1.2.3_x64-setup.exe",
  );
});

// Denetim D2-2: MSI ile kuran bilgisayar MSI, NSIS ile kuran NSIS alır;
// genel anahtar NSIS'te kalır.
test("manifest: windows MSI and NSIS get installer-specific keys", () => {
  const m = buildManifest({
    version: "1.2.3",
    channel: "stable",
    tag: "desktop-v1.2.3",
    files: [
      { name: "Hakan_1.2.3_x64-setup.exe", signature: "SIGNSIS" },
      { name: "Hakan_1.2.3_x64_en-US.msi", signature: "SIGMSI" },
    ],
  });
  assert.equal(m.platforms["windows-x86_64-msi"].signature, "SIGMSI");
  assert.ok(m.platforms["windows-x86_64-msi"].url.endsWith("/Hakan_1.2.3_x64_en-US.msi"));
  assert.equal(m.platforms["windows-x86_64-nsis"].signature, "SIGNSIS");
  assert.equal(m.platforms["windows-x86_64"].signature, "SIGNSIS");

  const msiOnly = buildManifest({
    version: "1.2.3",
    channel: "stable",
    tag: "desktop-v1.2.3",
    files: [{ name: "Hakan_1.2.3_x64_en-US.msi", signature: "SIGMSI" }],
  });
  assert.deepEqual(Object.keys(msiOnly.platforms).sort(), ["windows-x86_64", "windows-x86_64-msi"]);
  assert.equal(msiOnly.platforms["windows-x86_64"].signature, "SIGMSI");
});

test("manifest: base URL puts files under the channel; channel must match version", () => {
  const m = buildManifest({
    version: "1.3.0-beta.1",
    channel: "beta",
    tag: "desktop-v1.3.0-beta.1",
    baseUrl: "https://cdn.example.com/hakan",
    files: [{ name: "Hakan.app.tar.gz", signature: "S" }],
  });
  assert.equal(m.platforms["darwin-x86_64"].url, "https://cdn.example.com/hakan/beta/Hakan.app.tar.gz");
  assert.throws(() =>
    buildManifest({ version: "1.3.0-beta.1", channel: "stable", tag: "t", files: [{ name: "a.app.tar.gz", signature: "S" }] }),
  );
  assert.throws(() => buildManifest({ version: "1.2.3", channel: "stable", tag: "t", files: [] }));
});

test("collectSigned finds bundles that have a .sig next to them", () => {
  const dir = mkdtempSync(path.join(tmpdir(), "hakan-manifest-"));
  mkdirSync(path.join(dir, "mac"));
  writeFileSync(path.join(dir, "mac", "Hakan.app.tar.gz"), "x");
  writeFileSync(path.join(dir, "mac", "Hakan.app.tar.gz.sig"), "SIG");
  writeFileSync(path.join(dir, "orphan.exe.sig"), "SIG");
  writeFileSync(path.join(dir, "Hakan.dmg"), "x");
  assert.deepEqual(collectSigned(dir), [{ name: "Hakan.app.tar.gz", signature: "SIG" }]);
});

test("compareVersions is SemVer, not string order", () => {
  assert.ok(compareVersions("0.1.0-beta.10", "0.1.0-beta.8") > 0);
  assert.ok(compareVersions("0.1.0", "0.1.0-beta.10") > 0);
  assert.ok(compareVersions("0.2.0-beta.1", "0.1.9") > 0);
  assert.equal(compareVersions("1.2.3", "1.2.3"), 0);
  assert.ok(compareVersions("1.0.0-alpha", "1.0.0-beta") < 0);
});

test("publishChannels: stable goes to both channels, never downgrades", () => {
  assert.deepEqual(publishChannels("0.1.0-beta.9"), ["beta"]);
  assert.deepEqual(publishChannels("0.1.0-beta.9", { beta: "0.1.0-beta.8" }), ["beta"]);
  assert.deepEqual(publishChannels("0.1.0-beta.9", { beta: "0.1.0-beta.10" }), []);
  assert.deepEqual(publishChannels("0.1.0", { beta: "0.1.0-beta.10" }), ["stable", "beta"]);
  assert.deepEqual(publishChannels("0.1.1", { stable: "0.1.0", beta: "0.2.0-beta.1" }), ["stable"]);
  // Aynı sürümü yeniden derlemek manifesti tazeler.
  assert.deepEqual(publishChannels("0.1.0-beta.9", { beta: "0.1.0-beta.9" }), ["beta"]);
});
