/**
 * Efor / adam-saat ölçümü (#1167): saf yardımcılar. Haberin ne zaman
 * gideceği, süre yazımı ve zorluk puanının açıklaması.
 *
 * Süre her yerde tek biçimde yazılır: "7 sa 33 dk". "7,55" gibi ondalık
 * saat muhasebecide 7 saat 55 dakika diye okunur (aslında 7 sa 33 dk);
 * ekranda hiç kullanılmaz, yalnız Excel'de "Saat (ondalık)" sütununda var.
 */

import {
  formatAmount,
  fromMinor,
  parseAmountInput,
  toMinor,
} from "@/lib/decimal";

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

/**
 * Saniye → "7 sa 33 dk" ya da "12 dk"; 0 → "0 dk". En yakın dakikaya
 * yuvarlanır (sunucudaki Duration ile aynı kural): 3599 sn "1 sa 00 dk".
 */
export function durationLabel(seconds: number, locale = "tr"): string {
  const mins = Math.round(Math.max(0, seconds) / 60);
  const h = Math.floor(mins / 60);
  const m = mins % 60;
  const [hu, mu] = locale === "tr" ? ["sa", "dk"] : ["h", "min"];
  if (h === 0) return `${m} ${mu}`;
  return `${h} ${hu} ${String(m).padStart(2, "0")} ${mu}`;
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

/** Sunucudaki tutar ("15000.00") → alandaki metin ("15.000,00"); yoksa "". */
export function amountDraft(v: string | null | undefined): string {
  return v ? formatAmount(v) : "";
}

/**
 * Tablodaki tutar taslağının değişiklikleri: her satırın sunucudaki değeri
 * ile alandaki metin karşılaştırılır ("15.000" ile "15000.00" aynıdır).
 * Boş alan tutarı kaldırır (null). Okunamayan metin `invalid`'e girer.
 */
export function amountChanges(
  original: Record<string, string | null | undefined>,
  draft: Record<string, string>,
): { changes: { id: string; amount: string | null }[]; invalid: string[] } {
  const changes: { id: string; amount: string | null }[] = [];
  const invalid: string[] = [];
  for (const [id, was] of Object.entries(original)) {
    const text = draft[id];
    if (text === undefined) continue;
    const parsed = parseAmountInput(text);
    if (parsed === null) {
      invalid.push(id);
      continue;
    }
    const before = was ? fromMinor(toMinor(was)) : "";
    if (parsed === before) continue;
    changes.push({ id, amount: parsed === "" ? null : parsed });
  }
  return { changes, invalid };
}

/** Ayın gün sayısı ("2026-02" → 28). */
export function daysInMonth(month: string): number {
  const [y, m] = month.split("-").map(Number);
  return new Date(Date.UTC(y, m, 0)).getUTCDate();
}

/**
 * Bu ay, İstanbul saatiyle "YYYY-MM": rapor ayı sunucuda da İstanbul'a göre
 * kesilir; yurt dışındaki bir tarayıcı da aynı ayı görür.
 */
export function currentMonth(now = new Date()): string {
  const parts = new Intl.DateTimeFormat("en-CA", {
    timeZone: "Europe/Istanbul",
    year: "numeric",
    month: "2-digit",
  }).formatToParts(now);
  const y = parts.find((p) => p.type === "year")?.value;
  const m = parts.find((p) => p.type === "month")?.value;
  return `${y}-${m}`;
}

/** "2026-01" ± n ay ("2026-01", -1 → "2025-12"). */
export function shiftMonth(month: string, delta: number): string {
  const [y, m] = month.split("-").map(Number);
  const d = new Date(Date.UTC(y, m - 1 + delta, 1));
  return `${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, "0")}`;
}

/** "2026-12" → "Aralık 2026". */
export function monthTitle(month: string, locale = "tr"): string {
  const [y, m] = month.split("-").map(Number);
  return new Intl.DateTimeFormat(locale === "tr" ? "tr-TR" : "en-GB", {
    month: "long",
    year: "numeric",
    timeZone: "UTC",
  }).format(new Date(Date.UTC(y, m - 1, 1)));
}

/**
 * Elle kaydın süresi: saat ve dakika alanları → dakika. 1 dakika ile 24
 * saat arası; boş alan 0; okunamayan ya da aralık dışı → null.
 */
export function entryMinutes(hours: string, minutes: string): number | null {
  const read = (v: string) => {
    const t = v.trim();
    if (t === "") return 0;
    return /^\d{1,4}$/.test(t) ? Number(t) : NaN;
  };
  const total = read(hours) * 60 + read(minutes);
  if (!Number.isInteger(total) || total < 1 || total > 1440) return null;
  return total;
}
