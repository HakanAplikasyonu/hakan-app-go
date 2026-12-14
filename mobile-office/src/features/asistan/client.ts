// HAKAN Asistan (#1167, mobil) REST istemcisi: `/v1/tenant/asistan/*`.
// Ofis panelinin kullandığı uçların aynısı; yanıtlar JSON (SSE yok: mobil
// istemci akışı okumaz, cevap tek parça gelir, kaçan satırlar yoklamayla
// gelir). Saf modül: bağımlılıklar dışarıdan verilir, node --test sınar.
import { ApiError, unwrap } from '@hakan/mobile-core/api/envelope';

import type {
  AsistanAction,
  AsistanAnswer,
  AsistanConversation,
  AsistanFileCard,
  AsistanKindAnswer,
  AsistanMessage,
  AsistanTaxpayer,
  PickedFile,
} from './chat.ts';

type Opts = { organization?: string; query?: Record<string, string | number | undefined> };

/** Uygulamanın JSON istemcisinin kullandığımız kısmı (core/api/client). */
export type JsonApi = {
  get: <T>(path: string, opts?: Opts) => Promise<T>;
  post: <T>(path: string, body?: unknown, opts?: Opts) => Promise<T>;
};

export type AsistanDeps = {
  api: JsonApi;
  /** API kökü (/v1 olmadan). */
  baseUrl: () => string;
  /** Geçerli erişim belirteci. */
  token: () => string | null;
  /** Oturumu bir kez tazeler (401 sonrası); false: oturum bitti. */
  refresh: () => Promise<unknown>;
  fetch?: typeof fetch;
  /** Yükleme zaman aşımı (ms): sunucu dosyayı okuyup yerine koyana kadar. */
  uploadTimeoutMs?: number;
  /** FormData'ya dosya ekler (React Native dosya tanımı; web'de Blob). */
  appendFile?: (form: FormData, file: PickedFile) => void | Promise<void>;
};

export type AskBody = { text: string; engagement_uuid?: string | null; period?: string };
export type UploadFields = { batch: string; engagement_uuid?: string; period?: string; kind?: string; receipt_kind?: string };
export type ResolveBody = { engagement_uuid?: string | null; kind?: AsistanKindAnswer; period?: string; dismiss?: boolean };

const BASE = '/v1/tenant/asistan';

function defaultAppend(form: FormData, file: PickedFile) {
  // React Native FormData dosya tanımı nesnesi alır.
  form.append('file', { uri: file.uri, name: file.name, type: file.mimeType } as unknown as Blob, file.name);
}

export function createAsistanApi(deps: AsistanDeps) {
  const doFetch = deps.fetch ?? ((...a: Parameters<typeof fetch>) => fetch(...a));
  const { api } = deps;

  async function sendForm(org: string, file: PickedFile, fields: UploadFields) {
    const form = new FormData();
    await (deps.appendFile ?? defaultAppend)(form, file);
    for (const [k, v] of Object.entries(fields)) if (v) form.append(k, v);
    const headers: Record<string, string> = { Accept: 'application/json', 'X-Organization': org };
    const token = deps.token();
    if (token) headers.Authorization = `Bearer ${token}`;
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), deps.uploadTimeoutMs ?? 120_000);
    try {
      const res = await doFetch(`${deps.baseUrl()}${BASE}/files`, { method: 'POST', headers, body: form, signal: controller.signal });
      const payload = await res.json().catch(() => undefined);
      return { status: res.status, payload, requestId: res.headers.get('X-Request-ID') ?? undefined };
    } catch {
      throw new ApiError({ status: 0, code: controller.signal.aborted ? 'TIMEOUT' : 'NETWORK_ERROR', message: 'Network request failed' });
    } finally {
      clearTimeout(timer);
    }
  }

  return {
    /** Sohbet; `after` verilirse yalnızca ondan sonraki mesajlar (yoklama). */
    messages(org: string, after?: string) {
      return api.get<AsistanConversation>(`${BASE}/messages`, { organization: org, query: { after } });
    },

    /** Soru; cevap JSON gelir ({user, reply}). */
    ask(org: string, body: AskBody) {
      return api.post<AsistanAnswer>(`${BASE}/messages`, body, { organization: org });
    },

    /** Bir dosya (çok parçalı); 401'de oturum bir kez tazelenip yeniden denenir. */
    async upload(org: string, file: PickedFile, fields: UploadFields) {
      let res = await sendForm(org, file, fields);
      if (res.status === 401) {
        await deps.refresh();
        res = await sendForm(org, file, fields);
      }
      return unwrap<{ items: AsistanFileCard[] }>(res.status, res.payload, res.requestId);
    },

    resolve(org: string, messageUuid: string, body: ResolveBody) {
      return api.post<AsistanFileCard>(`${BASE}/files/${encodeURIComponent(messageUuid)}/resolve`, body, { organization: org });
    },

    closeBatch(org: string, batch: string) {
      return api.post<AsistanMessage>(`${BASE}/batches/${encodeURIComponent(batch)}/close`, undefined, { organization: org });
    },

    decide(org: string, actionUuid: string, confirm: boolean) {
      return api.post<AsistanAction>(`${BASE}/actions/${encodeURIComponent(actionUuid)}/${confirm ? 'confirm' : 'cancel'}`, undefined, { organization: org });
    },

    archive(org: string) {
      return api.post<void>(`${BASE}/conversation/archive`, undefined, { organization: org });
    },

    taxpayers(org: string, q: string) {
      return api.get<{ items: AsistanTaxpayer[] }>(`${BASE}/taxpayers`, { organization: org, query: { q } });
    },
  };
}

export type AsistanApi = ReturnType<typeof createAsistanApi>;

/** Türkçe hata metni: yetki, bağlantı ya da genel. */
export function asistanError(e: unknown, what: 'ask' | 'file' | 'generic'): string {
  if (e instanceof ApiError && e.status === 403) return what === 'file' ? 'Dosya yüklemek için yetkiniz yok.' : 'Bunun için yetkiniz yok.';
  if (e instanceof ApiError && e.status === 409) return 'Bu iş zaten karara bağlanmış.';
  if (e instanceof ApiError && e.status === 413) return "Dosya 20 MB'tan büyük.";
  if (what === 'ask') return 'Yanıt alınamadı. Bağlantınızı kontrol edip tekrar deneyin.';
  if (what === 'file') return 'Dosya gönderilemedi; tekrar deneyin.';
  return 'Bir şeyler ters gitti; tekrar deneyin.';
}
