"use client";

import {
  useMutation,
  useQueries,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useState } from "react";

import { keepPreviousWithin } from "@/lib/query/keep-previous";

import type { EngagementOption } from "../lib/engagement-options";

import { useEngagementDirectory } from "./use-engagement-directory";

import {
  officeInvoiceKeys,
  officeInvoiceService,
  type InvoiceFilter,
  type UBLUploadJob,
} from "@/features/office/services/office-invoices.service";

export type { EngagementOption } from "../lib/engagement-options";

/**
 * Active engagements the caller may see, each with its taxpayer title and
 * VKN/TCKN. Names come from the office engagement directory (one shared
 * request) instead of one request per engagement (#639). Only an engagement
 * the directory does not know is asked one by one. `enabled: false` (a page
 * whose taxpayer is fixed) sends no request of its own.
 */
export function useEngagementOptions(slug: string, enabled = true) {
  const list = useQuery({
    queryKey: officeInvoiceKeys.engagements(slug),
    queryFn: () => officeInvoiceService.activeEngagements(slug),
    enabled,
  });
  const directory = useEngagementDirectory();
  const items = list.data?.items ?? [];
  // Dizin gelmediyse (hata) eski yola düşülür: her mükellef tek tek.
  const missing = !enabled
    ? []
    : directory.isSuccess
      ? items.filter((e) => !directory.entries.has(e.uuid))
      : directory.isError
        ? items
        : [];
  const taxpayers = useQueries({
    queries: missing.map((e) => ({
      queryKey: officeInvoiceKeys.taxpayer(slug, e.uuid),
      queryFn: () => officeInvoiceService.taxpayer(slug, e.uuid),
      staleTime: 5 * 60_000,
    })),
  });
  const fallback = new Map(
    missing.map((e, i) => [e.uuid, taxpayers[i]?.data] as const),
  );
  const options: EngagementOption[] = items.map((e) => {
    const known = directory.entries.get(e.uuid);
    const extra = fallback.get(e.uuid);
    return {
      engagement: e.uuid,
      title: known?.title ?? extra?.title ?? "",
      taxId: known?.taxId ?? extra?.tax_id ?? "",
    };
  });
  return {
    options,
    isLoading:
      enabled &&
      (list.isLoading ||
        directory.isLoading ||
        taxpayers.some((q) => q.isLoading)),
    isError: list.isError,
  };
}

export function useEngagementInvoices(
  slug: string,
  engagement: string,
  filter: InvoiceFilter,
) {
  return useQuery({
    queryKey: officeInvoiceKeys.invoices(slug, engagement, filter),
    queryFn: () => officeInvoiceService.invoices(slug, engagement, filter),
    placeholderData: keepPreviousWithin(engagement),
    enabled: !!engagement,
  });
}

export function useEngagementInvoice(
  slug: string,
  engagement: string,
  invoice: string,
) {
  return useQuery({
    queryKey: officeInvoiceKeys.invoice(slug, engagement, invoice),
    queryFn: () => officeInvoiceService.invoice(slug, engagement, invoice),
    enabled: !!engagement && !!invoice,
  });
}

export function useInvoiceUBL(
  slug: string,
  engagement: string,
  invoice: string,
  enabled: boolean,
) {
  return useQuery({
    queryKey: officeInvoiceKeys.ubl(slug, engagement, invoice),
    queryFn: () => officeInvoiceService.ubl(slug, engagement, invoice),
    enabled: enabled && !!engagement && !!invoice,
    staleTime: Infinity,
  });
}

const pending = (j?: UBLUploadJob) =>
  j?.status === "queued" || j?.status === "processing";

export function useUBLUploads(slug: string, engagement: string) {
  return useQuery({
    queryKey: officeInvoiceKeys.uploads(slug, engagement),
    queryFn: () => officeInvoiceService.uploads(slug, engagement),
    enabled: !!engagement,
    // Jobs run in the background: poll while one is still working.
    refetchInterval: (q) =>
      q.state.data?.items.some((j) => pending(j)) ? 2000 : false,
  });
}

export function useUBLUpload(slug: string, engagement: string, job: string) {
  return useQuery({
    queryKey: officeInvoiceKeys.upload(slug, engagement, job),
    queryFn: () => officeInvoiceService.upload(slug, engagement, job),
    enabled: !!engagement && !!job,
    refetchInterval: (q) => (pending(q.state.data) ? 1500 : false),
  });
}

/** Uploads the files one by one (the endpoint takes one file per job). */
export function useCreateUBLUploads(slug: string, engagement: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (files: File[]) => {
      const jobs: UBLUploadJob[] = [];
      for (const f of files) {
        jobs.push(await officeInvoiceService.createUpload(slug, engagement, f));
      }
      return jobs;
    },
    onSettled: () => {
      void qc.invalidateQueries({
        queryKey: officeInvoiceKeys.uploads(slug, engagement),
      });
      void qc.invalidateQueries({
        queryKey: [
          "tenant",
          slug.toLowerCase(),
          "engagements",
          engagement.toLowerCase(),
          "invoices",
        ],
      });
    },
  });
}

/** Faturadan fiş (#669): dönemin faturaları taslak fişe; Fişler tazelenir. */
export function usePostInvoices(
  slug: string,
  engagement: string,
  documentClass?: InvoiceFilter["document_class"],
) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (period: string) =>
      officeInvoiceService.postPeriod(slug, engagement, period, documentClass),
    onSettled: () => {
      void qc.invalidateQueries({
        queryKey: [
          "tenant",
          slug.toLowerCase(),
          "engagements",
          engagement.toLowerCase(),
          "journals",
        ],
      });
    },
  });
}

/** Bir seferde kaç mükellefe bakılır: küçük istekler, dalga dalga. */
const FIRST_WITH_INVOICES_PROBE = 12;
/** En çok kaç mükellefe bakılır; sonra ilk mükellef açılır. */
const FIRST_WITH_INVOICES_MAX = 60;

/**
 * İlk açılış boş ekran olmasın (#780): adreste mükellef yokken listedeki
 * mükellefler arasından seçili dönemde faturası olan ilki. İlk 12'de yoksa
 * sonraki 12'ye bakılır (en çok 60); hiçbirinde yoksa null (ilk mükellef
 * açılır).
 */
export function useFirstEngagementWithInvoices(
  slug: string,
  options: EngagementOption[],
  period: string | undefined,
  enabled: boolean,
) {
  // Ofis ya da dönem değişince dalga sayısı baştan (render sırasında).
  const key = `${slug}|${period ?? ""}`;
  const [wave, setWave] = useState({ key, count: 1 });
  if (wave.key !== key) setWave({ key, count: 1 });
  const waves = wave.key === key ? wave.count : 1;
  const reach = Math.min(
    waves * FIRST_WITH_INVOICES_PROBE,
    FIRST_WITH_INVOICES_MAX,
  );
  const head = enabled ? options.slice(0, reach) : [];
  const filter: InvoiceFilter = { period, limit: 1, offset: 0 };
  const probes = useQueries({
    queries: head.map((o) => ({
      queryKey: officeInvoiceKeys.invoices(slug, o.engagement, filter),
      queryFn: () => officeInvoiceService.invoices(slug, o.engagement, filter),
      staleTime: 60_000,
    })),
  });
  const loading = probes.some((q) => q.isLoading);
  const idx = probes.findIndex((q) => (q.data?.items.length ?? 0) > 0);
  const more =
    enabled &&
    !loading &&
    idx < 0 &&
    head.length < Math.min(options.length, FIRST_WITH_INVOICES_MAX);
  // Önceki dalga bitti ve faturalı mükellef yok: sonraki dalga.
  if (more) setWave({ key, count: waves + 1 });
  const waiting = enabled && (options.length === 0 || loading || more);
  return {
    engagement: idx >= 0 ? (head[idx]?.engagement ?? null) : null,
    waiting,
  };
}
