"use client";

import { useQuery } from "@tanstack/react-query";
import {
  Check,
  ChevronDown,
  CircleAlert,
  CircleCheck,
  ExternalLink,
  FileUp,
  List,
  ListChecks,
  Loader2,
  MoreHorizontal,
  RefreshCw,
  Replace,
  Settings2,
  Sheet as SheetIcon,
  Upload,
  X,
} from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import {
  Suspense,
  useCallback,
  useMemo,
  useRef,
  useState,
  type DragEvent,
  type ReactNode,
} from "react";
import { toast } from "sonner";

import { EmptyState } from "@/components/common/empty-state";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { Skeleton } from "@/components/ui/skeleton";
import { StatusPill, type StatusTone } from "@/components/tables";
import { permissions } from "@/config/permissions";
import { routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useIsMobile } from "@/hooks/use-mobile";
import { cn } from "@/lib/utils";
import { useDialogs } from "@/providers/dialog-provider";
import { useLocale } from "@/providers/locale-provider";

import { useMonthTransfers } from "../hooks/use-agent-tasks";
import { useEinvoiceConnections } from "../hooks/use-einvoice-connections";
import { useJournalActions, useJournalPreview } from "../hooks/use-journals";
import { useMonthRecords } from "../hooks/use-month-records";
import { useRelatedRecords } from "../hooks/use-related";
import { useReviewSuggestions } from "../hooks/use-review";
import { useWarnings } from "../hooks/use-warnings";
import {
  ACCOUNT_CHANGE_PANEL,
  CHANGE_PARAM,
  PANEL_PARAM,
} from "../lib/account-change";
import { formatAmount } from "../lib/decimal";
import { journalErrorText } from "../lib/journal-error";
import {
  isOpenState,
  LUCA_KIND_ORDER,
  monthKindStates,
  type KindMonthState,
  type LucaKind,
} from "../lib/luca-kinds";
import {
  buildRows,
  dateText,
  entryIssues,
  entryTotals,
  filterEntries,
  issueLong,
  issueTone,
  PREVIEW_KINDS,
  type PreviewEntry,
  type PreviewKind,
} from "../lib/luca-preview";
import {
  approvable,
  DROP_CHOICES,
  dropPageOf,
  LUCA_KIND_OF,
  lucaKindsOf,
  rowState,
  type RowState,
  tabCounts,
  type DropChoice,
  type MonthTab,
} from "../lib/month-workspace";
import { recordTabCounts } from "../lib/month-records";
import { relatedHref } from "../lib/related-href";
import { useUrlOfficePeriod } from "../period";
import {
  agentTaskKeys,
  agentTaskService,
} from "../services/agent-tasks.service";
import type { RelatedRecord } from "../services/related.service";
import { LoadErrorState } from "./load-error-state";
import { AccountChangePanel } from "./account-change-panel";
import { BankTransactionMatchingPanel } from "./bank-transaction-matching";
import {
  BankStatementUpload,
  type BankDropHandle,
} from "./bank-statement-upload";
import { ExpenseQuickView } from "./expense-quick-view";
import { InvoicePdfButton } from "./invoice-quick-view";
import { useLedgerType } from "./ledger-type";
import { LucaLineModeControl } from "./luca-line-mode-control";
import {
  CariPanel,
  FixDialog,
  PreviewGrid,
  type FixTarget,
} from "./luca-preview-page";
import { LucaSendButton } from "./luca-send-button";
import { MonthRecordsView } from "./month-records-view";
import { MonthSheetView } from "./month-sheet-view";
import { Figure } from "./office-ui";
import { useSmartDropProcessor } from "./smart-drop-routes";
import { SmartDropZone, type SmartDropHandle } from "./smart-drop-zone";

const thisMonth = () => new Date().toISOString().slice(0, 7);

/** Adres parametreleri: tür sekmesi, "Sorunlu" süzgeci, Excel görünümü. */
export const MONTH_KIND_PARAM = "tur";
export const MONTH_PROBLEMS_PARAM = "sorunlu";
const VIEW_PARAM = "view";
/** Kayıtlar görünümünün ek süzgeci: düşük güven ya da uyarılı. */
const RECORD_FILTER_PARAM = "suz";
/** Görünümler: kayıtlar (varsayılan), fişler, Excel. */
const VIEWS = ["records", "list", "excel"] as const;
const VIEW_VALUE: Record<(typeof VIEWS)[number], string | null> = {
  records: null,
  list: "fis",
  excel: "excel",
};

type T = (key: string, params?: Record<string, string | number>) => string;

function useDate() {
  const { locale } = useLocale();
  return (at: string | null | undefined) =>
    at
      ? new Date(at).toLocaleString(
          locale.startsWith("en") ? "en-GB" : "tr-TR",
          {
            day: "2-digit",
            month: "2-digit",
            hour: "2-digit",
            minute: "2-digit",
          },
        )
      : "";
}

/** Türün bu ayki Luca aktarımı (sekmenin altında, kısa). */
function transferText(
  t: T,
  s: KindMonthState | undefined,
  date: (at: string | null) => string,
) {
  if (!s || s.state === "none") return "";
  if (s.state === "open") return t("office.month.transfer_open");
  if (s.state === "running") return t("office.month.transfer_running");
  return s.at
    ? t("office.month.transfer_sent_at", { date: date(s.at) })
    : t("office.month.transfer_sent");
}

/**
 * "Son çekme · Şimdi çek" (#1167): mükellefin e-Fatura entegratör
 * bağlantısı varsa ekrandan çıkmadan faturalar çekilir (mevcut eşitleme
 * ucu). Bağlantı yoksa `available` yanlıştır; düğme "⋯" menüsünde ve boş
 * fatura türünde görünür.
 */
function useEinvoiceSync(engagement: string) {
  const { t } = useLocale();
  const { permissions: perms } = useTenant();
  const date = useDate();
  const { connections, sync } = useEinvoiceConnections(engagement);
  const active = (connections.data?.items ?? []).filter(
    (c) => c.state !== "draft" && c.state !== "disabled",
  );
  const last = active
    .map((c) => c.last_success_at ?? "")
    .filter(Boolean)
    .sort()
    .at(-1);
  const run = async () => {
    try {
      for (const c of active) await sync.mutateAsync(c.uuid);
      toast.success(t("office.month.sync_started"));
    } catch {
      toast.error(t("office.month.sync_failed"));
    }
  };
  return {
    available: active.length > 0,
    canSync: perms.includes(permissions.tenant.engagements.write),
    pending: sync.isPending,
    lastText: last
      ? t("office.month.sync_last", { date: date(last) })
      : t("office.month.sync_never"),
    run,
  };
}

/**
 * Henüz fişe dönmemiş işler: onay bekleyen öneriler ve açık uyarılar
 * (sayı, tek satırlık sorgu). "⋯" menüsünde, her biri kendi ekranını bu
 * ayla açar; kayıtların kendi uyarıları listede.
 */
function useAttentionLinks(engagement: string, period: string) {
  const { slug, permissions: perms } = useTenant();
  const canReview = perms.includes(permissions.tenant.review.read);
  const canWarnings = perms.includes(permissions.tenant.warnings.read);
  const review = useReviewSuggestions(
    { engagement, period, status: "pending", limit: 1, offset: 0 },
    canReview,
    true,
  );
  const warnings = useWarnings(
    slug,
    { period, status: "open", limit: 1, offset: 0 },
    engagement,
    canWarnings,
  );
  const q = `?period=${encodeURIComponent(period)}`;
  return {
    pending: review.data?.total ?? 0,
    open: Number(warnings.data?.total ?? 0),
    reviewHref: `${routes.tenant.engagementReview(slug, engagement)}${q}`,
    warningsHref: `${routes.tenant.engagementWarnings(slug, engagement)}${q}`,
  };
}

/** Türü boş ayda o türün yükleme / çekme eylemi (#1167 UX). */
const KIND_UPLOAD: Partial<Record<PreviewKind, DropChoice>> = {
  purchase_invoice: "invoices",
  sales_invoice: "invoices",
  expense: "expenses",
  z_report: "zreports",
  bank: "bank",
};

function KindEmpty({
  kind,
  canUpload,
  onPick,
  sync,
}: {
  kind: PreviewKind;
  canUpload: boolean;
  onPick: (c: DropChoice) => void;
  sync: ReturnType<typeof useEinvoiceSync>;
}) {
  const { t } = useLocale();
  const choice = KIND_UPLOAD[kind];
  const invoice = kind === "purchase_invoice" || kind === "sales_invoice";
  const actions: ReactNode[] = [];
  if (canUpload && choice)
    actions.push(
      <Button
        key="upload"
        type="button"
        size="sm"
        onClick={() => onPick(choice)}
        data-testid="month-kind-empty-upload"
      >
        <Upload className="size-4" aria-hidden />
        {t(`office.month.upload_${choice}`)}
      </Button>,
    );
  if (invoice && sync.available && sync.canSync)
    actions.push(
      <Button
        key="sync"
        type="button"
        size="sm"
        variant="outline"
        disabled={sync.pending}
        onClick={() => void sync.run()}
        data-testid="month-kind-empty-sync"
      >
        {sync.pending ? (
          <Loader2 className="size-4 animate-spin" aria-hidden />
        ) : (
          <RefreshCw className="size-4" aria-hidden />
        )}
        {t("office.month.sync_einvoice")}
      </Button>,
    );
  return (
    <EmptyState
      className="border-line rounded-lg border"
      title={t("office.month.kind_empty", {
        kind: t(`office.month.kind_short.${kind}`),
      })}
      description={
        actions.length ? t("office.month.kind_empty_hint") : undefined
      }
      action={
        actions.length ? (
          <div
            className="flex flex-wrap justify-center gap-2"
            data-testid="month-kind-empty"
            data-kind={kind}
          >
            {actions}
          </div>
        ) : undefined
      }
    />
  );
}

/** Fişin kaynağı ya da ilişkili kaydı: yerinde işlem ya da bağlantı. */
function SourceItem({
  engagement,
  item,
  onChanged,
}: {
  engagement: string;
  item: RelatedRecord;
  onChanged: () => void;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const href = relatedHref(slug, engagement, item);
  const head = (
    <div className="flex flex-wrap items-center gap-2 text-sm">
      <span className="text-muted-foreground text-xs">
        {t(`office.month.related_${item.kind}`)}
      </span>
      <span className="font-medium">{item.label || "—"}</span>
      {item.detail ? (
        <span className="text-muted-foreground text-xs">{item.detail}</span>
      ) : null}
      {href ? (
        <Link
          href={href}
          className="text-brand-text ml-auto inline-flex items-center gap-1 text-xs hover:underline"
          data-testid="month-source-open"
        >
          {t("office.month.open_record")}
          <ExternalLink className="size-3" aria-hidden />
        </Link>
      ) : null}
    </div>
  );
  if (item.relation !== "source" || !item.uuid)
    return <li className="py-2">{head}</li>;
  return (
    <li className="space-y-2 py-2" data-testid={`month-source-${item.kind}`}>
      {head}
      {item.kind === "invoice" ? (
        <InvoicePdfButton
          engagement={engagement}
          invoice={item.uuid}
          number={item.label}
        />
      ) : item.kind === "expense" ? (
        <ExpenseQuickView
          engagement={engagement}
          expense={item.uuid}
          onChanged={onChanged}
        />
      ) : item.kind === "bank_transaction" ? (
        <BankTransactionMatchingPanel
          engagement={engagement}
          transaction={item.uuid}
          onChanged={onChanged}
        />
      ) : null}
    </li>
  );
}

/**
 * Fişin yan paneli: durum, sorunların açıklaması, satırlar (hesap kodu
 * düzeltme), onay ve kaynak belge (fatura PDF'i, masraf onayı, banka
 * eşleştirme, Z raporu kontrolleri o kaydın ekranında).
 */
function EntrySheet({
  engagement,
  entry,
  canEdit,
  canApprove,
  onFix,
  onClose,
  onChanged,
}: {
  engagement: string;
  entry: PreviewEntry | null;
  canEdit: boolean;
  canApprove: boolean;
  onFix: (target: FixTarget) => void;
  onClose: () => void;
  onChanged: () => void;
}) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const { approve } = useJournalActions(slug, engagement);
  const related = useRelatedRecords(
    slug,
    engagement,
    "journal_draft",
    entry?.uuid ?? "",
  );
  const state = entry ? rowState(entry) : "ready";
  const canApproveThis =
    !!entry && canApprove && approvable([entry]).length === 1;
  const doApprove = () => {
    if (!entry) return;
    approve.mutate(
      entry.issues.length ? { draft: entry.uuid, confirm: true } : entry.uuid,
      {
        onSuccess: () => {
          toast.success(t("office.month.approved", { count: 1 }));
          onChanged();
        },
        onError: (err) =>
          toast.error(
            journalErrorText(t, err, t("office.journals.action_error")),
          ),
      },
    );
  };
  const items = related.data?.items ?? [];
  const sources = items.filter((i) => i.relation === "source");
  const others = items.filter(
    (i) => i.relation !== "source" && i.relation !== "journal",
  );
  return (
    <Sheet open={!!entry} onOpenChange={(o) => (o ? null : onClose())}>
      <SheetContent
        side="right"
        className="w-full overflow-y-auto sm:max-w-xl"
        data-testid="month-entry-sheet"
      >
        {entry ? (
          <div className="space-y-4">
            <SheetHeader>
              <SheetTitle>
                {t("office.month.entry_title", {
                  no: entry.entry_no,
                  kind: t(`office.luca_preview.kind.${entry.kind}`),
                })}
              </SheetTitle>
              <SheetDescription>
                {dateText(entry.entry_date, locale)} ·{" "}
                {entry.description || "—"}
              </SheetDescription>
            </SheetHeader>

            {state === "ready" ? (
              <p className="text-status-approved flex items-center gap-1.5 text-sm">
                <CircleCheck className="size-4" aria-hidden />
                {t("office.month.entry_ready")}
              </p>
            ) : entry.issues.length ? (
              <ul className="space-y-1.5" data-testid="month-entry-issues">
                {entry.issues.map((is, i) => (
                  <li
                    key={`${is.code}-${i}`}
                    className={cn(
                      "flex gap-1.5 text-sm",
                      issueTone(is) === "danger"
                        ? "text-status-blocking"
                        : issueTone(is) === "warn"
                          ? "text-status-warning"
                          : "text-muted-foreground",
                    )}
                  >
                    <CircleAlert className="mt-0.5 size-4 shrink-0" />
                    <span>{issueLong(t, is, locale)}</span>
                  </li>
                ))}
              </ul>
            ) : null}

            <div className="flex flex-wrap gap-2">
              {canApproveThis ? (
                <Button
                  size="sm"
                  disabled={approve.isPending}
                  onClick={doApprove}
                  data-testid="month-entry-approve"
                >
                  {approve.isPending ? (
                    <Loader2 className="size-4 animate-spin" />
                  ) : (
                    <Check className="size-4" />
                  )}
                  {t("office.month.approve_one")}
                </Button>
              ) : null}
              <Button asChild size="sm" variant="outline">
                <Link
                  href={
                    relatedHref(slug, engagement, {
                      kind: "journal_draft",
                      uuid: entry.uuid,
                      label: "",
                    }) ?? routes.tenant.engagementJournals(slug, engagement)
                  }
                >
                  {t("office.month.open_in_journals")}
                </Link>
              </Button>
            </div>

            <section className="space-y-1">
              <h3 className="text-sm font-semibold">
                {t("office.month.lines")}
              </h3>
              <ul className="divide-line border-line divide-y rounded-md border text-xs">
                {entry.lines.map((l) => (
                  <li
                    key={l.line_no}
                    className="flex items-center gap-2 px-2 py-1.5"
                  >
                    <span className="w-24 shrink-0 font-mono">{l.account}</span>
                    <span
                      className="min-w-0 flex-1 truncate"
                      title={l.account_name}
                    >
                      {l.account_name ?? l.description}
                    </span>
                    <span className="w-20 text-right tabular-nums">
                      {l.debit && l.debit !== "0" ? formatAmount(l.debit) : ""}
                    </span>
                    <span className="w-20 text-right tabular-nums">
                      {l.credit && l.credit !== "0"
                        ? formatAmount(l.credit)
                        : ""}
                    </span>
                    {canEdit && entry.editable ? (
                      <Button
                        type="button"
                        size="sm"
                        variant="ghost"
                        className="h-6 px-2 text-xs"
                        onClick={() => onFix({ entry, line: l })}
                        data-testid="month-line-fix"
                      >
                        {t("office.month.change_account")}
                      </Button>
                    ) : null}
                  </li>
                ))}
              </ul>
            </section>

            <section className="space-y-1">
              <h3 className="text-sm font-semibold">
                {t("office.month.sources")}
              </h3>
              {related.isLoading ? (
                <Skeleton className="h-16 w-full" />
              ) : sources.length + others.length === 0 ? (
                <p className="text-muted-foreground text-xs">
                  {t("office.month.sources_none")}
                </p>
              ) : (
                <ul className="divide-line divide-y">
                  {[...sources, ...others].map((item, i) => (
                    <SourceItem
                      key={`${item.kind}-${item.uuid ?? i}`}
                      engagement={engagement}
                      item={item}
                      onChanged={onChanged}
                    />
                  ))}
                </ul>
              )}
            </section>
          </div>
        ) : null}
      </SheetContent>
    </Sheet>
  );
}

const STATUS_TONE: Record<PreviewEntry["status"], StatusTone> = {
  draft: "info",
  approved: "ok",
  exported: "neutral",
};

/** Kartın durum rengi: sorunlu fiş renkli zemin ve solda şerit. */
const CARD_STATE: Record<RowState, string> = {
  blocked: "border-l-4 border-l-status-blocking bg-danger-tint/50",
  problem: "border-l-4 border-l-status-warning bg-warn-tint/50",
  ready: "border-l-4 border-l-status-approved bg-surface",
  exported: "bg-surface",
};

/** Telefonda bir kerede çizilen kart sayısı ("Daha fazla" ile artar). */
const CARD_PAGE = 40;

/**
 * Telefonda geniş tablo yerine fiş kartları (#1167 UX): fiş no, tarih,
 * tür, açıklama, durum, tutar ve sorunun kendisi; kutu seçer, kart yan
 * paneli açar.
 */
function EntryCards({
  entries,
  selected,
  onToggle,
  onOpen,
}: {
  entries: readonly PreviewEntry[];
  selected: ReadonlySet<string>;
  onToggle: (e: PreviewEntry) => void;
  onOpen: (e: PreviewEntry) => void;
}) {
  const { t, locale } = useLocale();
  const [limit, setLimit] = useState(CARD_PAGE);
  const shown = entries.slice(0, limit);
  return (
    <div className="space-y-2">
      <ul className="space-y-2" data-testid="month-cards">
        {shown.map((e) => {
          const state = rowState(e);
          const issues = entryIssues(e);
          return (
            <li
              key={e.uuid}
              className={cn(
                "border-line flex items-start gap-3 rounded-lg border p-3",
                CARD_STATE[state],
              )}
              data-testid="luca-preview-entry"
              data-entry={e.uuid}
              data-state={state}
            >
              <Checkbox
                className="mt-0.5"
                checked={selected.has(e.uuid)}
                onCheckedChange={() => onToggle(e)}
                aria-label={t("office.month.select_entry", { no: e.entry_no })}
                data-testid="month-select-entry"
              />
              <Button
                type="button"
                variant="ghost"
                className="hover:bg-surface-2/60 -m-1 h-auto min-w-0 flex-1 flex-col items-stretch gap-1 p-1 text-left font-normal whitespace-normal"
                onClick={() => onOpen(e)}
                data-testid="month-open-entry"
              >
                <span className="text-muted-foreground flex items-center gap-2 text-xs tabular-nums">
                  <span className="text-foreground font-semibold">
                    {e.entry_no}
                  </span>
                  <span>{dateText(e.entry_date, locale)}</span>
                  <span>{t(`office.luca_preview.kind.${e.kind}`)}</span>
                </span>
                <span className="block truncate text-sm font-medium">
                  {e.description || "—"}
                </span>
                <span className="flex items-center justify-between gap-2">
                  <StatusPill tone={STATUS_TONE[e.status]} className="py-0">
                    {t(`office.luca_preview.status.${e.status}`)}
                  </StatusPill>
                  <span className="text-sm font-semibold tabular-nums">
                    {formatAmount(entryTotals(e).debit)}
                  </span>
                </span>
                {issues.length ? (
                  <span
                    className={cn(
                      "flex items-start gap-1 text-xs",
                      issueTone(issues[0]) === "danger"
                        ? "text-status-blocking"
                        : issueTone(issues[0]) === "warn"
                          ? "text-status-warning"
                          : "text-muted-foreground",
                    )}
                  >
                    <CircleAlert
                      className="mt-0.5 size-3.5 shrink-0"
                      aria-hidden
                    />
                    <span className="line-clamp-2">
                      {issueLong(t, issues[0], locale)}
                      {issues.length > 1
                        ? ` ${t("office.month.more_issues", { count: issues.length - 1 })}`
                        : ""}
                    </span>
                  </span>
                ) : state === "ready" ? (
                  <span className="text-status-approved flex items-center gap-1 text-xs">
                    <CircleCheck className="size-3.5" aria-hidden />
                    {t("office.month.ready")}
                  </span>
                ) : null}
              </Button>
            </li>
          );
        })}
      </ul>
      {entries.length > limit ? (
        <Button
          type="button"
          variant="outline"
          className="w-full"
          onClick={() => setLimit((n) => n + CARD_PAGE)}
          data-testid="month-cards-more"
        >
          {t("office.month.show_more", { count: entries.length - limit })}
        </Button>
      ) : null}
    </div>
  );
}

function MonthInner({ engagement }: { engagement: string }) {
  const { t } = useLocale();
  const { slug, permissions: perms } = useTenant();
  const { confirm } = useDialogs();
  const date = useDate();
  const { singleEntry } = useLedgerType(engagement);
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  // Dönem üst çubuktaki ofis dönemi (tek kaynak); "Tüm dönemler"de bu ay.
  const { period: selectedPeriod } = useUrlOfficePeriod();
  const period = selectedPeriod ?? thisMonth();

  const canEdit = perms.includes(permissions.tenant.journals.write);
  const canApprove = perms.includes(permissions.tenant.journals.approve);
  const canExport = perms.includes(permissions.tenant.journals.export);
  const canUpload =
    perms.includes(permissions.tenant.invoices.write) ||
    perms.includes(permissions.tenant.receipts.write) ||
    perms.includes(permissions.tenant.bank.write);

  // Adres: tür, sorunlu, Excel görünümü (yenileyince ve bağlantıyla kalır).
  const setParam = (key: string, value: string | null) => {
    const next = new URLSearchParams(params.toString());
    if (value) next.set(key, value);
    else next.delete(key);
    const qs = next.toString();
    router.replace(qs ? `${pathname}?${qs}` : pathname, { scroll: false });
  };
  const rawKind = params.get(MONTH_KIND_PARAM) ?? "";
  const tab: MonthTab = (PREVIEW_KINDS as string[]).includes(rawKind)
    ? (rawKind as PreviewKind)
    : "";
  const problemsOnly = params.get(MONTH_PROBLEMS_PARAM) === "1";
  const viewParam = params.get(VIEW_PARAM);
  const excel = viewParam === "excel";
  const view: (typeof VIEWS)[number] = excel
    ? "excel"
    : viewParam === "fis"
      ? "list"
      : "records";
  const recordsView = view === "records";
  const rawFilter = params.get(RECORD_FILTER_PARAM);
  const recordFilter =
    rawFilter === "low" || rawFilter === "warnings" ? rawFilter : "";
  const changePanel = params.get(PANEL_PARAM) === ACCOUNT_CHANGE_PANEL;

  const [search, setSearch] = useState("");
  const [selected, setSelected] = useState<ReadonlySet<string>>(new Set());
  const [openUuid, setOpenUuid] = useState<string | null>(null);
  const [fix, setFix] = useState<FixTarget | null>(null);
  const [dragging, setDragging] = useState(false);
  const [approving, setApproving] = useState(false);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const isMobile = useIsMobile();
  const bankDrop = useRef<BankDropHandle>(null);
  const dropRef = useRef<SmartDropHandle>(null);

  const preview = useJournalPreview(slug, engagement, period);
  const { approve } = useJournalActions(slug, engagement);
  const refresh = useCallback(() => void preview.refetch(), [preview]);
  const processDrop = useSmartDropProcessor(engagement, {
    onRecords: refresh,
    bank: bankDrop,
  });

  // Luca aktarımlarının ay durumu (LucaSendButton ile aynı sorgular).
  const settings = useQuery({
    queryKey: agentTaskKeys.settings(slug),
    queryFn: () => agentTaskService.settings(slug),
    enabled: canExport,
    staleTime: 60_000,
  });
  const lucaOn = canExport && !singleEntry && !!settings.data?.luca_enabled;
  const month = useMonthTransfers(slug, engagement, period, lucaOn);
  const kindStates = useMemo(
    () => monthKindStates(month.data?.items ?? [], period, LUCA_KIND_ORDER),
    [month.data, period],
  );
  const stateOf = (k: PreviewKind) =>
    kindStates.find((s) => s.kind === LUCA_KIND_OF[k]);

  const pages = preview.data?.pages;
  const entries = useMemo(() => (pages ?? []).flatMap((p) => p.items), [pages]);
  const first = pages?.[0];
  const monthRecords = useMonthRecords(
    engagement,
    period,
    entries,
    recordsView,
  );
  const records = monthRecords.records;
  // Kayıtlar görünümünde kart sayıları listelenen kayıtlardan (sayılar
  // listeyle aynı); fiş görünümünde önizlemenin özetinden.
  const tabs = useMemo(
    () =>
      recordsView
        ? recordTabCounts(records, PREVIEW_KINDS).map((x) => ({
            tab: x.tab,
            total: x.total,
            problems: x.attention,
          }))
        : tabCounts(first?.summary ?? null),
    [recordsView, records, first],
  );
  const filtered = useMemo(
    () => filterEntries(entries, { kind: tab, problemsOnly, search }),
    [entries, tab, problemsOnly, search],
  );
  const rows = useMemo(() => buildRows(filtered), [filtered]);
  const openEntry = openUuid
    ? (entries.find((e) => e.uuid === openUuid) ?? null)
    : null;
  const pickedEntries = entries.filter((e) => selected.has(e.uuid));
  const all = tabs[0];
  const current = tabs.find((x) => x.tab === tab) ?? all;
  // Kartlar: Tümü başta, kaydı olan türler sabit sırada, boş türler sonda.
  const orderedTabs = useMemo(
    () => [
      ...tabs.filter((x) => !x.tab || x.total > 0),
      ...tabs.filter((x) => x.tab && x.total === 0),
    ],
    [tabs],
  );
  const sync = useEinvoiceSync(engagement);
  const links = useAttentionLinks(engagement, period);
  const pickFiles = (c: DropChoice) => dropRef.current?.pick(dropPageOf(c));

  const toggle = useCallback((e: PreviewEntry) => {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(e.uuid)) next.delete(e.uuid);
      else next.add(e.uuid);
      return next;
    });
  }, []);
  const monthRow = useMemo(
    () => ({
      selected,
      onToggle: toggle,
      onOpen: (e: PreviewEntry) => setOpenUuid(e.uuid),
    }),
    [selected, toggle],
  );
  const selectShown = () => setSelected(new Set(filtered.map((e) => e.uuid)));
  const clearSelection = () => setSelected(new Set());

  // Gönderilecek türler: seçili fişlerin türleri; seçim yoksa sekmenin türü.
  const sendKinds = pickedEntries.length
    ? lucaKindsOf(pickedEntries.map((e) => e.kind))
    : tab
      ? lucaKindsOf([tab])
      : [];

  const approveSelected = async () => {
    const list = approvable(pickedEntries);
    if (!list.length) {
      toast.info(t("office.month.approve_none"));
      return;
    }
    const ok = await confirm({
      title: t("office.month.approve_title", { count: list.length }),
      description: t("office.month.approve_description", {
        skipped: pickedEntries.length - list.length,
      }),
      confirmLabel: t("office.month.approve"),
    });
    if (!ok) return;
    setApproving(true);
    let done = 0;
    let failed = 0;
    let reason = "";
    for (const e of list) {
      try {
        await approve.mutateAsync(
          e.issues.length ? { draft: e.uuid, confirm: true } : e.uuid,
        );
        done += 1;
      } catch (err) {
        failed += 1;
        reason = journalErrorText(t, err, t("office.journals.action_error"));
      }
    }
    setApproving(false);
    if (failed)
      toast.error(
        t("office.journals.check.approve_partial", {
          ok: done,
          failed,
          reason,
        }),
      );
    else toast.success(t("office.month.approved", { count: done }));
    clearSelection();
  };

  // Sürüklerken bütün sayfa bırakma alanıdır: üstteki örtü dosyaları alır
  // ve türüne göre yollar (kalıcı bırakma satırı yok, #1167 UX).
  const hasFiles = (e: DragEvent) =>
    Array.from(e.dataTransfer?.types ?? []).includes("Files");
  const onDragOver = (e: DragEvent) => {
    if (!canUpload || !hasFiles(e)) return;
    e.preventDefault();
    if (!dragging) setDragging(true);
  };
  const onDrop = (e: DragEvent) => {
    setDragging(false);
    if (e.defaultPrevented || !e.dataTransfer.files.length) return;
    e.preventDefault();
    dropRef.current?.take(Array.from(e.dataTransfer.files));
  };

  const settingsId = "month-settings";
  const sendLabel = (kinds: readonly LucaKind[]) =>
    kinds.length
      ? t("office.month.send_kinds", {
          kinds: kinds.map((k) => t(`office.luca_helper.file_${k}`)).join(", "),
        })
      : undefined;
  // Luca yardımcısı kapalıysa aktarım Fişler ekranından (mevcut akış).
  const journalsHref = `${routes.tenant.engagementJournals(slug, engagement)}?period=${encodeURIComponent(period)}`;

  return (
    <div
      className={cn("relative space-y-3", pickedEntries.length && "pb-20")}
      onDragEnter={onDragOver}
      onDragOver={onDragOver}
      onDrop={onDrop}
      data-testid="month-page"
    >
      {/* Sürüklerken bütün sayfa: "Bırakın" örtüsü. */}
      {dragging ? (
        <div
          className="bg-brand-tint/50 fixed inset-0 z-50 flex items-center justify-center p-6 backdrop-blur-[1px]"
          onDragOver={(e) => e.preventDefault()}
          onDragLeave={(e) => {
            const to = e.relatedTarget as Node | null;
            if (!to || !e.currentTarget.contains(to)) setDragging(false);
          }}
          data-testid="month-drop-overlay"
        >
          <div className="border-brand bg-background pointer-events-none flex max-w-md flex-col items-center gap-2 rounded-xl border-2 border-dashed px-8 py-6 text-center shadow-lg">
            <FileUp className="text-brand size-8" aria-hidden />
            <p className="text-lg font-semibold">
              {t("office.month.drop_overlay")}
            </p>
            <p className="text-muted-foreground text-sm">
              {t("office.month.drop_overlay_hint")}
            </p>
          </div>
        </div>
      ) : null}

      {/* Tek araç satırı: solda görünüm; sağda Yükle, asıl eylem (Fişler ve
          aktarım / Luca'ya aktar) ve "⋯" (toplu hesap değişikliği, ayarlar,
          entegratörden çekme, öneri ve uyarı ekranları). Dönem üst çubukta. */}
      <div className="flex items-center gap-2" data-testid="month-actions">
        <div
          role="group"
          aria-label={t("office.luca_sheet.view_label")}
          className="border-line bg-surface-2 flex shrink-0 items-center rounded-md border p-0.5"
        >
          {VIEWS.map((v) => {
            const label =
              v === "records"
                ? t("office.month_records.view")
                : v === "list"
                  ? t("office.month_records.view_entries")
                  : t(`office.luca_sheet.view_${v}`);
            return (
              <Button
                key={v}
                type="button"
                size="sm"
                variant={v === view ? "secondary" : "ghost"}
                className="h-7 px-3 text-xs max-sm:px-2"
                aria-pressed={v === view}
                aria-label={label}
                onClick={() => {
                  setParam(VIEW_PARAM, VIEW_VALUE[v]);
                  clearSelection();
                }}
                data-testid={`month-view-${v}`}
              >
                {v === "excel" ? (
                  <SheetIcon className="size-3.5" aria-hidden />
                ) : v === "list" ? (
                  <List className="size-3.5" aria-hidden />
                ) : (
                  <ListChecks className="size-3.5" aria-hidden />
                )}
                <span className="max-sm:sr-only">{label}</span>
              </Button>
            );
          })}
        </div>
        <div className="ml-auto flex min-w-0 items-center gap-2">
          {perms.includes(permissions.tenant.bank.write) ? (
            // Ekstrenin pencereleri (hesap seçimi, kolon eşleme, geri al);
            // ekstre "Yükle"den ya da bırakılarak gelir.
            <BankStatementUpload
              engagement={engagement}
              variant="outline"
              size="sm"
              allowUndo
              hideTrigger
              dropHandle={bankDrop}
              onImported={refresh}
            />
          ) : null}
          {canUpload ? (
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  aria-label={t("office.month.upload")}
                  data-testid="month-upload"
                >
                  <Upload className="size-4" aria-hidden />
                  <span className="max-sm:sr-only">
                    {t("office.month.upload")}
                  </span>
                  <ChevronDown className="size-3.5 max-sm:hidden" aria-hidden />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent
                align="end"
                className="w-72"
                data-testid="month-upload-menu"
              >
                <DropdownMenuItem
                  onSelect={() => pickFiles("auto")}
                  data-testid="month-upload-auto"
                >
                  <FileUp className="size-4" aria-hidden />
                  {t("office.month.upload_pick")}
                </DropdownMenuItem>
                <p className="text-muted-foreground px-2 pb-1.5 text-xs">
                  {t("office.month.drop_hint_auto")}
                </p>
                <DropdownMenuSeparator />
                <DropdownMenuLabel className="text-muted-foreground text-xs font-normal">
                  {t("office.month.upload_as")}
                </DropdownMenuLabel>
                {DROP_CHOICES.filter((c) => c !== "auto").map((c) => (
                  <DropdownMenuItem
                    key={c}
                    onSelect={() => pickFiles(c)}
                    title={t(`office.month.drop_hint_${c}`)}
                    data-testid={`month-upload-${c}`}
                  >
                    {t(`office.month.drop_${c}`)}
                  </DropdownMenuItem>
                ))}
              </DropdownMenuContent>
            </DropdownMenu>
          ) : null}
          {pickedEntries.length ? null : lucaOn ? (
            <LucaSendButton
              engagement={engagement}
              period={period}
              page="month"
              presetKinds={sendKinds}
              hideStates
              variant="default"
              label={sendLabel(sendKinds)}
            />
          ) : (
            <Button asChild size="sm" className="max-sm:hidden">
              <Link href={journalsHref} data-testid="month-to-journals">
                {t("office.month.to_journals")}
              </Link>
            </Button>
          )}
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button
                type="button"
                size="sm"
                variant="ghost"
                className="px-2"
                aria-label={t("office.month.more")}
                data-testid="month-more"
              >
                <MoreHorizontal className="size-4" aria-hidden />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent
              align="end"
              className="w-64"
              data-testid="month-more-menu"
            >
              {!lucaOn && !pickedEntries.length ? (
                <DropdownMenuItem asChild className="sm:hidden">
                  <Link href={journalsHref}>
                    {t("office.month.to_journals")}
                  </Link>
                </DropdownMenuItem>
              ) : null}
              {canEdit ? (
                <DropdownMenuItem
                  onSelect={() => setParam(PANEL_PARAM, ACCOUNT_CHANGE_PANEL)}
                  data-testid="month-account-change"
                >
                  <Replace className="size-4" aria-hidden />
                  {t("office.account_change.open")}
                </DropdownMenuItem>
              ) : null}
              <DropdownMenuItem
                onSelect={() => setSettingsOpen((o) => !o)}
                aria-expanded={settingsOpen}
                aria-controls={settingsId}
                data-testid="month-settings-toggle"
              >
                <Settings2 className="size-4" aria-hidden />
                {t("office.month.settings")}
              </DropdownMenuItem>
              {sync.available ? (
                <DropdownMenuItem
                  disabled={!sync.canSync || sync.pending}
                  onSelect={() => void sync.run()}
                  className="items-start"
                  data-testid="month-sync-now"
                >
                  {sync.pending ? (
                    <Loader2
                      className="mt-0.5 size-4 animate-spin"
                      aria-hidden
                    />
                  ) : (
                    <RefreshCw className="mt-0.5 size-4" aria-hidden />
                  )}
                  <span className="flex flex-col">
                    {t("office.month.sync_now")}
                    <span
                      className="text-muted-foreground text-xs"
                      data-testid="month-sync"
                    >
                      {sync.lastText}
                    </span>
                  </span>
                </DropdownMenuItem>
              ) : null}
              {links.pending || links.open ? <DropdownMenuSeparator /> : null}
              {links.pending ? (
                <DropdownMenuItem asChild>
                  <Link
                    href={links.reviewHref}
                    data-testid="month-attention-review"
                  >
                    <CircleAlert className="size-4" aria-hidden />
                    {t("office.month.attention_review", {
                      count: links.pending,
                    })}
                  </Link>
                </DropdownMenuItem>
              ) : null}
              {links.open ? (
                <DropdownMenuItem asChild>
                  <Link
                    href={links.warningsHref}
                    data-testid="month-attention-warnings"
                  >
                    <CircleAlert className="size-4" aria-hidden />
                    {t("office.month.attention_warnings", {
                      count: links.open,
                    })}
                  </Link>
                </DropdownMenuItem>
              ) : null}
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </div>

      {/* Ayarlar: fatura satır düzeni ve dönemin fişlerini yeniden kurma. */}
      {settingsOpen && engagement ? (
        <div
          id={settingsId}
          className="border-line bg-surface-2 rounded-lg border px-3 py-2"
          data-testid="month-settings"
        >
          <LucaLineModeControl
            key={engagement}
            engagement={engagement}
            period={period}
            canChange={canExport}
            canRebuild={canEdit}
          />
        </div>
      ) : null}

      {/* Dosyalar "Yükle"den seçilir ya da sayfaya bırakılır; burada yalnız
          sonuçlar görünür. */}
      {canUpload ? (
        <SmartDropZone
          bare
          handle={dropRef}
          page={dropPageOf("auto")}
          canUpload
          hint={t("office.month.drop_hint_auto")}
          process={processDrop}
          onSettled={refresh}
        />
      ) : null}

      {/* Tür kartları: Tümü başta, kaydı olan türler, boş türler sonda ve
          soluk; kayıt sayısı, dikkat isteyen sayısı ve Luca aktarımı. Telefonda
          yatay kayar. */}
      <div
        role="tablist"
        aria-label={t("office.month.kinds_label")}
        className="-mx-1 flex items-stretch gap-1.5 overflow-x-auto px-1 pb-1 md:flex-wrap md:overflow-visible"
        data-testid="month-tabs"
      >
        {orderedTabs.map((x) => {
          const on = x.tab === tab;
          const st = x.tab ? stateOf(x.tab) : undefined;
          const sent = transferText(t, st, date);
          const empty = !!x.tab && !x.total;
          return (
            <Button
              key={x.tab || "all"}
              type="button"
              variant="ghost"
              role="tab"
              aria-selected={on}
              onClick={() => {
                setParam(MONTH_KIND_PARAM, x.tab || null);
                clearSelection();
              }}
              className={cn(
                "border-line flex h-auto min-w-24 shrink-0 flex-col items-start gap-0 rounded-md border px-3 py-1.5 text-left text-sm font-normal whitespace-normal transition-colors",
                on
                  ? "border-brand bg-brand-tint/50"
                  : "bg-surface hover:bg-surface-2",
                empty &&
                  !on &&
                  "text-muted-foreground border-dashed opacity-70",
              )}
              data-testid={`month-tab-${x.tab || "all"}`}
              data-total={x.total}
              data-problems={x.problems}
              data-empty={empty || undefined}
            >
              <span className="font-medium">
                {x.tab
                  ? t(`office.month.kind_short.${x.tab}`)
                  : t("office.month.tab_all")}{" "}
                <Figure>{x.total}</Figure>
              </span>
              <span
                className={cn(
                  "text-xs",
                  x.problems
                    ? "text-status-warning"
                    : x.total
                      ? "text-status-approved"
                      : "text-muted-foreground",
                )}
              >
                {x.problems
                  ? recordsView
                    ? t("office.month_records.tab_attention", {
                        count: x.problems,
                      })
                    : t("office.month.tab_problems", { count: x.problems })
                  : x.total
                    ? t("office.month.tab_clean")
                    : t("office.month.tab_empty")}
              </span>
              {sent ? (
                <span
                  className={cn(
                    "text-[11px]",
                    isOpenState(st)
                      ? "text-status-review"
                      : "text-muted-foreground",
                  )}
                  data-testid={`month-tab-transfer-${x.tab}`}
                  data-state={st?.state}
                >
                  {sent}
                </span>
              ) : null}
            </Button>
          );
        })}
      </div>

      {recordsView ? (
        preview.isLoading || (monthRecords.isLoading && !records.length) ? (
          <Skeleton className="h-96 w-full" />
        ) : preview.isError && monthRecords.isError ? (
          <EmptyState title={t("office.api.load_error")} />
        ) : !records.length && !tab ? (
          <EmptyState
            title={t("office.month.empty", { count: 0 })}
            description={t("office.month.empty_hint")}
          />
        ) : tab && !current.total ? (
          <KindEmpty
            kind={tab}
            canUpload={canUpload}
            onPick={pickFiles}
            sync={sync}
          />
        ) : (
          <MonthRecordsView
            key={`${engagement}:${period}:${tab}`}
            engagement={engagement}
            period={period}
            kind={tab}
            attention={problemsOnly}
            onAttention={(on) =>
              setParam(MONTH_PROBLEMS_PARAM, on ? "1" : null)
            }
            filter={recordFilter}
            onFilter={(f) => setParam(RECORD_FILTER_PARAM, f || null)}
            records={records}
            entries={entries}
            loading={monthRecords.isFetching}
            sendBar={(kinds) => {
              const ks = lucaKindsOf(kinds);
              return lucaOn ? (
                <LucaSendButton
                  engagement={engagement}
                  period={period}
                  page="month"
                  presetKinds={ks}
                  hideStates
                  variant="default"
                  label={sendLabel(ks)}
                />
              ) : (
                <Button asChild size="sm">
                  <Link href={journalsHref} data-testid="month-to-journals">
                    <Upload className="size-4" aria-hidden />
                    {t("office.luca_send.button")}
                  </Link>
                </Button>
              );
            }}
          />
        )
      ) : preview.isLoading ? (
        <Skeleton className="h-96 w-full" />
      ) : preview.isError ? (
        <LoadErrorState
          error={preview.error}
          onRetry={() => void preview.refetch()}
          testId="month-preview-error"
        />
      ) : excel ? (
        <MonthSheetView
          engagement={engagement}
          period={period}
          kind={tab}
          entries={entries}
          canEdit={canEdit}
          onRecords={() => setParam(VIEW_PARAM, null)}
        />
      ) : !entries.length && !tab ? (
        <EmptyState
          title={t("office.month.empty", { count: 0 })}
          description={t("office.month.empty_hint")}
        />
      ) : tab && !current.total ? (
        <KindEmpty
          kind={tab}
          canUpload={canUpload}
          onPick={pickFiles}
          sync={sync}
        />
      ) : (
        <>
          <div className="flex flex-wrap items-center gap-2">
            <Input
              type="search"
              className="h-8 w-64 text-xs max-md:w-full"
              placeholder={t("office.luca_preview.search")}
              aria-label={t("office.luca_preview.search")}
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
            <Button
              type="button"
              size="sm"
              variant={problemsOnly ? "secondary" : "ghost"}
              className={cn(
                "h-7 px-2 text-xs",
                problemsOnly && "bg-warn-tint text-warn hover:bg-warn-tint",
              )}
              aria-pressed={problemsOnly}
              onClick={() =>
                setParam(MONTH_PROBLEMS_PARAM, problemsOnly ? null : "1")
              }
              data-testid="month-attention-filter"
              data-count={current.problems}
            >
              <CircleAlert className="size-3.5" aria-hidden />
              {t("office.month.problems_filter")}
              <span className="tabular-nums">{current.problems}</span>
            </Button>
            <span
              className="text-muted-foreground text-xs"
              data-testid="month-shown"
            >
              {t("office.month.shown", {
                shown: filtered.length,
                total: entries.length,
              })}
            </span>
            {filtered.length ? (
              <Button
                type="button"
                size="sm"
                variant="ghost"
                className="h-7 px-2 text-xs"
                onClick={pickedEntries.length ? clearSelection : selectShown}
                data-testid="month-select-shown"
              >
                {pickedEntries.length
                  ? t("office.month.clear_selection")
                  : t("office.month.select_shown", { count: filtered.length })}
              </Button>
            ) : null}
            {first?.truncated ? (
              <span className="text-status-warning text-xs">
                {t("office.luca_preview.truncated")}
              </span>
            ) : null}
          </div>
          {isMobile ? (
            rows.length ? (
              <EntryCards
                entries={filtered}
                selected={selected}
                onToggle={toggle}
                onOpen={(e) => setOpenUuid(e.uuid)}
              />
            ) : (
              <EmptyState
                title={
                  problemsOnly
                    ? t("office.month.no_problems")
                    : t("office.luca_preview.filtered_empty")
                }
              />
            )
          ) : (
            <div className="border-line overflow-hidden rounded-lg border">
              {rows.length ? (
                <PreviewGrid
                  rows={rows}
                  canEdit={canEdit}
                  onFix={(entry, line) => setFix({ entry, line })}
                  month={monthRow}
                />
              ) : (
                <EmptyState
                  className="m-4"
                  title={
                    problemsOnly
                      ? t("office.month.no_problems")
                      : t("office.luca_preview.filtered_empty")
                  }
                />
              )}
              <div className="border-line bg-surface-2 text-muted-foreground flex flex-wrap items-center gap-x-4 gap-y-1 border-t px-3 py-1.5 text-xs">
                <span>{t("office.month.keys_hint")}</span>
                {preview.hasNextPage || preview.isFetchingNextPage ? (
                  <span className="inline-flex items-center gap-1">
                    <Loader2 className="size-3 animate-spin" aria-hidden />
                    {t("office.luca_preview.loading_more", {
                      loaded: entries.length,
                      total: first?.total ?? entries.length,
                    })}
                  </span>
                ) : null}
              </div>
            </div>
          )}
          {first?.cari?.length ? <CariPanel cari={first.cari} /> : null}
        </>
      )}

      {/* Seçim çubuğu: fiş seçilince altta yapışkan; asıl eylem burada. */}
      {pickedEntries.length && !recordsView ? (
        <div
          role="region"
          aria-label={t("office.month.selection_bar")}
          className="border-line bg-background/95 supports-[backdrop-filter]:bg-background/80 sticky bottom-[calc(env(safe-area-inset-bottom)+0.75rem)] z-30 flex flex-wrap items-center gap-2 rounded-xl border px-3 py-2 shadow-lg backdrop-blur max-md:bottom-[calc(env(safe-area-inset-bottom)+4.5rem)]"
          data-testid="month-selection-bar"
        >
          <span className="text-sm font-medium" data-testid="month-selected">
            {t("office.month.selected", { count: pickedEntries.length })}
          </span>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            className="h-7 px-2 text-xs"
            onClick={clearSelection}
            data-testid="month-clear-selection"
          >
            <X className="size-3.5" aria-hidden />
            {t("office.month.clear_selection")}
          </Button>
          <div className="ml-auto flex flex-wrap items-center gap-2">
            {canApprove ? (
              <Button
                type="button"
                size="sm"
                variant="outline"
                disabled={approving}
                onClick={() => void approveSelected()}
                data-testid="month-approve-selected"
              >
                {approving ? (
                  <Loader2 className="size-4 animate-spin" />
                ) : (
                  <Check className="size-4" />
                )}
                {t("office.month.approve")}
              </Button>
            ) : null}
            {lucaOn ? (
              <LucaSendButton
                engagement={engagement}
                period={period}
                page="month"
                presetKinds={sendKinds}
                hideStates
                variant="default"
                label={sendLabel(sendKinds)}
              />
            ) : (
              <Button asChild size="sm">
                <Link href={journalsHref} data-testid="month-to-journals">
                  <Upload className="size-4" aria-hidden />
                  {t("office.luca_send.button")}
                </Link>
              </Button>
            )}
          </div>
        </div>
      ) : null}

      <EntrySheet
        engagement={engagement}
        entry={openEntry}
        canEdit={canEdit}
        canApprove={canApprove}
        onFix={setFix}
        onClose={() => setOpenUuid(null)}
        onChanged={refresh}
      />
      <FixDialog
        key={fix ? `${fix.entry.uuid}:${fix.line.line_no}` : "none"}
        engagement={engagement}
        target={fix}
        entries={entries}
        hasPlan={!!first?.has_plan}
        onClose={() => setFix(null)}
      />
      {changePanel && canEdit ? (
        <AccountChangePanel
          slug={slug}
          engagement={engagement}
          period={period}
          initialChange={params.get(CHANGE_PARAM)}
          onClose={() => {
            const next = new URLSearchParams(params.toString());
            next.delete(PANEL_PARAM);
            next.delete(CHANGE_PARAM);
            const qs = next.toString();
            router.replace(qs ? `${pathname}?${qs}` : pathname, {
              scroll: false,
            });
          }}
        />
      ) : null}
    </div>
  );
}

/**
 * Ay ekranı (#1167): mükellefin seçili ayı tek ekranda. Luca önizlemesinin
 * fişleri tür sekmeleriyle (kaç fiş, kaçı sorunlu, Luca'ya gitti mi),
 * sorunlu fiş renkli; fiş yan panelde onaylanır, hesap kodu değişir,
 * kaynak belgesi (masraf onayı, banka eşleştirme, fatura PDF'i) açılır.
 * Dosyalar ekrana bırakılır, entegratörden fatura çekilir, seçilen türler
 * Luca'ya aktarılır. Hiçbir şey Luca'ya bu ekrandan kendiliğinden gitmez.
 */
export function TaxpayerMonthPage({ engagement }: { engagement: string }) {
  return (
    <Suspense fallback={<Skeleton className="h-64 w-full" />}>
      <MonthInner engagement={engagement} />
    </Suspense>
  );
}
