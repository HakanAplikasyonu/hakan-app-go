"use client";

import { useQueryClient } from "@tanstack/react-query";
import { type RefObject, useCallback } from "react";

import { permissions } from "@/config/permissions";
import { routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { isApiError } from "@/lib/api";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import { listRowErrors } from "../lib/mustahsil";
import type { DetectedFile, DropRoute } from "../lib/smart-drop";
import {
  type ExcelDataTypeKey,
  type ExcelImport,
  excelImportKeys,
  excelImportsService,
} from "../services/excel-imports.service";
import type { UBLUploadJob } from "../services/office-invoices.service";
import type { ReceiptCapture } from "../services/receipts.service";
import {
  type CaptureKind,
  smartDropService,
} from "../services/smart-drop.service";
import type { BankDropHandle } from "./bank-statement-upload";
import type { DropOutcome } from "./smart-drop-zone";

/** e-Fatura yükleme işini en çok bu kadar bekler (sonra listede görünür). */
const UBL_WAIT_MS = 120_000;
const UBL_POLL_MS = 1_500;

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

type T = (key: string, params?: Record<string, string | number>) => string;

/** Excel aktarımının satır özeti (sunucunun summary nesnesi). */
type ExcelSummary = {
  rows?: number;
  added?: number;
  existing?: number;
  duplicates?: number;
  errors?: number;
};

const jpegName = (file: File) => file.name.replace(/\.hei[cf]$/i, "") + ".jpg";

/** Tarayıcının kendi çözücüsüyle (Safari) HEIC → JPEG; açamazsa null. */
async function nativeHeicToJpeg(file: File): Promise<File | null> {
  try {
    const bitmap = await createImageBitmap(file);
    const canvas = document.createElement("canvas");
    canvas.width = bitmap.width;
    canvas.height = bitmap.height;
    canvas.getContext("2d")?.drawImage(bitmap, 0, 0);
    bitmap.close();
    const blob = await new Promise<Blob | null>((res) =>
      canvas.toBlob(res, "image/jpeg", 0.92),
    );
    if (!blob) return null;
    return new File([blob], jpegName(file), { type: "image/jpeg" });
  } catch {
    return null;
  }
}

/**
 * iPhone fotoğrafı (HEIC) sunucuda okunmaz: önce tarayıcı açmayı dener
 * (Safari); açamazsa (Chrome, Firefox) çözücü kütüphane yalnız bu anda
 * yüklenir (#1167) ve JPEG'e çevirir. İkisi de olmazsa null.
 */
export async function heicToJpeg(file: File): Promise<File | null> {
  const native = await nativeHeicToJpeg(file);
  if (native) return native;
  try {
    const { default: heic2any } = await import("heic2any");
    const out = await heic2any({
      blob: file,
      toType: "image/jpeg",
      quality: 0.92,
    });
    const blob = Array.isArray(out) ? out[0] : out;
    if (!blob) return null;
    return new File([blob], jpegName(file), { type: "image/jpeg" });
  } catch {
    return null;
  }
}

/** Fiş okumasının sonucu: taslak, okuma kontrolü, okunamadı, zaten vardı. */
function captureOutcome(
  t: T,
  slug: string,
  engagement: string,
  v: ReceiptCapture,
): DropOutcome {
  if (v.status === "duplicate")
    return { state: "done", message: t("office.smart_drop.duplicate") };
  if (v.status === "failed")
    return { state: "check", message: t("office.smart_drop.unreadable") };
  if (v.status === "processing")
    return { state: "done", message: t("office.smart_drop.processing") };
  if (!v.draft)
    return { state: "check", message: t("office.smart_drop.no_record") };
  const isZ = v.draft.type === "retail_sale";
  const doc = isZ
    ? t("office.smart_drop.doc_z")
    : v.kind === "purchase_invoice"
      ? t("office.smart_drop.doc_purchase_invoice")
      : t("office.smart_drop.doc_expense");
  const link = isZ
    ? {
        href: routes.tenant.engagementZReports(slug, engagement),
        linkLabel: t("office.smart_drop.open_zreports"),
      }
    : {
        href: routes.tenant.engagementExpenses(slug, engagement),
        linkLabel: t("office.smart_drop.open_expenses"),
      };
  const review =
    (v.read_checks?.length ?? 0) > 0 || (v.in_review?.length ?? 0) > 0;
  return review
    ? {
        state: "check",
        message: t("office.smart_drop.read_check", { doc }),
        ...link,
      }
    : {
        state: "done",
        message: t("office.smart_drop.read_done", { doc }),
        ...link,
      };
}

/** e-Fatura yükleme işinin sonucu. */
function ublOutcome(t: T, job: UBLUploadJob): DropOutcome {
  if (job.status === "failed")
    return {
      state: "failed",
      message: job.error || t("office.smart_drop.failed"),
    };
  if (job.status !== "done")
    return { state: "done", message: t("office.smart_drop.ubl_waiting") };
  const added = job.report?.added ?? 0;
  const duplicate = job.report?.duplicate ?? 0;
  const failed = job.report?.failed ?? 0;
  if (failed === 0)
    return {
      state: "done",
      message: t("office.smart_drop.ubl_done", { added, duplicate }),
    };
  const bad = (job.report?.items ?? [])
    .filter((i) => i.status === "failed")
    .map((i) => i.name);
  return {
    state: "check",
    message: t("office.smart_drop.ubl_partial", { added, duplicate, failed }),
    detail: bad.slice(0, 3).join(", ") || undefined,
  };
}

/**
 * e-Müstahsil Excel listesinin (#1167) sonucu: eklenen / zaten olan makbuz
 * sayısı; okunamayan satırlar numaralarıyla ve nedenleriyle.
 */
function listOutcome(t: T, job: UBLUploadJob): DropOutcome {
  if (job.status !== "done") return ublOutcome(t, job);
  const added = job.report?.added ?? 0;
  const duplicate = job.report?.duplicate ?? 0;
  const failed = job.report?.failed ?? 0;
  if (failed === 0)
    return {
      state: "done",
      message: t("office.mustahsil.list_done", { added, duplicate }),
    };
  const errors = listRowErrors(t, job.report?.items ?? []);
  return {
    state: added + duplicate > 0 ? "check" : "failed",
    message: t("office.mustahsil.list_partial", { added, duplicate, failed }),
    detail: errors.join(" · ") || undefined,
  };
}

/**
 * Bırakma alanının (#1167) yönlendiricisi: her iş, sayfanın zaten var olan
 * yoluna gider (fiş okuma, masraf / Z raporu Excel'i, ortak Excel içe
 * aktarma, ekstre okuyucu, e-Fatura yükleme). Sonuç dosya satırında
 * görünür; kontrol isteyen kayıt sayfanın onay bekleyen listesine düşer.
 */
export function useSmartDropProcessor(
  engagement: string,
  opts: {
    /** Bir iş kayıt yazınca (liste yenilenir). */
    onRecords?: () => void;
    /** Banka sayfası: ekstre yükleyicinin bırakma tutamağı. */
    bank?: RefObject<BankDropHandle | null>;
    /** Faturalar sayfasında Excel için süzgeçteki yön (varsa). */
    invoiceDataType?: ExcelDataTypeKey;
  } = {},
) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const qc = useQueryClient();
  const { onRecords, bank, invoiceDataType } = opts;

  const fail = useCallback(
    (e: unknown): DropOutcome => ({
      state: "failed",
      message:
        e instanceof TypeError
          ? t("office.smart_drop.network")
          : isApiError(e)
            ? e.message
            : t("office.smart_drop.failed"),
    }),
    [t],
  );

  const noPermission = useCallback(
    (): DropOutcome => ({
      state: "unsupported",
      message: t("office.smart_drop.no_permission"),
    }),
    [t],
  );

  /** Fotoğraf / PDF okuma: Z raporu, masraf fişi ya da alış faturası. */
  const capture = useCallback(
    async (files: DetectedFile[], kind: CaptureKind): Promise<DropOutcome> => {
      if (!can(permissions.tenant.receipts.write)) return noPermission();
      const list: File[] = [];
      for (const f of files) {
        if (f.kind !== "heic") {
          list.push(f.file);
          continue;
        }
        const jpeg = await heicToJpeg(f.file);
        if (!jpeg)
          return {
            state: "unsupported",
            message: t("office.smart_drop.unsupported_heic"),
          };
        list.push(jpeg);
      }
      try {
        const v = await smartDropService.capture(slug, engagement, list, kind);
        onRecords?.();
        return captureOutcome(t, slug, engagement, v);
      } catch (e) {
        return fail(e);
      }
    },
    [can, noPermission, t, slug, engagement, fail, onRecords],
  );

  /** Ortak Excel içe aktarma: eşleme, denetim, temizse kayda işleme. */
  const excelImport = useCallback(
    async (
      file: File,
      dataType: ExcelDataTypeKey | undefined,
      allowed: ExcelDataTypeKey[],
    ): Promise<DropOutcome> => {
      if (!can(permissions.tenant.excelImports.write))
        return {
          state: "check",
          message: t("office.smart_drop.excel_no_permission"),
        };
      let x: ExcelImport;
      try {
        x = await excelImportsService.upload(slug, engagement, {
          file,
          dataType,
        });
      } catch (e) {
        return fail(e);
      }
      void qc.invalidateQueries({
        queryKey: excelImportKeys.list(slug, engagement),
      });
      const href = `${routes.tenant.engagementExcelImports(slug, engagement)}?aktarim=${encodeURIComponent(x.uuid)}`;
      const linkLabel = t("office.smart_drop.open_excel");
      const sum = (x.summary ?? {}) as ExcelSummary;
      switch (x.status) {
        case "failed":
          return {
            state: "failed",
            message: x.error || t("office.smart_drop.failed"),
          };
        case "mapping_review":
          return {
            state: "check",
            message: t("office.smart_drop.excel_mapping"),
            href,
            linkLabel: t("office.smart_drop.open_mapping"),
          };
        case "has_errors":
          return {
            state: "check",
            message: t("office.smart_drop.excel_errors", {
              count: sum.errors ?? 0,
            }),
            href,
            linkLabel,
          };
        case "preview":
          break;
        default:
          return {
            state: "check",
            message: t("office.smart_drop.excel_open"),
            href,
            linkLabel,
          };
      }
      const type = x.data_type as ExcelDataTypeKey | null | undefined;
      if (!type || !allowed.includes(type))
        return {
          state: "check",
          message: t("office.smart_drop.excel_other_type"),
          href,
          linkLabel,
        };
      if (!can(permissions.tenant.excelImports.commit))
        return {
          state: "check",
          message: t("office.smart_drop.excel_ready"),
          href,
          linkLabel,
        };
      try {
        const done = await excelImportsService.commit(slug, engagement, x.uuid);
        const s = (done.summary ?? {}) as ExcelSummary;
        onRecords?.();
        void qc.invalidateQueries({
          queryKey: excelImportKeys.list(slug, engagement),
        });
        return {
          state: "done",
          message: t("office.smart_drop.excel_done", {
            added: s.added ?? 0,
            existing: (s.existing ?? 0) + (s.duplicates ?? 0),
          }),
          href,
          linkLabel,
        };
      } catch (e) {
        // Kilitli döneme ait satır (#1053): onay Excel aktarımında verilir.
        return {
          state: "check",
          message: isApiError(e) ? e.message : t("office.smart_drop.failed"),
          href,
          linkLabel,
        };
      }
    },
    [can, t, slug, engagement, fail, qc, onRecords],
  );

  /**
   * Masraf / Z raporu Excel'i: kolonlar başlık adlarından eşlenir;
   * başlıklar tanınmazsa ortak Excel içe aktarma (AI ya da kolon eşleme).
   */
  const sheet = useCallback(
    async (
      file: File,
      target: "expenses" | "retail-sales",
    ): Promise<DropOutcome> => {
      if (!can(permissions.tenant.receipts.write)) return noPermission();
      try {
        const r = await smartDropService.importSheet(
          slug,
          engagement,
          target,
          file,
        );
        onRecords?.();
        const message = t("office.receipts.import_summary", {
          rows: r.rows,
          inserted: r.inserted,
          skipped: r.skipped,
          errors: r.errors.length,
        });
        if (r.errors.length === 0) return { state: "done", message };
        const first = r.errors[0];
        return {
          state: "check",
          message,
          detail: t("office.smart_drop.row_error", {
            line: first.line,
            message: first.message,
          }),
        };
      } catch (e) {
        if (isApiError(e) && e.code === "SHEET_HEADER_NOT_FOUND") {
          const type: ExcelDataTypeKey =
            target === "expenses" ? "expenses" : "retail_sales";
          return excelImport(file, type, [type]);
        }
        return fail(e);
      }
    },
    [can, noPermission, t, slug, engagement, onRecords, excelImport, fail],
  );

  /**
   * e-Fatura XML / ZIP (ya da UBL gömülü PDF): iş bitene kadar beklenir.
   * list: e-Müstahsil Excel listesi (#1167), sonuç satır satır.
   */
  const ubl = useCallback(
    async (file: File, list = false): Promise<DropOutcome | "no_ubl"> => {
      let job: UBLUploadJob;
      try {
        job = await smartDropService.createUBLUpload(slug, engagement, file);
      } catch (e) {
        if (isApiError(e) && e.code === "UNSUPPORTED_FILE") return "no_ubl";
        return fail(e);
      }
      const until = Date.now() + UBL_WAIT_MS;
      while (
        (job.status === "queued" || job.status === "processing") &&
        Date.now() < until
      ) {
        await sleep(UBL_POLL_MS);
        try {
          job = await smartDropService.ublUpload(slug, engagement, job.uuid);
        } catch {
          // Geçici okuma hatası: bir sonraki turda yeniden sorulur.
        }
      }
      void qc.invalidateQueries({
        queryKey: [
          "tenant",
          slug.toLowerCase(),
          "engagements",
          engagement.toLowerCase(),
        ],
      });
      onRecords?.();
      return list ? listOutcome(t, job) : ublOutcome(t, job);
    },
    [slug, engagement, fail, qc, onRecords, t],
  );

  /** Banka ekstresi: ekstre yükleyicinin kendi akışı (banka tanınır). */
  // Ref içeriği çağrı anında okunur; bu yüzden useCallback'siz.
  const statement = async (file: File): Promise<DropOutcome> => {
    const h = bank?.current;
    if (!h || !can(permissions.tenant.bank.write)) return noPermission();
    const r = await h.importDropped(file);
    if (r.state === "done")
      return {
        state: "done",
        message:
          r.inserted === 0 && r.already > 0
            ? t("office.bank.upload.already_loaded", { count: r.already })
            : t("office.bank.upload.done", {
                count: r.inserted,
                bank: r.bank,
              }),
      };
    if (r.state === "check")
      return {
        state: "check",
        message: r.message,
        action: { label: t("office.smart_drop.continue"), run: r.resume },
      };
    return { state: "failed", message: r.message };
  };

  /**
   * Ekstrenin fotoğrafları (#1167): HEIC önce JPEG'e çevrilir; sayfalar
   * okunur ve kontrol penceresi açılır. Kaydetme o pencereden yapılır.
   */
  const statementPhotos = async (
    files: DetectedFile[],
  ): Promise<DropOutcome> => {
    const h = bank?.current;
    if (!h || !can(permissions.tenant.bank.write)) return noPermission();
    const list: File[] = [];
    for (const f of files) {
      if (f.kind !== "heic") {
        list.push(f.file);
        continue;
      }
      const jpeg = await heicToJpeg(f.file);
      if (!jpeg)
        return {
          state: "unsupported",
          message: t("office.smart_drop.unsupported_heic"),
        };
      list.push(jpeg);
    }
    const r = await h.reviewPhotos(list);
    if (r.state === "check")
      return {
        state: "check",
        message: r.message,
        action: { label: t("office.smart_drop.continue"), run: r.resume },
      };
    if (r.state === "failed") return { state: "failed", message: r.message };
    return { state: "done", message: t("office.bank.photo.saved") };
  };

  // Bırakma anında çağrılır; kimliğinin her çizimde değişmesi sorun değil.
  return async (
    route: DropRoute,
    files: DetectedFile[],
  ): Promise<DropOutcome> => {
    const first = files[0].file;
    switch (route) {
      case "z_capture":
        return capture(files, "z_report");
      case "expense_capture":
        return capture(files, "expense_receipt");
      case "z_sheet":
        return sheet(first, "retail-sales");
      case "expense_sheet":
        return sheet(first, "expenses");
      case "bank_statement":
        return statement(first);
      case "bank_photo":
        return statementPhotos(files);
      case "ubl_upload": {
        if (!can(permissions.tenant.invoices.write)) return noPermission();
        const out = await ubl(first);
        return out === "no_ubl"
          ? {
              state: "unsupported",
              message: t("office.smart_drop.unsupported_ubl"),
            }
          : out;
      }
      case "invoice_pdf": {
        // Önce PDF'e gömülü e-Fatura (UBL); yoksa kâğıt / PDF alış
        // faturası olarak okunur ve Masraflar'da onay bekler.
        if (can(permissions.tenant.invoices.write)) {
          const out = await ubl(first);
          if (out !== "no_ubl") return out;
        }
        return capture(files, "purchase_invoice");
      }
      case "invoice_capture":
        return capture(files, "purchase_invoice");
      case "invoice_sheet":
        return excelImport(first, invoiceDataType, [
          "incoming_invoices",
          "outgoing_invoices",
        ]);
      case "mustahsil_ubl": {
        // e-Müstahsil makbuzu (#1167): XML / ZIP ya da XML'i gömülü PDF;
        // makbuz fotoğraftan okunmaz, PDF'te XML yoksa söylenir.
        if (!can(permissions.tenant.invoices.write)) return noPermission();
        const out = await ubl(first);
        return out === "no_ubl"
          ? {
              state: "unsupported",
              message: t("office.smart_drop.unsupported_mustahsil_pdf"),
            }
          : out;
      }
      case "mustahsil_list": {
        // GİB portalının makbuz listesi (.xlsx); CSV sunucuda okunmaz.
        if (!can(permissions.tenant.invoices.write)) return noPermission();
        const out = await ubl(first, true);
        return out === "no_ubl"
          ? {
              state: "unsupported",
              message: t("office.smart_drop.unsupported_mustahsil_sheet"),
            }
          : out;
      }
    }
  };
}
