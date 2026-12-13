"use client";

import { queryOptions, useQuery } from "@tanstack/react-query";
import {
  ExternalLink,
  FileText,
  RotateCw,
  ZoomIn,
  ZoomOut,
} from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { apiConfig } from "@/config/api";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { ORGANIZATION_HEADER } from "@/lib/api/tenant-request";
import { useLocale } from "@/providers/locale-provider";

import { receiptImageQuery } from "./review-receipt-image";

/**
 * Masrafın ya da Z'nin kendi belgesi (fotoğraf ya da PDF), oturumlu uçtan
 * blob adresi.
 */
async function fetchRecordFile(
  slug: string,
  engagement: string,
  path: "expenses" | "retail-sales",
  uuid: string,
): Promise<{ url: string; pdf: boolean } | null> {
  const base = apiConfig.baseUrl.replace(/\/$/, "");
  const response = await fetch(
    `${base}/v1/tenant/engagements/${encodeURIComponent(engagement)}/${path}/${encodeURIComponent(uuid)}/file`,
    { credentials: "include", headers: { [ORGANIZATION_HEADER]: slug } },
  );
  if (response.status === 404) return null;
  if (!response.ok) throw new Error(`record file ${response.status}`);
  const blob = await response.blob();
  return {
    url: URL.createObjectURL(blob),
    pdf: blob.type === "application/pdf",
  };
}

export function expenseFileQuery(
  slug: string,
  engagement: string,
  expense: string,
) {
  return queryOptions({
    queryKey: [
      "tenant",
      slug.toLowerCase(),
      "expense-file",
      engagement,
      expense,
    ],
    queryFn: () => fetchRecordFile(slug, engagement, "expenses", expense),
    staleTime: 5 * 60_000,
    retry: false,
  });
}

function retailSaleFileQuery(slug: string, engagement: string, sale: string) {
  return queryOptions({
    queryKey: [
      "tenant",
      slug.toLowerCase(),
      "retail-sale-file",
      engagement,
      sale,
    ],
    queryFn: () => fetchRecordFile(slug, engagement, "retail-sales", sale),
    staleTime: 5 * 60_000,
    retry: false,
  });
}

export type DocumentRef =
  | { kind: "expense"; uuid: string }
  | { kind: "retail_sale"; uuid: string }
  | { kind: "receipt"; uuid: string };

/**
 * Kaydın gösterilecek belgesi: masrafın dosyası, Z'nin fiş fotoğrafı (yoksa
 * kendi dosyası). Belgesi olmayan kayıt null.
 */
export function recordDocument(r: {
  source: string;
  uuid: string;
  hasFile: boolean;
  receipt: string | null;
}): DocumentRef | null {
  if (r.source === "expense")
    return r.hasFile ? { kind: "expense", uuid: r.uuid } : null;
  if (r.source === "retail_sale") {
    if (r.receipt) return { kind: "receipt", uuid: r.receipt };
    return r.hasFile ? { kind: "retail_sale", uuid: r.uuid } : null;
  }
  return null;
}

function useDocument(engagement: string, doc: DocumentRef, enabled = true) {
  const { slug } = useTenant();
  const q =
    doc.kind === "expense"
      ? expenseFileQuery(slug, engagement, doc.uuid)
      : doc.kind === "retail_sale"
        ? retailSaleFileQuery(slug, engagement, doc.uuid)
        : receiptImageQuery(slug, engagement, doc.uuid, 1);
  return useQuery({
    queryKey: q.queryKey as unknown[],
    queryFn: q.queryFn as () => Promise<{ url: string; pdf: boolean } | null>,
    staleTime: 5 * 60_000,
    retry: false,
    enabled,
  });
}

/** Görünür olunca true: listede küçük resim yalnız ekrandaki satırlar için. */
function useInView<T extends Element>() {
  const ref = useRef<T>(null);
  const [seen, setSeen] = useState(
    () => typeof IntersectionObserver === "undefined",
  );
  useEffect(() => {
    const el = ref.current;
    if (!el || seen) return;
    const io = new IntersectionObserver(
      (list) => {
        if (list.some((e) => e.isIntersecting)) setSeen(true);
      },
      { rootMargin: "200px" },
    );
    io.observe(el);
    return () => io.disconnect();
  }, [seen]);
  return { ref, seen };
}

/** Satırdaki küçük resim (masraf fişi); PDF'te belge simgesi. */
export function DocumentThumb({
  engagement,
  doc,
}: {
  engagement: string;
  doc: DocumentRef;
}) {
  const { t } = useLocale();
  const { ref, seen } = useInView<HTMLSpanElement>();
  const q = useDocument(engagement, doc, seen);
  return (
    <span
      ref={ref}
      className="border-line bg-surface-2 flex size-9 shrink-0 items-center justify-center overflow-hidden rounded border"
      data-testid="month-record-thumb"
    >
      {q.data && !q.data.pdf ? (
        // Oturumlu uçtan gelen blob: next/image kullanılamaz.
        // eslint-disable-next-line @next/next/no-img-element
        <img
          src={q.data.url}
          alt={t("office.month_records.thumb_alt")}
          className="size-full object-cover"
        />
      ) : (
        <FileText className="text-muted-foreground size-4" aria-hidden />
      )}
    </span>
  );
}

/**
 * Belgenin tam görüntüsü: fotoğraf yakınlaştırılır, döndürülür; PDF
 * çerçevede açılır (yeni sekmede de açılabilir).
 */
export function DocumentViewer({
  engagement,
  doc,
}: {
  engagement: string;
  doc: DocumentRef;
}) {
  const { t } = useLocale();
  const q = useDocument(engagement, doc);
  const [zoom, setZoom] = useState(1);
  const [turn, setTurn] = useState(0);
  if (q.isPending) return <Skeleton className="h-72 w-full" />;
  if (q.isError)
    return (
      <p className="text-muted-foreground text-sm">
        {t("office.review.receipt_image_failed")}
      </p>
    );
  if (!q.data)
    return (
      <p className="text-muted-foreground text-sm">
        {t("office.review.receipt_image_none")}
      </p>
    );
  const { url, pdf } = q.data;
  const open = (
    <Button asChild size="sm" variant="ghost" className="h-7 px-2 text-xs">
      <a href={url} target="_blank" rel="noreferrer">
        <ExternalLink className="size-3.5" aria-hidden />
        {t("office.month_records.doc_open")}
      </a>
    </Button>
  );
  if (pdf)
    return (
      <div className="space-y-1" data-testid="month-record-document">
        <div className="flex justify-end">{open}</div>
        <iframe
          src={url}
          title={t("office.month_records.doc_title")}
          className="border-line h-[60svh] w-full rounded-md border"
        />
      </div>
    );
  return (
    <div className="space-y-1" data-testid="month-record-document">
      <div
        className="flex items-center justify-end gap-1"
        role="toolbar"
        aria-label={t("office.month_records.doc_tools")}
      >
        <Button
          type="button"
          size="icon"
          variant="ghost"
          className="size-7"
          disabled={zoom <= 0.5}
          onClick={() => setZoom((z) => Math.max(0.5, z - 0.25))}
          aria-label={t("office.month_records.zoom_out")}
          data-testid="month-doc-zoom-out"
        >
          <ZoomOut className="size-4" aria-hidden />
        </Button>
        <span className="text-muted-foreground w-10 text-center text-xs tabular-nums">
          {Math.round(zoom * 100)}%
        </span>
        <Button
          type="button"
          size="icon"
          variant="ghost"
          className="size-7"
          disabled={zoom >= 3}
          onClick={() => setZoom((z) => Math.min(3, z + 0.25))}
          aria-label={t("office.month_records.zoom_in")}
          data-testid="month-doc-zoom-in"
        >
          <ZoomIn className="size-4" aria-hidden />
        </Button>
        <Button
          type="button"
          size="icon"
          variant="ghost"
          className="size-7"
          onClick={() => setTurn((r) => (r + 90) % 360)}
          aria-label={t("office.month_records.rotate")}
          data-testid="month-doc-rotate"
        >
          <RotateCw className="size-4" aria-hidden />
        </Button>
        {open}
      </div>
      <div className="border-line bg-surface-2 flex max-h-[60svh] items-start justify-center overflow-auto rounded-md border p-2">
        {/* Oturumlu uçtan gelen blob: next/image kullanılamaz. */}
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img
          src={url}
          alt={t("office.review.receipt_image_alt")}
          className={
            zoom === 1
              ? "h-auto max-h-[56svh] w-auto max-w-full object-contain transition-transform"
              : "h-auto max-w-none origin-center object-contain transition-transform"
          }
          style={{
            width: zoom === 1 ? undefined : `${zoom * 100}%`,
            transform: turn ? `rotate(${turn}deg)` : undefined,
          }}
          data-testid="month-record-image"
          data-rotation={turn}
        />
      </div>
    </div>
  );
}
