/** Faturanın binek otomobil KKEG kararı (#1167), ekranın okuduğu alanlar. */
export type PassengerCarView = {
  status: string;
  plate: string;
  chosen: string;
  rate: string;
  vat: boolean;
  found_plates: string[];
};

/**
 * Durum metnindeki değişkenler: plaka, oran ("30"), KDV payı notu (vatNote:
 * çevrilmiş "KDV dahil" metni, KDV payı kapalıysa boş) ve faturada okunan
 * plakalar.
 */
export function passengerCarText(
  c: PassengerCarView,
  vatNote: string,
): Record<string, string> {
  return {
    plate: c.plate,
    rate: c.rate || "0",
    vat: c.vat ? vatNote : "",
    found: c.found_plates.join(", "),
  };
}

/**
 * Seçim kutusunun değeri: müşavirin seçtiği plaka ya da "-"; seçim yoksa
 * "" (plaka faturadan bulunur).
 */
export function plateChoice(c: PassengerCarView): string {
  return c.chosen ?? "";
}
