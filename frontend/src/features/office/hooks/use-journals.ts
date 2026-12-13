"use client";

import { useEffect } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";

import {
  journalKeys,
  journalService,
  type JournalAccountChangeInput,
  type JournalDraftInput,
  type JournalExportInput,
  type JournalExportSettings,
  type JournalLineRef,
  type JournalPreviewSheet,
  type OfficeJournalExportSettings,
} from "@/features/office/services/journals.service";

import { applyEdit, type EditField } from "../lib/luca-sheet";

export function useExportDrivers(slug: string) {
  return useQuery({
    queryKey: journalKeys.drivers(slug),
    queryFn: () => journalService.drivers(slug),
    staleTime: 10 * 60_000,
  });
}

export function useJournalDrafts(
  slug: string,
  engagement: string,
  period: string,
) {
  return useQuery({
    queryKey: journalKeys.drafts(slug, engagement, period),
    queryFn: () => journalService.drafts(slug, engagement, period),
    enabled: !!engagement,
  });
}

/**
 * Hesap kodu değişiklik önerileri (#1154): the latest proposals of the
 * period and propose / apply / undo. Apply and undo refresh every journal
 * view of the taxpayer (preview, sheet, drafts).
 */
export function useAccountChanges(
  slug: string,
  engagement: string,
  period: string,
) {
  const qc = useQueryClient();
  const refresh = () =>
    qc.invalidateQueries({ queryKey: journalKeys.all(slug, engagement) });
  const list = useQuery({
    queryKey: journalKeys.accountChanges(slug, engagement, period),
    queryFn: () => journalService.accountChanges(slug, engagement, period),
    enabled: !!engagement && !!period,
  });
  return {
    list,
    propose: useMutation({
      mutationFn: (input: JournalAccountChangeInput) =>
        journalService.proposeAccountChange(slug, engagement, input),
      onSuccess: refresh,
    }),
    apply: useMutation({
      mutationFn: (change: string) =>
        journalService.applyAccountChange(slug, engagement, change),
      onSettled: refresh,
    }),
    undo: useMutation({
      mutationFn: (change: string) =>
        journalService.undoAccountChange(slug, engagement, change),
      onSettled: refresh,
    }),
    /** Opens a stored proposal (one the Co-pilot recorded from a sentence). */
    load: useMutation({
      mutationFn: (change: string) =>
        journalService.accountChange(slug, engagement, change),
    }),
    refresh,
  };
}

/**
 * Luca önizleme of a period: every page is fetched one after the other
 * (500 vouchers each; a period rarely needs a second one), so the screen
 * shows the whole period in one list.
 */
export function useJournalPreview(
  slug: string,
  engagement: string,
  period: string,
) {
  const query = useInfiniteQuery({
    queryKey: journalKeys.preview(slug, engagement, period),
    queryFn: ({ pageParam }) =>
      journalService.preview(slug, engagement, period, pageParam),
    initialPageParam: 0,
    getNextPageParam: (last) => {
      const next = last.offset + last.items.length;
      return last.items.length > 0 && next < last.total ? next : undefined;
    },
    enabled: !!engagement && !!period,
  });
  const { hasNextPage, isFetchingNextPage, fetchNextPage } = query;
  useEffect(() => {
    if (hasNextPage && !isFetchingNextPage) void fetchNextPage();
  }, [hasNextPage, isFetchingNextPage, fetchNextPage]);
  return query;
}

/** Excel görünümü of a period (the Luca driver's sheet). */
export function useJournalSheet(
  slug: string,
  engagement: string,
  period: string,
  kind: string,
  enabled = true,
) {
  return useQuery({
    queryKey: journalKeys.sheet(slug, engagement, period, kind),
    queryFn: () => journalService.sheet(slug, engagement, period, kind),
    enabled: enabled && !!engagement && !!period,
  });
}

/** The line was not changed (no longer a draft, or gone). */
export class SheetEditSkipped extends Error {
  constructor() {
    super("line skipped");
  }
}

export type SheetEdit = {
  draft: string;
  line: number;
  col: number;
  field: EditField;
  value: string;
};

/**
 * One cell edit of the Excel view: shown at once, rolled back when the
 * server refuses it; afterwards the sheet and the checks refresh.
 */
export function useSheetEdit(
  slug: string,
  engagement: string,
  period: string,
  kind: string,
) {
  const qc = useQueryClient();
  const key = journalKeys.sheet(slug, engagement, period, kind);
  return useMutation({
    mutationFn: async (e: SheetEdit) => {
      if (e.field === "account") {
        const res = await journalService.setLineAccounts(
          slug,
          engagement,
          [{ draft: e.draft, line_no: e.line }],
          e.value.trim(),
          true,
        );
        if (res.updated !== 1) throw new SheetEditSkipped();
        return;
      }
      await journalService.setLineDescription(
        slug,
        engagement,
        e.draft,
        e.line,
        e.value.trim(),
      );
    },
    onMutate: async (e) => {
      await qc.cancelQueries({ queryKey: key });
      const prev = qc.getQueryData<JournalPreviewSheet>(key);
      if (prev)
        qc.setQueryData<JournalPreviewSheet>(key, {
          ...prev,
          rows: prev.rows.map((r) =>
            r.draft === e.draft && r.line_no === e.line
              ? applyEdit(r, e.col, e.field, e.value)
              : r,
          ),
        });
      return { prev };
    },
    onError: (_err, _e, ctx) => {
      if (ctx?.prev) qc.setQueryData(key, ctx.prev);
    },
    onSettled: () =>
      qc.invalidateQueries({ queryKey: journalKeys.all(slug, engagement) }),
  });
}

/** One draft with its lines; draft "" = nothing open. */
export function useJournalDraft(
  slug: string,
  engagement: string,
  draft: string,
) {
  return useQuery({
    queryKey: journalKeys.draft(slug, engagement, draft),
    queryFn: () => journalService.draft(slug, engagement, draft),
    enabled: !!engagement && !!draft,
  });
}

export function useJournalExports(slug: string, engagement: string) {
  return useQuery({
    queryKey: journalKeys.exports(slug, engagement),
    queryFn: () => journalService.exports(slug, engagement),
    enabled: !!engagement,
  });
}

/** Transfers to the accounting program (#391); refreshed every 30 s while
 * one waits for the desktop agent. */
export function useJournalTransfers(slug: string, engagement: string) {
  return useQuery({
    queryKey: journalKeys.transfers(slug, engagement),
    queryFn: () => journalService.transfers(slug, engagement),
    enabled: !!engagement,
    refetchInterval: (q) =>
      q.state.data?.items.some(
        (t) => t.status === "queued" || t.status === "claimed",
      )
        ? 30_000
        : false,
  });
}

/** Ofis geneli bekleyen aktarımlar ve son aktarımlar (#574). */
export function useOfficePendingTransfers(slug: string) {
  return useQuery({
    queryKey: journalKeys.officePending(slug),
    queryFn: () => journalService.officePending(slug),
  });
}

/** Ayın fişleri mükellef ve tür başına (Aktarımlar özeti, #1167). */
export function useOfficeMonthKinds(slug: string, period: string) {
  return useQuery({
    queryKey: journalKeys.officeMonthKinds(slug, period),
    queryFn: () => journalService.officeMonthKinds(slug, period),
    enabled: !!period,
  });
}

export function useOfficeTransfers(slug: string) {
  return useQuery({
    queryKey: journalKeys.officeTransfers(slug),
    queryFn: () => journalService.officeTransfers(slug),
    refetchInterval: (q) =>
      q.state.data?.items.some(
        (t) => t.status === "queued" || t.status === "claimed",
      )
        ? 30_000
        : false,
  });
}

/** Document → file trail of the export history (#466). */
export function useJournalDocuments(
  slug: string,
  engagement: string,
  q: string,
  batch = "",
) {
  return useQuery({
    queryKey: journalKeys.documents(slug, engagement, q, batch),
    queryFn: () => journalService.documents(slug, engagement, q, batch),
    enabled: !!engagement,
  });
}

export function useJournalSettings(slug: string, engagement: string) {
  return useQuery({
    queryKey: journalKeys.settings(slug, engagement),
    queryFn: () => journalService.settings(slug, engagement),
    enabled: !!engagement,
  });
}

/**
 * Aylık toplu fiş önizlemesi (#1167): the period's grouped invoice fişler,
 * read when the preview is opened.
 */
export function useLucaInvoiceGroups(
  slug: string,
  engagement: string,
  period: string,
  enabled: boolean,
) {
  return useQuery({
    queryKey: journalKeys.invoiceGroups(slug, engagement, period),
    queryFn: () => journalService.invoiceGroups(slug, engagement, period),
    enabled: enabled && !!engagement && !!period,
    staleTime: 0,
  });
}

/**
 * What rebuilding the period's invoice fişleri would do (#1160): the dry
 * run behind the confirmation, fresh each time it opens (mode in the key).
 */
export function useInvoiceRebuildPlan(
  slug: string,
  engagement: string,
  period: string,
  mode: string,
  enabled: boolean,
) {
  return useQuery({
    queryKey: [
      ...journalKeys.all(slug, engagement),
      "rebuild-plan",
      period,
      mode,
    ],
    queryFn: () =>
      journalService.rebuildInvoiceEntries(slug, engagement, period, true),
    enabled: enabled && !!engagement,
    staleTime: 0,
    gcTime: 0,
  });
}

/** Office-wide export settings; saving refreshes every engagement's view. */
export function useOfficeJournalSettings(slug: string) {
  const qc = useQueryClient();
  const query = useQuery({
    queryKey: journalKeys.officeSettings(slug),
    queryFn: () => journalService.officeSettings(slug),
  });
  const save = useMutation({
    mutationFn: (input: OfficeJournalExportSettings) =>
      journalService.saveOfficeSettings(slug, input),
    // Her mükellefin yevmiye görünümü ofis ayarını okur; başka sorgu değil.
    onSuccess: () =>
      qc.invalidateQueries({
        predicate: (q) =>
          q.queryKey[0] === "tenant" &&
          q.queryKey[1] === slug.toLowerCase() &&
          ((q.queryKey[2] === "engagements" && q.queryKey[4] === "journals") ||
            q.queryKey[2] === "journal-export-settings"),
      }),
  });
  return { query, save };
}

/** Mutations of one engagement; every success refreshes its journal data. */
export function useJournalActions(slug: string, engagement: string) {
  const qc = useQueryClient();
  const refresh = () =>
    qc.invalidateQueries({ queryKey: journalKeys.all(slug, engagement) });
  return {
    create: useMutation({
      mutationFn: (input: JournalDraftInput) =>
        journalService.create(slug, engagement, input),
      onSuccess: refresh,
    }),
    approve: useMutation({
      mutationFn: (
        v:
          | string
          | {
              draft: string;
              confirm?: boolean;
              note?: string;
              sendDuplicate?: boolean;
              reason?: string;
            },
      ) =>
        typeof v === "string"
          ? journalService.approve(slug, engagement, v)
          : journalService.approve(slug, engagement, v.draft, v),
      onSuccess: refresh,
    }),
    setLineAccount: useMutation({
      mutationFn: (v: { draft: string; line: number; account: string }) =>
        journalService.setLineAccount(
          slug,
          engagement,
          v.draft,
          v.line,
          v.account,
        ),
      onSuccess: refresh,
    }),
    setLineAccounts: useMutation({
      mutationFn: (v: { lines: JournalLineRef[]; account: string }) =>
        journalService.setLineAccounts(slug, engagement, v.lines, v.account),
      onSuccess: refresh,
    }),
    setLineAmounts: useMutation({
      mutationFn: async (v: {
        draft: string;
        lines: { line: number; debit: string; credit: string }[];
      }) => {
        for (const l of v.lines)
          await journalService.setLineAmounts(
            slug,
            engagement,
            v.draft,
            l.line,
            l.debit,
            l.credit,
          );
      },
      onSettled: refresh,
    }),
    unapprove: useMutation({
      mutationFn: (v: { draft: string; reason: string }) =>
        journalService.unapprove(slug, engagement, v.draft, v.reason),
      onSuccess: refresh,
    }),
    reverse: useMutation({
      mutationFn: (v: { draft: string; reason: string }) =>
        journalService.reverse(slug, engagement, v.draft, v.reason),
      onSuccess: refresh,
    }),
    cancelExport: useMutation({
      mutationFn: (v: { draft: string; reason: string }) =>
        journalService.cancelExport(slug, engagement, v.draft, v.reason),
      onSuccess: refresh,
    }),
    export: useMutation({
      mutationFn: (input: JournalExportInput) =>
        journalService.export(slug, engagement, input),
      onSuccess: refresh,
    }),
    check: useMutation({
      mutationFn: (input: JournalExportInput) =>
        journalService.check(slug, engagement, input),
    }),
    saveSettings: useMutation({
      mutationFn: (
        input: Omit<JournalExportSettings, "effective_luca_pull_integrators">,
      ) => journalService.saveSettings(slug, engagement, input),
      onSuccess: refresh,
    }),
    /** Fatura fişlerini yeni düzene göre yeniden kur (#1160); refreshes the
     * preview and the Excel view. */
    rebuildInvoiceEntries: useMutation({
      mutationFn: (period: string) =>
        journalService.rebuildInvoiceEntries(slug, engagement, period, false),
      onSuccess: refresh,
    }),
    requestTransfer: useMutation({
      mutationFn: (batch: string) =>
        journalService.requestTransfer(slug, engagement, batch),
      onSuccess: refresh,
    }),
    // Sıradaki iş zinciri de yenilenir: aktarım adımı biter (#780).
    markUploaded: useMutation({
      mutationFn: (batch: string) =>
        journalService.markUploaded(slug, engagement, batch),
      onSuccess: () => {
        void refresh();
        void qc.invalidateQueries({
          queryKey: ["tenant", slug.toLowerCase(), "copilot"],
        });
      },
    }),
    completeTransfer: useMutation({
      mutationFn: (v: {
        transfer: string;
        outcome: "imported" | "failed";
        message?: string;
      }) =>
        journalService.completeTransfer(
          slug,
          engagement,
          v.transfer,
          v.outcome,
          v.message,
        ),
      onSuccess: refresh,
    }),
    cancelTransfer: useMutation({
      mutationFn: (transfer: string) =>
        journalService.cancelTransfer(slug, engagement, transfer),
      onSuccess: refresh,
    }),
    retryTransfer: useMutation({
      mutationFn: (transfer: string) =>
        journalService.retryTransfer(slug, engagement, transfer),
      onSuccess: refresh,
    }),
  };
}
