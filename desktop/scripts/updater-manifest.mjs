#!/usr/bin/env node
// Tauri güncelleyici manifesti (latest.json) üretir (#183).
//
// desktop-release iş akışı imzalı güncelleme paketlerini (.app.tar.gz +
// .sig, NSIS .exe + .sig) sürüm Release'ine (desktop-vX.Y.Z) yükler; bu
// betik onlardan bir manifest yazar. İş akışı manifesti kanalın sabit
// Release'ine (`desktop-<kanal>-latest`, ör. desktop-beta-latest) asset
// olarak koyar; uygulama oradan okur (depo herkese açık, oturum gerekmez).
//
//   node scripts/updater-manifest.mjs --dir <artefakt klasörü> --version 1.2.3 \
//     --channel stable --tag desktop-v1.2.3 [--base-url https://...] [--notes "..."] \
//     [--out latest.json]
//
//   # Bu sürümün manifesti hangi kanallara yayımlanır (geri gitmez):
//   node scripts/updater-manifest.mjs targets --version 1.2.3 --stable 1.2.2 --beta 1.3.0-beta.1
//
// Dosya adresleri: --base-url verilirse <base>/<kanal>/<dosya>, verilmezse
// GitHub Release indirme adresi (…/releases/download/<etiket>/<dosya>).
import { readdirSync, readFileSync, statSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

export const REPO = "HakanAplikasyonu/hakan-app-go";
export const CHANNELS = ["stable", "beta"];

/** desktop-v1.2.3 → stable, desktop-v1.2.3-beta.1 → beta. */
export function channelFor(version) {
  if (!/^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$/.test(version)) {
    throw new Error(`invalid version: ${version}`);
  }
  return version.includes("-") ? "beta" : "stable";
}

/** Kanalın manifestinin durduğu sabit Release etiketi (desktop-v* değil:
 * ofis panelinin indirme listesine karışmaz). */
export function channelTag(channel) {
  if (!CHANNELS.includes(channel)) throw new Error(`unknown channel: ${channel}`);
  return `desktop-${channel}-latest`;
}

/** Uygulamanın baktığı manifest adresi (src-tauri/src/updater.rs `endpoint`). */
export function endpointFor(channel, baseUrl = "") {
  const tag = channelTag(channel);
  if (baseUrl) return `${baseUrl.replace(/\/+$/, "")}/${channel}/latest.json`;
  return `https://github.com/${REPO}/releases/download/${tag}/latest.json`;
}

function parseVersion(v) {
  const m = /^(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?$/.exec(v);
  if (!m) throw new Error(`invalid version: ${v}`);
  return {
    core: [Number(m[1]), Number(m[2]), Number(m[3])],
    pre: m[4] ? m[4].split(".").map((p) => (/^\d+$/.test(p) ? Number(p) : p)) : [],
  };
}

/** SemVer karşılaştırması: a > b ise pozitif (beta.10 > beta.8, 1.0.0 > 1.0.0-beta.9). */
export function compareVersions(a, b) {
  const x = parseVersion(a);
  const y = parseVersion(b);
  for (let i = 0; i < 3; i++) if (x.core[i] !== y.core[i]) return x.core[i] - y.core[i];
  if (!x.pre.length || !y.pre.length) return y.pre.length - x.pre.length;
  for (let i = 0; i < Math.max(x.pre.length, y.pre.length); i++) {
    const p = x.pre[i];
    const q = y.pre[i];
    if (p === undefined) return -1;
    if (q === undefined) return 1;
    if (p === q) continue;
    if (typeof p === "number" && typeof q === "number") return p - q;
    if (typeof p === "number") return -1;
    if (typeof q === "number") return 1;
    return p < q ? -1 : 1;
  }
  return 0;
}

/**
 * Bu sürümün manifesti hangi kanallara konur. Kararlı sürüm kararlı ve beta
 * kanalına (beta kullanıcısı da kararlıya geçer), beta sürüm yalnız beta
 * kanalına. Kanalda daha yeni bir sürüm varsa o kanal atlanır (eski bir
 * etiketin yeniden derlenmesi kullanıcıyı geri götürmesin).
 * current: { stable?: "1.2.2", beta?: "1.3.0-beta.1" } (yoksa boş).
 */
export function publishChannels(version, current = {}) {
  const own = channelFor(version);
  const targets = own === "stable" ? ["stable", "beta"] : ["beta"];
  return targets.filter((ch) => !current[ch] || compareVersions(version, current[ch]) >= 0);
}

function fileUrl({ name, channel, tag, baseUrl }) {
  if (baseUrl) return `${baseUrl.replace(/\/+$/, "")}/${channel}/${encodeURIComponent(name)}`;
  return `https://github.com/${REPO}/releases/download/${encodeURIComponent(tag)}/${encodeURIComponent(name)}`;
}

/**
 * files: [{ name, signature }] (imzası olan güncelleme paketleri).
 * macOS universal paket hem darwin-aarch64 hem darwin-x86_64 için kullanılır.
 *
 * Windows (denetim D2-2): güncelleyici önce kurulum türüne özel anahtarı
 * (`windows-x86_64-msi` / `windows-x86_64-nsis`) arar, yoksa
 * `windows-x86_64`'e düşer. MSI ile kuran bilgisayara MSI, NSIS ile kurana
 * NSIS iner; aksi hâlde MSI kullanıcısına NSIS kurulur ve bilgisayarda iki
 * ayrı kopya oluşur. Genel anahtar NSIS'te kalır (kurulum türü bilinmeyen
 * eski sürümler).
 */
export function buildManifest({ version, channel, tag, baseUrl = "", notes = "", pubDate, files }) {
  if (channelFor(version) !== channel) {
    throw new Error(`version ${version} does not belong to channel ${channel}`);
  }
  const platforms = {};
  const add = (key, f) => {
    platforms[key] = { signature: f.signature.trim(), url: fileUrl({ name: f.name, channel, tag, baseUrl }) };
  };
  for (const f of files) {
    if (f.name.endsWith(".app.tar.gz")) {
      add("darwin-aarch64", f);
      add("darwin-x86_64", f);
    } else if (/-setup\.exe$/i.test(f.name) || f.name.endsWith(".nsis.zip")) {
      add("windows-x86_64", f);
      add("windows-x86_64-nsis", f);
    } else if (/\.msi$/i.test(f.name) || f.name.endsWith(".msi.zip")) {
      add("windows-x86_64-msi", f);
    }
  }
  if (platforms["windows-x86_64-msi"] && !platforms["windows-x86_64"]) {
    // Yalnız MSI imzalandıysa genel anahtar da MSI'ı göstersin.
    platforms["windows-x86_64"] = platforms["windows-x86_64-msi"];
  }
  if (Object.keys(platforms).length === 0) {
    throw new Error("no signed updater bundles (.app.tar.gz / -setup.exe / .msi with .sig)");
  }
  return { version, notes, pub_date: pubDate ?? new Date().toISOString(), platforms };
}

/** Klasördeki (alt klasörler dahil) imzalı paketleri bulur. */
export function collectSigned(dir) {
  const out = [];
  const walk = (d) => {
    for (const e of readdirSync(d)) {
      const p = path.join(d, e);
      if (statSync(p).isDirectory()) walk(p);
      else if (p.endsWith(".sig")) {
        const bundle = p.slice(0, -4);
        try {
          statSync(bundle);
          out.push({ name: path.basename(bundle), signature: readFileSync(p, "utf8") });
        } catch {
          // .sig without its bundle: ignore.
        }
      }
    }
  };
  walk(dir);
  return out;
}

function parseArgs(argv) {
  const args = {};
  for (let i = 0; i < argv.length; i += 2) {
    if (!argv[i].startsWith("--")) throw new Error(`unexpected argument: ${argv[i]}`);
    args[argv[i].slice(2)] = argv[i + 1] ?? "";
  }
  return args;
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const argv = process.argv.slice(2);
  if (argv[0] === "targets") {
    const a = parseArgs(argv.slice(1));
    if (!a.version) throw new Error("--version is required");
    console.log(publishChannels(a.version, { stable: a.stable || undefined, beta: a.beta || undefined }).join(" "));
    process.exit(0);
  }
  const a = parseArgs(argv);
  for (const k of ["dir", "version", "channel", "tag"]) {
    if (!a[k]) throw new Error(`--${k} is required`);
  }
  const manifest = buildManifest({
    version: a.version,
    channel: a.channel,
    tag: a.tag,
    baseUrl: a["base-url"] ?? "",
    notes: a.notes ?? "",
    files: collectSigned(a.dir),
  });
  const out = a.out ?? "latest.json";
  writeFileSync(out, JSON.stringify(manifest, null, 2) + "\n");
  console.log(`${out}: ${a.channel} ${a.version} → ${Object.keys(manifest.platforms).join(", ")}`);
}
