import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useCallback, useMemo } from 'react';

import { api, request } from '@/core/api/client';
import { errorMessage, isApiError, type Schemas } from '@/core/api/envelope';
import { useAuth, useOrganization } from '@/core/auth/auth-provider';

import {
  buildMonthRecords,
  canApprove,
  lineSuggestions,
  liveLineCode,
  type BankPosting,
  type DataWarning,
  type Expense,
  type Invoice,
  type MonthRecord,
  type PreviewEntry,
  type RetailSale,
  type Suggestion,
} from './records';

export type ReceiptCapture = Schemas['ReceiptCapture'];

type Page<T> = { items: T[]; total?: number | string };

/** Bir listenin bütün sayfaları (ayın kayıtları birkaç yüzü geçmez). */
async function all<T>(page: (limit: number, offset: number) => Promise<Page<T>>, limit: number): Promise<T[]> {
  const out: T[] = [];
  for (let offset = 0; offset < 5_000; offset += limit) {
    const p = await page(limit, offset);
    out.push(...p.items);
    if (p.items.length < limit) break;
    if (p.total !== undefined && out.length >= Number(p.total)) break;
  }
  return out;
}

const eng = (engagement: string) => `/v1/tenant/engagements/${encodeURIComponent(engagement)}`;

export const recordsKey = (org: string, engagement: string) => ['engagement', org, engagement, 'month-records'] as const;

/**
 * Ayın kaynak kayıtları (#1167; web'deki `useMonthRecords` ile aynı uçlar):
 * faturalar, hesap kodu önerileri, masraflar, Z raporları, banka
 * eşleştirmesi, açık uyarılar ve Luca önizlemesinin fişleri (`sources`).
 * Her liste kendi yetkisiyle istenir; yetkisi olmayan tür boş gelir.
 */
export function useMonthRecords(engagement: string, period: string) {
  const org = useOrganization();
  const { can } = useAuth();
  const on = !!engagement && !!period;
  const key = (s: string) => [...recordsKey(org, engagement), period, s];
  const get = <T>(path: string, query: Record<string, string | number>) => api.get<Page<T>>(`${eng(engagement)}${path}`, { organization: org, query });

  const invoices = useQuery({
    queryKey: key('invoices'),
    queryFn: () => all<Invoice>((limit, offset) => get('/invoices', { period, hide_excluded: 'true', limit, offset }), 200),
    enabled: on && can('tenant.invoices.read'),
  });
  const suggestions = useQuery({
    queryKey: key('suggestions'),
    queryFn: () => all<Suggestion>((limit, offset) => get('/suggestions', { period, status: 'all', kind: 'account_code', limit, offset }), 100),
    enabled: on && can('tenant.review.read'),
  });
  const expenses = useQuery({
    queryKey: key('expenses'),
    queryFn: () => all<Expense>((limit, offset) => get('/expenses', { period, limit, offset }), 100),
    enabled: on && can('tenant.receipts.read'),
  });
  const retail = useQuery({
    queryKey: key('retail'),
    queryFn: () => all<RetailSale>((limit, offset) => get('/retail-sales', { period, limit, offset }), 100),
    enabled: on && can('tenant.receipts.read'),
  });
  const bank = useQuery({
    queryKey: key('bank'),
    queryFn: () => all<BankPosting>((limit, offset) => get('/bank-postings', { period, limit, offset }), 200),
    enabled: on && can('tenant.bank.read'),
  });
  const warnings = useQuery({
    queryKey: key('warnings'),
    queryFn: () => all<DataWarning>((limit, offset) => get('/warnings', { period, status: 'open', limit, offset }), 100),
    enabled: on && can('tenant.warnings.read'),
  });
  const entries = useQuery({
    queryKey: key('entries'),
    queryFn: () => all<PreviewEntry>((limit, offset) => get('/journal-preview', { period, limit, offset }), 500),
    enabled: on && can('tenant.journals.read'),
  });

  // Okunamayan ya da hâlâ okunan mükellef fişleri: kayda dönmedikleri için
  // listelerde yok; ofis onları da görsün (mobil denetim, #1167).
  const unread = useQuery({
    queryKey: key('unread'),
    queryFn: async () => {
      const [failed, processing] = await Promise.all(
        (['failed', 'processing'] as const).map((status) => get<ReceiptCapture>('/receipts', { period, status, limit: 100, offset: 0 })),
      );
      return [...processing.items, ...failed.items];
    },
    enabled: on && can('tenant.receipts.read'),
  });

  const parts = [invoices, suggestions, expenses, retail, bank, warnings, entries];
  const records = useMemo(
    () =>
      buildMonthRecords({
        invoices: invoices.data,
        suggestions: suggestions.data,
        expenses: expenses.data,
        retailSales: retail.data,
        bank: bank.data,
        warnings: warnings.data,
        entries: entries.data,
      }),
    [invoices.data, suggestions.data, expenses.data, retail.data, bank.data, warnings.data, entries.data],
  );
  const failed = parts.find((p) => p.isError && !p.data);
  return {
    records,
    entries: entries.data ?? [],
    unread: unread.data ?? [],
    isLoading: parts.some((p) => p.isLoading),
    /** Bütün listeler düştüyse (çevrimdışı) hata; biri düştüyse diğerleri gösterilir. */
    error: parts.every((p) => !p.isEnabled || (p.isError && !p.data)) && failed ? failed.error : null,
    partial: !!failed,
    isRefetching: parts.some((p) => p.isRefetching),
    refetch: () => Promise.all([...parts, unread].filter((p) => p.isEnabled).map((p) => p.refetch())),
  };
}

/** Hatanın Türkçe metni: API hatası ya da buradaki açıklama. */
function errText(err: unknown): string {
  return !isApiError(err) && err instanceof Error && err.message ? err.message : errorMessage(err);
}

export type ActionResult = { done: number; failed: number; reason: string };

type Posting = { outcome: string; reason?: string; detail?: string; draft?: { uuid: string; status: string } | null };
type Decided = { journal?: { uuid: string; status: string } | null };

/**
 * Kayıt eylemleri (web'deki `useMonthRecordActions` ile aynı uçlar, yeni
 * yazım yolu yok):
 *  - onay: fatura önerileri kabul → faturanın fişi kurulur ve onaylanır;
 *    masraf / Z raporu onayı → taslak fiş onaylanır; banka karşı hesabı
 *    onayı → fiş taslakları kurulur ve onaylanır.
 *  - hesap kodu: fatura önerisi düzeltilir, masrafın / banka hareketinin
 *    hesabı yazılır.
 *  - işaret: "İncelemeye işaretle" uyarısı (`warnings/review-flags`).
 */
export function useRecordActions(engagement: string, period: string) {
  const org = useOrganization();
  const qc = useQueryClient();
  const base = eng(engagement);
  const post = useCallback(<T>(path: string, body?: unknown) => api.post<T>(`${base}${path}`, body, { organization: org }), [base, org]);

  const refresh = useCallback(async () => {
    await qc.invalidateQueries({ queryKey: ['engagement', org, engagement] });
    void qc.invalidateQueries({ queryKey: ['dashboard', org] });
    void qc.invalidateQueries({ queryKey: ['review', org] });
  }, [qc, org, engagement]);

  const approveDraft = useCallback(
    async (draft: string | null | undefined) => {
      if (!draft) return;
      await post(`/journal-drafts/${encodeURIComponent(draft)}/approve`, { confirm_warnings: true });
    },
    [post],
  );

  const approveOne = useCallback(
    async (r: MonthRecord) => {
      switch (r.source) {
        case 'invoice': {
          for (const s of r.pending) await post(`/suggestions/${encodeURIComponent(s.uuid)}/accept`, {});
          const res = await post<Posting>(`/invoices/${encodeURIComponent(r.uuid)}/journal-draft`, { rebuild: true });
          if (res.outcome === 'refused') throw new Error(res.detail || res.reason || 'Fatura fişe dönemedi.');
          if (res.draft?.status === 'draft') await approveDraft(res.draft.uuid);
          return;
        }
        case 'expense':
        case 'retail_sale': {
          if (r.sourceApproved) {
            if (r.draft?.status === 'draft') await approveDraft(r.draft.uuid);
            return;
          }
          const path = r.source === 'expense' ? '/expenses' : '/retail-sales';
          const d = await post<Decided>(`${path}/${encodeURIComponent(r.uuid)}/approve`);
          if (d.journal?.status === 'draft') await approveDraft(d.journal.uuid);
          return;
        }
        case 'bank_transaction':
          await post('/bank-postings/approve', { transaction_uuids: [r.uuid] });
          return;
      }
    },
    [approveDraft, post],
  );

  const approve = useCallback(
    async (list: readonly MonthRecord[]): Promise<ActionResult> => {
      const res: ActionResult = { done: 0, failed: 0, reason: '' };
      const ok = list.filter(canApprove);
      res.failed += list.length - ok.length;
      if (list.length > ok.length) res.reason = 'Onaylanamayan kayıt atlandı (onaylı, kodu yok ya da engelli).';
      const bank = ok.filter((r) => r.source === 'bank_transaction');
      for (const r of ok) {
        if (r.source === 'bank_transaction') continue;
        try {
          await approveOne(r);
          res.done += 1;
        } catch (err) {
          res.failed += 1;
          res.reason = errText(err);
        }
      }
      if (bank.length) {
        try {
          await post('/bank-postings/approve', { transaction_uuids: bank.map((r) => r.uuid) });
          const made = await post<{ drafts: { uuid: string; status: string }[] }>('/bank-postings/drafts', { period });
          for (const d of made.drafts ?? []) if (d.status === 'draft') await approveDraft(d.uuid).catch(() => {});
          res.done += bank.length;
        } catch (err) {
          res.failed += bank.length;
          res.reason = errText(err);
        }
      }
      await refresh();
      return res;
    },
    [approveDraft, approveOne, period, post, refresh],
  );

  const setCodeOne = useCallback(
    async (r: MonthRecord, code: string, name?: string | null) => {
      switch (r.source) {
        case 'invoice': {
          let lines = lineSuggestions(r);
          if (!lines.length) {
            // Önerisi olmayan fatura: öneriler istenir, sonra düzeltilir.
            await post(`/invoices/${encodeURIComponent(r.uuid)}/account-suggestions`, {});
            const page = await api.get<Page<Suggestion>>(`${base}/suggestions`, {
              organization: org,
              query: { invoice: r.uuid, status: 'all', kind: 'account_code', limit: 100, offset: 0 },
            });
            lines = page.items.filter(liveLineCode);
          }
          if (!lines.length) throw new Error('Faturada kodlanacak satır yok.');
          for (const s of lines) {
            const value: Record<string, unknown> = s.proposed_value && typeof s.proposed_value === 'object' ? { ...(s.proposed_value as object) } : {};
            value.account_code = code;
            if (name) {
              value.account_name = name;
              if ('open_new' in value) value.open_new = false;
            } else {
              delete value.account_name;
              delete value.open_new;
            }
            await post(`/suggestions/${encodeURIComponent(s.uuid)}/correct`, { reason: 'Mobil ay ekranında hesap kodu değiştirildi', value });
          }
          return;
        }
        case 'expense':
          await request('PATCH', `${base}/expenses/${encodeURIComponent(r.uuid)}`, { organization: org, body: { account_code: code } });
          return;
        case 'bank_transaction':
          await request('PUT', `${base}/bank-postings/${encodeURIComponent(r.uuid)}`, { organization: org, body: { account_code: code, account_name: name ?? '' } });
          return;
        default:
          throw new Error('Z raporunun hesabı fiş ayarlarından gelir.');
      }
    },
    [base, org, post],
  );

  const setCode = useCallback(
    async (list: readonly MonthRecord[], code: string, name?: string | null): Promise<ActionResult> => {
      const res: ActionResult = { done: 0, failed: 0, reason: '' };
      for (const r of list) {
        try {
          await setCodeOne(r, code, name);
          res.done += 1;
        } catch (err) {
          res.failed += 1;
          res.reason = errText(err);
        }
      }
      await refresh();
      return res;
    },
    [refresh, setCodeOne],
  );

  const flag = useCallback(
    async (list: readonly MonthRecord[], flagged: boolean): Promise<ActionResult> => {
      const res: ActionResult = { done: 0, failed: 0, reason: '' };
      for (const r of list) {
        try {
          await post('/warnings/review-flags', { entity_type: r.source, entity_uuid: r.uuid, period, flagged });
          res.done += 1;
        } catch (err) {
          res.failed += 1;
          res.reason = errText(err);
        }
      }
      await refresh();
      return res;
    },
    [period, post, refresh],
  );

  return { approve, setCode, flag, refresh };
}

/** Eylemin sonucu, kısa Türkçe: "3 kayıt onaylandı", "2 tamam, 1 olmadı: …". */
export function resultText(res: ActionResult, verb: string): string {
  if (!res.failed) return `${res.done} kayıt ${verb}.`;
  if (!res.done) return res.reason || 'İşlem yapılamadı.';
  return `${res.done} kayıt ${verb}; ${res.failed} kayıt olmadı${res.reason ? `: ${res.reason}` : '.'}`;
}
