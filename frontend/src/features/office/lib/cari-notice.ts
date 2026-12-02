import type { LucaCariDocument } from "../services/agent-tasks.service";

/**
 * Hesap planı okunamazken "Luca'ya aktar" cari görevi açmaz; yeni cari
 * gerektiren faturalar aktarım ekranında kısa satırlarla gösterilir.
 * Satır: belge no · tarih · karşı taraf; birden çok mükellef seçildiyse
 * mükellef adı başa gelir.
 */
export function cariNoticeLine(d: LucaCariDocument, withTaxpayer: boolean): string {
  const parts = [d.document_no || "—"];
  if (d.date) parts.push(d.date);
  if (d.counterparty) parts.push(d.counterparty);
  const line = parts.join(" · ");
  return withTaxpayer && d.taxpayer_title ? `${d.taxpayer_title}: ${line}` : line;
}

/** Listede birden çok mükellef var mı (satırlara mükellef adı eklenir). */
export function cariNoticeManyTaxpayers(docs: LucaCariDocument[]): boolean {
  return new Set(docs.map((d) => d.taxpayer_title)).size > 1;
}
