/**
 * Kendiliğinden hesap önerisi (#1167): fatura açılınca, öneri yoksa ve
 * kodu olmayan satır varsa "Hesap öner" kullanıcı beklemeden çalışır. Her
 * fatura sayfa oturumunda bir kez denenir; çoklu editörde aynı anda en çok
 * birkaç istek gider (100 kart 100 istek açmaz).
 */

export type AutoSuggestStatus =
  "idle" | "queued" | "running" | "done" | "error";

export type AutoSuggestInput = {
  /** Kullanıcı öneri kararı verebilir (`tenant.review.decide`). */
  canDecide: boolean;
  /** Fatura ve önerileri yüklendi. */
  loaded: boolean;
  /** Faturanın her durumdaki öneri sayısı (reddedilen dâhil). */
  suggestionCount: number;
  /** Hesap kodu olmayan satır var. */
  missingCodes: boolean;
  /** Bu oturumda bu fatura için zaten denendi. */
  tried: boolean;
};

/** Otomatik öneri bu fatura için şimdi istenmeli mi. */
export function shouldAutoSuggest(i: AutoSuggestInput): boolean {
  return (
    i.canDecide &&
    i.loaded &&
    i.suggestionCount === 0 &&
    i.missingCodes &&
    !i.tried
  );
}

/** Öneri sürerken gösterilen durum (sırada ya da çalışıyor). */
export function isSuggesting(s: AutoSuggestStatus) {
  return s === "queued" || s === "running";
}

/**
 * Faturaları sırayla öneren küçük kuyruk: anahtar başına bir kez (zorla
 * yeniden istenmedikçe), aynı anda en çok `maxInFlight` iş.
 */
export function createAutoSuggester(maxInFlight = 3) {
  const status = new Map<string, AutoSuggestStatus>();
  const waiting: { key: string; job: () => Promise<unknown> }[] = [];
  const listeners = new Set<() => void>();
  let inFlight = 0;
  let version = 0;

  const emit = () => {
    version++;
    for (const l of listeners) l();
  };
  const set = (key: string, s: AutoSuggestStatus) => {
    status.set(key, s);
    emit();
  };
  const pump = () => {
    while (inFlight < maxInFlight && waiting.length) {
      const next = waiting.shift()!;
      inFlight++;
      set(next.key, "running");
      void next
        .job()
        .then(
          () => set(next.key, "done"),
          () => set(next.key, "error"),
        )
        .finally(() => {
          inFlight--;
          pump();
        });
    }
  };

  return {
    /** Denendi mi (her durumda; boşta değil). */
    tried: (key: string) => (status.get(key) ?? "idle") !== "idle",
    status: (key: string): AutoSuggestStatus => status.get(key) ?? "idle",
    /**
     * İşi sıraya koyar. `force` olmadan aynı anahtar ikinci kez sıraya
     * girmez; zorla istekte de sürmekte olan iş tekrarlanmaz.
     */
    request(key: string, job: () => Promise<unknown>, force = false) {
      const s = status.get(key) ?? "idle";
      if (isSuggesting(s)) return false;
      if (s !== "idle" && !force) return false;
      waiting.push({ key, job });
      set(key, "queued");
      pump();
      return true;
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

export type AutoSuggester = ReturnType<typeof createAutoSuggester>;
