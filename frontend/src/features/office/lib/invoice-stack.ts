/**
 * Çoklu fatura editörü (#1167): seçilen faturalar tek pencerede alt alta.
 * Bu dosya ekrandan bağımsız mantık: kartların kayıt kuyruğu (hiçbir
 * değişiklik kaybolmaz), kart durumu, arama ve klavye.
 */

/** Bir alana (öneriye) yazılacak karar: kodu düzelt ya da öneriyi onayla. */
export type SaveOp = { kind: "correct"; code: string } | { kind: "accept" };

export type FieldStatus = "queued" | "saving" | "saved" | "error";

export type FieldState = {
  op: SaveOp;
  status: FieldStatus;
  /** Kayıt sürerken gelen son değişiklik; kayıt bitince bu gönderilir. */
  next?: SaveOp;
  attempts: number;
  error?: unknown;
};

export type SaveTask = { card: string; field: string; op: SaveOp };

/** Kartın kuyruk durumu (sunucudaki onay durumu ayrı: `cardBadge`). */
export type QueueStatus = "idle" | "saving" | "error" | "invalid";

export type CardQueueState = {
  status: QueueStatus;
  /** Kaydı süren ya da sırada bekleyen alan sayısı. */
  inFlight: number;
  failed: number;
  invalid: number;
  /** En az bir alan bu pencerede başarıyla kaydedildi. */
  savedAny: boolean;
};

export type SaveQueueOptions = {
  run: (task: SaveTask) => Promise<void>;
  /** Kalıcı hata (4xx) yeniden denenmez; ağ / sunucu hatası denenir. */
  isPermanent?: (err: unknown) => boolean;
  /** Otomatik yeniden deneme beklemeleri (ms); bitince "Hata". */
  retryDelays?: readonly number[];
  /** Aynı anda en çok kaç istek. */
  concurrency?: number;
  schedule?: (fn: () => void, ms: number) => unknown;
  /** Bir alan kaydedilince (kart verisini tazelemek için). */
  onSaved?: (task: SaveTask) => void;
};

const key = (card: string, field: string) => `${card}\u0000${field}`;

/**
 * Kayıt kuyruğu. Her alan (öneri) sırayla kaydedilir: kayıt sürerken gelen
 * değişiklik bekletilir ve kayıt bitince en sonuncusu gönderilir, araya
 * giren değer kaybolmaz. Kartlar birbirinden bağımsızdır: bir kartın
 * kaydı ya da hatası öbürünün durumuna dokunmaz. Geçici hatalar birkaç kez
 * kendiliğinden denenir; sonra kart "Hata" olur ve `retry` ile yeniden
 * gönderilir. Başarılı kaydın değeri saklanır: sunucu verisi tazelenene
 * kadar ekran eski değere dönmez.
 */
export function createSaveQueue(opts: SaveQueueOptions) {
  const isPermanent = opts.isPermanent ?? (() => false);
  const delays = opts.retryDelays ?? [800, 2500];
  const limit = Math.max(1, opts.concurrency ?? 4);
  const schedule =
    opts.schedule ?? ((fn: () => void, ms: number) => setTimeout(fn, ms));

  const fields = new Map<string, FieldState & SaveTask>();
  const invalid = new Set<string>();
  const waiting: string[] = [];
  let running = 0;
  let version = 0;
  const listeners = new Set<() => void>();

  const notify = () => {
    version++;
    for (const l of listeners) l();
  };

  const startNext = () => {
    while (running < limit && waiting.length) {
      const k = waiting.shift()!;
      const f = fields.get(k);
      if (!f || f.status !== "queued") continue;
      send(k, f);
    }
  };

  const enqueue = (k: string) => {
    if (!waiting.includes(k)) waiting.push(k);
    startNext();
  };

  const send = (k: string, f: FieldState & SaveTask) => {
    running++;
    f.status = "saving";
    f.error = undefined;
    const op = f.op;
    notify();
    opts.run({ card: f.card, field: f.field, op }).then(
      () => {
        running--;
        if (f.next) {
          // Kayıt sürerken değişti: son değer şimdi gönderilir.
          f.op = f.next;
          f.next = undefined;
          f.attempts = 0;
          f.status = "queued";
          notify();
          enqueue(k);
          return;
        }
        f.status = "saved";
        f.attempts = 0;
        notify();
        opts.onSaved?.({ card: f.card, field: f.field, op });
        startNext();
      },
      (err: unknown) => {
        running--;
        if (f.next) {
          // Eski değer kaydedilemedi ama yenisi var: yenisi denenir.
          f.op = f.next;
          f.next = undefined;
          f.attempts = 0;
          f.status = "queued";
          notify();
          enqueue(k);
          return;
        }
        if (!isPermanent(err) && f.attempts < delays.length) {
          const wait = delays[f.attempts]!;
          f.attempts++;
          f.status = "queued";
          notify();
          schedule(() => {
            if (f.status === "queued") enqueue(k);
          }, wait);
          startNext();
          return;
        }
        f.status = "error";
        f.error = err;
        notify();
        startNext();
      },
    );
  };

  return {
    /** Alanın yeni kararı: hemen sıraya girer (kayıt sürüyorsa ardından). */
    edit(card: string, field: string, op: SaveOp) {
      const k = key(card, field);
      invalid.delete(k);
      const f = fields.get(k);
      if (f && f.status === "saving") {
        f.next = op;
        notify();
        return;
      }
      if (f && f.status === "queued" && sameOp(f.op, op)) return;
      fields.set(k, { card, field, op, status: "queued", attempts: 0 });
      notify();
      enqueue(k);
    },
    /** Kart (verilmezse bütün kartlar) için hatalı alanları yeniden gönderir. */
    retry(card?: string) {
      for (const [k, f] of fields) {
        if (f.status !== "error" || (card && f.card !== card)) continue;
        f.status = "queued";
        f.attempts = 0;
        f.error = undefined;
        waiting.push(k);
      }
      notify();
      startNext();
    },
    /** Kutudaki metin geçerli bir kod değil: kayıt yapılmaz, kart uyarır. */
    setInvalid(card: string, field: string, on: boolean) {
      const k = key(card, field);
      if (on === invalid.has(k)) return;
      if (on) invalid.add(k);
      else invalid.delete(k);
      notify();
    },
    /** Alanın bu penceredeki son kararı (sunucu değerinin yerine gösterilir). */
    opOf(card: string, field: string): SaveOp | undefined {
      const f = fields.get(key(card, field));
      return f ? (f.next ?? f.op) : undefined;
    },
    fieldStatus(card: string, field: string): FieldStatus | undefined {
      const f = fields.get(key(card, field));
      if (!f) return undefined;
      return f.next ? "saving" : f.status;
    },
    isInvalid(card: string, field: string) {
      return invalid.has(key(card, field));
    },
    card(card: string): CardQueueState {
      let inFlight = 0;
      let failed = 0;
      let bad = 0;
      let savedAny = false;
      for (const f of fields.values()) {
        if (f.card !== card) continue;
        if (f.status === "queued" || f.status === "saving" || f.next)
          inFlight++;
        else if (f.status === "error") failed++;
        else if (f.status === "saved") savedAny = true;
      }
      for (const k of invalid) if (k.startsWith(`${card}\u0000`)) bad++;
      const status: QueueStatus = failed
        ? "error"
        : inFlight
          ? "saving"
          : bad
            ? "invalid"
            : "idle";
      return { status, inFlight, failed, invalid: bad, savedAny };
    },
    /** Kaybolabilecek iş olan kartlar: kaydı süren, hatalı ya da geçersiz. */
    unsavedCards(): string[] {
      const out = new Set<string>();
      for (const f of fields.values())
        if (f.status !== "saved" || f.next) out.add(f.card);
      for (const k of invalid) out.add(k.split("\u0000")[0]!);
      return [...out];
    },
    subscribe(fn: () => void) {
      listeners.add(fn);
      return () => {
        listeners.delete(fn);
      };
    },
    version: () => version,
  };
}

export type SaveQueue = ReturnType<typeof createSaveQueue>;

function sameOp(a: SaveOp, b: SaveOp) {
  return (
    a.kind === b.kind &&
    (a.kind !== "correct" || a.code === (b as typeof a).code)
  );
}

// --- Kart durumu ---------------------------------------------------------

/** Kartın başındaki işaret. */
export type CardBadge =
  | "loading"
  | "saving"
  | "error"
  | "invalid"
  | "suggesting"
  | "no_suggestions"
  | "needs_approval"
  | "saved";

/**
 * Kart işareti: kuyruk (kaydediliyor / hata / geçersiz) önce gelir; sonra
 * sunucudaki durum: bekleyen (onaylanmamış) öneri kaldıysa "Onay bekliyor",
 * hiç öneri yoksa "Hesap önerisi yok", hepsi uygulanmışsa "Kaydedildi".
 * `pendingLeft`: bu pencerede karar verilmemiş bekleyen öneri sayısı.
 * `suggesting`: hesap önerisi kendiliğinden istendi, sonuç bekleniyor (#1167).
 */
export function cardBadge(input: {
  loaded: boolean;
  queue: CardQueueState;
  suggestionCount: number;
  pendingLeft: number;
  suggesting?: boolean;
}): CardBadge {
  if (input.queue.status === "error") return "error";
  if (input.queue.status === "saving") return "saving";
  if (input.queue.status === "invalid") return "invalid";
  if (!input.loaded) return "loading";
  if (input.suggestionCount === 0)
    return input.suggesting ? "suggesting" : "no_suggestions";
  if (input.pendingLeft > 0) return "needs_approval";
  return "saved";
}

// --- Arama ---------------------------------------------------------------

export type SearchField = { id: string; text: string };

export type SearchMatch = {
  card: string;
  field: string;
  /** Alandaki kaçıncı eşleşme (0'dan). */
  occurrence: number;
};

/** Türkçe büyük / küçük harf ayrımı olmadan karşılaştırma için. */
export function foldText(s: string) {
  return s.toLocaleLowerCase("tr-TR");
}

/** `text` içinde `query`nin başlangıç konumları (çakışmasız). */
export function findAll(text: string, query: string): number[] {
  const q = foldText(query.trim());
  if (!q) return [];
  const t = foldText(text);
  const out: number[] = [];
  // toLocaleLowerCase uzunluğu değiştirebilir (İ → i̇); öyleyse konumlar
  // güvenilmez, yalnızca var / yok sayılır.
  const sameLength = t.length === text.length;
  let i = t.indexOf(q);
  while (i !== -1) {
    out.push(sameLength ? i : 0);
    if (!sameLength) break;
    i = t.indexOf(q, i + q.length);
  }
  return out;
}

/** Bütün kartlarda, ekrandaki sırayla eşleşmeler. */
export function searchCards(
  cards: readonly { card: string; fields: readonly SearchField[] }[],
  query: string,
): SearchMatch[] {
  const out: SearchMatch[] = [];
  if (!query.trim()) return out;
  for (const c of cards) {
    for (const f of c.fields) {
      findAll(f.text, query).forEach((_, occurrence) =>
        out.push({ card: c.card, field: f.id, occurrence }),
      );
    }
  }
  return out;
}

/** Enter sonraki, Shift+Enter önceki eşleşme; uçlarda başa / sona sarar. */
export function stepMatch(current: number, total: number, back: boolean) {
  if (total <= 0) return -1;
  if (current < 0) return back ? total - 1 : 0;
  return (current + (back ? -1 : 1) + total) % total;
}

// --- Klavye --------------------------------------------------------------

export type StackKey = "next" | "prev" | "save" | null;

type KeyLike = {
  key: string;
  ctrlKey?: boolean;
  metaKey?: boolean;
  altKey?: boolean;
  shiftKey?: boolean;
  /** Odak bir yazı kutusundaysa J / K ve oklar yazıya aittir. */
  inField?: boolean;
};

/** J / ↓ sonraki kart, K / ↑ önceki kart, Ctrl/Cmd+S kartı kaydet. */
export function stackKey(e: KeyLike): StackKey {
  if ((e.ctrlKey || e.metaKey) && !e.altKey && e.key.toLowerCase() === "s")
    return "save";
  if (e.inField || e.ctrlKey || e.metaKey || e.altKey) return null;
  if (e.key === "j" || e.key === "J" || e.key === "ArrowDown") return "next";
  if (e.key === "k" || e.key === "K" || e.key === "ArrowUp") return "prev";
  return null;
}

/**
 * Adresteki seçim: virgülle ayrılmış fatura uuid'leri, tekrarsız. Adres
 * uzamasın diye en çok `STACK_URL_MAX` fatura adrese yazılır; daha büyük
 * seçim (yüzlerce fatura) pencerede tutulur.
 */
export const STACK_PARAM = "coklu";
export const STACK_URL_MAX = 100;

const UUID_RE =
  /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export function parseStackParam(raw: string | null | undefined): string[] {
  if (!raw) return [];
  const seen = new Set<string>();
  for (const part of raw.split(",")) {
    const id = part.trim().toLowerCase();
    if (UUID_RE.test(id)) seen.add(id);
    if (seen.size >= STACK_URL_MAX) break;
  }
  return [...seen];
}

// --- Sayfalar ------------------------------------------------------------

/**
 * Bir sayfadaki kart sayısı: yüzlerce kayıt sayfa sayfa gösterilir; kartlar
 * yalnız açık sayfa (ve arkasından gelen) için yüklenir.
 */
export const STACK_PAGE_SIZE = 50;

export function pageCount(total: number, size = STACK_PAGE_SIZE) {
  return Math.max(1, Math.ceil(total / size));
}

/** Kartın (sıradaki yerinin) sayfası, 0'dan. */
export function pageOf(index: number, size = STACK_PAGE_SIZE) {
  return Math.max(0, Math.floor(index / size));
}

/** Sayfanın kartları: [başlangıç, bitiş). */
export function pageRange(
  page: number,
  total: number,
  size = STACK_PAGE_SIZE,
): readonly [number, number] {
  const start = Math.min(Math.max(0, page) * size, total);
  return [start, Math.min(start + size, total)];
}

/**
 * J / K: sayfanın son kartında J sonraki sayfanın ilk kartına, ilk kartında
 * K önceki sayfanın son kartına geçer (uçlarda durur).
 */
export function stepCard(index: number, total: number, back: boolean) {
  if (total <= 0) return 0;
  return Math.max(0, Math.min(total - 1, index + (back ? -1 : 1)));
}

export type BatchControl = { stopped: boolean };

/**
 * İşleri küçük gruplar hâlinde çalıştırır (grup içi aynı anda); her işten
 * sonra ilerleme bildirilir. `control.stopped` olunca yeni grup başlamaz
 * (süren grup biter). Dönen değer: biten iş sayısı.
 */
export async function runInBatches<T>(
  items: readonly T[],
  size: number,
  fn: (item: T) => Promise<void>,
  control: BatchControl,
  onProgress?: (done: number) => void,
): Promise<number> {
  let done = 0;
  const step = Math.max(1, size);
  for (let i = 0; i < items.length; i += step) {
    if (control.stopped) break;
    await Promise.all(
      items.slice(i, i + step).map(async (item) => {
        try {
          await fn(item);
        } finally {
          done++;
          onProgress?.(done);
        }
      }),
    );
  }
  return done;
}
