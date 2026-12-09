/**
 * Belge isteği şablonları ve WhatsApp'a yapıştırılacak mesaj. Saf modül:
 * "Belge iste" formundaki tek tıklık şablonlar (ofisin kendi şablonları
 * önce, sonra hazır olanlar) başlık, açıklama ve son tarihi doldurur;
 * "Mesajı kopyala" mükellefin açık isteklerini nazik bir metne döker.
 */

import { periodText } from "./change-request-text";

type Translate = (
  key: string,
  vars?: Record<string, string | number>,
) => string;

/** organizations.settings anahtarı: ofisin kendi şablonları (backend doğrular). */
export const DOC_REQUEST_TEMPLATES_SETTING = "doc_request_templates";

/** Backend sınırlarıyla aynı. */
export const TEMPLATE_LIMITS = {
  count: 30,
  title: 200,
  note: 1000,
  dueDays: 90,
} as const;

export const DEFAULT_DUE_DAYS = 7;

export type DocRequestTemplate = {
  title: string;
  note: string;
  due_days?: number;
};

/** Hazır şablonlar ve son tarih (gün) varsayılanları. */
export const BUILTIN_TEMPLATES = [
  { key: "bank_statement", dueDays: 5 },
  { key: "z_reports", dueDays: 5 },
  { key: "expenses", dueDays: 5 },
  { key: "purchase_invoices", dueDays: 5 },
  { key: "lease", dueDays: 7 },
  { key: "payroll", dueDays: 5 },
  { key: "cash_count", dueDays: 3 },
  { key: "credit_card", dueDays: 5 },
  { key: "cheques", dueDays: 7 },
  { key: "stock_count", dueDays: 10 },
] as const;

export type TemplateChip = {
  id: string;
  label: string;
  own: boolean;
  template: DocRequestTemplate;
};

/** Ayardan ofisin şablonları; bozuk kayıtlar atlanır. */
export function readOfficeTemplates(
  settings: Record<string, unknown> | undefined,
): DocRequestTemplate[] {
  const raw = settings?.[DOC_REQUEST_TEMPLATES_SETTING];
  if (!Array.isArray(raw)) return [];
  const out: DocRequestTemplate[] = [];
  for (const x of raw) {
    if (!x || typeof x !== "object") continue;
    const r = x as Record<string, unknown>;
    const title = typeof r.title === "string" ? r.title.trim() : "";
    if (!title) continue;
    const due = r.due_days;
    out.push({
      title,
      note: typeof r.note === "string" ? r.note : "",
      ...(typeof due === "number" && Number.isInteger(due) && due > 0
        ? { due_days: due }
        : {}),
    });
  }
  return out.slice(0, TEMPLATE_LIMITS.count);
}

/** Ofis şablonundaki `{ay}` / `{month}` yerine dönemin adı ("Kasım 2026"). */
export function fillMonth(text: string, month: string): string {
  return text.replace(/\{\{?\s*(ay|month)\s*\}?\}/gi, month);
}

/**
 * Formdaki çipler: ofisin şablonları önce, sonra hazır şablonlar. Aynı
 * başlık bir kez görünür.
 */
export function templateChips(
  own: DocRequestTemplate[],
  period: string,
  t: Translate,
  locale: string,
): TemplateChip[] {
  const month = periodText(period, locale);
  const seen = new Set<string>();
  const out: TemplateChip[] = [];
  own.forEach((x, i) => {
    const title = fillMonth(x.title, month);
    const key = title.toLocaleLowerCase(locale);
    if (seen.has(key)) return;
    seen.add(key);
    out.push({
      id: `own-${i}`,
      label: title,
      own: true,
      template: { ...x, title, note: fillMonth(x.note, month) },
    });
  });
  for (const b of BUILTIN_TEMPLATES) {
    const p = `office.doc_request.tpl_${b.key}`;
    const title = t(`${p}_title`, { month });
    const key = title.toLocaleLowerCase(locale);
    if (seen.has(key)) continue;
    seen.add(key);
    out.push({
      id: b.key,
      label: t(`${p}_label`),
      own: false,
      template: { title, note: t(`${p}_note`, { month }), due_days: b.dueDays },
    });
  }
  return out;
}

/** Yerel takvimde `from`dan n gün sonrası (YYYY-MM-DD). */
export function dateAfter(days: number, from: Date = new Date()): string {
  const d = new Date(from);
  d.setDate(d.getDate() + days);
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

/** Şablonun formu doldurduğu değerler. */
export function applyTemplate(
  tpl: DocRequestTemplate,
  from: Date = new Date(),
): { title: string; note: string; due: string } {
  const days = Math.min(
    Math.max(tpl.due_days ?? DEFAULT_DUE_DAYS, 1),
    TEMPLATE_LIMITS.dueDays,
  );
  return {
    title: tpl.title.slice(0, TEMPLATE_LIMITS.title),
    note: tpl.note.slice(0, TEMPLATE_LIMITS.note),
    due: dateAfter(days, from),
  };
}

export type CopyRequest = {
  title: string;
  due_at?: string | null;
  /** Mükellef uygulamasında isteğin bağlantısı (varsa). */
  link?: string | null;
};

function dueText(iso: string, locale: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  return d.toLocaleDateString(locale === "tr" ? "tr-TR" : "en-GB", {
    timeZone: "Europe/Istanbul",
  });
}

/**
 * WhatsApp'a yapıştırılacak nazik mesaj: selam, açık isteklerin listesi
 * (son tarihleriyle, en yakın önce), yükleme yolu ve teşekkür. Gönderim
 * yoktur; ofis metni kendisi yapıştırır.
 */
export function openRequestsMessage(
  input: {
    taxpayer?: string;
    office?: string;
    requests: CopyRequest[];
    /** Mükellef uygulamasının genel bağlantısı (varsa). */
    link?: string | null;
  },
  t: Translate,
  locale: string,
): string {
  const items = [...input.requests].sort((a, b) =>
    (a.due_at ?? "9999").localeCompare(b.due_at ?? "9999"),
  );
  const p = "office.doc_request.copy";
  const lines: string[] = [];
  const name = input.taxpayer?.trim();
  lines.push(name ? t(`${p}_greeting_named`, { name }) : t(`${p}_greeting`));
  lines.push("");
  lines.push(t(`${p}_intro`, { count: items.length }));
  for (const x of items) {
    const date = x.due_at ? dueText(x.due_at, locale) : "";
    let line = date
      ? t(`${p}_item_due`, { title: x.title, date })
      : t(`${p}_item`, { title: x.title });
    if (x.link) line += ` ${x.link}`;
    lines.push(line);
  }
  lines.push("");
  lines.push(
    input.link
      ? t(`${p}_upload_link`, { link: input.link })
      : t(`${p}_upload_app`),
  );
  lines.push("");
  const office = input.office?.trim();
  lines.push(office ? t(`${p}_closing_office`, { office }) : t(`${p}_closing`));
  return lines.join("\n");
}
