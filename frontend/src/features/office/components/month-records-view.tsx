"use client";

import {
  ArrowDownLeft,
  ArrowUpRight,
  Check,
  ChevronLeft,
  ChevronRight,
  CircleAlert,
  Flag,
  Loader2,
  Pencil,
  Replace,
  X,
} from "lucide-react";
import Link from "next/link";
import {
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
import { StatusPill, type StatusTone } from "@/components/tables";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { permissions } from "@/config/permissions";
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
  issueLong,
  type PreviewEntry,
  type PreviewKind,
} from "../lib/luca-preview";
import {
  blocking,
  canApprove,
  canChangeCode,
  filterRecords,
  lowConfidence,
  needsAttention,
  rangeKeys,
  RECORD_FILTERS,
  type MonthRecord,
  type RecordFilter,
  type RecordStatus,
  type RecordWarning,
} from "../lib/month-records";
import { relatedHref } from "../lib/related-href";
import { BankTransactionMatchingPanel } from "./bank-transaction-matching";
import { ExpenseQuickView } from "./expense-quick-view";
import { InvoiceQuickView } from "./invoice-quick-view";
import { READ_CHECK_KEYS } from "./engagement-zreports-page";
import { DocumentThumb, DocumentViewer } from "./month-record-document";
import { resolveWarningMessage } from "./office-ui";
import { CodePicker } from "./review-code-picker";
import { ZReportQuickView } from "./zreport-quick-view";

type T = (key: string, params?: Record<string, string | number>) => string;

const STATUS_TONE: Record<RecordStatus, StatusTone> = {
  needs_code: "warn",
  suggested: "info",
  approved: "ok",
  transferred: "neutral",
};

/** Ekranda bir kerede çizilen satır ("Daha fazla" ile artar). */
const ROW_PAGE = 300;

/** Uyarının metni: veri uyarısı, kaydın kontrolü ya da fişin sorunu. */
export function warningLabel(t: T, w: RecordWarning, locale: string) {
  if (w.kind === "issue") return issueLong(t, w.issue, locale);
  const params = w.kind === "warning" ? w.params : {};
  const text = resolveWarningMessage(t, w.code, params);
  if (text) return text;
  const zKey = (READ_CHECK_KEYS as Record<string, string>)[w.code];
  for (const key of [
    ...(zKey ? [zKey] : []),
    `office.receipts.read_check.${w.code}`,
    `office.month_records.check.${w.code}`,
  ]) {
    const v = t(key);
    if (v !== key) return v;
  }
  return w.code;
}

function severityClass(w: RecordWarning | undefined) {
  if (!w) return "";
  return w.severity === "blocker"
    ? "text-status-blocking"
    : w.severity === "warning"
      ? "text-status-warning"
      : "text-muted-foreground";
}

/** Önerinin gerekçesi: kod ekranda çevrilir, yoksa saklanan metin. */
export function reasonLabel(t: T, r: MonthRecord) {
  if (r.reasonCode) {
    const key =
      r.source === "expense"
        ? `office.expenses.source_${r.reasonCode}`
        : r.source === "bank_transaction"
          ? `office.bank.posting.reason_${r.reasonCode}`
          : "";
    const v = key ? t(key, { code: r.code, name: r.codeName }) : key;
    if (v && v !== key) return v;
  }
  return r.reason;
}

/** Satırın rengi: engelleyen kırmızı, uyarılı sarı. */
function rowTone(r: MonthRecord) {
  if (blocking(r)) return "bg-danger-tint/50 border-l-status-blocking";
  // Bilgi düzeyindeki uyarı satırda yazar ama satırı boyamaz.
  if (r.warnings.some((w) => w.severity !== "info") || r.flag)
    return "bg-warn-tint/50 border-l-status-warning";
  return "border-l-transparent";
}

/** Kodun yanındaki rozet: güven yüzdesi ya da "öneri". */
function CodeBadge({ r }: { r: MonthRecord }) {
  const { t } = useLocale();
  if (r.codeOrigin === "suggested") {
    const low = lowConfidence(r);
    return (
      <span
        className={cn(
          "rounded px-1 py-px text-[10px] font-medium",
          low
            ? "bg-warn-tint text-status-warning"
            : "bg-brand-tint text-brand-text",
        )}
        data-testid="month-record-confidence"
        title={reasonLabel(t, r) || undefined}
      >
        {r.confidence !== null
          ? t("office.month_records.confidence", {
              percent: Math.round(r.confidence * 100),
            })
          : t("office.month_records.suggestion")}
      </span>
    );
  }
  if (r.codeOrigin === "setting")
    return (
      <span className="text-muted-foreground text-[10px]">
        {t("office.month_records.from_settings")}
      </span>
    );
  return null;
}

/** Hesap kodu hücresi: kod, adı, rozet; tıklanınca hesap arama açılır. */
function CodeCell({
  r,
  engagement,
  editable,
  onPick,
}: {
  r: MonthRecord;
  engagement: string;
  editable: boolean;
  onPick: (r: MonthRecord, code: string, name?: string) => void;
}) {
  const { t } = useLocale();
  const [open, setOpen] = useState(false);
  const body = (
    <span className="flex min-w-0 flex-col items-start">
      <span className="flex items-center gap-1.5">
        {r.code ? (
          <span className="font-mono text-xs" data-testid="month-record-code">
            {r.code}
          </span>
        ) : r.codeOrigin === "setting" ? null : (
          <span className="text-status-warning text-xs">
            {t("office.month_records.no_code")}
          </span>
        )}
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
      open={open}
      onOpenChange={setOpen}
      onPick={(code, name) => {
        setOpen(false);
        onPick(r, code, name);
      }}
    >
      <Button
        type="button"
        variant="ghost"
        className="group hover:bg-surface-2 -mx-1 h-auto max-w-full justify-start gap-1 px-1 py-0.5 text-left font-normal"
        onClick={(e) => {
          e.stopPropagation();
          setOpen(true);
        }}
        aria-label={t("office.month_records.edit_code")}
        data-testid="month-record-code-edit"
      >
        {body}
        <Pencil
          className="text-muted-foreground size-3 shrink-0 opacity-0 group-hover:opacity-100 group-focus-visible:opacity-100"
          aria-hidden
        />
      </Button>
    </CodePicker>
  );
}

function Amount({ r }: { r: MonthRecord }) {
  if (!r.amount) return null;
  return (
    <span className="inline-flex items-center gap-1 tabular-nums">
      {r.direction === "in" ? (
        <ArrowDownLeft className="text-status-approved size-3" aria-hidden />
      ) : r.direction === "out" ? (
        <ArrowUpRight className="text-muted-foreground size-3" aria-hidden />
      ) : null}
      {formatAmount(r.amount)}
      {r.currency && r.currency !== "TRY" ? (
        <span className="text-muted-foreground text-[10px]">{r.currency}</span>
      ) : null}
    </span>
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
  canEditCode: boolean;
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
                <StatusPill tone={STATUS_TONE[r.status]} className="py-0">
                  {t(`office.month_records.status.${r.status}`)}
                </StatusPill>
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
                {canFlag && r.source !== "journal_draft" ? (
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
                {canEditCode && canChangeCode(r) ? (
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
                      <span>{warningLabel(t, w, locale)}</span>
                    </li>
                  ))}
                </ul>
              </section>
            ) : null}

            {r.source === "expense" && r.hasFile ? (
              <section className="space-y-1">
                <h3 className="text-sm font-semibold">
                  {t("office.month_records.document")}
                </h3>
                <DocumentViewer
                  key={r.uuid}
                  engagement={engagement}
                  doc={{ kind: "expense", uuid: r.uuid }}
                />
              </section>
            ) : r.source === "retail_sale" && r.receipt ? (
              <section className="space-y-1">
                <h3 className="text-sm font-semibold">
                  {t("office.month_records.document")}
                </h3>
                <DocumentViewer
                  key={r.uuid}
                  engagement={engagement}
                  doc={{ kind: "receipt", uuid: r.receipt }}
                />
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
  filter: Exclude<RecordFilter, "" | "attention"> | "";
  onFilter: (f: Exclude<RecordFilter, "" | "attention"> | "") => void;
  records: readonly MonthRecord[];
  entries: readonly PreviewEntry[];
  loading: boolean;
  sendBar: (kinds: readonly PreviewKind[]) => ReactNode;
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
  filter,
  onFilter,
  records,
  entries,
  loading,
  sendBar,
}: MonthRecordsViewProps) {
  const { t, locale } = useLocale();
  const { permissions: perms } = useTenant();
  const { confirm } = useDialogs();
  const actions = useMonthRecordActions(engagement, period);
  const canApproveAny = perms.includes(permissions.tenant.journals.approve);
  const canEditCode = perms.includes(permissions.tenant.journals.write);
  const canFlag = perms.includes(permissions.tenant.warnings.write);

  const [search, setSearch] = useState("");
  const [selected, setSelected] = useState<ReadonlySet<string>>(new Set());
  const [active, setActive] = useState<string | null>(null);
  const [openKey, setOpenKey] = useState<string | null>(null);
  const [anchor, setAnchor] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [bulkPick, setBulkPick] = useState(false);
  const [limit, setLimit] = useState(ROW_PAGE);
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
  const picked = shown.filter((r) => selected.has(r.key));
  const openIndex = openKey ? shown.findIndex((r) => r.key === openKey) : -1;
  const openRecord = openIndex >= 0 ? shown[openIndex] : null;
  const entryOf = useMemo(() => {
    const m = new Map(entries.map((e) => [e.uuid, e]));
    return (r: MonthRecord | null) =>
      r?.draft ? (m.get(r.draft.uuid) ?? null) : null;
  }, [entries]);

  const report = useCallback(
    (res: ActionResult, ok: string) => {
      if (res.failed)
        toast.error(
          t("office.month_records.partial", {
            ok: res.done,
            failed: res.failed,
            reason: res.reason || t("office.journals.action_error"),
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
      const ok = list.filter(canChangeCode);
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
    [actions, report, run, t],
  );

  const flag = useCallback(
    async (list: readonly MonthRecord[]) => {
      const flaggable = list.filter((r) => r.source !== "journal_draft");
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

  const sendKinds = useMemo(() => {
    const ks = new Set<PreviewKind>();
    for (const r of picked) ks.add(r.kind);
    if (!ks.size && kind) ks.add(kind);
    return [...ks];
  }, [picked, kind]);

  return (
    <div className="space-y-2" data-testid="month-records">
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
          {RECORD_FILTERS.filter((f) => f !== "attention").map((f) => {
            const on = filter === f;
            return (
              <Button
                key={f}
                type="button"
                size="sm"
                variant={on ? "secondary" : "ghost"}
                className="h-7 px-2 text-xs"
                aria-pressed={on}
                onClick={() => onFilter(on ? "" : (f as "low" | "warnings"))}
                data-testid={`month-records-filter-${f}`}
              >
                {t(`office.month_records.filter_${f}`)}
              </Button>
            );
          })}
        </div>
        <span
          className="text-muted-foreground ml-auto text-xs"
          data-testid="month-records-shown"
          data-shown={shown.length}
        >
          {t("office.month_records.shown", {
            shown: shown.length,
            total: records.length,
          })}
        </span>
      </div>

      {loading && !records.length ? null : !shown.length ? (
        <EmptyState
          className="border-line rounded-lg border"
          title={
            attention || filter
              ? t("office.month_records.none_filtered")
              : t("office.month_records.none")
          }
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
              className="border-line bg-surface-2 text-muted-foreground grid grid-cols-[2rem_6rem_minmax(0,1fr)_7rem_minmax(9rem,13rem)_6.5rem_minmax(0,14rem)] items-center gap-2 border-b px-2 py-1.5 text-xs max-lg:hidden"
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
                const first = r.warnings[0];
                return (
                  <div
                    key={r.key}
                    role="row"
                    aria-rowindex={i + 2}
                    aria-selected={on}
                    tabIndex={active === r.key || (!active && i === 0) ? 0 : -1}
                    onFocus={() => setActive(r.key)}
                    onClick={(e: MouseEvent) => {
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
                      "grid cursor-pointer grid-cols-[2rem_6rem_minmax(0,1fr)_7rem_minmax(9rem,13rem)_6.5rem_minmax(0,14rem)] items-center gap-2 border-l-4 px-2 py-1.5 outline-none max-lg:grid-cols-[2rem_minmax(0,1fr)_auto] max-lg:gap-y-1",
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
                  >
                    <span role="gridcell" className="flex items-center">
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
                      {r.source === "expense" && r.hasFile ? (
                        <DocumentThumb
                          engagement={engagement}
                          doc={{ kind: "expense", uuid: r.uuid }}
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
                            {r.party || r.description || "—"}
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
                        editable={canEditCode && canChangeCode(r) && !busy}
                        onPick={(rec, code, name) =>
                          void setCode([rec], code, name)
                        }
                      />
                    </span>
                    <span role="gridcell" className="max-lg:text-right">
                      <StatusPill
                        tone={STATUS_TONE[r.status]}
                        className="py-0 text-[11px]"
                        data-testid="month-record-status"
                      >
                        {t(`office.month_records.status.${r.status}`)}
                      </StatusPill>
                    </span>
                    <span
                      role="gridcell"
                      className="min-w-0 max-lg:col-span-2 max-lg:col-start-2"
                    >
                      {first || r.flag ? (
                        <span
                          className={cn(
                            "flex min-w-0 items-start gap-1 text-xs",
                            first
                              ? severityClass(first)
                              : "text-status-warning",
                          )}
                          data-testid="month-record-warning"
                          title={r.warnings
                            .map((w) => warningLabel(t, w, locale))
                            .join("\n")}
                        >
                          <span
                            className="inline-flex size-4 shrink-0 items-center justify-center rounded-full bg-current/15 text-[10px] font-bold"
                            aria-hidden
                          >
                            !
                          </span>
                          <span className="line-clamp-2">
                            {first
                              ? warningLabel(t, first, locale)
                              : t("office.month_records.flagged")}
                            {r.warnings.length > 1
                              ? ` ${t("office.month.more_issues", { count: r.warnings.length - 1 })}`
                              : ""}
                          </span>
                          {r.flag && first ? (
                            <Flag
                              className="text-status-warning mt-0.5 size-3 shrink-0"
                              aria-label={t("office.month_records.flagged")}
                            />
                          ) : null}
                        </span>
                      ) : null}
                    </span>
                  </div>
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
            >
              {t("office.month_records.show_more", {
                count: shown.length - limit,
              })}
            </Button>
          ) : null}
          <div className="border-line bg-surface-2 text-muted-foreground border-t px-3 py-1.5 text-xs max-md:hidden">
            {t("office.month_records.keys_hint")}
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
          <Button
            type="button"
            size="sm"
            variant="ghost"
            className="h-7 px-2 text-xs"
            onClick={() => setSelected(new Set())}
            data-testid="month-clear-selection"
          >
            <X className="size-3.5" aria-hidden />
            {t("office.month.clear_selection")}
          </Button>
          <div className="ml-auto flex flex-wrap items-center gap-2">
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
                {picked.every((r) => r.flag)
                  ? t("office.month_records.unflag")
                  : t("office.month_records.flag")}
              </Button>
            ) : null}
            {canEditCode ? (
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
                  {t("office.month_records.change_code")}
                </Button>
              </CodePicker>
            ) : null}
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
                {t("office.month_records.approve_suggestions")}
              </Button>
            ) : null}
            {sendBar(sendKinds)}
          </div>
        </div>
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
