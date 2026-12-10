import { apiConfig } from "@/config/api";
import { unwrap } from "@/lib/api";
import { ORGANIZATION_HEADER, tenantRequest } from "@/lib/api/tenant-request";

import type { UBLUploadJob } from "./office-invoices.service";
import {
  partField,
  type ReceiptCapture,
  type ReceiptImportResult,
} from "./receipts.service";

const eng = (engagement: string) =>
  `/v1/tenant/engagements/${encodeURIComponent(engagement)}`;

/**
 * Sessiz çok parçalı gönderim: hata bildirimi atılmaz, bırakma alanı her
 * dosyanın sonucunu kendi satırında gösterir.
 */
async function postForm<T>(slug: string, path: string, form: FormData) {
  const response = await fetch(
    `${apiConfig.baseUrl.replace(/\/$/, "")}${path}`,
    {
      method: "POST",
      credentials: "include",
      headers: { Accept: "application/json", [ORGANIZATION_HEADER]: slug },
      body: form,
    },
  );
  const payload = await response.json().catch(() => undefined);
  return unwrap<T>({ data: payload, response }, { silent: true });
}

/** Fiş okumasının tür ipucu (sunucudaki extract.Kind*). */
export type CaptureKind = "z_report" | "expense_receipt" | "purchase_invoice";

/**
 * Bırakma alanının (#1167) mevcut uçlara sessiz çağrıları: fiş okuma,
 * masraf / Z raporu Excel içe aktarma, e-Fatura yükleme işi.
 */
export const smartDropService = {
  /**
   * Fiş okuma (fotoğraf ya da PDF). Birden çok fotoğraf tek belgenin
   * sırasıyla parçalarıdır (parçalı Z raporu).
   */
  capture(slug: string, engagement: string, files: File[], kind: CaptureKind) {
    const form = new FormData();
    for (const [i, f] of files.entries())
      form.append(partField(i + 1), f, f.name);
    form.append("kind", kind);
    return postForm<ReceiptCapture>(slug, `${eng(engagement)}/receipts`, form);
  },
  /** Masraf ya da Z raporu Excel / CSV'si (kolonlar başlık adlarından). */
  importSheet(
    slug: string,
    engagement: string,
    target: "expenses" | "retail-sales",
    file: File,
  ) {
    const form = new FormData();
    form.append("file", file);
    return postForm<ReceiptImportResult>(
      slug,
      `${eng(engagement)}/${target}/import`,
      form,
    );
  },
  /** e-Fatura XML / ZIP ya da UBL gömülü PDF: yükleme işi açar. */
  createUBLUpload(slug: string, engagement: string, file: File) {
    const form = new FormData();
    form.append("file", file);
    return postForm<UBLUploadJob>(slug, `${eng(engagement)}/ubl-uploads`, form);
  },
  ublUpload(slug: string, engagement: string, job: string) {
    return tenantRequest<UBLUploadJob>(
      slug,
      "GET",
      `${eng(engagement)}/ubl-uploads/${encodeURIComponent(job)}`,
      { silent: true },
    );
  },
};
