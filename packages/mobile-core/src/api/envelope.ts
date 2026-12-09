/**
 * Response envelope of the Go API: `{ success: true, data, meta }` or
 * `{ success: false, error: { code, message, details }, meta }`.
 * Pure (no React Native imports) so `node --test` can run it.
 */

export type ErrorDetail = { field?: string; message?: string; code?: string };

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly details: ErrorDetail[];
  readonly requestId?: string;

  constructor(init: { status: number; code: string; message: string; details?: ErrorDetail[]; requestId?: string }) {
    super(init.message);
    this.name = 'ApiError';
    this.status = init.status;
    this.code = init.code;
    this.details = init.details ?? [];
    this.requestId = init.requestId;
  }
}

export const isApiError = (e: unknown): e is ApiError => e instanceof ApiError;

type Envelope = { success?: unknown; data?: unknown; error?: { code?: unknown; message?: unknown; details?: unknown } };

/** Returns `data` of a 2xx envelope, or throws the API's error as ApiError. */
export function unwrap<T>(status: number, payload: unknown, requestId?: string): T {
  const body = (payload ?? {}) as Envelope;
  if (status >= 200 && status < 300 && body.success !== false) {
    return body.data as T;
  }
  const err = body.error ?? {};
  throw new ApiError({
    status,
    code: typeof err.code === 'string' && err.code ? err.code : status === 0 ? 'NETWORK_ERROR' : `HTTP_${status}`,
    message: typeof err.message === 'string' && err.message ? err.message : `Request failed (${status})`,
    details: Array.isArray(err.details) ? (err.details as ErrorDetail[]) : [],
    requestId,
  });
}

const UNEXPECTED = 'Beklenmeyen bir hata oluştu.';

/** Messages for codes both apps can hit. */
export const commonMessages: Readonly<Record<string, string>> = {
  INVALID_CREDENTIALS: 'E-posta veya parola hatalı.',
  MFA_REQUIRED: 'Doğrulama uygulamanızdaki kodu girin.',
  INVALID_MFA_CODE: 'Doğrulama kodu hatalı.',
  ACCOUNT_DEACTIVATED: 'Bu hesap kapatılmış.',
  RATE_LIMITED: 'Çok fazla deneme yapıldı. Biraz sonra tekrar deneyin.',
  NETWORK_ERROR: 'Sunucuya ulaşılamadı. Bağlantınızı kontrol edin.',
  TIMEOUT: 'Sunucuya ulaşılamadı. Bağlantınızı kontrol edin.',
  NOT_FOUND: 'Kayıt bulunamadı; silinmiş ya da taşınmış olabilir.',
  PERIOD_LOCKED: 'Bu dönem kilitli; değişiklik için müşavirin dönemi açması gerekir.',
  TARGET_PERIOD_LOCKED: 'Hedef dönem kilitli; değişiklik için dönemin açılması gerekir.',
  TASK_CLOSED: 'Bu istek kapanmış.',
  REMINDED_TODAY: 'Bu isteğe son 24 saatte hatırlatma gitti; yarın yeniden deneyebilirsiniz.',
  UNSUPPORTED_FILE: 'Bu dosya türü desteklenmiyor. Fotoğraf ya da PDF gönderin.',
  IMAGE_REQUIRED: 'Bir fotoğraf ya da PDF seçin.',
  FILE_EMPTY: 'Dosya boş görünüyor. Yeniden seçin.',
  HEIC_NOT_SUPPORTED: 'Bu fotoğraf biçimi okunamadı. Kamerayla yeniden çekin.',
  SCANNED_PDF: 'Bu PDF taranmış görüntü; fotoğraf olarak gönderin.',
  DOCUMENT_EXISTS: 'Bu belge daha önce gönderilmiş.',
  DOCUMENT_UPLOADS_OFF: 'Belge gönderimi ofis ayarlarında kapalı.',
  RECEIPTS_UNAVAILABLE: 'Fiş okuma şu an kullanılamıyor. Biraz sonra tekrar deneyin.',
  AI_UNAVAILABLE: 'Otomatik okuma şu an kullanılamıyor. Biraz sonra tekrar deneyin.',
  LEGAL_VERSION_OUTDATED: 'Sözleşme metni güncellendi. Uygulamayı yeniden açıp onaylayın.',
  UPLOAD_TOO_LARGE: 'Dosya çok büyük. Daha küçük bir fotoğraf ya da PDF gönderin.',
};

// Sunucu mesajlarının bir kısmı İngilizce ve teknik ("Request failed (500)",
// "settings must be ..."); onlar kullanıcıya gösterilmez, duruma göre genel
// bir Türkçe cümle olur. Türkçe yazılmış mesaj olduğu gibi gösterilir.
const english =
  /\b(the|must|is|are|was|not|invalid|required|failed|request|cannot|can't|should|be|of|for|to|with|already|unknown|missing|too|only|no)\b/i;
const shown = (m: string | undefined): m is string => !!m && !english.test(m);

function byStatus(status: number): string {
  if (status === 401) return 'Oturumunuz sona erdi. Yeniden giriş yapın.';
  if (status === 403) return 'Bu işlem için yetkiniz yok.';
  if (status === 404) return commonMessages.NOT_FOUND;
  if (status === 409) return 'Bu işlem şu an yapılamıyor. Sayfayı yenileyip tekrar deneyin.';
  if (status === 413) return commonMessages.UPLOAD_TOO_LARGE;
  if (status >= 500) return 'Sunucuda bir sorun oluştu. Biraz sonra tekrar deneyin.';
  return UNEXPECTED;
}

/**
 * Builds the app's `errorMessage`: Turkish, user-facing text for an error.
 * `messages` adds the app's own codes (e.g. NO_TAXPAYER_MEMBERSHIP); other
 * codes fall back to the server message when it is Turkish, otherwise to a
 * Turkish sentence chosen by the HTTP status.
 */
export function createErrorMessage(messages: Readonly<Record<string, string>> = {}): (e: unknown) => string {
  return (e) => {
    if (!isApiError(e)) return UNEXPECTED;
    if (Object.hasOwn(messages, e.code)) return messages[e.code];
    if (Object.hasOwn(commonMessages, e.code)) return commonMessages[e.code];
    if (e.code === 'VALIDATION_ERROR') {
      const m = e.details[0]?.message;
      return shown(m) ? m : 'Girilen bilgileri kontrol edin.';
    }
    if (shown(e.message)) return e.message;
    return byStatus(e.status);
  };
}
