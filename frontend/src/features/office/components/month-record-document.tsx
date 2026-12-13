"use client";

import { queryOptions, useQuery } from "@tanstack/react-query";
import {
  Download,
  ExternalLink,
  FileQuestion,
  FileText,
  RotateCcw,
  RotateCw,
  ZoomIn,
  ZoomOut,
} from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";

import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { apiConfig } from "@/config/api";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { ORGANIZATION_HEADER } from "@/lib/api/tenant-request";
import { useLocale } from "@/providers/locale-provider";

import { renderEmbeddedXslt } from "./invoice-preview";
import { receiptImageQuery } from "./review-receipt-image";

/**
 * Belge yoksa sunucunun söylediği neden (#1167): kayıt belgesiz geldi,
 * dosya tarayıcının gösterebileceği türde değil ya da ön muhasebe
 * programının fişi şu an alınamadı.
 */
export type MissingReason =
  "DOCUMENT_NONE" | "DOCUMENT_NOT_PREVIEWABLE" | "DOCUMENT_SOURCE_UNAVAILABLE";

/** Kaydın belgesi: blob adresi ve türü; ya da neden yok. */
export type RecordFile =
  | {
      url: string;
      pdf: boolean;
      /** XML (e-belge) ise metni: tarayıcıda faturanın XSLT'siyle çizilir. */
      xml?: string;
      type?: string;
      missing?: undefined;
    }
  | { missing: MissingReason; detail: string }
  | null;

const MISSING = new Set<string>([
  "DOCUMENT_NONE",
  "DOCUMENT_NOT_PREVIEWABLE",
  "DOCUMENT_SOURCE_UNAVAILABLE",
]);

/**
 * Masrafın ya da Z'nin kendi belgesi (fotoğraf, PDF ya da e-belge XML'i),
 * oturumlu uçtan blob adresi. 404'te sunucunun nedeni döner.
 */
async function fetchRecordFile(
  slug: string,
  engagement: string,
  path: "expenses" | "retail-sales",
  uuid: string,
): Promise<RecordFile> {
  const base = apiConfig.baseUrl.replace(/\/$/, "");
  const response = await fetch(
    `${base}/v1/tenant/engagements/${encodeURIComponent(engagement)}/${path}/${encodeURIComponent(uuid)}/file`,
    { credentials: "include", headers: { [ORGANIZATION_HEADER]: slug } },
  );
  if (response.status === 404) {
    let code = "";
    let detail = "";
    try {
      const body = (await response.json()) as {
        error?: { code?: string; message?: string };
      };
      code = body.error?.code ?? "";
      detail = body.error?.message ?? "";
    } catch {
      // Gövdesiz 404: belge yok.
    }
    return {
      missing: (MISSING.has(code) ? code : "DOCUMENT_NONE") as MissingReason,
      detail,
    };
  }
  if (!response.ok) throw new Error(`record file ${response.status}`);
  const blob = await response.blob();
  const type = blob.type.split(";")[0]?.trim() ?? "";
  return {
    url: URL.createObjectURL(blob),
    pdf: type === "application/pdf",
    type,
    xml:
      type === "application/xml" || type === "text/xml"
        ? await blob.text()
        : undefined,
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
  | {
      kind: "expense";
      uuid: string;
      /**
       * Belge saklanmamış, ön muhasebe programından istenince indirilir:
       * listede küçük resim için istenmez (yalnız açılınca).
       */
      remote?: boolean;
    }
  | { kind: "retail_sale"; uuid: string }
  | { kind: "receipt"; uuid: string };

/**
 * Kaydın gösterilecek belgesi: masrafın dosyası (ya da programdaki fişi),
 * Z'nin fiş fotoğrafı (yoksa kendi dosyası). Belgesi olmayan kayıt null.
 */
export function recordDocument(r: {
  source: string;
  uuid: string;
  hasFile: boolean;
  fileRemote?: boolean;
  receipt: string | null;
}): DocumentRef | null {
  if (r.source === "expense")
    return r.hasFile
      ? { kind: "expense", uuid: r.uuid, remote: !!r.fileRemote }
      : null;
  // Okunamayan yükleme: fotoğrafın kendisi.
  if (r.source === "receipt_capture")
    return r.receipt ? { kind: "receipt", uuid: r.receipt } : null;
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
    queryFn: q.queryFn as () => Promise<RecordFile>,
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

/** Tarayıcının gösterebildiği görsel (HEIC yalnız Safari'de açılır). */
const browserImage = (type: string | undefined) =>
  !type || (type.startsWith("image/") && type !== "image/heic");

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
  // Programdaki fiş listede indirilmez (her satır için programa gidilmez).
  const remote = doc.kind === "expense" && !!doc.remote;
  const q = useDocument(engagement, doc, seen && !remote);
  const file = q.data && !q.data.missing ? q.data : null;
  return (
    <span
      ref={ref}
      className="border-line bg-surface-2 flex size-9 shrink-0 items-center justify-center overflow-hidden rounded border"
      data-testid="month-record-thumb"
    >
      {file && !file.pdf && !file.xml && browserImage(file.type) ? (
        // Oturumlu uçtan gelen blob: next/image kullanılamaz.
        // eslint-disable-next-line @next/next/no-img-element
        <img
          src={file.url}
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
 * Belgesi olmayan kaydın açıklaması: neden yok (elle girildi, Excel'den
 * geldi, ön muhasebe programı fiş göndermedi) ve ne yapılacağı.
 */
export function MissingDocument({
  origin,
  reason = "DOCUMENT_NONE",
  detail,
  fileUrl,
  onRetry,
}: {
  /** Kaydın geliş yolu (capture_method). */
  origin?: string;
  /** LOAD_FAILED: istek düştü (sunucu / ağ), tekrar denenir. */
  reason?: MissingReason | "LOAD_FAILED";
  detail?: string;
  /** Gösterilemeyen dosya indirilebilir. */
  fileUrl?: string;
  onRetry?: () => void;
}) {
  const { t } = useLocale();
  const text =
    reason === "DOCUMENT_NOT_PREVIEWABLE"
      ? t("office.month_records.doc_not_previewable")
      : reason === "DOCUMENT_SOURCE_UNAVAILABLE"
        ? t("office.month_records.doc_source_unavailable")
        : reason === "LOAD_FAILED"
          ? t("office.month_records.doc_load_failed")
          : t(`office.month_records.doc_none_${originKey(origin)}`);
  return (
    <div
      className="border-line bg-surface-2 text-text-2 flex flex-col items-start gap-2 rounded-md border border-dashed p-3 text-sm"
      data-testid="month-record-no-document"
      data-reason={reason}
    >
      <p className="flex items-start gap-2">
        <FileQuestion
          className="text-muted-foreground mt-0.5 size-4 shrink-0"
          aria-hidden
        />
        <span>{text}</span>
      </p>
      {reason === "DOCUMENT_NOT_PREVIEWABLE" && detail ? (
        <p className="text-text-3 text-xs">{detail}</p>
      ) : null}
      <div className="flex flex-wrap gap-2">
        {fileUrl ? (
          <Button asChild size="sm" variant="outline" className="h-7 text-xs">
            <a href={fileUrl} download data-testid="month-record-doc-download">
              <Download className="size-3.5" aria-hidden />
              {t("office.month_records.doc_download")}
            </a>
          </Button>
        ) : null}
        {onRetry ? (
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="h-7 text-xs"
            onClick={onRetry}
            data-testid="month-record-doc-retry"
          >
            <RotateCcw className="size-3.5" aria-hidden />
            {t("office.invoice_stack.retry")}
          </Button>
        ) : null}
      </div>
    </div>
  );
}

/** Geliş yolunun çeviri anahtarı (bilinmeyen: genel metin). */
function originKey(origin: string | undefined) {
  switch (origin) {
    case "manual":
    case "excel_import":
    case "api":
    case "ocr":
      return origin;
    default:
      return "other";
  }
}

/** E-belge XML'i: faturanın kendi XSLT'siyle çizilir (betiksiz çerçevede). */
function XmlDocument({ xml, url }: { xml: string; url: string }) {
  const { t } = useLocale();
  const html = useMemo(() => renderEmbeddedXslt(xml), [xml]);
  if (!html)
    return (
      <MissingDocument
        reason="DOCUMENT_NOT_PREVIEWABLE"
        detail={t("office.month_records.doc_xml_no_view")}
        fileUrl={url}
      />
    );
  return (
    <div className="space-y-1" data-testid="month-record-document">
      <iframe
        title={t("office.month_records.doc_title")}
        sandbox=""
        srcDoc={html}
        className="border-line h-[60svh] w-full rounded-md border bg-white"
        data-testid="month-record-xml"
      />
    </div>
  );
}

/**
 * Belgenin tam görüntüsü: fotoğraf yakınlaştırılır, döndürülür; PDF
 * çerçevede açılır (yeni sekmede de açılabilir); e-belge XML'i faturanın
 * görüntüsüyle çizilir. Gösterilemeyen dosya (HEIC, bozuk görsel) indirilir;
 * belgesi olmayan kayıt nedenini yazar.
 */
export function DocumentViewer({
  engagement,
  doc,
  origin,
}: {
  engagement: string;
  doc: DocumentRef;
  /** Kaydın geliş yolu: belgesi yoksa nedeni buna göre yazılır. */
  origin?: string;
}) {
  const { t } = useLocale();
  const q = useDocument(engagement, doc);
  const [zoom, setZoom] = useState(1);
  const [turn, setTurn] = useState(0);
  const [broken, setBroken] = useState("");
  if (q.isPending) return <Skeleton className="h-72 w-full" />;
  if (q.isError)
    return (
      <MissingDocument
        reason="LOAD_FAILED"
        origin={origin}
        onRetry={() => void q.refetch()}
      />
    );
  if (!q.data) return <MissingDocument origin={origin} />;
  if (q.data.missing)
    return (
      <MissingDocument
        reason={q.data.missing}
        detail={q.data.detail}
        origin={origin}
        onRetry={
          q.data.missing === "DOCUMENT_SOURCE_UNAVAILABLE"
            ? () => void q.refetch()
            : undefined
        }
      />
    );
  const { url, pdf, xml, type } = q.data;
  if (xml !== undefined) return <XmlDocument xml={xml} url={url} />;
  if (!pdf && (!browserImage(type) || broken === url))
    return (
      <MissingDocument
        reason="DOCUMENT_NOT_PREVIEWABLE"
        detail={
          type === "image/heic"
            ? t("office.month_records.doc_heic")
            : t("office.month_records.doc_broken")
        }
        fileUrl={url}
      />
    );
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
          data-testid="month-record-pdf"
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
          onError={() => setBroken(url)}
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
