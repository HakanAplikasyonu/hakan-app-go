/**
 * Efor / adam-saat ölçümü (#1167): saf yardımcılar. Haberin ne zaman
 * gideceği, süre yazımı ve zorluk puanının açıklaması.
 */

/** Tarayıcı bu aralıkla haber verir (sunucuyla aynı: HeartbeatSeconds). */
export const HEARTBEAT_MS = 30_000;
/** Son işlemden bu kadar sonra çalışan "boşta" sayılır (IdleSeconds). */
export const IDLE_MS = 120_000;
/** Bir kez gösterilen gizlilik bilgisi (tarayıcıda saklanır). */
export const PRIVACY_NOTICE_STORAGE = "hakan.effort.privacy.v1";

/** Haber gitsin mi: sayfa görünür ve son 2 dakikada işlem var. */
export function shouldBeat(
  visible: boolean,
  lastActive: number,
  now: number,
  idleMs = IDLE_MS,
): boolean {
  return visible && now - lastActive <= idleMs;
}

/** Saniye → "1 sa 05 dk" ya da "12 dk"; 0 → "0 dk". */
export function durationLabel(seconds: number, locale = "tr"): string {
  const s = Math.max(0, Math.round(seconds));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const [hu, mu] = locale === "tr" ? ["sa", "dk"] : ["h", "min"];
  if (h === 0) return `${m} ${mu}`;
  return `${h} ${hu} ${String(m).padStart(2, "0")} ${mu}`;
}

/** Saniye → saat, iki ondalık (Excel ve tablo için). */
export function hours(seconds: number): number {
  return Math.round(seconds / 36) / 100;
}

/** Çalışan süre ölçer: "05:07" ya da "1:05:07". */
export function clockLabel(fromIso: string, now: number): string {
  const s = Math.max(0, Math.floor((now - Date.parse(fromIso)) / 1000));
  const h = Math.floor(s / 3600);
  const m = String(Math.floor((s % 3600) / 60)).padStart(2, "0");
  const sec = String(s % 60).padStart(2, "0");
  return h > 0 ? `${h}:${m}:${sec}` : `${m}:${sec}`;
}

/**
 * Zorluk puanının rengi: 1 ofis ortalaması; 1,5 ve üstü yüksek, 0,5 ve
 * altı düşük.
 */
export function difficultyTone(d: number): "ok" | "neutral" | "warn" {
  if (d >= 1.5) return "warn";
  if (d <= 0.5) return "ok";
  return "neutral";
}

/** Para metni → "1.250,50" (tr) ya da "1,250.50" (en); boşsa tire. */
export function moneyLabel(v: string | null | undefined, locale = "tr") {
  if (v === null || v === undefined || v === "") return "—";
  const n = Number(v);
  if (!Number.isFinite(n)) return v;
  return new Intl.NumberFormat(locale === "tr" ? "tr-TR" : "en-GB", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  }).format(n);
}

/** Ayın gün sayısı ("2026-02" → 28). */
export function daysInMonth(month: string): number {
  const [y, m] = month.split("-").map(Number);
  return new Date(Date.UTC(y, m, 0)).getUTCDate();
}

/** Bu ay (yerel saat), "YYYY-MM". */
export function currentMonth(now = new Date()): string {
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`;
}
