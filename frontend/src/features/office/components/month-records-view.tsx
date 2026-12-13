"use client";

import {
  Check,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  CircleAlert,
  Flag,
  Layers,
  ListFilter,
  Loader2,
  Replace,
  X,
} from "lucide-react";
import Link from "next/link";
import {
  Fragment,
  useCallback,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
  type MouseEvent,
  type ReactNode,
} from "react";
import { toast } from "sonner";

import { EmptyState } from "@/components/common/empty-state";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { permissions } from "@/config/permissions";
import { useIsMobile } from "@/hooks/use-mobile";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { cn } from "@/lib/utils";
import { useDialogs } from "@/providers/dialog-provider";
import { useLocale } from "@/providers/locale-provider";

import {
  useMonthRecordActions,
  type ActionResult,
} from "../hooks/use-month-records";
import { formatAmount } from "../lib/decimal";
import {
  dateText,
  type PreviewEntry,
  type PreviewKind,
} from "../lib/luca-preview";
import { actionErrorText } from "../lib/action-errors";
import {
  blocking,
  canApprove,
  codeEditable,
  filterRecords,
  flagEntity,
  lowConfidence,
  needsAttention,
  rangeKeys,
  type MonthRecord,
  type RecordFilter,
} from "../lib/month-records";
import { editRows, entryMap, voucherState } from "../lib/month-unified";
import { relatedHref } from "../lib/related-href";
import { BankTransactionMatchingPanel } from "./bank-transaction-matching";
import { ExpenseQuickView } from "./expense-quick-view";
import { InvoiceQuickView } from "./invoice-quick-view";
import {
  DocumentThumb,
  DocumentViewer,
  MissingDocument,
  recordDocument,
} from "./month-record-document";
import {
  Amount,
  CodeBadge,
  reasonLabel,
  RecordStatusBadge,
  severityClass,
  warningLabel,
  warningShort,
} from "./month-record-parts";
import { MonthEditGrid } from "./month-edit-grid";
import { UnreadableActions } from "./month-record-unreadable";
import { RecordVoucher } from "./month-record-voucher";
import { MonthStackEditor } from "./month-stack-editor";
import { CodePicker } from "./review-code-picker";
import { ZReportQuickView } from "./zreport-quick-view";

/** Ekranda bir kerede çizilen satır ("Daha fazla" ile artar). */
const ROW_PAGE = 300;

/** Satırın rengi: engelleyen kırmızı, uyarılı sarı; aktarılan soluk. */
function rowTone(r: MonthRecord) {
  if (r.status === "transferred")
    return "border-l-transparent text-muted-foreground [&_.font-medium]:font-normal";
  if (blocking(r)) return "bg-danger-tint/50 border-l-status-blocking";
  // Bilgi düzeyindeki uyarı satırda yazar ama satırı boyamaz.
  if (r.warnings.some((w) => w.severity !== "info") || r.flag)
    return "bg-warn-tint/50 border-l-status-warning";
  return "border-l-transparent";
}

/**
 * Hesap kodu hücresi (#1167 UX): kod doğrudan satırda girilir. Tıklayınca
 * (ya da satırda C) seçici açılır: önerilen kod, son kullanılanlar ve
 * türün hesapları hazır; yazınca planda arar, Enter kaydeder, Tab kaydedip
 * sıradaki kaydın koduna geçer. Kodu olmayan kayıtta kutu "Kod seç" der.
 */
function CodeCell({
  r,
  engagement,
  editable,
  open,
  onOpenChange,
  onPick,
  onNext,
}: {
  r: MonthRecord;
  engagement: string;
  editable: boolean;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onPick: (r: MonthRecord, code: string, name?: string) => void;
  /** Tab: sıradaki kaydın kodu. */
  onNext: () => void;
}) {
  const { t } = useLocale();
  const missing = !r.code && r.codeOrigin !== "setting";
  const body = (
    <span className="flex min-w-0 flex-col items-start">
      <span className="flex items-center gap-1.5">
        {r.code ? (
          <span className="font-mono text-xs" data-testid="month-record-code">
            {r.code}
          </span>
        ) : missing ? (
          <span className="text-status-warning text-xs">
            {editable
              ? t("office.month_records.pick_code")
              : t("office.month_records.no_code")}
          </span>
        ) : null}
        {r.codeCount > 1 ? (
          <span className="text-muted-foreground text-[10px]">
            {t("office.month_records.more_codes", { count: r.codeCount - 1 })}
          </span>
        ) : null}
        <CodeBadge r={r} />
      </span>
      {r.codeName ? (
        <span className="text-muted-foreground max-w-full truncate text-[11px]">
          {r.codeName}
        </span>
      ) : null}
    </span>
  );
  if (!editable) return body;
  return (
    <CodePicker
      engagement={engagement}
      current={r.code}
      kind={r.kind}
      open={open}
      onOpenChange={onOpenChange}
      onPick={(code, name) => {
        onOpenChange(false);
        if (code !== r.code) onPick(r, code, name);
      }}
      onTab={onNext}
    >
      <Button
        type="button"
        variant="ghost"
        className={cn(
          "group h-auto w-full max-w-full justify-between gap-1 rounded-md border px-1.5 py-1 text-left font-normal",
          missing
            ? "border-status-warning/50 hover:border-status-warning border-dashed"
            : "hover:border-line hover:bg-surface-2 border-transparent",
          open && "border-brand bg-surface-2",
        )}
        onClick={(e) => {
          e.stopPropagation();
          onOpenChange(true);
        }}
        data-testid="month-record-code-edit"
      >
        {body}
        <span className="sr-only">{t("office.month_records.edit_code")}</span>
        <ChevronDown
          className="text-muted-foreground size-3.5 shrink-0 opacity-40 group-hover:opacity-100 group-focus-visible:opacity-100"
          aria-hidden
        />
      </Button>
    </CodePicker>
  );
}

/**
 * Satırdaki uyarı (#1167 UX): ilk uyarının kısa adı ve "+N"; bütün
 * uyarıların tam metni ipucunda (yan panelde de).
 */
function WarningCell({ r }: { r: MonthRecord }) {
  const { t, locale } = useLocale();
  const first = r.warnings[0];
  const more = r.warnings.length - 1 + (first && r.flag ? 1 : 0);
  const full = [
    ...(r.flag ? [t("office.month_records.flagged")] : []),
    ...r.warnings.map((w) => warningLabel(t, w, locale, r.kind)),
  ];
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span
          className={cn(
            "inline-flex max-w-full min-w-0 items-center gap-1 text-xs",
            first ? severityClass(first) : "text-status-warning",
          )}
          tabIndex={0}
          aria-label={full.join(". ")}
          data-testid="month-record-warning"
          data-codes={r.warnings
            .map((w) => (w.kind === "issue" ? w.issue.code : w.code))
            .join(" ")}
        >
          {first ? (
            <CircleAlert className="size-3.5 shrink-0" aria-hidden />
          ) : (
            <Flag className="size-3.5 shrink-0" aria-hidden />
          )}
          <span className="truncate" data-testid="month-record-warning-short">
            {first
              ? warningShort(t, first)
              : t("office.month_records.short.REVIEW_FLAGGED")}
          </span>
          {more > 0 ? (
            <span
              className="bg-surface-3 text-text-2 shrink-0 rounded px-1 text-[10px] font-medium tabular-nums"
              data-testid="month-record-warning-more"
            >
              {t("office.month_records.more_short", { count: more })}
            </span>
          ) : null}
        </span>
      </TooltipTrigger>
      <TooltipContent side="left" className="max-w-sm">
        <ul className="space-y-0.5" data-testid="month-record-warning-full">
          {full.map((x, i) => (
            <li key={i}>{x}</li>
          ))}
        </ul>
      </TooltipContent>
    </Tooltip>
  );
}

/** Kaydın tam görünümü: belge, kod, uyarılar, satırlar, onay, gezinme. */
function RecordSheet({
  engagement,
  record,
  entry,
  index,
  count,
  canEditCode,
  canApproveAny,
  canFlag,
  busy,
  onMove,
  onApprove,
  onCode,
  onFlag,
  onClose,
}: {
  engagement: string;
  record: MonthRecord | null;
  entry: PreviewEntry | null;
  index: number;
  count: number;
  canEditCode: (r: MonthRecord) => boolean;
  canApproveAny: boolean;
  canFlag: boolean;
  busy: boolean;
  onMove: (step: number) => void;
  onApprove: (r: MonthRecord) => void;
  onCode: (r: MonthRecord, code: string, name?: string) => void;
  onFlag: (r: MonthRecord) => void;
  onClose: () => void;
}) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const [picking, setPicking] = useState(false);
  const r = record;
  const doc = r ? recordDocument(r) : null;
  const draftHref =
    r?.draft &&
    relatedHref(slug, engagement, {
      kind: "journal_draft",
      uuid: r.draft.uuid,
      label: "",
    });
  const onKey = (e: KeyboardEvent) => {
    if (e.target instanceof HTMLInputElement) return;
    if (e.key === "ArrowDown" || e.key === "j") {
      e.preventDefault();
      onMove(1);
    } else if (e.key === "ArrowUp" || e.key === "k") {
      e.preventDefault();
      onMove(-1);
    }
  };
  return (
    <Sheet open={!!r} onOpenChange={(o) => (o ? null : onClose())}>
      <SheetContent
        side="right"
        className="w-full overflow-y-auto sm:max-w-3xl"
        onKeyDown={onKey}
        data-testid="month-record-sheet"
      >
        {r ? (
          <div className="space-y-4">
            <SheetHeader className="pr-8">
              <SheetTitle className="flex flex-wrap items-center gap-2">
                <span>{t(`office.month.kind_short.${r.kind}`)}</span>
                <span
                  className={cn(
                    "text-base",
                    r.source !== "bank_transaction" && "font-mono",
                  )}
                >
                  {r.number || "—"}
                </span>
                <RecordStatusBadge status={r.status} />
              </SheetTitle>
              <SheetDescription className="flex flex-wrap gap-x-3">
                <span>{dateText(r.date ?? undefined, locale) || "—"}</span>
                <span>{r.party || "—"}</span>
                {r.description ? <span>{r.description}</span> : null}
                <Amount r={r} />
              </SheetDescription>
            </SheetHeader>

            <div className="flex flex-wrap items-center gap-2">
              <Button
                type="button"
                size="sm"
                variant="outline"
                disabled={index <= 0}
                onClick={() => onMove(-1)}
                data-testid="month-record-prev"
              >
                <ChevronLeft className="size-4" aria-hidden />
                {t("office.month_records.prev")}
              </Button>
              <span className="text-muted-foreground text-xs tabular-nums">
                {index + 1} / {count}
              </span>
              <Button
                type="button"
                size="sm"
                variant="outline"
                disabled={index >= count - 1}
                onClick={() => onMove(1)}
                data-testid="month-record-next"
              >
                {t("office.month_records.next")}
                <ChevronRight className="size-4" aria-hidden />
              </Button>
              <div className="ml-auto flex flex-wrap gap-2">
                {canFlag && flagEntity(r) ? (
                  <Button
                    type="button"
                    size="sm"
                    variant={r.flag ? "secondary" : "ghost"}
                    disabled={busy}
                    onClick={() => onFlag(r)}
                    aria-pressed={!!r.flag}
                    data-testid="month-record-flag"
                  >
                    <Flag className="size-4" aria-hidden />
                    {r.flag
                      ? t("office.month_records.unflag")
                      : t("office.month_records.flag")}
                  </Button>
                ) : null}
                {canApproveAny && canApprove(r) ? (
                  <Button
                    type="button"
                    size="sm"
                    disabled={busy}
                    onClick={() => onApprove(r)}
                    data-testid="month-record-approve"
                  >
                    {busy ? (
                      <Loader2 className="size-4 animate-spin" />
                    ) : (
                      <Check className="size-4" />
                    )}
                    {t("office.month_records.approve_one")}
                  </Button>
                ) : null}
              </div>
            </div>

            <section
              className="border-line space-y-1 rounded-lg border p-3"
              data-testid="month-record-code-section"
            >
              <div className="flex flex-wrap items-center gap-2">
                <h3 className="text-sm font-semibold">
                  {t("office.month_records.code_title")}
                </h3>
                {canEditCode(r) ? (
                  <CodePicker
                    engagement={engagement}
                    current={r.code}
                    open={picking}
                    onOpenChange={setPicking}
                    onPick={(code, name) => {
                      setPicking(false);
                      onCode(r, code, name);
                    }}
                  >
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      className="ml-auto h-7 text-xs"
                      onClick={() => setPicking(true)}
                      data-testid="month-record-change-code"
                    >
                      <Replace className="size-3.5" aria-hidden />
                      {t("office.month_records.change_code")}
                    </Button>
                  </CodePicker>
                ) : null}
              </div>
              <div className="flex flex-wrap items-center gap-2 text-sm">
                {r.code ? (
                  <span className="font-mono">{r.code}</span>
                ) : (
                  <span className="text-status-warning">
                    {t("office.month_records.no_code")}
                  </span>
                )}
                {r.codeName ? <span>{r.codeName}</span> : null}
                <CodeBadge r={r} />
              </div>
              {reasonLabel(t, r) ? (
                <p
                  className="text-muted-foreground text-xs"
                  data-testid="month-record-reason"
                >
                  {t("office.month_records.reason", {
                    reason: reasonLabel(t, r),
                  })}
                </p>
              ) : null}
              {r.codeOrigin === "setting" ? (
                <p className="text-muted-foreground text-xs">
                  {t("office.month_records.setting_hint")}
                </p>
              ) : null}
            </section>

            {r.warnings.length || r.flag ? (
              <section className="space-y-1">
                <h3 className="text-sm font-semibold">
                  {t("office.month_records.warnings_title")}
                </h3>
                <ul className="space-y-1" data-testid="month-record-warnings">
                  {r.flag ? (
                    <li className="text-status-warning flex gap-1.5 text-sm">
                      <Flag className="mt-0.5 size-4 shrink-0" aria-hidden />
                      {t("office.month_records.flagged")}
                    </li>
                  ) : null}
                  {r.warnings.map((w) => (
                    <li
                      key={w.key}
                      className={cn("flex gap-1.5 text-sm", severityClass(w))}
                    >
                      <CircleAlert
                        className="mt-0.5 size-4 shrink-0"
                        aria-hidden
                      />
                      <span>{warningLabel(t, w, locale, r.kind)}</span>
                    </li>
                  ))}
                </ul>
              </section>
            ) : null}

            {doc ? (
              <section className="space-y-1">
                <h3 className="text-sm font-semibold">
                  {t("office.month_records.document")}
                </h3>
                <DocumentViewer
                  key={r.uuid}
                  engagement={engagement}
                  doc={doc}
                  origin={r.origin}
                />
              </section>
            ) : r.source === "expense" || r.source === "retail_sale" ? (
              <section className="space-y-1">
                <h3 className="text-sm font-semibold">
                  {t("office.month_records.document")}
                </h3>
                <MissingDocument origin={r.origin} />
              </section>
            ) : null}

            {entry ? (
              <section className="space-y-1">
                <h3 className="flex items-center gap-2 text-sm font-semibold">
                  {t("office.month_records.lines", { no: entry.entry_no })}
                  {draftHref ? (
                    <Link
                      href={draftHref}
                      className="text-brand-text text-xs font-normal hover:underline"
                    >
                      {t("office.month.open_in_journals")}
                    </Link>
                  ) : null}
                </h3>
                <ul
                  className="divide-line border-line divide-y rounded-md border text-xs"
                  data-testid="month-record-lines"
                >
                  {entry.lines.map((l) => (
                    <li
                      key={l.line_no}
                      className={cn(
                        "flex items-center gap-2 px-2 py-1.5",
                        l.role === "vat" && "bg-surface-2",
                      )}
                    >
                      <span className="w-24 shrink-0 font-mono">
                        {l.account}
                      </span>
                      <span
                        className="min-w-0 flex-1 truncate"
                        title={l.account_name}
                      >
                        {l.account_name ?? l.description}
                        {l.role === "vat" && l.vat_rate ? (
                          <span className="text-muted-foreground ml-1">
                            {t("office.month_records.vat_rate", {
                              rate: Number(l.vat_rate),
                            })}
                          </span>
                        ) : null}
                      </span>
                      <span className="w-24 text-right tabular-nums">
                        {l.debit && l.debit !== "0"
                          ? formatAmount(l.debit)
                          : ""}
                      </span>
                      <span className="w-24 text-right tabular-nums">
                        {l.credit && l.credit !== "0"
                          ? formatAmount(l.credit)
                          : ""}
                      </span>
                    </li>
                  ))}
                </ul>
              </section>
            ) : null}

            <section className="space-y-1">
              <h3 className="text-sm font-semibold">
                {t("office.month_records.record")}
              </h3>
              <RecordDetail key={r.key} engagement={engagement} r={r} />
            </section>
          </div>
        ) : null}
      </SheetContent>
    </Sheet>
  );
}

/** Kaydın kendi görünümü (mevcut hızlı görünümler). */
function RecordDetail({
  engagement,
  r,
}: {
  engagement: string;
  r: MonthRecord;
}) {
  const { t } = useLocale();
  switch (r.source) {
    case "invoice":
      return <InvoiceQuickView engagement={engagement} invoice={r.uuid} />;
    case "expense":
      return <ExpenseQuickView engagement={engagement} expense={r.uuid} />;
    case "retail_sale":
      return <ZReportQuickView engagement={engagement} sale={r.uuid} />;
    case "receipt_capture":
      return <UnreadableActions engagement={engagement} record={r} />;
    case "bank_transaction":
      return (
        <BankTransactionMatchingPanel
          engagement={engagement}
          transaction={r.uuid}
        />
      );
    default:
      return (
        <p className="text-muted-foreground text-xs">
          {t("office.month_records.no_source")}
        </p>
      );
  }
}

export type MonthRecordsViewProps = {
  engagement: string;
  period: string;
  kind: PreviewKind | "";
  attention: boolean;
  /** "Dikkat isteyenler" süzgecini aç / kapat (adres parametresi). */
  onAttention: (on: boolean) => void;
  filter: Exclude<RecordFilter, "" | "attention"> | "";
  onFilter: (f: Exclude<RecordFilter, "" | "attention"> | "") => void;
  records: readonly MonthRecord[];
  entries: readonly PreviewEntry[];
  loading: boolean;
  sendBar: (kinds: readonly PreviewKind[]) => ReactNode;
  /** Liste ya da düzenleme modu (elektronik tablo). */
  mode?: "list" | "edit";
  /** Liste | Düzenle seçimi (araç satırının sağında). */
  viewToggle?: ReactNode;
};

/**
 * Ayın kayıtları (#1167): türlerine göre kaynak kayıtlar, fişe dönmemiş
 * olanlar da; her satırda kod (güven / öneri rozeti), durum ve uyarı.
 * Hızlı inceleme: sekmedeki hepsini seç, Shift ile aralık; toplu "önerileri
 * onayla", "hesap kodunu değiştir", "incelemeye işaretle"; satırda kod
 * arama; ↑↓ gezinme, Boşluk seç, Enter aç, A onayla.
 */
export function MonthRecordsView({
  engagement,
  period,
  kind,
  attention,
  onAttention,
  filter,
  onFilter,
  records,
  entries,
  loading,
  sendBar,
  mode = "list",
  viewToggle,
}: MonthRecordsViewProps) {
  const { t, locale } = useLocale();
  // Düzenleme modu tablosu geniş ekran içindir (sütunlar ~1040 px); dar
  // ekranda liste gösterilir, üstünde kısa bir not.
  const narrow = useIsMobile();
  const gridMode = mode === "edit" && !narrow;
  const { permissions: perms } = useTenant();
  const { confirm } = useDialogs();
  const actions = useMonthRecordActions(engagement, period);
  const canApproveAny = perms.includes(permissions.tenant.journals.approve);
  const canEditCode = useCallback(
    (r: MonthRecord) => codeEditable(r, perms),
    [perms],
  );
  const canEditAnyCode =
    perms.includes(permissions.tenant.journals.write) ||
    perms.includes(permissions.tenant.receipts.write);
  const canFlag = perms.includes(permissions.tenant.warnings.write);

  const [search, setSearch] = useState("");
  const [selected, setSelected] = useState<ReadonlySet<string>>(new Set());
  const [active, setActive] = useState<string | null>(null);
  const [openKey, setOpenKey] = useState<string | null>(null);
  const [anchor, setAnchor] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [bulkPick, setBulkPick] = useState(false);
  /** Kod seçicisi açık satır (satırda doğrudan kod girişi). */
  const [codeOpen, setCodeOpen] = useState<string | null>(null);
  const [limit, setLimit] = useState(ROW_PAGE);
  /** "Seçilenleri aç": çoklu kayıt editöründe açılan kayıtlar. */
  const [stack, setStack] = useState<readonly string[] | null>(null);
  /** Satırında fişi açık kayıtlar. */
  const [expanded, setExpanded] = useState<ReadonlySet<string>>(new Set());
  const toggleExpanded = useCallback((key: string, on?: boolean) => {
    setExpanded((prev) => {
      const next = new Set(prev);
      if (on ?? !prev.has(key)) next.add(key);
      else next.delete(key);
      return next;
    });
  }, []);
  const listRef = useRef<HTMLDivElement>(null);

  const shown = useMemo(
    () =>
      filterRecords(records, {
        kind,
        filter: filter || (attention ? "attention" : ""),
        search,
      }).filter((r) => !attention || needsAttention(r)),
    [records, kind, filter, attention, search],
  );
  const visible = shown.slice(0, limit);
  // Süzgeç sayıları seçili türden (Tümü'de bütün kayıtlar): kartın
  // "N dikkat" sayısıyla aynı.
  const counts = useMemo(() => {
    const ofKind = kind ? records.filter((r) => r.kind === kind) : records;
    return {
      attention: ofKind.filter(needsAttention).length,
      low: ofKind.filter(lowConfidence).length,
      warnings: ofKind.filter((r) => r.warnings.length > 0 || !!r.flag).length,
    };
  }, [records, kind]);
  const picked = shown.filter((r) => selected.has(r.key));
  const openIndex = openKey ? shown.findIndex((r) => r.key === openKey) : -1;
  const openRecord = openIndex >= 0 ? shown[openIndex] : null;
  const entryOf = useMemo(() => entryMap(entries), [entries]);
  const gridRows = useMemo(
    () => (gridMode ? editRows(shown, entryOf) : []),
    [gridMode, shown, entryOf],
  );

  const report = useCallback(
    (res: ActionResult, ok: string) => {
      if (res.failed)
        toast.error(
          t("office.month_records.partial", {
            ok: res.done,
            failed: res.failed,
            reason: res.error
              ? actionErrorText(t, res.error)
              : res.reason || t("office.journals.action_error"),
          }),
        );
      else if (res.done) toast.success(ok);
    },
    [t],
  );

  const run = useCallback(async (fn: () => Promise<void>) => {
    setBusy(true);
    try {
      await fn();
    } finally {
      setBusy(false);
    }
  }, []);

  const approve = useCallback(
    async (list: readonly MonthRecord[], ask: boolean) => {
      const ok = list.filter(canApprove);
      if (!ok.length) {
        toast.info(t("office.month_records.approve_none"));
        return;
      }
      if (ask) {
        const yes = await confirm({
          title: t("office.month_records.approve_title", { count: ok.length }),
          description:
            list.length > ok.length
              ? t("office.month_records.approve_description", {
                  skipped: list.length - ok.length,
                })
              : t("office.month_records.approve_description_all"),
          confirmLabel: t("office.month_records.approve"),
        });
        if (!yes) return;
      }
      await run(async () => {
        const res = await actions.approve(ok);
        report(res, t("office.month_records.approved", { count: res.done }));
        setSelected(new Set());
      });
    },
    [actions, confirm, report, run, t],
  );

  const setCode = useCallback(
    async (list: readonly MonthRecord[], code: string, name?: string) => {
      const ok = list.filter(canEditCode);
      if (!ok.length) {
        toast.info(t("office.month_records.code_none"));
        return;
      }
      await run(async () => {
        const res = await actions.setCode(ok, code, name);
        report(
          res,
          t("office.month_records.code_changed", { count: res.done, code }),
        );
      });
    },
    [actions, canEditCode, report, run, t],
  );

  const flag = useCallback(
    async (list: readonly MonthRecord[]) => {
      const flaggable = list.filter((r) => flagEntity(r) !== null);
      if (!flaggable.length) return;
      const on = flaggable.some((r) => !r.flag);
      await run(async () => {
        const res = await actions.flag(flaggable, on);
        report(
          res,
          on
            ? t("office.month_records.flagged_done", { count: res.done })
            : t("office.month_records.unflagged_done", { count: res.done }),
        );
      });
    },
    [actions, report, run, t],
  );

  const toggle = (r: MonthRecord, shift: boolean) => {
    setSelected((prev) => {
      const next = new Set(prev);
      if (shift && anchor) {
        const on = !prev.has(r.key);
        for (const k of rangeKeys(shown, anchor, r.key))
          if (on) next.add(k);
          else next.delete(k);
      } else if (next.has(r.key)) next.delete(r.key);
      else next.add(r.key);
      return next;
    });
    setAnchor(r.key);
    setActive(r.key);
  };

  const allOn = shown.length > 0 && picked.length === shown.length;
  const someOn = picked.length > 0 && !allOn;
  const toggleAll = () =>
    setSelected(allOn ? new Set() : new Set(shown.map((r) => r.key)));

  const focusRow = (key: string) => {
    setActive(key);
    const el = listRef.current?.querySelector<HTMLElement>(
      `[data-record="${CSS.escape(key)}"]`,
    );
    el?.focus();
    el?.scrollIntoView({ block: "nearest" });
  };

  const onListKey = (e: KeyboardEvent<HTMLDivElement>) => {
    const target = e.target as HTMLElement;
    if (target.closest("input, [role=dialog], [cmdk-root]")) return;
    if (e.metaKey || e.ctrlKey || e.altKey) return;
    const i = active ? shown.findIndex((r) => r.key === active) : -1;
    const cur = i >= 0 ? shown[i] : null;
    switch (e.key) {
      case "ArrowDown":
      case "j": {
        e.preventDefault();
        const n = shown[Math.min(shown.length - 1, i + 1)];
        if (n) focusRow(n.key);
        if (i + 1 >= limit) setLimit((x) => x + ROW_PAGE);
        return;
      }
      case "ArrowUp":
      case "k": {
        e.preventDefault();
        const n = shown[Math.max(0, i - 1)];
        if (n) focusRow(n.key);
        return;
      }
      case "ArrowRight":
      case "ArrowLeft":
        if (!cur || target.closest("button:not([data-record-open])")) return;
        e.preventDefault();
        toggleExpanded(cur.key, e.key === "ArrowRight");
        return;
      case " ":
        if (!cur || target.closest("button[role=checkbox]")) return;
        e.preventDefault();
        toggle(cur, e.shiftKey);
        return;
      case "Enter":
        if (!cur || target.closest("button:not([data-record-open])")) return;
        e.preventDefault();
        setOpenKey(cur.key);
        return;
      case "c":
      case "C":
        if (!cur || !canEditCode(cur) || (busy && selected.has(cur.key)))
          return;
        e.preventDefault();
        setCodeOpen(cur.key);
        return;
      case "a":
      case "A":
        if (!canApproveAny) return;
        e.preventDefault();
        if (picked.length) void approve(picked, true);
        else if (cur) void approve([cur], false);
        return;
    }
  };

  const move = (step: number) => {
    const n = shown[openIndex + step];
    if (n) {
      setOpenKey(n.key);
      setActive(n.key);
    }
  };

  // Seçimin tamamı açılır (yüzlerce kayıt): editör sayfa sayfa gösterir.
  const openStack = () => setStack(picked.map((r) => r.key));

  const sendKinds = useMemo(() => {
    const ks = new Set<PreviewKind>();
    for (const r of picked) ks.add(r.kind);
    if (!ks.size && kind) ks.add(kind);
    return [...ks];
  }, [picked, kind]);

  return (
    <div className="space-y-2" data-testid="month-records">
      {/* Listenin araçları: arama, dikkat süzgeci, ek süzgeçler ve görünüm. */}
      <div className="flex flex-wrap items-center gap-2">
        <Input
          type="search"
          className="h-8 w-64 text-xs max-md:w-full"
          placeholder={t("office.month_records.search")}
          aria-label={t("office.month_records.search")}
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          data-testid="month-records-search"
        />
        <div
          role="group"
          aria-label={t("office.month_records.filters_label")}
          className="flex flex-wrap items-center gap-1"
        >
          <Button
            type="button"
            size="sm"
            variant={attention ? "secondary" : "ghost"}
            className={cn(
              "h-8 px-2 text-xs",
              attention && "bg-warn-tint text-warn hover:bg-warn-tint",
            )}
            aria-pressed={attention}
            onClick={() => onAttention(!attention)}
            data-testid="month-attention-filter"
            data-count={counts.attention}
          >
            <CircleAlert className="size-3.5" aria-hidden />
            {t("office.month_records.attention_filter")}
            <span className="tabular-nums">{counts.attention}</span>
          </Button>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button
                type="button"
                size="sm"
                variant={filter ? "secondary" : "ghost"}
                className="h-8 px-2 text-xs"
                data-testid="month-records-filters"
              >
                <ListFilter className="size-3.5" aria-hidden />
                {filter
                  ? t(`office.month_records.filter_${filter}`)
                  : t("office.month_records.filters_more")}
                <ChevronDown className="size-3" aria-hidden />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="start" className="w-56">
              {(["low", "warnings"] as const).map((f) => (
                <DropdownMenuCheckboxItem
                  key={f}
                  checked={filter === f}
                  onCheckedChange={(on) => onFilter(on ? f : "")}
                  aria-pressed={filter === f}
                  data-testid={`month-records-filter-${f}`}
                  data-count={counts[f]}
                >
                  <span className="flex-1">
                    {t(`office.month_records.filter_${f}`)}
                  </span>
                  <span className="text-muted-foreground tabular-nums">
                    {counts[f]}
                  </span>
                </DropdownMenuCheckboxItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
        {/* Sayı yalnız süzülünce görünür (sekmede zaten yazıyor). */}
        <span
          className={cn(
            "text-muted-foreground text-xs",
            !(search || attention || filter) && "sr-only",
          )}
          data-testid="month-records-shown"
          data-shown={shown.length}
          role="status"
        >
          {t("office.month_records.shown", {
            shown: shown.length,
            total: kind
              ? records.filter((r) => r.kind === kind).length
              : records.length,
          })}
        </span>
        {viewToggle ? <div className="ml-auto">{viewToggle}</div> : null}
      </div>

      {mode === "edit" && narrow ? (
        <p
          className="border-line bg-surface-2 text-text-2 rounded-lg border px-3 py-2 text-sm"
          role="status"
          data-testid="month-edit-narrow"
        >
          {t("office.month_unified.edit_narrow")}
        </p>
      ) : null}

      {loading && !records.length ? null : !shown.length ? (
        <EmptyState
          className="border-line rounded-lg border"
          title={
            attention || filter
              ? t("office.month_records.none_filtered")
              : t("office.month_records.none")
          }
        />
      ) : gridMode ? (
        <MonthEditGrid
          engagement={engagement}
          rows={gridRows}
          selected={selected}
          busy={busy}
          onToggle={toggle}
          allSelected={allOn ? true : someOn ? "indeterminate" : false}
          onToggleAll={toggleAll}
          onOpen={(r) => setOpenKey(r.key)}
          onRecordCode={(r, code, name) => void setCode([r], code, name)}
        />
      ) : (
        <div
          ref={listRef}
          className="border-line overflow-hidden rounded-lg border"
          onKeyDown={onListKey}
        >
          <div
            role="grid"
            aria-label={t("office.month_records.list_label")}
            aria-rowcount={shown.length + 1}
            aria-multiselectable
            className="text-sm"
            data-testid="month-records-list"
          >
            <div
              role="row"
              className="border-line bg-surface-2 text-muted-foreground grid grid-cols-[3.25rem_5.5rem_minmax(12rem,1fr)_6.5rem_minmax(8.5rem,11rem)_6.5rem_minmax(0,11rem)] items-center gap-2 border-b px-2 py-1.5 text-xs max-lg:hidden"
            >
              <span role="columnheader" className="flex items-center">
                <Checkbox
                  checked={allOn ? true : someOn ? "indeterminate" : false}
                  onCheckedChange={toggleAll}
                  aria-label={t("office.month_records.select_all", {
                    count: shown.length,
                  })}
                  data-testid="month-records-select-all"
                />
              </span>
              <span role="columnheader">
                {t("office.month_records.col_date")}
              </span>
              <span role="columnheader">
                {t("office.month_records.col_record")}
              </span>
              <span role="columnheader" className="text-right">
                {t("office.month_records.col_amount")}
              </span>
              <span role="columnheader">
                {t("office.month_records.col_code")}
              </span>
              <span role="columnheader">
                {t("office.month_records.col_status")}
              </span>
              <span role="columnheader">
                {t("office.month_records.col_warnings")}
              </span>
            </div>
            <div className="divide-line divide-y">
              {visible.map((r, i) => {
                const on = selected.has(r.key);
                const open = expanded.has(r.key);
                const entry = entryOf(r);
                const vs = voucherState(r, entry);
                return (
                  <Fragment key={r.key}>
                    <div
                      role="row"
                      aria-rowindex={i + 2}
                      aria-selected={on}
                      tabIndex={
                        active === r.key || (!active && i === 0) ? 0 : -1
                      }
                      onFocus={() => setActive(r.key)}
                      onClick={(e: MouseEvent) => {
                        // Satırın açılır pencereleri (kod seçici) React
                        // ağacında satırın içinde ama DOM'da dışında:
                        // oradaki tıklama paneli açmaz.
                        if (!e.currentTarget.contains(e.target as Node)) return;
                        if (
                          (e.target as HTMLElement).closest(
                            "button, a, [role=checkbox]",
                          )
                        )
                          return;
                        if (e.shiftKey) toggle(r, true);
                        else setOpenKey(r.key);
                      }}
                      className={cn(
                        "grid cursor-pointer grid-cols-[3.25rem_5.5rem_minmax(12rem,1fr)_6.5rem_minmax(8.5rem,11rem)_6.5rem_minmax(0,11rem)] items-center gap-2 border-l-4 px-2 py-1.5 outline-none max-lg:grid-cols-[3.25rem_minmax(0,1fr)_auto] max-lg:gap-y-1",
                        rowTone(r),
                        on && "bg-brand-tint/40",
                        "hover:bg-surface-2/70 focus-visible:ring-ring focus-visible:ring-2 focus-visible:ring-inset",
                      )}
                      data-testid="month-record"
                      data-record={r.key}
                      data-kind={r.kind}
                      data-status={r.status}
                      data-code={r.code}
                      data-warnings={r.warnings.length}
                      data-voucher={vs}
                      data-expanded={open || undefined}
                    >
                      <span
                        role="gridcell"
                        className="flex items-center gap-0.5"
                      >
                        <Button
                          type="button"
                          variant="ghost"
                          size="icon"
                          className="text-muted-foreground hover:text-foreground -ml-1 size-6"
                          aria-expanded={open}
                          aria-label={
                            open
                              ? t("office.month_unified.collapse")
                              : t("office.month_unified.expand")
                          }
                          tabIndex={-1}
                          onClick={(e) => {
                            e.stopPropagation();
                            toggleExpanded(r.key);
                          }}
                          data-testid="month-record-expand"
                        >
                          <ChevronDown
                            className={cn(
                              "size-4 transition-transform",
                              !open && "-rotate-90",
                            )}
                            aria-hidden
                          />
                        </Button>
                        <Checkbox
                          checked={on}
                          onClick={(e) => {
                            e.preventDefault();
                            toggle(r, e.shiftKey);
                          }}
                          aria-label={t("office.month_records.select_one", {
                            record: r.number || r.party || r.key,
                          })}
                          data-testid="month-record-select"
                        />
                      </span>
                      <span
                        role="gridcell"
                        className="text-muted-foreground text-xs tabular-nums max-lg:hidden"
                      >
                        {dateText(r.date ?? undefined, locale)}
                      </span>
                      <span
                        role="gridcell"
                        className="flex min-w-0 items-center gap-2"
                      >
                        {recordDocument(r) ? (
                          <DocumentThumb
                            engagement={engagement}
                            doc={recordDocument(r)!}
                          />
                        ) : null}
                        <span className="flex min-w-0 flex-col">
                          <span className="flex min-w-0 items-center gap-1.5">
                            {!kind ? (
                              <span className="text-muted-foreground shrink-0 text-[11px]">
                                {t(`office.month.kind_short.${r.kind}`)}
                              </span>
                            ) : null}
                            <span className="truncate font-medium">
                              {r.party ||
                                r.description ||
                                (r.status === "unreadable"
                                  ? t("office.month_unified.unreadable_title")
                                  : "—")}
                            </span>
                          </span>
                          <span className="text-muted-foreground truncate text-xs">
                            <span className="lg:hidden">
                              {dateText(r.date ?? undefined, locale)} ·{" "}
                            </span>
                            {r.number}
                            {r.party && r.description
                              ? ` · ${r.description}`
                              : ""}
                          </span>
                        </span>
                      </span>
                      <span
                        role="gridcell"
                        className="text-right text-sm font-medium"
                      >
                        <Amount r={r} />
                      </span>
                      <span
                        role="gridcell"
                        className="min-w-0 max-lg:col-start-2"
                      >
                        <CodeCell
                          r={r}
                          engagement={engagement}
                          editable={canEditCode(r) && !(busy && on)}
                          open={codeOpen === r.key}
                          onOpenChange={(o) => {
                            setCodeOpen(o ? r.key : null);
                            if (!o) setActive(r.key);
                          }}
                          onPick={(rec, code, name) =>
                            void setCode([rec], code, name)
                          }
                          onNext={() => {
                            const next = shown
                              .slice(i + 1)
                              .find((x) => canEditCode(x));
                            setCodeOpen(next?.key ?? null);
                            if (next) setActive(next.key);
                          }}
                        />
                      </span>
                      <span
                        role="gridcell"
                        className="flex flex-col items-start gap-0.5 max-lg:items-end"
                      >
                        <RecordStatusBadge status={r.status} />
                        {vs === "none" ? (
                          <span
                            className="text-muted-foreground text-[11px]"
                            data-testid="month-record-no-voucher"
                          >
                            {t("office.month_unified.no_voucher_short")}
                          </span>
                        ) : null}
                      </span>
                      <span
                        role="gridcell"
                        className="min-w-0 max-lg:col-span-2 max-lg:col-start-2"
                      >
                        {r.warnings.length || r.flag ? (
                          <WarningCell r={r} />
                        ) : null}
                      </span>
                    </div>
                    {open ? (
                      <div
                        role="row"
                        className="bg-surface-2/40 border-l-4 border-l-transparent"
                        data-testid="month-record-panel"
                        data-record={r.key}
                      >
                        <div role="gridcell" aria-colspan={7}>
                          <RecordVoucher
                            engagement={engagement}
                            record={r}
                            entry={entry}
                            canEditCode={canEditCode(r)}
                            canApproveAny={canApproveAny}
                            busy={busy}
                            onApprove={(rec) => void approve([rec], false)}
                            onCode={(rec, code, name) =>
                              void setCode([rec], code, name)
                            }
                            onOpen={(rec) => setOpenKey(rec.key)}
                            onChanged={() => void actions.refresh()}
                          />
                        </div>
                      </div>
                    ) : null}
                  </Fragment>
                );
              })}
            </div>
          </div>
          {shown.length > limit ? (
            <Button
              type="button"
              variant="ghost"
              className="w-full rounded-none"
              onClick={() => setLimit((n) => n + ROW_PAGE)}
              data-testid="month-records-more"
            >
              {t("office.month_records.show_more", {
                count: shown.length - limit,
              })}
            </Button>
          ) : null}
          <div className="border-line bg-surface-2 text-muted-foreground border-t px-3 py-1.5 text-xs max-md:hidden">
            {t("office.month_unified.list_keys_hint")}
          </div>
        </div>
      )}

      {/* Seçim çubuğu: toplu eylemler ve Luca'ya aktar. */}
      {picked.length ? (
        <div
          role="region"
          aria-label={t("office.month.selection_bar")}
          className="border-line bg-background/95 supports-[backdrop-filter]:bg-background/80 sticky bottom-[calc(env(safe-area-inset-bottom)+0.75rem)] z-30 flex flex-wrap items-center gap-2 rounded-xl border px-3 py-2 shadow-lg backdrop-blur max-md:bottom-[calc(env(safe-area-inset-bottom)+4.5rem)]"
          data-testid="month-selection-bar"
        >
          <span className="text-sm font-medium" data-testid="month-selected">
            {t("office.month_records.selected", { count: picked.length })}
          </span>
          <div className="flex flex-wrap items-center gap-2">
            <Button
              type="button"
              size="sm"
              variant="outline"
              disabled={busy}
              onClick={openStack}
              data-testid="month-records-open-selected"
            >
              <Layers className="size-4" aria-hidden />
              <span className="max-sm:sr-only">
                {t("office.month_stack.open_selected")}
              </span>
            </Button>
            {canApproveAny ? (
              <Button
                type="button"
                size="sm"
                variant="outline"
                disabled={busy}
                onClick={() => void approve(picked, true)}
                data-testid="month-records-approve"
              >
                {busy ? (
                  <Loader2 className="size-4 animate-spin" />
                ) : (
                  <Check className="size-4" />
                )}
                <span className="max-sm:sr-only">
                  {t("office.month_records.approve")}
                </span>
              </Button>
            ) : null}
            {canEditAnyCode ? (
              <CodePicker
                engagement={engagement}
                open={bulkPick}
                onOpenChange={setBulkPick}
                onPick={(code, name) => {
                  setBulkPick(false);
                  void setCode(picked, code, name);
                }}
              >
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  disabled={busy}
                  onClick={() => setBulkPick(true)}
                  data-testid="month-records-change-code"
                >
                  <Replace className="size-4" aria-hidden />
                  <span className="max-sm:sr-only">
                    {t("office.month_records.change_code")}
                  </span>
                </Button>
              </CodePicker>
            ) : null}
            {canFlag ? (
              <Button
                type="button"
                size="sm"
                variant="ghost"
                disabled={busy}
                onClick={() => void flag(picked)}
                data-testid="month-records-flag"
              >
                <Flag className="size-4" aria-hidden />
                <span className="max-sm:sr-only">
                  {picked.every((r) => r.flag)
                    ? t("office.month_records.unflag")
                    : t("office.month_records.flag")}
                </span>
              </Button>
            ) : null}
            <Button
              type="button"
              size="sm"
              variant="ghost"
              onClick={() => setSelected(new Set())}
              data-testid="month-clear-selection"
            >
              <X className="size-4" aria-hidden />
              <span className="max-sm:sr-only">
                {t("office.month.clear_selection")}
              </span>
            </Button>
          </div>
          <div className="ml-auto flex flex-wrap items-center gap-2">
            {sendBar(sendKinds)}
          </div>
        </div>
      ) : null}

      {stack ? (
        <MonthStackEditor
          engagement={engagement}
          period={period}
          keys={stack}
          records={records}
          entries={entries}
          onClose={() => {
            setStack(null);
            setSelected(new Set());
          }}
        />
      ) : null}

      <RecordSheet
        engagement={engagement}
        record={openRecord}
        entry={entryOf(openRecord)}
        index={openIndex}
        count={shown.length}
        canEditCode={canEditCode}
        canApproveAny={canApproveAny}
        canFlag={canFlag}
        busy={busy}
        onMove={move}
        onApprove={(r) => void approve([r], false)}
        onCode={(r, code, name) => void setCode([r], code, name)}
        onFlag={(r) => void flag([r])}
        onClose={() => {
          const k = openKey;
          setOpenKey(null);
          if (k) requestAnimationFrame(() => focusRow(k));
        }}
      />
    </div>
  );
}
