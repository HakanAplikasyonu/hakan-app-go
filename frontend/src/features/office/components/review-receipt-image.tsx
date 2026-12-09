"use client";

import { queryOptions, useQuery } from "@tanstack/react-query";
import { FileText } from "lucide-react";
import { Skeleton } from "@/components/ui/skeleton";
import { apiConfig } from "@/config/api";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { ORGANIZATION_HEADER } from "@/lib/api/tenant-request";
import { useLocale } from "@/providers/locale-provider";

/**
 * Fişin fotoğrafı (BFF oturumu eklenir) tarayıcı adresi olarak; görsel yoksa
 * null. Adres sorgu önbelleğinde kalır (aynı fişin alanları arasında
 * gezilirken yeniden indirilmez).
 */
async function fetchReceiptImage(
  slug: string,
  engagement: string,
  receipt: string,
  part: number,
): Promise<{ url: string; pdf: boolean } | null> {
  const base = apiConfig.baseUrl.replace(/\/$/, "");
  const query = part > 1 ? `?part=${part}` : "";
  const response = await fetch(
    `${base}/v1/tenant/engagements/${encodeURIComponent(engagement)}/receipts/${encodeURIComponent(receipt)}/image${query}`,
    { credentials: "include", headers: { [ORGANIZATION_HEADER]: slug } },
  );
  if (response.status === 404) return null;
  if (!response.ok) throw new Error(`receipt image ${response.status}`);
  const blob = await response.blob();
  return {
    url: URL.createObjectURL(blob),
    pdf: blob.type === "application/pdf",
  };
}

/**
 * Fiş fotoğrafı sorgusu; kuyruk sıradaki fişin fotoğrafını bununla önceden
 * yükler (Enter'dan sonra görsel beklenmez).
 */
export function receiptImageQuery(
  slug: string,
  engagement: string,
  receipt: string,
  part: number,
) {
  return queryOptions({
    queryKey: [
      "tenant",
      slug.toLowerCase(),
      "receipt-image",
      engagement,
      receipt,
      part,
    ],
    queryFn: () => fetchReceiptImage(slug, engagement, receipt, part),
    staleTime: 5 * 60_000,
    retry: false,
  });
}

/**
 * İnceleme kuyruğunda fişten okunan alanın yanında fişin fotoğrafı (#569):
 * müşavir "Fiş no = 7776" doğru mu diye belgeye bakar. Görsele tıklayınca
 * tam boy açılır.
 */
export function ReviewReceiptImage({
  engagement,
  receipt,
  part = 1,
}: {
  engagement: string;
  receipt: string;
  /** Parça N of a Z report captured in parts; 1 is the capture's photo. */
  part?: number;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const q = useQuery(receiptImageQuery(slug, engagement, receipt, part));
  const url = q.data?.url;

  if (q.isPending) return <Skeleton className="h-72 w-full" />;
  if (q.isError)
    return (
      <p className="text-muted-foreground text-sm">
        {t("office.review.receipt_image_failed")}
      </p>
    );
  if (!url)
    return (
      <p className="text-muted-foreground text-sm">
        {t("office.review.receipt_image_none")}
      </p>
    );
  return (
    <a
      href={url}
      target="_blank"
      rel="noreferrer"
      className="focus-visible:ring-ring block rounded-md focus-visible:ring-2 focus-visible:outline-none"
      title={t("office.review.receipt_image_open")}
      data-testid="review-receipt-image"
    >
      {q.data?.pdf ? (
        // PDF fiş / alış faturası (#780): yeni sekmede açılır.
        <span className="text-brand-text inline-flex items-center gap-2 rounded-md border px-3 py-2 text-sm">
          <FileText className="size-4" aria-hidden />
          {t("office.review.receipt_pdf_open")}
        </span>
      ) : (
        <>
          {/* Oturumlu uçtan gelen blob: next/image kullanılamaz. */}
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img
            src={url}
            alt={t("office.review.receipt_image_alt")}
            className="max-h-[70svh] w-auto max-w-full rounded-md border object-contain"
          />
        </>
      )}
    </a>
  );
}
