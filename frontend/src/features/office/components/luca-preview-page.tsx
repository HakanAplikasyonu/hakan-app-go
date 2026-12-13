"use client";

import {
  ArrowRight,
  CircleAlert,
  CircleCheck,
  FileSearch,
  PanelRightOpen,
  Info,
  List,
  Loader2,
  PencilLine,
  Replace,
  Sheet,
} from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import {
  Suspense,
  useCallback,
  useMemo,
  useState,
  type KeyboardEvent,
} from "react";
import { toast } from "sonner";

import { EmptyState } from "@/components/common/empty-state";
import { PageHeader } from "@/components/layout/page-header";
import { StatusPill, type StatusTone } from "@/components/tables";
import {
  AsyncCombobox,
  type ComboboxOption,
} from "@/components/ui/async-combobox";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { FilterChip } from "@/components/ui/filter-chip";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { MonthPicker } from "@/components/ui/month-picker";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { EXPORT_ANCHOR, routes } from "@/config/routes";
import { permissions } from "@/config/permissions";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useRowWindow } from "@/hooks/use-row-window";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import { useEngagementScope } from "../engagement-scope";
import { useJournalActions, useJournalPreview } from "../hooks/use-journals";
import {
  ACCOUNT_CHANGE_PANEL,
  CHANGE_PARAM,
  PANEL_PARAM,
} from "../lib/account-change";
import { formatAmount } from "../lib/decimal";
import { rowState, type RowState } from "../lib/month-workspace";
import { journalErrorText } from "../lib/journal-error";
import {
  ACCOUNT_CODE,
  PREVIEW_KINDS,
  buildRows,
  cariCounts,
  dateText,
  entryIssues,
  filterEntries,
  issueLong,
  issueTone,
  moveActive,
  sameKindLines,
  scrollToRow,
  summarize,
  type GridRow,
  type NavKey,
  type PreviewCari,
  type PreviewEntry,
  type PreviewIssue,
  type PreviewKind,
  type PreviewLine,
} from "../lib/luca-preview";
import { ALL_PERIODS, isPeriod, useUrlOfficePeriod } from "../period";
import { reviewService } from "../services/review.service";
import {
  ENGAGEMENT_PARAM,
  EngagementPicker,
  useSelectedEngagement,
} from "./engagement-picker";
import { AccountChangePanel } from "./account-change-panel";
import { LucaLineModeControl } from "./luca-line-mode-control";
import { LucaSheetView } from "./luca-sheet-view";
import { Figure, Panel } from "./office-ui";

const thisMonth = () => new Date().toISOString().slice(0, 7);

/** Address parameter of the view: "excel" = Excel görünümü. */
const VIEW_PARAM = "view";

/** Row height of the grid (px); fixed, so only visible rows render. */
const ROW_H = 28;

/**
 * Columns in the order of Luca's fiş screen / fiş Excel: Fiş No, Fiş
 * Tarihi, Belge Türü, Hesap Kodu, Hesap Adı, Detay Açıklama, Evrak No,
 * Evrak Tarihi, Borç, Alacak, KDV, TC/Vergi No, then the checks.
 */
const GRID_COLS =
  "grid-cols-[4rem_5.5rem_3.5rem_8.5rem_minmax(10rem,1fr)_minmax(12rem,1.4fr)_8rem_5.5rem_7.5rem_7.5rem_3.5rem_6.5rem_minmax(11rem,1fr)]";
const MIN_W = "min-w-[1360px]";

// Ay ekranıyla aynı renk dili: taslak mavi, onaylı yeşil, aktarılan soluk.
const statusTone: Record<PreviewEntry["status"], StatusTone> = {
  draft: "info",
  approved: "ok",
  exported: "neutral",
};

const toneText: Record<ReturnType<typeof issueTone>, string> = {
  danger: "text-status-blocking",
  warn: "text-status-warning",
  info: "text-muted-foreground",
};

function IssueBadge({ issue }: { issue: PreviewIssue }) {
  const { t, locale } = useLocale();
  const long = issueLong(t, issue, locale);
  return (
    <span
      className={cn(
        "inline-flex shrink-0 items-center gap-0.5 text-[11px] leading-none whitespace-nowrap",
        toneText[issueTone(issue)],
      )}
      title={long}
      data-issue={issue.code}
    >
      <CircleAlert className="size-3" aria-hidden />
      {t(`office.luca_preview.issue.${issue.code}`)}
      <span className="sr-only">: {long}</span>
    </span>
  );
}

function Issues({ issues }: { issues: PreviewIssue[] }) {
  if (!issues.length) return null;
  return (
    <span className="flex min-w-0 items-center gap-2 overflow-hidden">
      {issues.map((is, i) => (
        <IssueBadge key={`${is.code}-${i}`} issue={is} />
      ))}
    </span>
  );
}

/**
 * Ay ekranı (#1167): fiş satırında seçim kutusu, ayrıntı düğmesi ve durum
 * rengi (sorunlu fiş renkli sol kenar, hazır fiş yeşil tik).
 */
export type MonthRowProps = {
  selected: ReadonlySet<string>;
  onToggle: (entry: PreviewEntry) => void;
  onOpen: (entry: PreviewEntry) => void;
};

const STATE_ROW: Record<RowState, string> = {
  blocked: "border-l-4 border-l-status-blocking bg-danger-tint",
  problem: "border-l-4 border-l-status-warning bg-warn-tint",
  ready: "border-l-4 border-l-status-approved",
  exported: "border-l-4 border-l-transparent",
};

/**
 * Sorunlu fişin bütün bloğu (satırlar ve toplam) açık renkli zeminde,
 * solda aynı renkli şeritle: fiş bir bakışta ayrılır.
 */
const STATE_BLOCK: Record<RowState, string> = {
  blocked: "border-l-4 border-l-status-blocking bg-danger-tint/40",
  problem: "border-l-4 border-l-status-warning bg-warn-tint/40",
  ready: "border-l-4 border-l-transparent",
  exported: "border-l-4 border-l-transparent",
};

/** Fiş başlığında görünen sorun metni: ilki uzun, kalanı sayı. */
function IssueText({ issues }: { issues: PreviewIssue[] }) {
  const { t, locale } = useLocale();
  if (!issues.length) return null;
  const first = issues[0];
  return (
    <span
      className={cn(
        "inline-flex min-w-0 items-center gap-1 text-[11px] font-medium",
        toneText[issueTone(first)],
      )}
      data-testid="month-entry-issue-text"
    >
      <CircleAlert className="size-3 shrink-0" aria-hidden />
      <span className="truncate">{issueLong(t, first, locale)}</span>
      {issues.length > 1 ? (
        <span className="shrink-0">
          {t("office.month.more_issues", { count: issues.length - 1 })}
        </span>
      ) : null}
    </span>
  );
}

const cell = "truncate px-2";
const num = "px-2 text-right tabular-nums";

/** One grid row (voucher header, line or voucher total). */
function Row({
  row,
  index,
  active,
  canEdit,
  onActivate,
  onFix,
  month,
}: {
  row: GridRow;
  index: number;
  active: boolean;
  canEdit: boolean;
  onActivate: (index: number) => void;
  onFix: (entry: PreviewEntry, line: PreviewLine) => void;
  month?: MonthRowProps;
}) {
  const { t, locale } = useLocale();
  const base = cn(
    "absolute inset-x-0 grid items-center text-xs",
    GRID_COLS,
    active && "ring-ring bg-brand-tint/60 ring-1 ring-inset",
  );
  const style = { top: index * ROW_H, height: ROW_H };
  const common = {
    id: `lp-row-${index}`,
    role: "row" as const,
    "aria-rowindex": index + 2,
    "aria-selected": active,
    style,
    onMouseDown: () => onActivate(index),
  };
  if (row.type === "entry") {
    const e = row.entry;
    const issues = entryIssues(e);
    const state = rowState(e);
    return (
      <div
        {...common}
        className={cn(
          base,
          "bg-surface-2 border-line border-t font-medium",
          month && STATE_ROW[state],
        )}
        data-testid="luca-preview-entry"
        data-state={month ? state : undefined}
        data-entry={e.uuid}
        onDoubleClick={month ? () => month.onOpen(e) : undefined}
      >
        <span
          role="gridcell"
          className={cn(cell, "flex items-center gap-1.5 tabular-nums")}
        >
          {month ? (
            <Checkbox
              checked={month.selected.has(e.uuid)}
              onCheckedChange={() => month.onToggle(e)}
              aria-label={t("office.month.select_entry", { no: e.entry_no })}
              tabIndex={-1}
              data-testid="month-select-entry"
            />
          ) : null}
          {e.entry_no}
        </span>
        <span role="gridcell" className={cn(cell, "tabular-nums")}>
          {dateText(e.entry_date, locale)}
        </span>
        <span role="gridcell" className={cell}>
          {e.luca_document_type ?? ""}
        </span>
        <span
          role="gridcell"
          className="col-span-9 flex min-w-0 items-center gap-2 px-2"
        >
          <span className="text-muted-foreground shrink-0 font-normal">
            {t(`office.luca_preview.kind.${e.kind}`)}
          </span>
          <span className="truncate" title={e.description}>
            {e.description || "—"}
          </span>
          <StatusPill tone={statusTone[e.status]} className="py-0">
            {t(`office.luca_preview.status.${e.status}`)}
          </StatusPill>
          {month ? <IssueText issues={issues} /> : null}
          {month ? (
            <Button
              type="button"
              variant="ghost"
              size="icon-xs"
              className="text-muted-foreground hover:text-foreground ml-auto size-5"
              onClick={() => month.onOpen(e)}
              aria-label={t("office.month.open_entry", { no: e.entry_no })}
              tabIndex={-1}
              data-testid="month-open-entry"
            >
              <PanelRightOpen className="size-3.5" aria-hidden />
            </Button>
          ) : null}
        </span>
        <span
          role="gridcell"
          className="flex min-w-0 items-center gap-2 px-2 font-normal"
        >
          {month && state === "ready" ? (
            <span
              className="text-status-approved inline-flex items-center gap-1 text-[11px]"
              data-testid="month-entry-ready"
            >
              <CircleCheck className="size-3" aria-hidden />
              {t("office.month.ready")}
            </span>
          ) : null}
          {/* Ay ekranında sorun metni fiş başlığında görünür. */}
          {month ? null : <Issues issues={issues} />}
        </span>
      </div>
    );
  }
  if (row.type === "total") {
    const tot = row.totals;
    return (
      <div
        {...common}
        className={cn(
          base,
          "border-line text-muted-foreground border-b",
          month && STATE_BLOCK[rowState(row.entry)],
        )}
      >
        <span role="gridcell" className="col-span-8 px-2 text-right">
          {t("office.luca_preview.entry_total")}
        </span>
        <span role="gridcell" className={cn(num, "border-line border-t")}>
          {formatAmount(tot.debit)}
        </span>
        <span role="gridcell" className={cn(num, "border-line border-t")}>
          {formatAmount(tot.credit)}
        </span>
        <span role="gridcell" className="col-span-2" />
        <span role="gridcell" className="px-2">
          {tot.balanced ? (
            <span className="text-status-approved inline-flex items-center gap-1">
              <CircleCheck className="size-3" aria-hidden />
              {t("office.luca_preview.balanced")}
            </span>
          ) : (
            <span className="text-status-blocking inline-flex items-center gap-1">
              <CircleAlert className="size-3" aria-hidden />
              {t("office.luca_preview.difference", {
                amount: formatAmount(tot.difference),
              })}
            </span>
          )}
        </span>
      </div>
    );
  }
  const { entry, line, issues } = row;
  const editable = canEdit && entry.editable;
  return (
    <div
      {...common}
      className={cn(base, month && STATE_BLOCK[rowState(entry)])}
      data-testid="luca-preview-line"
    >
      <span role="gridcell" className={cn(cell, "text-muted-foreground")}>
        {line.line_no}
      </span>
      <span role="gridcell" />
      <span role="gridcell" />
      <span
        role="gridcell"
        className="flex min-w-0 items-center gap-1 px-2 font-mono"
      >
        <span className="truncate" title={line.account}>
          {line.account}
        </span>
        {editable ? (
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            className="text-muted-foreground hover:text-foreground size-5"
            onClick={() => onFix(entry, line)}
            aria-label={t("office.luca_preview.fix_line", {
              entry: entry.entry_no,
              line: line.line_no,
            })}
            tabIndex={-1}
          >
            <PencilLine className="size-3" aria-hidden />
          </Button>
        ) : null}
      </span>
      <span role="gridcell" className={cell} title={line.account_name}>
        {line.account_name ?? ""}
      </span>
      <span role="gridcell" className={cell} title={line.description}>
        {line.description}
      </span>
      <span role="gridcell" className={cell} title={line.document_no}>
        {line.document_no ?? ""}
      </span>
      <span role="gridcell" className={cn(cell, "tabular-nums")}>
        {dateText(line.document_date, locale)}
      </span>
      <span role="gridcell" className={num}>
        {line.debit && line.debit !== "0" ? formatAmount(line.debit) : ""}
      </span>
      <span role="gridcell" className={num}>
        {line.credit && line.credit !== "0" ? formatAmount(line.credit) : ""}
      </span>
      <span role="gridcell" className={cn(num, "text-muted-foreground")}>
        {line.vat_rate ? `%${Number(line.vat_rate)}` : ""}
      </span>
      <span role="gridcell" className={cn(cell, "tabular-nums")}>
        {line.tax_id ?? ""}
      </span>
      <span role="gridcell" className="min-w-0 px-2">
        <Issues issues={issues} />
      </span>
    </div>
  );
}

/** Dense, virtualized voucher list with keyboard navigation. */
export function PreviewGrid({
  rows,
  canEdit,
  onFix,
  month,
}: {
  rows: GridRow[];
  canEdit: boolean;
  onFix: (entry: PreviewEntry, line: PreviewLine) => void;
  /** Ay ekranı: seçim ve ayrıntı paneli. */
  month?: MonthRowProps;
}) {
  const { t } = useLocale();
  const [active, setActive] = useState(0);
  const count = rows.length;
  const current = Math.min(active, Math.max(0, count - 1));

  // One header row stays on top of the scroller.
  const { ref, setRef, onScroll, viewport, start, end } = useRowWindow({
    count,
    rowHeight: ROW_H,
    headerHeight: ROW_H,
  });
  const go = useCallback(
    (index: number) => {
      setActive(index);
      const el = ref.current;
      if (!el) return;
      const next = scrollToRow(index, el.scrollTop, viewport, ROW_H);
      if (next !== el.scrollTop) el.scrollTop = next;
    },
    [ref, viewport],
  );
  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    const keys: NavKey[] = [
      "ArrowDown",
      "ArrowUp",
      "PageDown",
      "PageUp",
      "Home",
      "End",
    ];
    if ((keys as string[]).includes(e.key)) {
      e.preventDefault();
      go(
        moveActive(
          current,
          e.key as NavKey,
          count,
          Math.floor(viewport / ROW_H) - 1,
        ),
      );
      return;
    }
    if (e.key === "Enter" || e.key === "F2") {
      const row = rows[current];
      if (row?.type === "line" && canEdit && row.entry.editable) {
        e.preventDefault();
        onFix(row.entry, row.line);
      } else if (row?.type === "entry" && month) {
        e.preventDefault();
        month.onOpen(row.entry);
      }
    }
    // Boşluk: ay ekranında fişi seçer / seçimi kaldırır.
    if (e.key === " " && month) {
      const row = rows[current];
      if (row) {
        e.preventDefault();
        month.onToggle(row.entry);
      }
    }
  };

  const headers = [
    "entry_no",
    "entry_date",
    "doc_type",
    "account",
    "account_name",
    "description",
    "document_no",
    "document_date",
    "debit",
    "credit",
    "vat",
    "tax_id",
    "checks",
  ];
  return (
    <div
      ref={setRef}
      role="grid"
      tabIndex={0}
      aria-label={t("office.luca_preview.grid_label")}
      aria-rowcount={count + 1}
      aria-colcount={headers.length}
      aria-activedescendant={count ? `lp-row-${current}` : undefined}
      onKeyDown={onKeyDown}
      onScroll={onScroll}
      className="focus-visible:ring-ring relative h-[min(68vh,44rem)] overflow-auto focus-visible:ring-2 focus-visible:outline-none"
      data-testid="luca-preview-grid"
    >
      <div className={MIN_W}>
        <div
          role="row"
          aria-rowindex={1}
          className={cn(
            "bg-surface border-line text-muted-foreground sticky top-0 z-10 grid items-center border-b text-[11px] font-medium",
            GRID_COLS,
          )}
          style={{ height: ROW_H }}
        >
          {headers.map((h) => (
            <span
              key={h}
              role="columnheader"
              className={cn(
                "truncate px-2",
                (h === "debit" || h === "credit" || h === "vat") &&
                  "text-right",
              )}
            >
              {t(`office.luca_preview.col.${h}`)}
            </span>
          ))}
        </div>
        <div className="relative" style={{ height: count * ROW_H }}>
          {rows.slice(start, end).map((row, i) => (
            <Row
              key={row.key}
              row={row}
              index={start + i}
              active={start + i === current}
              canEdit={canEdit}
              onActivate={setActive}
              onFix={onFix}
              month={month}
            />
          ))}
        </div>
      </div>
    </div>
  );
}

export type FixTarget = { entry: PreviewEntry; line: PreviewLine };

/**
 * Hesap kodu düzeltme: a code from the taxpayer's plan (searched by code or
 * name) for one line or for the same kind of lines in this preview. The
 * change goes to the voucher drafts (like "Hesabı düzelt"); approved and
 * exported vouchers do not change and nothing is sent to Luca.
 */
export function FixDialog({
  engagement,
  target,
  entries,
  hasPlan,
  onClose,
}: {
  engagement: string;
  target: FixTarget | null;
  entries: PreviewEntry[];
  hasPlan: boolean;
  onClose: () => void;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { setLineAccount, setLineAccounts } = useJournalActions(
    slug,
    engagement,
  );
  const [account, setAccount] = useState("");
  const [typed, setTyped] = useState("");
  const [scope, setScope] = useState<"line" | "kind">("line");
  const same = useMemo(
    () => (target ? sameKindLines(entries, target.entry, target.line) : []),
    [entries, target],
  );
  const loadOptions = useCallback(
    async (q: string): Promise<ComboboxOption[]> => {
      const page = await reviewService.accounts(slug, engagement, q);
      return page.items.map((a) => ({
        value: a.code,
        label: `${a.code} ${a.name}`,
        description: a.is_leaf
          ? undefined
          : t("office.luca_preview.fix_parent_account"),
        disabled: !a.is_leaf,
      }));
    },
    [slug, engagement, t],
  );
  if (!target) return null;
  const code = (account || typed).trim();
  const valid = ACCOUNT_CODE.test(code) && code !== target.line.account;
  const pending = setLineAccount.isPending || setLineAccounts.isPending;
  const done = (n: number, skipped: number) => {
    toast.success(
      skipped
        ? t("office.luca_preview.fixed_skipped", {
            count: n,
            skipped,
            account: code,
          })
        : t("office.luca_preview.fixed", { count: n, account: code }),
    );
    onClose();
  };
  const fail = (err: unknown) =>
    toast.error(journalErrorText(t, err, t("office.journals.action_error")));
  const submit = () => {
    if (!valid) return;
    if (scope === "kind" && same.length > 1) {
      setLineAccounts.mutate(
        { lines: same, account: code },
        {
          onSuccess: (r) => done(r.updated, r.skipped.length),
          onError: fail,
        },
      );
      return;
    }
    setLineAccount.mutate(
      { draft: target.entry.uuid, line: target.line.line_no, account: code },
      { onSuccess: () => done(1, 0), onError: fail },
    );
  };
  return (
    <Dialog open onOpenChange={(open) => (open ? null : onClose())}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>
            {t("office.luca_preview.fix_title", {
              entry: target.entry.entry_no,
              line: target.line.line_no,
            })}
          </DialogTitle>
          <DialogDescription>
            {t("office.luca_preview.fix_description", {
              account: target.line.account,
              name: target.line.account_name ?? "",
            })}
          </DialogDescription>
        </DialogHeader>
        <div className="space-y-4">
          {hasPlan ? (
            <div className="space-y-1.5">
              <Label htmlFor="lp-fix-account">
                {t("office.luca_preview.fix_pick")}
              </Label>
              <AsyncCombobox
                id="lp-fix-account"
                value={account}
                onValueChange={setAccount}
                loadOptions={loadOptions}
                placeholder={t("office.luca_preview.fix_pick_placeholder")}
                searchPlaceholder={t("office.luca_preview.fix_search")}
                emptyText={t("office.luca_preview.fix_none")}
              />
            </div>
          ) : (
            <div className="space-y-1.5">
              <Label htmlFor="lp-fix-typed">
                {t("office.luca_preview.fix_type")}
              </Label>
              <Input
                id="lp-fix-typed"
                className="font-mono"
                placeholder="770.01"
                value={typed}
                onChange={(e) => setTyped(e.target.value)}
              />
              <p className="text-muted-foreground text-xs">
                {t("office.luca_preview.fix_no_plan")}
              </p>
            </div>
          )}
          {same.length > 1 ? (
            <RadioGroup
              value={scope}
              onValueChange={(v) => setScope(v as "line" | "kind")}
              className="gap-2"
            >
              <Label className="flex items-center gap-2 font-normal">
                <RadioGroupItem value="line" />
                {t("office.luca_preview.fix_scope_line")}
              </Label>
              <Label className="flex items-center gap-2 font-normal">
                <RadioGroupItem value="kind" />
                {t("office.luca_preview.fix_scope_kind", {
                  count: same.length,
                  account: target.line.account,
                  kind: t(`office.luca_preview.kind.${target.entry.kind}`),
                })}
              </Label>
            </RadioGroup>
          ) : null}
          <p className="text-muted-foreground flex gap-1.5 text-xs">
            <Info className="mt-0.5 size-3.5 shrink-0" aria-hidden />
            {t("office.luca_preview.fix_note")}
          </p>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {t("office.luca_preview.fix_cancel")}
          </Button>
          <Button disabled={!valid || pending} onClick={submit}>
            {pending ? <Loader2 className="size-4 animate-spin" /> : null}
            {t("office.luca_preview.fix_apply")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

const cariTone: Record<PreviewCari["status"], StatusTone> = {
  known: "ok",
  will_open: "warn",
  conflict: "danger",
};

/** The period's counterparties: Luca cari code, to be opened, conflicts. */
export function CariPanel({ cari }: { cari: PreviewCari[] }) {
  const { t } = useLocale();
  const counts = cariCounts(cari);
  return (
    <Panel
      title={t("office.luca_preview.cari_title")}
      description={
        cari.length
          ? t("office.luca_preview.cari_summary", {
              total: cari.length,
              known: counts.known,
              will_open: counts.will_open,
              conflict: counts.conflict,
            })
          : t("office.luca_preview.cari_empty")
      }
    >
      {cari.length ? (
        <div className="max-h-80 overflow-auto">
          <Table className="text-xs" data-testid="luca-preview-cari">
            <TableHeader className="bg-surface sticky top-0">
              <TableRow>
                {(
                  [
                    "name",
                    "tax_id",
                    "main",
                    "memory",
                    "used",
                    "entries",
                    "status",
                  ] as const
                ).map((c) => (
                  <TableHead
                    key={c}
                    className={cn(
                      "h-8 px-3 text-xs",
                      c === "entries" && "text-right",
                    )}
                  >
                    {t(`office.luca_preview.cari_col.${c}`)}
                  </TableHead>
                ))}
              </TableRow>
            </TableHeader>
            <TableBody>
              {cari.map((c) => (
                <TableRow key={`${c.tax_id}-${c.main_code}`}>
                  <TableCell
                    className="max-w-64 truncate px-3 py-1"
                    title={c.name}
                  >
                    {c.name || "—"}
                  </TableCell>
                  <TableCell className="px-3 py-1 tabular-nums">
                    {c.tax_id}
                  </TableCell>
                  <TableCell className="px-3 py-1 font-mono">
                    {c.main_code}
                  </TableCell>
                  <TableCell className="px-3 py-1 font-mono">
                    {c.account ?? "—"}
                  </TableCell>
                  <TableCell className="px-3 py-1 font-mono">
                    {c.used.join(", ") || "—"}
                  </TableCell>
                  <TableCell className="px-3 py-1 text-right tabular-nums">
                    {c.entries}
                  </TableCell>
                  <TableCell className="px-3 py-1">
                    <StatusPill tone={cariTone[c.status]} className="py-0">
                      {t(`office.luca_preview.cari_status.${c.status}`)}
                    </StatusPill>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
          <p className="text-muted-foreground px-3 py-2 text-xs">
            {t("office.luca_preview.cari_note")}
          </p>
        </div>
      ) : null}
    </Panel>
  );
}

function LucaPreviewInner() {
  const { t } = useLocale();
  const { slug, permissions: perms } = useTenant();
  const scope = useEngagementScope();
  const { options, selected, select, isLoading, isError } =
    useSelectedEngagement(slug, scope);
  const engagement = scope ?? selected?.engagement ?? "";
  const { period: selectedPeriod, setPeriod: setGlobalPeriod } =
    useUrlOfficePeriod();
  const period = selectedPeriod ?? thisMonth();
  const setPeriod = (value: string) =>
    setGlobalPeriod(isPeriod(value) ? value : ALL_PERIODS);
  const preview = useJournalPreview(slug, engagement, period);
  const canEdit = perms.includes(permissions.tenant.journals.write);

  const [kind, setKind] = useState<PreviewKind | "">("");
  const [problemsOnly, setProblemsOnly] = useState(false);
  const [search, setSearch] = useState("");
  const [fix, setFix] = useState<FixTarget | null>(null);
  // Excel görünümü (?view=excel): kept in the address, so a reload stays.
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const excel = params.get(VIEW_PARAM) === "excel";
  const setExcel = (on: boolean) => {
    const next = new URLSearchParams(params.toString());
    if (on) next.set(VIEW_PARAM, "excel");
    else next.delete(VIEW_PARAM);
    const qs = next.toString();
    router.replace(qs ? `${pathname}?${qs}` : pathname, { scroll: false });
  };
  // Toplu hesap değişikliği (#1154): ?panel=account-change opens it (the
  // Co-pilot command bar links here).
  const changePanel = params.get(PANEL_PARAM) === ACCOUNT_CHANGE_PANEL;
  const setChangePanel = (on: boolean) => {
    const next = new URLSearchParams(params.toString());
    if (on) next.set(PANEL_PARAM, ACCOUNT_CHANGE_PANEL);
    else {
      next.delete(PANEL_PARAM);
      // A proposal the Co-pilot recorded opens only once.
      next.delete(CHANGE_PARAM);
    }
    const qs = next.toString();
    router.replace(qs ? `${pathname}?${qs}` : pathname, { scroll: false });
  };

  const pages = preview.data?.pages;
  const entries = useMemo(() => (pages ?? []).flatMap((p) => p.items), [pages]);
  const first = pages?.[0];
  const filtered = useMemo(
    () => filterEntries(entries, { kind, problemsOnly, search }),
    [entries, kind, problemsOnly, search],
  );
  const rows = useMemo(() => buildRows(filtered), [filtered]);
  const shown = useMemo(() => summarize(filtered), [filtered]);
  const whole = useMemo(() => summarize(entries), [entries]);
  const onFix = useCallback(
    (entry: PreviewEntry, line: PreviewLine) => setFix({ entry, line }),
    [],
  );

  const transferHref = `${
    scope
      ? routes.tenant.engagementJournals(slug, engagement)
      : `${routes.tenant.journals(slug)}?${ENGAGEMENT_PARAM}=${encodeURIComponent(engagement)}&period=${encodeURIComponent(period)}`
  }#${EXPORT_ANCHOR}`;

  const header = (
    <PageHeader
      title={t("office.luca_preview.title")}
      description={t("office.luca_preview.description")}
      icon={<FileSearch className="size-6" />}
      headingLevel={scope ? 2 : 1}
    />
  );
  if (!scope && isLoading)
    return (
      <div className="space-y-4">
        {header}
        <Skeleton className="h-64 w-full" />
      </div>
    );
  if (!scope && (isError || options.length === 0))
    return (
      <div className="space-y-4">
        {header}
        <EmptyState
          title={
            isError
              ? t("office.api.load_error")
              : t("office.api.no_engagements")
          }
        />
      </div>
    );

  const loadingMore = preview.hasNextPage || preview.isFetchingNextPage;
  return (
    <div className="space-y-4">
      {header}
      <div className="flex flex-wrap items-center gap-3">
        {scope ? null : (
          <EngagementPicker
            options={options}
            selected={selected}
            onSelect={select}
          />
        )}
        <div className="flex items-center gap-2 text-xs">
          <Label
            htmlFor="luca-preview-period"
            className="text-muted-foreground text-xs font-normal"
          >
            {t("office.api.col_period")}
          </Label>
          <MonthPicker
            id="luca-preview-period"
            stepper
            className="h-8 w-40"
            value={period}
            onChange={setPeriod}
          />
        </div>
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
              onClick={() => setExcel(v === "excel")}
              data-testid={`luca-preview-view-${v}`}
            >
              {v === "excel" ? (
                <Sheet className="size-3.5" aria-hidden />
              ) : (
                <List className="size-3.5" aria-hidden />
              )}
              {t(`office.luca_sheet.view_${v}`)}
            </Button>
          ))}
        </div>
        {canEdit && engagement ? (
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="ml-auto"
            onClick={() => setChangePanel(true)}
            data-testid="luca-preview-account-change"
          >
            <Replace className="size-4" aria-hidden />
            {t("office.account_change.open")}
          </Button>
        ) : null}
        <Button
          asChild
          size="sm"
          className={canEdit && engagement ? undefined : "ml-auto"}
        >
          <Link href={transferHref} data-testid="luca-preview-transfer">
            {t("office.luca_preview.to_transfer", { count: whole.approved })}
            <ArrowRight className="size-4" />
          </Link>
        </Button>
      </div>
      {engagement ? (
        <LucaLineModeControl
          key={engagement}
          engagement={engagement}
          period={period}
          canChange={perms.includes(permissions.tenant.journals.export)}
          canRebuild={canEdit}
        />
      ) : null}

      {preview.isLoading ? (
        <Skeleton className="h-96 w-full" />
      ) : preview.isError ? (
        <EmptyState title={t("office.api.load_error")} />
      ) : !entries.length ? (
        <EmptyState
          title={t("office.luca_preview.empty")}
          description={t("office.luca_preview.empty_hint")}
        />
      ) : (
        <>
          {excel ? null : (
            <section
              aria-label={t("office.luca_preview.summary_label")}
              className="border-line bg-surface flex flex-wrap items-center gap-x-5 gap-y-2 rounded-lg border px-4 py-2.5 text-sm"
              data-testid="luca-preview-summary"
            >
              <span>
                <Figure className="font-semibold">{shown.entries}</Figure>{" "}
                {t("office.luca_preview.sum_entries")}
              </span>
              <span>
                <Figure className="font-semibold">{shown.lines}</Figure>{" "}
                {t("office.luca_preview.sum_lines")}
              </span>
              <span
                className={cn(
                  shown.issues ? "text-status-warning" : "text-status-approved",
                )}
              >
                <Figure className="font-semibold">{shown.issues}</Figure>{" "}
                {t("office.luca_preview.sum_issues", {
                  entries: shown.problems,
                })}
              </span>
              <span className="text-muted-foreground">
                {t("office.luca_preview.sum_status", {
                  drafts: shown.drafts,
                  approved: shown.approved,
                  exported: shown.exported,
                })}
              </span>
              <span className="ml-auto flex items-center gap-3 tabular-nums">
                <span>
                  {t("office.luca_preview.col.debit")}{" "}
                  <Figure className="font-semibold">
                    {formatAmount(shown.totals.debit)}
                  </Figure>
                </span>
                <span>
                  {t("office.luca_preview.col.credit")}{" "}
                  <Figure className="font-semibold">
                    {formatAmount(shown.totals.credit)}
                  </Figure>
                </span>
                {shown.totals.balanced ? (
                  <span className="text-status-approved inline-flex items-center gap-1 text-xs">
                    <CircleCheck className="size-3.5" aria-hidden />
                    {t("office.luca_preview.grand_balanced")}
                  </span>
                ) : (
                  <span className="text-status-blocking inline-flex items-center gap-1 text-xs">
                    <CircleAlert className="size-3.5" aria-hidden />
                    {t("office.luca_preview.difference", {
                      amount: formatAmount(shown.totals.difference),
                    })}
                  </span>
                )}
              </span>
            </section>
          )}

          <div className="flex flex-wrap items-center gap-2">
            <FilterChip
              pressed={kind === ""}
              onPressedChange={() => setKind("")}
              className="px-3 text-xs md:min-h-8"
            >
              {t("office.luca_preview.kind_all", { count: entries.length })}
            </FilterChip>
            {PREVIEW_KINDS.filter(
              (k) => (first?.summary.kinds[k] ?? 0) > 0,
            ).map((k) => (
              <FilterChip
                key={k}
                pressed={kind === k}
                onPressedChange={(on) => setKind(on ? k : "")}
                className="px-3 text-xs md:min-h-8"
              >
                {t(`office.luca_preview.kind.${k}`)}{" "}
                <Figure>{first?.summary.kinds[k] ?? 0}</Figure>
              </FilterChip>
            ))}
            {excel ? null : (
              <>
                <Label className="ml-2 flex items-center gap-2 text-xs font-normal">
                  <Switch
                    checked={problemsOnly}
                    onCheckedChange={setProblemsOnly}
                    aria-label={t("office.luca_preview.only_problems")}
                  />
                  {t("office.luca_preview.only_problems")}
                </Label>
                <Input
                  type="search"
                  className="ml-auto h-8 w-64 text-xs"
                  placeholder={t("office.luca_preview.search")}
                  aria-label={t("office.luca_preview.search")}
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                />
              </>
            )}
          </div>

          {!first?.has_plan ? (
            <p className="text-muted-foreground flex items-center gap-1.5 text-xs">
              <Info className="size-3.5" aria-hidden />
              {t("office.luca_preview.no_plan")}
            </p>
          ) : null}
          {first?.truncated ? (
            <p className="text-status-warning text-xs">
              {t("office.luca_preview.truncated")}
            </p>
          ) : null}

          {excel ? (
            <LucaSheetView
              engagement={engagement}
              period={period}
              kind={kind}
              canEdit={canEdit}
            />
          ) : (
            <div className="border-line overflow-hidden rounded-lg border">
              {rows.length ? (
                <PreviewGrid rows={rows} canEdit={canEdit} onFix={onFix} />
              ) : (
                <EmptyState
                  className="m-4"
                  title={t("office.luca_preview.filtered_empty")}
                />
              )}
              <div className="border-line bg-surface-2 text-muted-foreground flex flex-wrap items-center gap-x-4 gap-y-1 border-t px-3 py-1.5 text-xs">
                <span>{t("office.luca_preview.keys_hint")}</span>
                {loadingMore ? (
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

          <CariPanel cari={first?.cari ?? []} />
        </>
      )}

      <FixDialog
        key={fix ? `${fix.entry.uuid}:${fix.line.line_no}` : "none"}
        engagement={engagement}
        target={fix}
        entries={entries}
        hasPlan={!!first?.has_plan}
        onClose={() => setFix(null)}
      />
      {changePanel && canEdit && engagement ? (
        <AccountChangePanel
          slug={slug}
          engagement={engagement}
          period={period}
          initialChange={params.get(CHANGE_PARAM)}
          onClose={() => setChangePanel(false)}
        />
      ) : null}
    </div>
  );
}

export function LucaPreviewPage() {
  return (
    <Suspense fallback={<Skeleton className="h-64 w-full" />}>
      <LucaPreviewInner />
    </Suspense>
  );
}
