/**
 * Fiş yapay zekâ kontrolleri (pure): fiş okunurken sunucunun bulduğu
 * uyarılar (`checks` kodları), mükellefe önizlemede ve fiş ekranında
 * gösterilir. Ofis bir kodu uyarı ayarlarından kapattıysa sunucu o kodu
 * göndermez.
 */
import type { ReceiptResult } from './queue';

export type ReceiptCheck = { code: string; text: string; hint: string };

const messages: Record<string, { text: string; hint: string }> = {
  RECEIPT_BUYER_MISMATCH: {
    text: 'Bu fiş başka biri adına kesilmiş',
    hint: 'Fişteki alıcı bilgisi şirketinizle uyuşmuyor. Fiş sizin değilse müşavirinize bildirin.',
  },
  RECEIPT_NO_BUYER: {
    text: 'Faturada alıcı yok',
    hint: 'Faturada alıcı VKN/TCKN’si okunamadı. Fatura şirketiniz adına kesilmediyse gider yazılamaz; alıcının göründüğü bir fotoğraf çekin ya da müşavirinize yazın.',
  },
  RECEIPT_ALREADY_IN_INVOICES: {
    text: 'Bu e-Fatura zaten faturalarda var',
    hint: 'Bu e-Fatura entegratörden zaten geldi; masraf olarak ikinci kez işlenmesin. Müşaviriniz bu yüklemeyi ayıklar.',
  },
  OUT_OF_PERIOD: {
    text: 'Belge kapanmış bir döneme ait',
    hint: 'Belgenin ait olduğu ayın beyannamesi verildi ya da ay kapandı. Müşaviriniz belgeyi hangi döneme işleyeceğine karar verir.',
  },
  PLATE_NOT_REGISTERED: {
    text: 'Plaka mükellefin araçlarında yok',
    hint: 'Araç sizinse Profil › Araçlarım’dan ekleyin; müşaviriniz de görür.',
  },
  PLATE_UNREADABLE: {
    text: 'Plaka okunamadı',
    hint: 'Akaryakıt fişinde plaka görünmüyor. Plakanın göründüğü bir fotoğraf çekin ya da müşavirinize yazın.',
  },
  // Okuma kontrolleri (sunucu: extract/validate.go).
  READ_VAT_SUM_MISMATCH: {
    text: 'Okuma kontrol edilmeli',
    hint: 'KDV oranlarının toplamı genel toplamı tutmuyor. Okunan tutarları belgeyle karşılaştırın.',
  },
  READ_VAT_TOTAL_MISMATCH: {
    text: 'Okuma kontrol edilmeli',
    hint: 'Oranların KDV’si toplam KDV’yi tutmuyor. Okunan KDV tutarlarını belgeyle karşılaştırın.',
  },
  READ_VAT_RATE_MISMATCH: {
    text: 'Okuma kontrol edilmeli',
    hint: 'Bir oranın KDV’si matrahın o oranına denk gelmiyor. Matrah ve KDV’yi belgeyle karşılaştırın.',
  },
  READ_PAYMENT_MISMATCH: {
    text: 'Okuma kontrol edilmeli',
    hint: 'Nakit ve kredi kartı toplamı genel toplamı tutmuyor. Ödeme tutarlarını Z raporuyla karşılaştırın.',
  },
  // Alan kontrolleri (sunucu: extract/legal.go).
  READ_TAX_ID_INVALID: {
    text: 'Okuma kontrol edilmeli',
    hint: 'Satıcının VKN / TCKN’si geçersiz görünüyor; bir hane yanlış okunmuş olabilir. Fişteki numarayla karşılaştırın.',
  },
  READ_VAT_RATE_NOT_LEGAL: {
    text: 'Okuma kontrol edilmeli',
    hint: 'Okunan KDV oranı belgenin tarihinde geçerli değil. Oranı ve tarihi belgeyle karşılaştırın.',
  },
  READ_DATE_IN_FUTURE: {
    text: 'Okuma kontrol edilmeli',
    hint: 'Okunan tarih bugünden sonra. Tarihi belgeyle karşılaştırın.',
  },
  READ_OKC_SERIAL_MISSING: {
    text: 'Yazar kasa seri no okunamadı',
    hint: 'Z raporundaki ÖKC seri no okunamadı; müşaviriniz atlanan Z raporlarını denetleyemez. Seri no’nun göründüğü bir fotoğraf çekin.',
  },
};

/** Codes of the server's read checks. */
export const READ_CHECKS = [
  'READ_VAT_SUM_MISMATCH',
  'READ_VAT_TOTAL_MISMATCH',
  'READ_VAT_RATE_MISMATCH',
  'READ_PAYMENT_MISMATCH',
  'READ_TAX_ID_INVALID',
  'READ_VAT_RATE_NOT_LEGAL',
  'READ_DATE_IN_FUTURE',
  'READ_OKC_SERIAL_MISSING',
];

/** The warnings to show for a capture result, in the server's order. */
export function receiptChecks(
  result: Pick<ReceiptResult, 'checks' | 'plate_check' | 'read_checks'> | null | undefined,
  opts: { withRead?: boolean } = {},
): ReceiptCheck[] {
  if (!result) return [];
  // Eski sunucu: yalnız plate_check gelir.
  const codes = [
    ...(result.checks ?? (result.plate_check === 'not_registered' ? ['PLATE_NOT_REGISTERED'] : [])),
    ...(opts.withRead === false ? [] : (result.read_checks ?? [])),
  ];
  const out: ReceiptCheck[] = [];
  for (const code of codes) {
    const m = messages[code];
    if (m && !out.some((c) => c.code === code)) out.push({ code, ...m });
  }
  return out;
}
