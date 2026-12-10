/**
 * Listede önceki / sonraki kayda geçiş (#1167 Faz 5): mükellefler arası
 * geçiş ve açık fişten bir sonraki fişe geçiş aynı kuralı kullanır.
 * Uçlarda başa ya da sona sarılmaz: ilk kayıtta "önceki", son kayıtta
 * "sonraki" yoktur.
 */
export type StepPosition<T> = {
  /** Listede sıfırdan başlayan sıra; kayıt listede yoksa -1. */
  index: number;
  total: number;
  prev: T | null;
  next: T | null;
};

export function stepPosition<T>(
  list: readonly T[],
  isCurrent: (item: T) => boolean,
): StepPosition<T> {
  const index = list.findIndex(isCurrent);
  return {
    index,
    total: list.length,
    prev: index > 0 ? (list[index - 1] ?? null) : null,
    next:
      index >= 0 && index < list.length - 1 ? (list[index + 1] ?? null) : null,
  };
}

/** "3 / 42" metni için: sıra 1'den başlar; kayıt listede yoksa null. */
export function positionText(pos: { index: number; total: number }) {
  return pos.index < 0 ? null : `${pos.index + 1} / ${pos.total}`;
}

/**
 * Yazı alanında (girdi, metin kutusu, düzenlenebilir alan, açılır liste)
 * kısayol çalışmaz: oklar ve harfler orada metne aittir.
 */
export function isTypingTarget(target: EventTarget | null): boolean {
  if (!target || typeof (target as HTMLElement).tagName !== "string")
    return false;
  const el = target as HTMLElement;
  const tag = el.tagName.toLowerCase();
  if (tag === "input" || tag === "textarea" || tag === "select") return true;
  if (el.isContentEditable) return true;
  const role = el.getAttribute?.("role");
  return role === "combobox" || role === "textbox" || role === "listbox";
}

/**
 * Mükellef geçişinin kısayolu: Alt+← önceki, Alt+→ sonraki. Başka
 * değiştirici tuşla (Ctrl, Cmd, Shift) basılırsa tarayıcıya bırakılır.
 */
export function engagementStepKey(e: {
  key: string;
  altKey: boolean;
  ctrlKey: boolean;
  metaKey: boolean;
  shiftKey: boolean;
}): -1 | 1 | 0 {
  if (!e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return 0;
  if (e.key === "ArrowLeft") return -1;
  if (e.key === "ArrowRight") return 1;
  return 0;
}

/**
 * Açık fişte kısayol: J ya da → sonraki, K ya da ← önceki (değiştirici
 * tuşsuz).
 */
export function recordStepKey(e: {
  key: string;
  altKey: boolean;
  ctrlKey: boolean;
  metaKey: boolean;
}): -1 | 1 | 0 {
  if (e.altKey || e.ctrlKey || e.metaKey) return 0;
  switch (e.key) {
    case "j":
    case "J":
    case "ArrowRight":
      return 1;
    case "k":
    case "K":
    case "ArrowLeft":
      return -1;
    default:
      return 0;
  }
}

/** Adreste mükellefe özgü kayıt gösteren parametreler: başka mükellefte anlamsız. */
const RECORD_PARAMS = ["kayit", "istek", "page", "offset", "talepler"];

/** Mükellef değişince alt yolu korunan ikinci düzey sayfalar. */
const KEPT_SUBPAGES = new Set(["journals/preview"]);

/**
 * Aynı sekmenin başka mükellefteki adresi: `/t/x/engagements/A/invoices`
 * → `/t/x/engagements/B/invoices`. Sekmenin içindeki tek bir kaydın
 * sayfası (fatura ayrıntısı gibi) öbür mükellefte yoktur; sekmenin
 * listesine gidilir. Dönem ve süzgeç parametreleri kalır, kayda özgü
 * olanlar (`kayit`, sayfa) düşer.
 */
export function switchEngagementHref(
  pathname: string,
  search: string,
  from: string,
  to: string,
): string {
  const parts = pathname.split("/");
  const at = parts.findIndex(
    (p, i) =>
      i > 0 &&
      parts[i - 1] === "engagements" &&
      decodeURIComponent(p).toLowerCase() === from.toLowerCase(),
  );
  let path: string;
  if (at < 0) {
    path = pathname;
  } else {
    const rest = parts.slice(at + 1).filter(Boolean);
    const two = rest.slice(0, 2).join("/");
    const kept = KEPT_SUBPAGES.has(two) ? rest.slice(0, 2) : rest.slice(0, 1);
    path = [...parts.slice(0, at), encodeURIComponent(to), ...kept].join("/");
  }
  const params = new URLSearchParams(search);
  for (const p of RECORD_PARAMS) params.delete(p);
  const qs = params.toString();
  return qs ? `${path}?${qs}` : path;
}
