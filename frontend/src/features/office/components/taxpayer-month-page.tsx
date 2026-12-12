"use client";

import { useQuery } from "@tanstack/react-query";
import {
  CalendarDays,
  Check,
  CircleAlert,
  CircleCheck,
  ExternalLink,
  List,
  Loader2,
  RefreshCw,
  Replace,
  Sheet as SheetIcon,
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
} from "react";
import { toast } from "sonner";

import { EmptyState } from "@/components/common/empty-state";
import { PageHeader } from "@/components/layout/page-header";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { MonthPicker } from "@/components/ui/month-picker";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { Skeleton } from "@/components/ui/skeleton";
import { permissions } from "@/config/permissions";
import { routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { cn } from "@/lib/utils";
import { useDialogs } from "@/providers/dialog-provider";
import { useLocale } from "@/providers/locale-provider";

import { useMonthTransfers } from "../hooks/use-agent-tasks";
import { useEinvoiceConnections } from "../hooks/use-einvoice-connections";
import { useJournalActions, useJournalPreview } from "../hooks/use-journals";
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
} from "../lib/luca-kinds";
import {
  buildRows,
  dateText,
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
  tabCounts,
  type DropChoice,
  type MonthTab,
} from "../lib/month-workspace";
import { relatedHref } from "../lib/related-href";
import { ALL_PERIODS, isPeriod, useUrlOfficePeriod } from "../period";
import {
  agentTaskKeys,
  agentTaskService,
} from "../services/agent-tasks.service";
import type { RelatedRecord } from "../services/related.service";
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
import { LucaSheetView } from "./luca-sheet-view";
import { Figure } from "./office-ui";
import { useSmartDropProcessor } from "./smart-drop-routes";
import { SmartDropZone, type SmartDropHandle } from "./smart-drop-zone";

const thisMonth = () => new Date().toISOString().slice(0, 7);

/** Adres parametreleri: tür sekmesi, "Sorunlu" süzgeci, Excel görünümü. */
export const MONTH_KIND_PARAM = "tur";
export const MONTH_PROBLEMS_PARAM = "sorunlu";
const VIEW_PARAM = "view";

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
 * ucu). Bağlantı yoksa görünmez.
 */
function SyncControl({ engagement }: { engagement: string }) {
  const { t } = useLocale();
  const { permissions: perms } = useTenant();
  const date = useDate();
  const { connections, sync } = useEinvoiceConnections(engagement);
  const active = (connections.data?.items ?? []).filter(
    (c) => c.state !== "draft" && c.state !== "disabled",
  );
  if (!active.length) return null;
  const last = active
    .map((c) => c.last_success_at ?? "")
    .filter(Boolean)
    .sort()
    .at(-1);
  const canSync = perms.includes(permissions.tenant.engagements.write);
  const run = async () => {
    try {
      for (const c of active) await sync.mutateAsync(c.uuid);
      toast.success(t("office.month.sync_started"));
    } catch {
      toast.error(t("office.month.sync_failed"));
    }
  };
  return (
    <span
      className="text-muted-foreground inline-flex items-center gap-2 text-xs"
      data-testid="month-sync"
    >
      {last
        ? t("office.month.sync_last", { date: date(last) })
        : t("office.month.sync_never")}
      {canSync ? (
        <Button
          type="button"
          size="sm"
          variant="ghost"
          className="h-7 px-2 text-xs"
          disabled={sync.isPending}
          onClick={() => void run()}
          data-testid="month-sync-now"
        >
          {sync.isPending ? (
            <Loader2 className="size-3.5 animate-spin" aria-hidden />
          ) : (
            <RefreshCw className="size-3.5" aria-hidden />
          )}
          {t("office.month.sync_now")}
        </Button>
      ) : null}
    </span>
  );
}

/**
 * Henüz fişe dönmemiş işler: onay bekleyen öneriler ve açık uyarılar
 * (sayı, tek satırlık sorgu). Her biri kendi ekranını bu ayla açar.
 */
function AttentionStrip({
  engagement,
  period,
}: {
  engagement: string;
  period: string;
}) {
  const { t } = useLocale();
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
  const pending = review.data?.total ?? 0;
  const open = Number(warnings.data?.total ?? 0);
  if (!pending && !open) return null;
  const q = `?period=${encodeURIComponent(period)}`;
  return (
    <div
      className="border-line bg-warn-tint/40 flex flex-wrap items-center gap-x-4 gap-y-1 rounded-lg border px-3 py-2 text-sm"
      data-testid="month-attention"
    >
      <CircleAlert className="text-status-warning size-4" aria-hidden />
      {pending ? (
        <Link
          href={`${routes.tenant.engagementReview(slug, engagement)}${q}`}
          className="hover:underline"
          data-testid="month-attention-review"
        >
          {t("office.month.attention_review", { count: pending })}
        </Link>
      ) : null}
      {open ? (
        <Link
          href={`${routes.tenant.engagementWarnings(slug, engagement)}${q}`}
          className="hover:underline"
          data-testid="month-attention-warnings"
        >
          {t("office.month.attention_warnings", { count: open })}
        </Link>
      ) : null}
    </div>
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

function MonthInner({ engagement }: { engagement: string }) {
  const { t } = useLocale();
  const { slug, permissions: perms } = useTenant();
  const { confirm } = useDialogs();
  const date = useDate();
  const { singleEntry } = useLedgerType(engagement);
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const { period: selectedPeriod, setPeriod: setGlobalPeriod } =
    useUrlOfficePeriod();
  const period = selectedPeriod ?? thisMonth();
  const setPeriod = (value: string) =>
    setGlobalPeriod(isPeriod(value) ? value : ALL_PERIODS);

  const canEdit = perms.includes(permissions.tenant.journals.write);
  const canApprove = perms.includes(permissions.tenant.journals.approve);
  const canExport = perms.includes(permissions.tenant.journals.export);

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
  const excel = params.get(VIEW_PARAM) === "excel";
  const changePanel = params.get(PANEL_PARAM) === ACCOUNT_CHANGE_PANEL;

  const [search, setSearch] = useState("");
  const [selected, setSelected] = useState<ReadonlySet<string>>(new Set());
  const [openUuid, setOpenUuid] = useState<string | null>(null);
  const [fix, setFix] = useState<FixTarget | null>(null);
  const [choice, setChoice] = useState<DropChoice>("auto");
  const [dragging, setDragging] = useState(false);
  const [approving, setApproving] = useState(false);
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
  const tabs = useMemo(() => tabCounts(first?.summary ?? null), [first]);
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

  // Sayfanın her yerine dosya bırakılabilir (alanın kendisi de alır).
  const onDragOver = (e: DragEvent) => {
    if (!e.dataTransfer.types.includes("Files")) return;
    e.preventDefault();
    if (!dragging) setDragging(true);
  };
  const onDrop = (e: DragEvent) => {
    setDragging(false);
    if (e.defaultPrevented || !e.dataTransfer.files.length) return;
    e.preventDefault();
    dropRef.current?.take(Array.from(e.dataTransfer.files));
  };

  const canUpload =
    perms.includes(permissions.tenant.invoices.write) ||
    perms.includes(permissions.tenant.receipts.write) ||
    perms.includes(permissions.tenant.bank.write);

  return (
    <div
      className={cn(
        "relative space-y-3",
        dragging && "outline-brand rounded-lg outline-2 outline-dashed",
      )}
      onDragOver={onDragOver}
      onDragLeave={(e) => {
        if (e.currentTarget === e.target) setDragging(false);
      }}
      onDrop={onDrop}
      data-testid="month-page"
    >
      <PageHeader
        title={t("office.month.title")}
        description={t("office.month.description")}
        icon={<CalendarDays className="size-6" />}
        headingLevel={2}
      />

      <div className="flex flex-wrap items-center gap-3">
        <div className="flex items-center gap-2 text-xs">
          <Label
            htmlFor="month-period"
            className="text-muted-foreground text-xs font-normal"
          >
            {t("office.api.col_period")}
          </Label>
          <MonthPicker
            id="month-period"
            stepper
            className="h-8 w-40"
            value={period}
            onChange={setPeriod}
          />
        </div>
        <SyncControl engagement={engagement} />
        <div
          role="group"
          aria-label={t("office.luca_sheet.view_label")}
          className="border-line bg-surface-2 flex items-center rounded-md border p-0.5"
        >
          {(["list", "excel"] as const).map((v) => (
            <Button
              key={v}
              type="button"
              size="sm"
              variant={(v === "excel") === excel ? "secondary" : "ghost"}
              className="h-7 px-3 text-xs"
              aria-pressed={(v === "excel") === excel}
              onClick={() =>
                setParam(VIEW_PARAM, v === "excel" ? "excel" : null)
              }
              data-testid={`month-view-${v}`}
            >
              {v === "excel" ? (
                <SheetIcon className="size-3.5" aria-hidden />
              ) : (
                <List className="size-3.5" aria-hidden />
              )}
              {t(`office.luca_sheet.view_${v}`)}
            </Button>
          ))}
        </div>
        <div className="ml-auto flex flex-wrap items-start gap-2">
          {perms.includes(permissions.tenant.bank.write) ? (
            <BankStatementUpload
              engagement={engagement}
              variant="outline"
              size="sm"
              allowUndo
              dropHandle={bankDrop}
              onImported={refresh}
            />
          ) : null}
          {canEdit ? (
            <Button
              type="button"
              size="sm"
              variant="outline"
              onClick={() => setParam(PANEL_PARAM, ACCOUNT_CHANGE_PANEL)}
              data-testid="month-account-change"
            >
              <Replace className="size-4" aria-hidden />
              {t("office.account_change.open")}
            </Button>
          ) : null}
        </div>
      </div>

      {canUpload ? (
        <SmartDropZone
          compact
          handle={dropRef}
          page={dropPageOf(choice)}
          canUpload
          hint={t(`office.month.drop_hint_${choice}`)}
          process={processDrop}
          onSettled={refresh}
          options={
            <>
              <span className="text-muted-foreground">
                {t("office.month.drop_kind")}
              </span>
              {DROP_CHOICES.map((c) => (
                <Button
                  key={c}
                  type="button"
                  size="sm"
                  variant={choice === c ? "secondary" : "ghost"}
                  className="h-6 px-2 text-xs"
                  aria-pressed={choice === c}
                  onClick={() => setChoice(c)}
                  data-testid={`month-drop-${c}`}
                >
                  {t(`office.month.drop_${c}`)}
                </Button>
              ))}
            </>
          }
        />
      ) : null}

      <AttentionStrip engagement={engagement} period={period} />

      {/* Tür sekmeleri: fiş sayısı, sorunlu sayısı ve Luca aktarımı. */}
      <div className="flex flex-wrap items-stretch gap-1.5">
        <div
          role="tablist"
          aria-label={t("office.month.kinds_label")}
          className="flex flex-wrap items-stretch gap-1.5"
          data-testid="month-tabs"
        >
          {tabs.map((x) => {
            const on = x.tab === tab;
            const st = x.tab ? stateOf(x.tab) : undefined;
            const sent = transferText(t, st, date);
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
                  "border-line flex h-auto min-w-28 flex-col items-start gap-0 rounded-md border px-3 py-1.5 text-left text-sm font-normal whitespace-normal transition-colors",
                  on
                    ? "border-brand bg-brand-tint/50"
                    : "bg-surface hover:bg-surface-2",
                )}
                data-testid={`month-tab-${x.tab || "all"}`}
                data-total={x.total}
                data-problems={x.problems}
              >
                <span className="font-medium">
                  {x.tab
                    ? t(`office.luca_preview.kind.${x.tab}`)
                    : t("office.month.tab_all")}{" "}
                  <Figure>{x.total}</Figure>
                </span>
                <span
                  className={cn(
                    "text-xs",
                    x.problems ? "text-status-warning" : "text-status-approved",
                  )}
                >
                  {x.problems
                    ? t("office.month.tab_problems", { count: x.problems })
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
        <Button
          type="button"
          variant="ghost"
          aria-pressed={problemsOnly}
          onClick={() =>
            setParam(MONTH_PROBLEMS_PARAM, problemsOnly ? null : "1")
          }
          className={cn(
            "flex h-auto min-w-24 flex-col items-start gap-0 rounded-md border px-3 py-1.5 text-left text-sm font-normal whitespace-normal transition-colors",
            problemsOnly
              ? "border-status-warning bg-warn-tint/60"
              : "border-line bg-surface hover:bg-surface-2",
          )}
          data-testid="month-tab-problems"
          data-problems={current.problems}
        >
          <span className="text-status-warning inline-flex items-center gap-1 font-medium">
            <CircleAlert className="size-3.5" aria-hidden />
            {t("office.month.problems_filter")}{" "}
            <Figure>{current.problems}</Figure>
          </span>
          <span className="text-muted-foreground text-xs">
            {problemsOnly
              ? t("office.month.problems_on")
              : t("office.month.problems_off")}
          </span>
        </Button>
      </div>

      {/* Seçim ve aktarım çubuğu. */}
      <div
        className="border-line bg-surface flex flex-wrap items-center gap-2 rounded-lg border px-3 py-2 text-sm"
        data-testid="month-actions"
      >
        {pickedEntries.length ? (
          <span data-testid="month-selected">
            {t("office.month.selected", { count: pickedEntries.length })}
          </span>
        ) : (
          <span className="text-muted-foreground text-xs">
            {t("office.month.select_hint")}
          </span>
        )}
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
        <div className="ml-auto flex flex-wrap items-start gap-2">
          {pickedEntries.length && canApprove ? (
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
          <LucaSendButton
            engagement={engagement}
            period={period}
            page="month"
            presetKinds={sendKinds}
            hideStates
            label={
              sendKinds.length
                ? t("office.month.send_kinds", {
                    kinds: sendKinds
                      .map((k) => t(`office.luca_helper.file_${k}`))
                      .join(", "),
                  })
                : undefined
            }
          />
          {!lucaOn ? (
            <Button asChild size="sm" variant="outline">
              <Link
                href={`${routes.tenant.engagementJournals(slug, engagement)}?period=${encodeURIComponent(period)}`}
                data-testid="month-to-journals"
              >
                {t("office.month.to_journals")}
              </Link>
            </Button>
          ) : null}
        </div>
      </div>

      {engagement ? (
        <LucaLineModeControl
          key={engagement}
          engagement={engagement}
          period={period}
          canChange={canExport}
          canRebuild={canEdit}
        />
      ) : null}

      {preview.isLoading ? (
        <Skeleton className="h-96 w-full" />
      ) : preview.isError ? (
        <EmptyState title={t("office.api.load_error")} />
      ) : !entries.length ? (
        <EmptyState
          title={t("office.month.empty", { count: 0 })}
          description={t("office.month.empty_hint")}
        />
      ) : excel ? (
        <LucaSheetView
          engagement={engagement}
          period={period}
          kind={tab}
          canEdit={canEdit}
        />
      ) : (
        <>
          <div className="flex flex-wrap items-center gap-2">
            <Input
              type="search"
              className="h-8 w-64 text-xs"
              placeholder={t("office.luca_preview.search")}
              aria-label={t("office.luca_preview.search")}
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
            <span
              className="text-muted-foreground text-xs"
              data-testid="month-shown"
            >
              {t("office.month.shown", {
                shown: filtered.length,
                total: entries.length,
              })}
            </span>
            {first?.truncated ? (
              <span className="text-status-warning text-xs">
                {t("office.luca_preview.truncated")}
              </span>
            ) : null}
          </div>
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
          {first?.cari?.length ? <CariPanel cari={first.cari} /> : null}
        </>
      )}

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
