"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Undo2, Upload } from "lucide-react";
import {
  type Ref,
  useImperativeHandle,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import { toast } from "sonner";

import { BolumSiniri } from "@/components/hakan";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { isApiError } from "@/lib/api";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import {
  bankPostingService,
  type BankStatementAnalysis,
  type BankStatementOverrides,
  type BankStatementReport,
} from "../services/bank-posting.service";
import { invalidateWarningCounts } from "../hooks/use-warnings";
import { AccountForm, EMPTY, type Draft } from "./bank-accounts-section";
import {
  BankStatementPreview,
  type PreviewDecision,
} from "./bank-statement-preview";
import { BankStatementSummary } from "./bank-statement-summary";
import { BankStatementPhotoReview } from "./bank-statement-photo-review";
import { heicToJpeg } from "./smart-drop-routes";
import { accountsOf, periodsOf } from "../lib/bank-statement";
import {
  balanceBreakOf,
  photoTableFile,
  trAmount,
  trDate,
} from "../lib/bank-photo";
import {
  byNaturalName,
  detectKind,
  MAX_BANK_PHOTO_PAGES,
} from "../lib/smart-drop";
import type { BankStatementPhotoReview as PhotoReview } from "../services/bank-posting.service";
import { bankFromIban, formatIban } from "./iban";

/** Backend hata kodları: Türkçe ileti (ham İngilizce ileti gösterilmez). */
const UPLOAD_ERRORS = [
  "BANK_ACCOUNT_REQUIRED",
  "UNKNOWN_BANK_ACCOUNT",
  "UNSUPPORTED_FILE",
  "SCANNED_PDF",
  // #780: bozuk, şifreli ya da tablosuz PDF: Excel / CSV indirilir.
  "PDF_UNREADABLE",
  "STATEMENT_BALANCE_MISMATCH",
  "INVALID_OVERRIDES",
  // #780: okunamayan dosyada beklenen kolonlar söylenir.
  "STATEMENT_UNREADABLE",
  "STATEMENT_LAYOUT_UNKNOWN",
  "STATEMENT_XLS_LEGACY",
  "STATEMENT_INVALID_ROW",
  "UPLOAD_TOO_LARGE",
  "FILE_UNREADABLE",
  "PHOTO_UNREADABLE",
  "TOO_MANY_FILES",
] as const;

/** Dosyanın söylediği, listede olmayan hesap: "Listeye ekle" ön dolgusu. */
export type AccountSuggestion = {
  bank_id: string;
  iban: string;
  currency: string;
};

/**
 * Sunucu bilinmeyen hesabın bankasını, IBAN'ını ve para birimini ADD_ACCOUNT
 * kodlu ayrıntılarda yollar (ofis ayarı bank_statement_tracking açıksa).
 */
export function suggestionOf(e: unknown): AccountSuggestion | null {
  if (!isApiError(e)) return null;
  const d = (e.details ?? []).filter((x) => x?.code === "ADD_ACCOUNT");
  if (d.length === 0) return null;
  const get = (f: string) => d.find((x) => x.field === f)?.message ?? "";
  return {
    bank_id: get("bank_id"),
    iban: get("iban"),
    currency: get("currency") || "TRY",
  };
}

/**
 * "Hesap ekle" formunun ilk değerleri: dosyanın söylediği banka, IBAN ve
 * para birimi (yoksa boş; müşavir yazar).
 */
export function draftOfSuggestion(s: AccountSuggestion | null): Draft {
  if (!s) return EMPTY;
  return {
    ...EMPTY,
    bank: s.bank_id || bankFromIban(s.iban) || "",
    iban: s.iban ? formatIban(s.iban) : "",
    currency: s.currency || "TRY",
  };
}

/** Son yükleme (geri alma için); sekmeler arası değil, oturumda tutulur. */
type LastImport = { id: string; count: number; at: number };

const lastKey = (slug: string, engagement: string) =>
  `hakan.bank.last-import.${slug.toLowerCase()}.${engagement}`;

function readLastRaw(slug: string, engagement: string): string | null {
  if (typeof window === "undefined") return null;
  try {
    return window.sessionStorage.getItem(lastKey(slug, engagement));
  } catch {
    return null;
  }
}

function parseLast(raw: string | null): LastImport | null {
  try {
    const v = JSON.parse(raw ?? "null") as LastImport | null;
    return v && typeof v.id === "string" && v.id ? v : null;
  } catch {
    return null;
  }
}

// Bu sekmede yazılınca dinleyenler yeniden okur (sessionStorage olayı
// yalnız başka sekmelere gider).
const lastListeners = new Set<() => void>();
function subscribeLast(cb: () => void) {
  lastListeners.add(cb);
  return () => {
    lastListeners.delete(cb);
  };
}

function writeLast(slug: string, engagement: string, v: LastImport | null) {
  if (typeof window === "undefined") return;
  try {
    if (v)
      window.sessionStorage.setItem(
        lastKey(slug, engagement),
        JSON.stringify(v),
      );
    else window.sessionStorage.removeItem(lastKey(slug, engagement));
    for (const cb of lastListeners) cb();
  } catch {
    // Depolama kapalıysa geri alma yalnız bu sayfada kalır.
  }
}

/** Bırakma alanından gelen ekstrenin sonucu (#1167). */
export type BankDropResult =
  | { state: "done"; inserted: number; already: number; bank: string }
  /** Hesap seçimi / ekleme ya da kolon eşleme gerekiyor: resume açar. */
  | { state: "check"; message: string; resume: () => void }
  | { state: "failed"; message: string };

export type BankDropHandle = {
  importDropped: (file: File) => Promise<BankDropResult>;
  /**
   * Ekstrenin fotoğrafları (sayfa sırasıyla, JPEG / PNG / WebP) ya da
   * taranmış PDF'i (#1167): okunur ve kontrol penceresi açılır.
   */
  reviewPhotos: (files: File[]) => Promise<BankDropResult>;
  /**
   * WhatsApp'tan gelip kontrol bekleyen ekstre (#1167): kontrol penceresi
   * okunan sayfalarla dolu açılır; kaydedilince listeden düşer.
   */
  openReview: (id: string, review: PhotoReview) => void;
  /**
   * Okunamayan ekstrenin saklanan dosyası (#1167) yeniden okunur; pencere
   * açılırsa kaydedilen tablo o bekleyen ekstreyi kapatır.
   */
  readReview: (id: string, files: File[]) => Promise<BankDropResult>;
};

/** Seçilen dosya fotoğraf mı (HEIC dahil). */
async function photoKind(f: File) {
  const head = new Uint8Array(await f.slice(0, 64).arrayBuffer());
  return detectKind(f.name, f.type, head);
}

/** Bu hatalarda ekstre, yükleyicinin pencereleriyle tamamlanır. */
const INTERACTIVE_ERRORS = [
  "BANK_ACCOUNT_REQUIRED",
  "UNKNOWN_BANK_ACCOUNT",
  "STATEMENT_LAYOUT_UNKNOWN",
];

/** Bu güven ve üstündeki hesap önerileri tek tıkla toplu onaylanabilir. */
export const HIGH_CONFIDENCE = 0.7;

/**
 * Ekstre yükleme (#383, #669 ekstre). MT940 doğrudan okunur. Excel, CSV ve
 * metin PDF önce deneme okumasından geçer, sonra Excel benzeri önizlemede
 * gösterilir: kolonların anlamı, dışarıda bırakılacak satırlar, okunamayan
 * hücreler. Biçim tanınmadıysa kolonlar başlık adlarından (ve AI'dan)
 * önerilir. Onaylanan eşleme ofis şablonu olarak kaydedilir; aynı düzendeki
 * bir sonraki ekstrede kendiliğinden gelir. Yükleme bitince hesap önerisi
 * kendiliğinden çalışır; yüksek güvenli öneriler bildirimden tek tıkla
 * onaylanır, ardından taslak fiş oluşturulur.
 */
export function BankStatementUpload({
  engagement,
  variant = "outline",
  source,
  onImported,
  size,
  className,
  allowUndo = false,
  dropHandle,
  hideTrigger = false,
}: {
  engagement: string;
  /** Sayfanın birincil eylemiyse "default" (#710: tek birincil eylem). */
  variant?: "default" | "outline";
  /**
   * Dosya seçici yerine hazır dosya (#780): mükellefin belge isteğine
   * gönderdiği ekstre aynı akıştan (önizleme, hesap seçimi, öneri) geçer.
   */
  source?: { label: string; load: () => Promise<File> };
  /** İçe aktarma bittiğinde (ör. belge isteğini tamamlamak için). */
  onImported?: (rep: BankStatementReport) => void;
  size?: "default" | "sm";
  className?: string;
  /** "Son yüklemeyi geri al" düğmesi (banka sayfası). */
  allowUndo?: boolean;
  /**
   * Sayfanın bırakma alanı (#1167) dosyaları bu tutamaktan gönderir: ekstre
   * doğrudan okunur; hesap seçimi ya da kolon eşleme gerekirse aynı
   * pencereler "Devam et" ile açılır.
   */
  dropHandle?: Ref<BankDropHandle>;
  /**
   * Kendi "Ekstre yükle" düğmesi çizilmez (ay ekranı, #1167): ekstre
   * sayfanın "Yükle" akışından `dropHandle` ile gelir; pencereler aynıdır.
   */
  hideTrigger?: boolean;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const canWrite = can("tenant.bank.write");
  const qc = useQueryClient();
  const input = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);
  const [file, setFile] = useState<File | null>(null);
  const [analysis, setAnalysis] = useState<BankStatementAnalysis | null>(null);
  // Dosya hesap taşımıyorsa (#780) müşavir hesabı seçer; seçim bu dosyanın
  // deneme okumasına, önizlemesine ve içe aktarmasına gider.
  const [needBox, setNeedBox] = useState<File | null>(null);
  const [box, setBox] = useState("");
  // Listede olmayan hesap (Oğuz'un geri bildirimi): banka, IBAN ve para
  // birimi dosyadan dolu gelir (bilinmiyorsa müşavir yazar); eklenince aynı
  // dosya yeniden okunur. pick: dosyada hesap yoktu, eklenen hesap seçilir.
  const [addFor, setAddFor] = useState<{
    file: File;
    s: AccountSuggestion | null;
    pick: boolean;
  } | null>(null);
  const [addOpen, setAddOpen] = useState(false);
  // MT940 deneme okuması (#31 denetim): hesap, dönem, sayı, bakiyeler ve
  // uyarılar gösterilir; "Yükle" ile içe aktarılır.
  const [summary, setSummary] = useState<{
    file: File;
    report: BankStatementReport;
    box: string;
  } | null>(null);
  // Son yükleme: "Son yüklemeyi geri al" (onaylı).
  // Oturum deposundan okunur (sunucuda yok: ilk çizim tutarlı kalır).
  const lastRaw = useSyncExternalStore(
    subscribeLast,
    () => (allowUndo ? readLastRaw(slug, engagement) : null),
    () => null,
  );
  const last = useMemo(() => parseLast(lastRaw), [lastRaw]);
  const [undoOpen, setUndoOpen] = useState(false);
  // Fotoğraf / taranmış ekstrenin kontrol penceresi (#1167).
  const [photo, setPhoto] = useState<PhotoReview | null>(null);
  // Pencere kontrol bekleyen bir ekstreyi açtıysa onun kimliği; kaydedilen
  // tablo dosyası (file) ona bağlanır, başka dosyanın yüklemesine gitmez.
  const reviewOf = useRef<{ id: string; file: File | null } | null>(null);
  const boxes = useQuery({
    queryKey: ["tenant", slug.toLowerCase(), "cash-boxes", engagement],
    queryFn: () => bankPostingService.cashBoxes(slug, engagement),
    enabled: needBox !== null,
  });
  const activeBoxes = (boxes.data?.items ?? []).filter(
    (b) => b.type === "bank_account" && b.active,
  );

  const uploadError = (e: unknown) => {
    // fetch ağ hatasında TypeError atar (bağlantı koptu, vekil sunucu
    // büyük dosyada bağlantıyı kesti).
    if (e instanceof TypeError) return t("office.bank.upload.error_network");
    let code = isApiError(e) ? e.code : "";
    // Vekil sunucunun (nginx) JSON olmayan 413 / 502 / 504 yanıtları.
    if (code === "HTTP_413") code = "UPLOAD_TOO_LARGE";
    if (code === "HTTP_502" || code === "HTTP_504")
      return t("office.bank.upload.error_network");
    // Bakiyenin bozulduğu satır (#1167): hangi sayfa / satır, beklenen ve
    // okunan bakiye. Hiçbir hareket aktarılmamıştır.
    const br =
      isApiError(e) && code === "STATEMENT_BALANCE_MISMATCH"
        ? balanceBreakOf(e.details)
        : null;
    if (br && br.row > 0)
      return t(
        br.page > 0
          ? "office.bank.upload.balance_break_page"
          : "office.bank.upload.balance_break",
        {
          page: br.page,
          row: br.row,
          date: trDate(br.date),
          amount: trAmount(br.amount),
          expected: trAmount(br.expected),
          actual: trAmount(br.actual),
        },
      );
    return (UPLOAD_ERRORS as readonly string[]).includes(code)
      ? t(`office.bank.upload.error_${code}`)
      : t("office.bank.upload.failed");
  };

  const refresh = () => {
    for (const k of [
      "bank-transactions",
      "bank-postings",
      "bank-ledger-accounts",
      // Ekstre gelince aylık durum değişir, o ayın açık isteği kapanır.
      "bank-statement-status",
      "doc-tasks",
      // Hesap kartları ve bakiye kontrolü yeni hareketle değişir.
      "bank-account-cards",
      "bank-balance-check",
      "cash-boxes",
      // Kaydedilen ekstre kontrol bekleyenlerden düşer (#1167).
      "bank-statement-reviews",
    ])
      void qc.invalidateQueries({
        queryKey: ["tenant", slug.toLowerCase(), k, engagement],
      });
    void qc.invalidateQueries({
      queryKey: ["tenant", slug.toLowerCase(), "bank-statement-gaps"],
    });
    void qc.invalidateQueries({
      queryKey: ["tenant", slug.toLowerCase(), "bank-statement-coverage"],
    });
    // Co-pilot'un sıradaki işi; uyarılar, pano ve dönem şeridi (eksik
    // ekstre, bekleyen iş, komuta merkezi) birlikte (#54 denetim).
    void qc.invalidateQueries({
      queryKey: [
        "tenant",
        slug.toLowerCase(),
        "copilot",
        "engagement",
        engagement.toLowerCase(),
      ],
    });
    void invalidateWarningCounts(qc, slug, engagement);
  };

  const makeDrafts = async (periods: string[]) => {
    try {
      let drafts = 0;
      let count = 0;
      for (const p of periods) {
        const r = await bankPostingService.drafts(slug, engagement, p);
        drafts += r.drafts.length;
        count += r.transactions;
      }
      toast.success(t("office.bank.posting.drafts_done", { drafts, count }));
      refresh();
    } catch (e) {
      toast.error(uploadError(e));
    }
  };

  const approveHigh = async (ids: string[], periods: string[]) => {
    try {
      const r = await bankPostingService.approve(slug, engagement, ids);
      toast.success(
        t("office.bank.posting.approve_done", {
          approved: r.approved,
          skipped: r.skipped,
        }),
        {
          duration: 30_000,
          action: {
            label: t("office.bank.upload.make_drafts"),
            onClick: () => void makeDrafts(periods),
          },
        },
      );
      refresh();
    } catch (e) {
      toast.error(uploadError(e));
    }
  };

  // Yüklemeden sonra hesap önerisi kendiliğinden çalışır (eşleşen cari ve
  // işlem türüne göre); yüksek güvenliler bildirimden toplu onaylanır.
  const suggestAfter = async (rep: BankStatementReport) => {
    try {
      const periods = periodsOf(rep);
      if (!canWrite || periods.length === 0) return;
      let count = 0;
      const high: string[] = [];
      for (const p of periods) {
        const r = await bankPostingService.suggest(slug, engagement, p);
        count += r.suggested + r.auto_approved;
        const page = await bankPostingService.list(slug, engagement, {
          period: p,
          status: "suggested",
          limit: 200,
          offset: 0,
        });
        for (const x of page?.items ?? [])
          if (
            x.suggestion_status === "pending" &&
            Number(x.confidence ?? 0) >= HIGH_CONFIDENCE
          )
            high.push(x.uuid);
      }
      refresh();
      if (!(count > 0)) return;
      toast.info(
        t("office.bank.upload.suggested", { count, high: high.length }),
        high.length > 0
          ? {
              duration: 30_000,
              action: {
                label: t("office.bank.upload.approve_high", {
                  count: high.length,
                }),
                onClick: () => void approveHigh(high, periods),
              },
            }
          : undefined,
      );
    } catch {
      // Öneri çalışmazsa yükleme yine tamamdır; Hesap eşleştirme
      // sekmesinden elle çalıştırılabilir.
    }
  };

  const done = (rep: BankStatementReport) => {
    const accounts = accountsOf(rep);
    const num = (v: unknown) => (Number.isFinite(Number(v)) ? Number(v) : 0);
    const inserted = accounts.reduce((n, a) => n + num(a?.inserted), 0);
    const already = accounts.reduce(
      (n, a) => n + num(a?.merged) + num(a?.skipped),
      0,
    );
    if (inserted === 0 && already > 0)
      // Aynı ekstre ikinci kez: hiçbir şey eklenmez, açıkça söylenir.
      toast.warning(t("office.bank.upload.already_loaded", { count: already }));
    else
      toast.success(
        t("office.bank.upload.done", {
          count: inserted,
          bank: rep?.bank_id ? t(`office.bank.banks.${rep.bank_id}`) : "—",
        }),
      );
    setAnalysis(null);
    setSummary(null);
    if (allowUndo && inserted > 0 && rep?.import_id) {
      const v = { id: rep.import_id, count: inserted, at: Date.now() };
      writeLast(slug, engagement, v);
    }
    refresh();
    void suggestAfter(rep);
    onImported?.(rep);
  };

  const undo = async () => {
    if (!last) return;
    setBusy(true);
    try {
      const r = await bankPostingService.undoImport(slug, engagement, last.id);
      toast.success(t("office.bank.upload.undo_done", { count: r.deleted }));
      writeLast(slug, engagement, null);
      refresh();
      void qc.invalidateQueries({
        queryKey: ["tenant", slug.toLowerCase(), "bank-postings", engagement],
      });
    } catch (e) {
      toast.error(
        isApiError(e) && e.code === "PERIOD_LOCKED"
          ? t("office.bank.upload.undo_locked")
          : t("office.bank.upload.undo_failed"),
      );
    } finally {
      setBusy(false);
      setUndoOpen(false);
    }
  };

  const importFile = async (
    f: File,
    o?: BankStatementOverrides,
    cashBox = box,
  ) => {
    const review =
      reviewOf.current && reviewOf.current.file === f
        ? reviewOf.current.id
        : undefined;
    done(
      await bankPostingService.importStatement(
        slug,
        engagement,
        f,
        o,
        false,
        cashBox || undefined,
        false,
        review,
      ),
    );
    if (review) reviewOf.current = null;
  };

  const open = async (f: File, cashBox = "") => {
    setBusy(true);
    setBox(cashBox);
    try {
      // Deneme okuması: hesap ve biçim hataları hemen söylenir.
      try {
        const dry = await bankPostingService.importStatement(
          slug,
          engagement,
          f,
          undefined,
          true,
          cashBox || undefined,
          true,
        );
        if (dry?.format === "mt940") {
          // Önce özet (#31 denetim): müşavir görür, "Yükle" ile aktarır.
          setSummary({ file: f, report: dry, box: cashBox });
          return;
        }
        if (dry?.format === "photo") {
          // Fotoğraf ekstresinin satırları kontrol penceresinde görüldü
          // (#1167): hesap da bulununca doğrudan aktarılır.
          await importFile(f, undefined, cashBox);
          return;
        }
      } catch (e) {
        // Taranmış PDF (#1167): sayfalar okunur, kontrol penceresi açılır.
        if (isApiError(e) && e.code === "SCANNED_PDF_REVIEW") {
          const r = await readPhotos([f]);
          if (r.state === "failed") toast.error(r.message);
          return;
        }
        const s = canWrite ? suggestionOf(e) : null;
        // Dosyada hesap yok: hesap seçimi istenir (#780); listede uyan
        // hesap yoksa "Hesap ekle" (banka biliniyorsa dolu gelir).
        if (isApiError(e) && e.code === "BANK_ACCOUNT_REQUIRED" && !cashBox) {
          setAddFor(canWrite ? { file: f, s, pick: true } : null);
          setNeedBox(f);
          return;
        }
        // Dosyadaki hesap listede yok: "Hesap ekle" (dosyanın bankası,
        // IBAN'ı ve para birimiyle dolu; ofis ayarı kapalıysa boş form).
        if (isApiError(e) && e.code === "UNKNOWN_BANK_ACCOUNT" && canWrite) {
          setAddFor({ file: f, s, pick: false });
          setAddOpen(true);
          return;
        }
        // Bilinmeyen düzen: kolonlar önizlemede seçilir.
        if (!isApiError(e) || e.code !== "STATEMENT_LAYOUT_UNKNOWN") throw e;
      }
      setAnalysis(await bankPostingService.analyzeStatement(slug, f));
    } catch (e) {
      toast.error(uploadError(e));
    } finally {
      setBusy(false);
    }
  };

  // Fotoğraf / taranmış ekstre (#1167): sayfalar okunur, kontrol penceresi
  // açılır; kaydetme o pencereden olağan yüklemeye (hesap seçimi, eşleşme)
  // gider.
  const readPhotos = async (files: File[]): Promise<BankDropResult> => {
    setBusy(true);
    try {
      const rev = await bankPostingService.readStatementPhotos(
        slug,
        engagement,
        files,
      );
      setPhoto(rev);
      return {
        state: "check",
        message: rev.balanced
          ? t("office.bank.photo.read_done", {
              count: rev.lines,
              pages: rev.pages.length,
            })
          : t("office.bank.photo.read_check", { count: rev.lines }),
        resume: () => setPhoto(rev),
      };
    } catch (e) {
      return { state: "failed", message: uploadError(e) };
    } finally {
      setBusy(false);
    }
  };

  const recheckPhotos = async (pages: string[][][]) => {
    try {
      return await bankPostingService.recheckStatementPhotos(
        slug,
        engagement,
        pages,
      );
    } catch (e) {
      toast.error(uploadError(e));
      return null;
    }
  };

  const confirmPhotos = async (pages: string[][][]) => {
    const f = photoTableFile(pages);
    if (reviewOf.current) reviewOf.current.file = f;
    setPhoto(null);
    setFile(f);
    await open(f);
  };

  // Dosya seçiciden gelen dosyalar: fotoğraflar tek ekstrenin sayfalarıdır
  // (ad sırasıyla, HEIC JPEG'e çevrilir); değilse ilk dosya olağan yoldan.
  const pick = async (list: File[]) => {
    reviewOf.current = null;
    const kinds = await Promise.all(list.map(photoKind));
    const photos = list
      .map((file, i) => ({ file, kind: kinds[i] }))
      .filter((x) => x.kind === "image" || x.kind === "heic");
    if (photos.length === 0) {
      setFile(list[0]);
      void open(list[0]);
      return;
    }
    if (photos.length > MAX_BANK_PHOTO_PAGES) {
      toast.error(t("office.bank.upload.error_TOO_MANY_FILES"));
      return;
    }
    const files: File[] = [];
    for (const x of byNaturalName(photos)) {
      const f = x.kind === "heic" ? await heicToJpeg(x.file) : x.file;
      if (!f) {
        toast.error(t("office.smart_drop.unsupported_heic"));
        return;
      }
      files.push(f);
    }
    const r = await readPhotos(files);
    if (r.state === "failed") toast.error(r.message);
  };

  // Bırakma alanı (#1167): ekstre doğrudan içe aktarılır (banka ve hesap
  // dosyadan tanınır); hesap ya da kolon sorusu varsa "Devam et" aynı
  // pencereleri açar. Sonrası (öneri, geri alma) düğmeyle yüklemeyle aynı.
  useImperativeHandle(dropHandle, () => ({
    reviewPhotos: async (files: File[]) => {
      reviewOf.current = null;
      return readPhotos(files);
    },
    openReview: (id: string, review: PhotoReview) => {
      reviewOf.current = { id, file: null };
      setPhoto(review);
    },
    readReview: async (id: string, files: File[]) => {
      reviewOf.current = { id, file: null };
      return readPhotos(files);
    },
    importDropped: async (f: File): Promise<BankDropResult> => {
      try {
        const rep = await bankPostingService.importStatement(
          slug,
          engagement,
          f,
          undefined,
          false,
          undefined,
          true,
        );
        const accounts = accountsOf(rep);
        const num = (v: unknown) =>
          Number.isFinite(Number(v)) ? Number(v) : 0;
        done(rep);
        return {
          state: "done",
          inserted: accounts.reduce((n, a) => n + num(a?.inserted), 0),
          already: accounts.reduce(
            (n, a) => n + num(a?.merged) + num(a?.skipped),
            0,
          ),
          bank: rep?.bank_id ? t(`office.bank.banks.${rep.bank_id}`) : "—",
        };
      } catch (e) {
        // Taranmış PDF: sayfaları okunur ve kontrol penceresi açılır.
        if (isApiError(e) && e.code === "SCANNED_PDF_REVIEW")
          return readPhotos([f]);
        if (isApiError(e) && INTERACTIVE_ERRORS.includes(e.code))
          return {
            state: "check",
            message: uploadError(e),
            resume: () => {
              setFile(f);
              void open(f);
            },
          };
        return { state: "failed", message: uploadError(e) };
      }
    },
  }));

  // Hesap eklendi (AccountForm kaydetti): aynı dosya yeniden okunur; dosyada
  // hesap yoksa yeni hesap seçili gider.
  const accountAdded = async (saved: { uuid: string }) => {
    if (!addFor) return;
    const { file: f, pick } = addFor;
    for (const k of [
      "cash-boxes",
      "bank-statement-status",
      "bank-account-cards",
    ])
      void qc.invalidateQueries({
        queryKey: ["tenant", slug.toLowerCase(), k, engagement],
      });
    setAddOpen(false);
    setAddFor(null);
    setNeedBox(null);
    await open(f, pick ? saved.uuid : "");
  };

  // MT940 özetinden "Yükle".
  const confirmSummary = async () => {
    if (!summary) return;
    setBusy(true);
    try {
      await importFile(summary.file, undefined, summary.box);
    } catch (e) {
      toast.error(uploadError(e));
    } finally {
      setBusy(false);
    }
  };
  const summaryNew = accountsOf(summary?.report).reduce(
    (n, a) =>
      n + (Number.isFinite(Number(a?.inserted)) ? Number(a.inserted) : 0),
    0,
  );

  const confirm = async (d: PreviewDecision) => {
    if (!analysis || !file) return;
    setBusy(true);
    try {
      if (d.saveTemplate) {
        await bankPostingService.saveTemplate(slug, {
          format: analysis.format,
          bank_id: analysis.bank_id || undefined,
          name: d.templateName || undefined,
          columns: d.overrides.columns,
        });
      }
      await importFile(file, d.overrides);
    } catch (e) {
      toast.error(uploadError(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <input
        ref={input}
        type="file"
        className="sr-only"
        accept=".xlsx,.xls,.csv,.txt,.pdf,.sta,.940,.mt940,.jpg,.jpeg,.png,.webp,.heic,.heif"
        multiple
        aria-label={t("office.bank.upload.button")}
        onChange={(e) => {
          const list = Array.from(e.target.files ?? []);
          e.target.value = "";
          if (list.length === 0) return;
          void pick(list);
        }}
      />
      <Button
        variant={variant}
        size={size}
        className={cn(className, hideTrigger && "hidden")}
        disabled={busy}
        onClick={async () => {
          if (!source) {
            input.current?.click();
            return;
          }
          setBusy(true);
          let f: File;
          try {
            f = await source.load();
          } catch {
            setBusy(false);
            toast.error(t("office.bank.upload.failed"));
            return;
          }
          setFile(f);
          await open(f);
        }}
      >
        <Upload className="size-4" aria-hidden />
        {source ? source.label : t("office.bank.upload.button")}
      </Button>
      {allowUndo && canWrite && last ? (
        <Button
          variant="ghost"
          size="sm"
          className="max-md:min-h-11"
          disabled={busy}
          onClick={() => setUndoOpen(true)}
          data-testid="bank-statement-undo"
        >
          <Undo2 className="size-4" aria-hidden />
          {t("office.bank.upload.undo")}
        </Button>
      ) : null}

      <AlertDialog open={undoOpen} onOpenChange={setUndoOpen}>
        <AlertDialogContent data-testid="bank-statement-undo-confirm">
          <AlertDialogHeader>
            <AlertDialogTitle>
              {t("office.bank.upload.undo_title")}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t("office.bank.upload.undo_description", {
                count: last?.count ?? 0,
              })}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={busy}>
              {t("common.cancel")}
            </AlertDialogCancel>
            <AlertDialogAction
              disabled={busy}
              onClick={(e) => {
                e.preventDefault();
                void undo();
              }}
            >
              {t("office.bank.upload.undo_confirm")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <Dialog
        open={summary !== null}
        onOpenChange={(o) => {
          if (!o) setSummary(null);
        }}
      >
        <DialogContent
          className="max-w-2xl"
          data-testid="bank-statement-summary"
        >
          <DialogHeader>
            <DialogTitle>{t("office.bank.summary.title")}</DialogTitle>
            <DialogDescription>
              {t("office.bank.preview.description", {
                file: summary?.file.name ?? "",
                bank: summary?.report.bank_id
                  ? t(`office.bank.banks.${summary.report.bank_id}`)
                  : "—",
              })}
            </DialogDescription>
          </DialogHeader>
          {summary ? <BankStatementSummary report={summary.report} /> : null}
          {summary && summaryNew === 0 ? (
            <p className="text-warn text-sm">
              {t("office.bank.summary.nothing_new")}
            </p>
          ) : null}
          <DialogFooter>
            <Button variant="outline" onClick={() => setSummary(null)}>
              {t("common.cancel")}
            </Button>
            <Button
              disabled={busy || summaryNew === 0}
              onClick={() => void confirmSummary()}
            >
              {t("office.bank.summary.load", { count: summaryNew })}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {analysis && file ? (
        // Önizleme beklenmedik bir dosyada düşerse yalnızca diyalog kapanır;
        // banka sayfası çalışmaya devam eder.
        <BolumSiniri
          baslik={t("office.bank.upload.crash_title")}
          aciklama={t("office.bank.upload.crash_description")}
          onReset={() => setAnalysis(null)}
          resetKeys={[analysis]}
          sarmal={(kart, kapat) => (
            <Dialog open onOpenChange={(o) => (o ? null : kapat())}>
              <DialogContent data-testid="bank-statement-crash">
                <DialogHeader className="sr-only">
                  <DialogTitle>
                    {t("office.bank.upload.crash_title")}
                  </DialogTitle>
                  <DialogDescription>
                    {t("office.bank.upload.crash_description")}
                  </DialogDescription>
                </DialogHeader>
                {kart}
              </DialogContent>
            </Dialog>
          )}
        >
          <BankStatementPreview
            key={`${file.name}-${file.lastModified}-${analysis.fingerprint ?? ""}`}
            fileName={file.name}
            analysis={analysis}
            busy={busy}
            tryRead={(o) =>
              bankPostingService.importStatement(
                slug,
                engagement,
                file,
                o,
                true,
                box || undefined,
              )
            }
            onCancel={() => setAnalysis(null)}
            onConfirm={(d) => void confirm(d)}
          />
        </BolumSiniri>
      ) : null}

      {photo ? (
        <BankStatementPhotoReview
          key={`${photo.pages.length}-${photo.lines}-${photo.from ?? ""}-${photo.total_in}-${photo.total_out}`}
          review={photo}
          busy={busy}
          onRecheck={recheckPhotos}
          onConfirm={(pages) => void confirmPhotos(pages)}
          onCancel={() => {
            reviewOf.current = null;
            setPhoto(null);
          }}
        />
      ) : null}

      <Dialog
        open={needBox !== null}
        onOpenChange={(o) => {
          if (!o) setNeedBox(null);
        }}
      >
        <DialogContent data-testid="bank-statement-account">
          <DialogHeader>
            <DialogTitle>{t("office.bank.upload.pick_title")}</DialogTitle>
            <DialogDescription>
              {activeBoxes.length > 0 || boxes.isLoading
                ? t("office.bank.upload.pick_description")
                : t("office.bank.upload.pick_none")}
            </DialogDescription>
          </DialogHeader>
          {activeBoxes.length > 0 ? (
            <Select value={box} onValueChange={setBox}>
              <SelectTrigger aria-label={t("office.bank.upload.pick_label")}>
                <SelectValue placeholder={t("office.bank.upload.pick_label")} />
              </SelectTrigger>
              <SelectContent>
                {activeBoxes.map((b) => (
                  <SelectItem key={b.uuid} value={b.uuid}>
                    {b.name}
                    {b.bank_id
                      ? ` · ${t(`office.bank.banks.${b.bank_id}`)}`
                      : ""}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          ) : null}
          {addFor ? (
            <p className="text-text-2 text-sm">
              {addFor.s?.bank_id
                ? t("office.bank.upload.add_hint", {
                    bank: t(`office.bank.banks.${addFor.s.bank_id}`),
                  })
                : t("office.bank.upload.add_hint_plain")}{" "}
              <Button
                variant="link"
                className="h-auto p-0"
                onClick={() => {
                  setNeedBox(null);
                  setAddOpen(true);
                }}
              >
                {t("office.bank.upload.add_button")}
              </Button>
            </p>
          ) : null}
          <DialogFooter>
            <Button variant="outline" onClick={() => setNeedBox(null)}>
              {t("common.cancel")}
            </Button>
            <Button
              disabled={!box || busy}
              onClick={() => {
                const f = needBox;
                setNeedBox(null);
                if (f) void open(f, box);
              }}
            >
              {t("office.bank.upload.pick_continue")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={addOpen && addFor !== null}
        onOpenChange={(o) => {
          if (!o) {
            setAddOpen(false);
            setAddFor(null);
          }
        }}
      >
        <DialogContent
          className="max-w-2xl"
          data-testid="bank-statement-add-account"
        >
          <DialogHeader>
            <DialogTitle>{t("office.bank.upload.add_title")}</DialogTitle>
            <DialogDescription>
              {addFor?.s
                ? t("office.bank.upload.add_description")
                : t("office.bank.upload.add_description_plain")}
            </DialogDescription>
          </DialogHeader>
          {addFor ? (
            <AccountForm
              key={addFor.file.name + addFor.file.lastModified}
              engagement={engagement}
              initial={draftOfSuggestion(addFor.s)}
              className="grid gap-3 sm:grid-cols-2"
              onDone={(saved) => void accountAdded(saved)}
              onCancel={() => {
                setAddOpen(false);
                setAddFor(null);
              }}
            />
          ) : null}
        </DialogContent>
      </Dialog>
    </>
  );
}
