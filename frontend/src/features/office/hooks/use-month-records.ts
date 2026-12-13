"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useCallback, useMemo } from "react";

import { permissions } from "@/config/permissions";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { tenantRequest } from "@/lib/api/tenant-request";

import { PostingRefusedError } from "../lib/action-errors";
import type { PreviewEntry } from "../lib/luca-preview";
import {
  buildMonthRecords,
  canApprove,
  lineSuggestions,
  liveLineCode,
  type MonthRecord,
} from "../lib/month-records";
import { recordCodeLines } from "../lib/month-unified";
import { correctedAccountValue } from "./use-review";
import { bankPostingService } from "../services/bank-posting.service";
import { journalService } from "../services/journals.service";
import { officeInvoiceService } from "../services/office-invoices.service";
import { receiptsService } from "../services/receipts.service";
import { reviewService } from "../services/review.service";
import { warningService } from "../services/warnings.service";

type Page<T> = { items: T[]; total?: number | string };

/** KDV hesapları (191 / 391 ve alt hesapları): kayıt kodu değişiminde dokunulmaz. */
const VAT_ACCOUNT = /^(191|391)(\.|$)/;

/** Bir listenin bütün sayfaları (ayın kayıtları birkaç yüzü geçmez). */
async function all<T>(
  page: (limit: number, offset: number) => Promise<Page<T>>,
  limit: number,
): Promise<T[]> {
  const out: T[] = [];
  for (let offset = 0; offset < 20_000; offset += limit) {
    const p = await page(limit, offset);
    out.push(...p.items);
    if (p.items.length < limit) break;
    if (p.total !== undefined && out.length >= Number(p.total)) break;
  }
  return out;
}

export const monthRecordKeys = {
  all: (slug: string, engagement: string) =>
    [
      "tenant",
      slug.toLowerCase(),
      "engagements",
      engagement.toLowerCase(),
      "month-records",
    ] as const,
  source: (slug: string, engagement: string, period: string, source: string) =>
    [...monthRecordKeys.all(slug, engagement), period, source] as const,
};

/**
 * Ayın kaynak kayıtları (#1167): mevcut listeler (faturalar, hesap kodu
 * önerileri, masraflar, Z raporları, banka eşleştirmesi, açık uyarılar)
 * ve Luca önizlemesinin fişleri birleştirilir. Her liste kendi yetkisiyle
 * istenir; yetkisi olmayan tür boş gelir.
 */
export function useMonthRecords(
  engagement: string,
  period: string,
  entries: readonly PreviewEntry[] | undefined,
  enabled = true,
) {
  const { slug, permissions: perms } = useTenant();
  const can = (p: string) => perms.includes(p);
  const on = enabled && !!engagement && !!period;
  const key = (s: string) =>
    monthRecordKeys.source(slug, engagement, period, s);

  const invoices = useQuery({
    queryKey: key("invoices"),
    queryFn: () =>
      all(
        (limit, offset) =>
          officeInvoiceService.invoices(slug, engagement, {
            period,
            hide_excluded: "true",
            limit,
            offset,
          }),
        200,
      ),
    enabled: on && can(permissions.tenant.invoices.read),
  });
  const suggestions = useQuery({
    queryKey: key("suggestions"),
    queryFn: () =>
      all(
        (limit, offset) =>
          reviewService.list(slug, {
            engagement,
            period,
            status: "all",
            kind: "account_code",
            limit,
            offset,
          }),
        100,
      ),
    enabled: on && can(permissions.tenant.review.read),
  });
  const expenses = useQuery({
    queryKey: key("expenses"),
    queryFn: () =>
      all(
        (limit, offset) =>
          receiptsService.expenses(slug, engagement, { period, limit, offset }),
        100,
      ),
    enabled: on && can(permissions.tenant.receipts.read),
  });
  // Okunamayan fotoğraflar: taslağı yok, ayda "Okunamadı" kaydı olur.
  const unreadable = useQuery({
    queryKey: key("unreadable"),
    queryFn: () =>
      all(
        (limit, offset) =>
          receiptsService.failedCaptures(slug, engagement, {
            period,
            limit,
            offset,
          }),
        100,
      ),
    enabled: on && can(permissions.tenant.receipts.read),
  });
  const retail = useQuery({
    queryKey: key("retail"),
    queryFn: () =>
      all(
        (limit, offset) =>
          receiptsService.retailSales(slug, engagement, {
            period,
            limit,
            offset,
          }),
        100,
      ),
    enabled: on && can(permissions.tenant.receipts.read),
  });
  const bank = useQuery({
    queryKey: key("bank"),
    queryFn: () =>
      all(
        (limit, offset) =>
          bankPostingService.list(slug, engagement, { period, limit, offset }),
        200,
      ),
    enabled: on && can(permissions.tenant.bank.read),
  });
  const warnings = useQuery({
    queryKey: key("warnings"),
    queryFn: () =>
      all(
        (limit, offset) =>
          warningService.listEngagement(slug, engagement, {
            period,
            status: "open",
            limit,
            offset,
          }),
        100,
      ),
    enabled: on && can(permissions.tenant.warnings.read),
  });

  const parts = [
    invoices,
    suggestions,
    expenses,
    unreadable,
    retail,
    bank,
    warnings,
  ];
  const records = useMemo(
    () =>
      buildMonthRecords({
        invoices: invoices.data,
        suggestions: suggestions.data,
        expenses: expenses.data,
        unreadable: unreadable.data,
        retailSales: retail.data,
        bank: bank.data,
        warnings: warnings.data,
        entries,
      }),
    [
      invoices.data,
      suggestions.data,
      expenses.data,
      unreadable.data,
      retail.data,
      bank.data,
      warnings.data,
      entries,
    ],
  );
  return {
    records,
    isLoading: parts.some((p) => p.isLoading),
    isError: parts.some((p) => p.isError),
    /** İlk düşen listenin hatası (ekran nedenini yazar). */
    error: parts.find((p) => p.isError)?.error ?? null,
    /** Düşen listeler yeniden istenir. */
    refetch: () => {
      for (const p of parts) if (p.isError) void p.refetch();
    },
    isFetching: parts.some((p) => p.isFetching),
  };
}

export type ActionResult = {
  done: number;
  failed: number;
  reason: string;
  /** İlk hatanın kendisi: ekran Türkçe metnini çıkarır (actionErrorText). */
  error?: unknown;
};

/** Hatanın kısa metni (sunucunun iletisi). */
function errText(err: unknown) {
  if (err && typeof err === "object" && "message" in err)
    return String((err as { message: unknown }).message ?? "");
  return "";
}

/**
 * Ay ekranının kayıt eylemleri: mevcut uçlar, yeni yazım yolu yok.
 *  - onay: fatura önerileri kabul → faturanın fişi kurulur; masraf / Z
 *    raporu onayı; banka karşı hesabı onayı → fiş taslağı. Ardından taslak
 *    fiş onaylanır (sorunu varsa "yine de onayla" ile, ay ekranındaki
 *    fiş onayıyla aynı). Engelleyen sorunlu fiş taslakta kalır.
 *  - hesap kodu: fatura önerisi düzeltilir, masraf / banka hareketinin
 *    hesabı, fiş satırlarının kodu (aynı uçlar).
 *  - işaret: "İncelemeye işaretle" uyarısı.
 */
export function useMonthRecordActions(engagement: string, period: string) {
  const { slug } = useTenant();
  const qc = useQueryClient();

  const refresh = useCallback(
    () => qc.invalidateQueries({ queryKey: ["tenant", slug.toLowerCase()] }),
    [qc, slug],
  );

  const approveDraft = useCallback(
    async (draft: string | null | undefined) => {
      if (!draft) return;
      await journalService.approve(slug, engagement, draft, { confirm: true });
    },
    [engagement, slug],
  );

  /**
   * Faturanın fişi kurulur (dokunulmamış fiş güncel hesaplarla yeniden) ve
   * onaylanır; öneriler önceden kararlı olmalı. Engelleyen sorunlu fiş
   * taslakta kalır (hata döner).
   */
  const postInvoice = useCallback(
    async (invoice: string): Promise<void> => {
      const res = await officeInvoiceService.postInvoice(
        slug,
        engagement,
        invoice,
        { rebuild: true },
      );
      // Nedeni kodla taşınır; ekran Türkçe yazar (ham kod gösterilmez).
      if (res.outcome === "refused") throw new PostingRefusedError(res);
      if (res.draft?.status === "draft") await approveDraft(res.draft.uuid);
    },
    [approveDraft, engagement, slug],
  );

  const approveOne = useCallback(
    async (r: MonthRecord): Promise<void> => {
      switch (r.source) {
        case "invoice": {
          for (const s of r.pending)
            await reviewService.decide(slug, engagement, s.uuid, "accept", {});
          await postInvoice(r.uuid);
          return;
        }
        case "expense": {
          if (r.sourceApproved) {
            if (r.draft?.status === "draft") await approveDraft(r.draft.uuid);
            return;
          }
          const e = await receiptsService.decideExpense(
            slug,
            engagement,
            r.uuid,
            true,
          );
          if (e.journal?.status === "draft") await approveDraft(e.journal.uuid);
          return;
        }
        case "retail_sale": {
          if (r.sourceApproved) {
            if (r.draft?.status === "draft") await approveDraft(r.draft.uuid);
            return;
          }
          const z = await receiptsService.decideRetailSale(
            slug,
            engagement,
            r.uuid,
            true,
          );
          if (z.journal?.status === "draft") await approveDraft(z.journal.uuid);
          return;
        }
        case "bank_transaction":
          await bankPostingService.approve(slug, engagement, [r.uuid]);
          return;
        case "journal_draft":
          await approveDraft(r.uuid);
          return;
      }
    },
    [approveDraft, engagement, postInvoice, slug],
  );

  /**
   * Çoklu kayıt editöründe faturanın onayı: önerileri editörün kuyruğu
   * kabul eder, burada fiş kurulur ve onaylanır (listedeki onayla aynı).
   */
  const approveInvoice = useCallback(
    async (invoice: string): Promise<void> => {
      try {
        await postInvoice(invoice);
      } finally {
        await refresh();
      }
    },
    [postInvoice, refresh],
  );

  /**
   * Onaylanan banka karşı hesaplarının fiş taslakları kurulur ve onaylanır
   * (toplu onayın sonunda bir kez).
   */
  const approveBankDrafts = useCallback(async () => {
    const made = await bankPostingService.drafts(slug, engagement, period);
    for (const d of made.drafts)
      if (d.status === "draft") await approveDraft(d.uuid).catch(() => {});
  }, [approveDraft, engagement, period, slug]);

  /** Seçimin onaylanabilenleri tek tek; banka hareketleri tek istekte. */
  const approve = useCallback(
    async (list: readonly MonthRecord[]): Promise<ActionResult> => {
      const res: ActionResult = { done: 0, failed: 0, reason: "" };
      const ok = list.filter(canApprove);
      const bank = ok.filter((r) => r.source === "bank_transaction");
      for (const r of ok) {
        if (r.source === "bank_transaction") continue;
        try {
          await approveOne(r);
          res.done += 1;
        } catch (err) {
          res.failed += 1;
          res.reason ||= errText(err);
          res.error ??= err;
        }
      }
      if (bank.length) {
        try {
          await bankPostingService.approve(
            slug,
            engagement,
            bank.map((r) => r.uuid),
          );
          // Onaylanan karşı hesaplar fiş taslağına; taslaklar onaylanır.
          const made = await bankPostingService.drafts(
            slug,
            engagement,
            period,
          );
          for (const d of made.drafts)
            if (d.status === "draft")
              await approveDraft(d.uuid).catch(() => {});
          res.done += bank.length;
        } catch (err) {
          res.failed += bank.length;
          res.reason ||= errText(err);
          res.error ??= err;
        }
      }
      await refresh();
      return res;
    },
    [approveDraft, approveOne, engagement, period, refresh, slug],
  );

  const setCodeOne = useCallback(
    async (r: MonthRecord, code: string, name?: string) => {
      switch (r.source) {
        case "invoice": {
          let lines = lineSuggestions(r);
          if (!lines.length) {
            // Önerisi olmayan fatura: fatura detayındaki gibi öneriler
            // istenir (kodu olmayan her satıra bir öneri), sonra düzeltilir.
            await reviewService.suggestInvoice(slug, engagement, r.uuid);
            const page = await reviewService.list(slug, {
              engagement,
              invoice: r.uuid,
              status: "all",
              kind: "account_code",
              limit: 100,
              offset: 0,
            });
            lines = page.items.filter(liveLineCode);
          }
          if (!lines.length) throw new Error("no line to code");
          for (const s of lines) {
            await reviewService.decide(slug, engagement, s.uuid, "correct", {
              reason: "Ay ekranında hesap kodu değiştirildi",
              value: correctedAccountValue(s.proposed_value, code, name),
            });
          }
          return;
        }
        case "expense":
          await receiptsService.setPosting(slug, engagement, r.uuid, {
            account_code: code,
          });
          return;
        case "bank_transaction":
          await bankPostingService.setAccount(
            slug,
            engagement,
            r.uuid,
            code,
            name ?? "",
          );
          return;
        case "journal_draft": {
          // Kaydın kodunu taşıyan bütün satırlar değişir (yalnız 1. satır
          // değil); KDV ve cari satırlarına dokunulmaz.
          const entry = r.draft?.uuid ?? r.uuid;
          const detail = await journalService.draft(slug, engagement, entry);
          const lines = recordCodeLines(
            (detail.items ?? []).map((l) => ({
              ...l,
              role: VAT_ACCOUNT.test(l.account) ? "vat" : undefined,
            })),
            r.code,
          );
          if (!lines.length) throw new Error("no line to code");
          await journalService.setLineAccounts(
            slug,
            engagement,
            lines.map((line_no) => ({ draft: entry, line_no })),
            code,
            true,
          );
          return;
        }
        default:
          throw new Error("not supported");
      }
    },
    [engagement, slug],
  );

  const setCode = useCallback(
    async (
      list: readonly MonthRecord[],
      code: string,
      name?: string,
    ): Promise<ActionResult> => {
      const res: ActionResult = { done: 0, failed: 0, reason: "" };
      for (const r of list) {
        try {
          await setCodeOne(r, code, name);
          res.done += 1;
        } catch (err) {
          res.failed += 1;
          res.reason ||= errText(err);
          res.error ??= err;
        }
      }
      await refresh();
      return res;
    },
    [refresh, setCodeOne],
  );

  /**
   * Onaylı kaydın kodunu değiştirebilmek için fişinin onayı geri alınır
   * (aktarılmamış fiş): fiş taslağa döner, kod değişir, yeniden onaylanır.
   */
  const unapproveForCode = useCallback(
    async (r: MonthRecord, reason: string): Promise<void> => {
      const draft =
        r.draft?.uuid ?? (r.source === "journal_draft" ? r.uuid : "");
      if (!draft) throw new Error("no entry");
      try {
        await journalService.unapprove(slug, engagement, draft, reason);
      } finally {
        await refresh();
      }
    },
    [engagement, refresh, slug],
  );

  const flag = useCallback(
    async (
      list: readonly MonthRecord[],
      flagged: boolean,
    ): Promise<ActionResult> => {
      const res: ActionResult = { done: 0, failed: 0, reason: "" };
      for (const r of list) {
        if (r.source === "journal_draft") {
          res.failed += 1;
          continue;
        }
        try {
          await tenantRequest<{ flagged: boolean }>(
            slug,
            "POST",
            `/v1/tenant/engagements/${encodeURIComponent(engagement)}/warnings/review-flags`,
            {
              body: {
                entity_type: r.source,
                entity_uuid: r.uuid,
                period,
                flagged,
              },
              silent: true,
            },
          );
          res.done += 1;
        } catch (err) {
          res.failed += 1;
          res.reason ||= errText(err);
          res.error ??= err;
        }
      }
      await refresh();
      return res;
    },
    [engagement, period, refresh, slug],
  );

  return {
    approve,
    approveInvoice,
    setCode,
    unapproveForCode,
    flag,
    refresh,
    /** Tek kaydın onayı, liste yenilenmeden (toplu onay için). */
    approveQuiet: approveOne,
    /** Faturanın fişi kurulur ve onaylanır, liste yenilenmeden. */
    postInvoice,
    approveBankDrafts,
  };
}
