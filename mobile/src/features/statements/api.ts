/**
 * Mobilden "Ekstre gönder" (#780): mükellef banka ekstresini WhatsApp yerine
 * uygulamadan gönderir.
 *
 * - `GET /v1/taxpayer/bank-accounts`: ofisin şirket için tanımladığı banka
 *   hesapları ve kredi kartları (IBAN'ın yalnız son 4 hanesi).
 * - `POST /v1/taxpayer/bank-statements` (multipart `file`, `cash_box_uuid`):
 *   `201 imported` hareketler hesaba aktarıldı; `202 in_review` dosya
 *   okunamadı, ofisin görev listesine düştü (müşavir aktarır).
 */
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Platform } from 'react-native';

import { api } from '@/core/api/client';
import { ApiError, unwrap, type Schemas } from '@/core/api/envelope';
import { useAuth } from '@/core/auth/auth-provider';
import { session } from '@/core/auth/session';
import { env } from '@/core/config/env';

export type BankAccount = Schemas['TaxpayerBankAccount'];
export type StatementSent = Schemas['TaxpayerStatementSent'];
export type PickedFile = { uri: string; name: string; mimeType: string };

export const STATEMENT_PATH = '/v1/taxpayer/bank-statements';

/** Şirketin banka hesapları ve kartları. */
export function useBankAccounts() {
  const { taxpayer } = useAuth();
  const uuid = taxpayer?.taxpayer.uuid ?? '';
  const q = useQuery({
    queryKey: ['taxpayer-bank-accounts', uuid],
    enabled: !!uuid,
    queryFn: () => api.get<{ items: BankAccount[] }>('/v1/taxpayer/bank-accounts', { taxpayer: uuid }),
    retry: false,
  });
  return { ...q, items: q.data?.items ?? [] };
}

async function post(taxpayer: string, file: PickedFile, cashBox: string | null, token: string | null) {
  const form = new FormData();
  if (Platform.OS === 'web') {
    form.append('file', await (await fetch(file.uri)).blob(), file.name);
  } else {
    // React Native FormData dosya tanımı nesnesi alır.
    form.append('file', { uri: file.uri, name: file.name, type: file.mimeType } as unknown as Blob);
  }
  if (cashBox) form.append('cash_box_uuid', cashBox);
  const headers: Record<string, string> = { Accept: 'application/json', 'X-Taxpayer': taxpayer };
  if (token) headers.Authorization = `Bearer ${token}`;
  try {
    const res = await fetch(`${env.apiUrl}${STATEMENT_PATH}`, { method: 'POST', headers, body: form });
    const payload = await res.json().catch(() => undefined);
    return { status: res.status, payload, requestId: res.headers.get('X-Request-ID') ?? undefined };
  } catch {
    throw new ApiError({ status: 0, code: 'NETWORK_ERROR', message: 'Network request failed' });
  }
}

/** Ekstreyi gönderir; 401'de oturumu bir kez tazeleyip yeniden dener. */
export async function sendStatement(taxpayer: string, file: PickedFile, cashBox: string | null): Promise<StatementSent> {
  let res = await post(taxpayer, file, cashBox, session.get()?.accessToken ?? null);
  if (res.status === 401) {
    await api.get('/v1/auth/me').catch(() => {});
    res = await post(taxpayer, file, cashBox, session.get()?.accessToken ?? null);
  }
  return unwrap<StatementSent>(res.status, res.payload, res.requestId);
}

export function useSendStatement() {
  const { taxpayer } = useAuth();
  const uuid = taxpayer?.taxpayer.uuid ?? '';
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ file, cashBox }: { file: PickedFile; cashBox: string | null }) => sendStatement(uuid, file, cashBox),
    // Kapanan ekstre talepleri görev listesinden düşer.
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['tasks'] }),
  });
}
