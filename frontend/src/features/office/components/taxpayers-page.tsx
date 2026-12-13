"use client";

import {
  Building2,
  CalendarDays,
  Check,
  FolderInput,
  MessageSquareText,
  MoreHorizontal,
  Plus,
  UsersRound,
} from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import {
  Suspense,
  useEffect,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
} from "react";
import type { ColumnDef } from "@tanstack/react-table";

import { EntityTable } from "@/components/entity";
import { createColumn, createSelectColumnDef } from "@/components/tables";
import { PageHeader } from "@/components/layout/page-header";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { FilterChip } from "@/components/ui/filter-chip";
import { Input } from "@/components/ui/input";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import { Skeleton } from "@/components/ui/skeleton";
import { permissions } from "@/config/permissions";
import { routes } from "@/config/routes";
import { BulkComposer } from "@/features/communication/components/bulk-composer";
import { useTenantMembers } from "@/features/tenant/hooks/use-tenant-admin";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";
import { appToast } from "@/providers/toast-provider";

import {
  useOfficeDashboard,
  useOfficeDeadlines,
  useOrgAssignments,
  usePeriodMatrix,
  useToggleAssignment,
} from "../hooks/use-office-data";
import type { EngagementAssignment } from "../services/engagements.service";
import type { PeriodMatrixRow } from "../services/periods.service";
import { cellHref, cellTarget } from "../lib/command";
import {
  agendaRange,
  deadlineItems,
  type AgendaItem,
} from "../lib/deadline-agenda";
import {
  attentionScore,
  matchesTaxpayer,
  needsAttention,
  rowSignals,
  type RowSignals,
} from "../lib/taxpayer-list";
import { todayInOffice, useOfficePeriod } from "../period";
import { BulkDocumentRequestDialog } from "./bulk-document-request";
import { CellBadge } from "./command-center";
import { Figure } from "./office-ui";
import { useReviewTaxpayers } from "./review-taxpayers";

type Member = { uuid: string; name: string; role: string };

/** Office members for the assignee picker (needs tenant.members.read). */
function useAssignableMembers(): Member[] {
  const { slug, permissions: perms } = useTenant();
  const canRead = perms.includes(permissions.tenant.members.read);
  const { data } = useTenantMembers(slug, canRead);
  return useMemo(
    () =>
      (data?.items ?? []).map((m) => ({
        uuid: m.user.uuid,
        name: `${m.user.name} ${m.user.surname}`.trim() || m.user.email,
        role: m.role.name,
      })),
    [data],
  );
}

/** Assignees of one engagement, with a picker for users who may change them. */
function Assignees({
  engagement,
  items,
  isLoading,
  members,
  canWrite,
}: {
  engagement: string;
  items: EngagementAssignment[];
  isLoading: boolean;
  members: Member[];
  canWrite: boolean;
}) {
  const { t } = useLocale();
  const toggle = useToggleAssignment(engagement);
  const assigned = new Set(items.map((a) => a.user_uuid));

  const chips = isLoading ? (
    <Skeleton className="h-5 w-24" />
  ) : items.length ? (
    <div className="flex flex-wrap gap-1">
      {items.map((a) => (
        <span
          key={a.user_uuid}
          className="bg-secondary rounded-md px-1.5 py-0.5 text-xs"
        >
          {`${a.name} ${a.surname}`.trim() || a.email}
        </span>
      ))}
    </div>
  ) : (
    <span className="text-muted-foreground text-xs">
      {t("office.unassigned")}
    </span>
  );

  if (!canWrite || members.length === 0) return chips;
  return (
    <div className="flex items-center justify-between gap-2">
      {chips}
      <Popover>
        <PopoverTrigger asChild>
          <Button variant="outline" size="sm">
            <UsersRound className="size-3.5" />
            {t("office.assign")}
          </Button>
        </PopoverTrigger>
        <PopoverContent align="end" className="w-64 p-1" data-no-row-click>
          <p className="text-muted-foreground px-2 py-1.5 text-xs">
            {t("office.assign_hint")}
          </p>
          {members.map((m) => {
            const on = assigned.has(m.uuid);
            return (
              <Button
                key={m.uuid}
                variant="ghost"
                size="sm"
                disabled={toggle.isPending}
                onClick={() => toggle.mutate({ user: m.uuid, assigned: on })}
                className="h-auto w-full justify-start gap-2 px-2 py-1.5 text-left font-normal disabled:opacity-60"
                aria-pressed={on}
              >
                <span
                  className={cn(
                    "flex size-4 items-center justify-center rounded border",
                    on && "bg-primary text-primary-foreground border-primary",
                  )}
                >
                  {on ? <Check className="size-3" /> : null}
                </span>
                <span className="flex-1 truncate">{m.name}</span>
                <span className="text-muted-foreground text-xs">{m.role}</span>
              </Button>
            );
          })}
        </PopoverContent>
      </Popover>
    </div>
  );
}

type TaxpayerRow = PeriodMatrixRow & { signals: RowSignals };

type Tone = "danger" | "warn" | "muted";

const chipTone: Record<Tone, string> = {
  danger: "border-status-blocking/40 text-status-blocking",
  warn: "border-warn bg-warn-tint",
  muted: "border-line text-text-2",
};

/**
 * "Bu ay" çipleri (#1167 UX): beyan son günü, başarısız aktarım, eksik
 * belge, okunamayan fiş, onay bekleyen. Uyarı ve engel sayısı dönem
 * rozetinde yazdığı için burada tekrar edilmez.
 */
function SignalChips({ s }: { s: RowSignals }) {
  const { t } = useLocale();
  const chips: { key: string; tone: Tone; text: string }[] = [];
  if (s.deadline) {
    const kind = t(`office.tax_returns.kind_${s.deadline.kind}`);
    chips.push({
      key: "deadline",
      tone: s.deadline.daysLeft < 0 ? "danger" : "warn",
      text:
        s.deadline.daysLeft < 0
          ? t("office.taxpayers.chip_deadline_passed", {
              kind,
              count: -s.deadline.daysLeft,
            })
          : s.deadline.daysLeft === 0
            ? t("office.taxpayers.chip_deadline_today", { kind })
            : t("office.taxpayers.chip_deadline_left", {
                kind,
                count: s.deadline.daysLeft,
              }),
    });
  }
  if (s.failedTransfers)
    chips.push({
      key: "failed",
      tone: "danger",
      text: t("office.taxpayers.chip_failed", { count: s.failedTransfers }),
    });
  if (s.missing)
    chips.push({
      key: "missing",
      tone: "warn",
      text: t("office.taxpayers.chip_missing", { count: s.missing }),
    });
  if (s.unreadable)
    chips.push({
      key: "unreadable",
      tone: "warn",
      text: t("office.taxpayers.chip_unreadable", { count: s.unreadable }),
    });
  if (s.review)
    chips.push({
      key: "review",
      tone: "muted",
      text: t("office.taxpayers.chip_review", { count: s.review }),
    });
  if (!chips.length)
    return (
      <span className="text-text-3 text-xs">
        {t("office.taxpayers.chip_none")}
      </span>
    );
  return (
    <ul className="flex flex-wrap gap-1" data-testid="taxpayer-signals">
      {chips.map((c) => (
        <li
          key={c.key}
          data-signal={c.key}
          className={cn(
            "rounded-md border px-1.5 py-0.5 text-xs whitespace-nowrap",
            chipTone[c.tone],
          )}
        >
          {c.text}
        </li>
      ))}
    </ul>
  );
}

/** Satır menüsü: Ayı aç, Belge iste, Mesaj. */
function RowMenu({
  row,
  canRequest,
  canMessage,
  onRequest,
  onMessage,
}: {
  row: TaxpayerRow;
  canRequest: boolean;
  canMessage: boolean;
  onRequest: (row: TaxpayerRow) => void;
  onMessage: (row: TaxpayerRow) => void;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const router = useRouter();
  const period = row.cells[0]?.period;
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant="ghost"
          size="icon"
          className="size-8 max-md:size-11"
          aria-label={t("office.taxpayers.row_menu", {
            name: row.taxpayer_title,
          })}
          data-testid="taxpayer-row-menu"
        >
          <MoreHorizontal className="size-4" aria-hidden />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="min-w-44">
        <DropdownMenuItem
          onSelect={() =>
            router.push(
              routes.tenant.engagementMonth(slug, row.engagement_uuid, {
                period,
              }),
            )
          }
        >
          <CalendarDays className="size-4" aria-hidden />
          {t("office.taxpayers.open_month")}
        </DropdownMenuItem>
        {canRequest ? (
          <DropdownMenuItem onSelect={() => onRequest(row)}>
            <FolderInput className="size-4" aria-hidden />
            {t("office.taxpayers.request_documents")}
          </DropdownMenuItem>
        ) : null}
        {canMessage ? (
          <DropdownMenuItem onSelect={() => onMessage(row)}>
            <MessageSquareText className="size-4" aria-hidden />
            {t("office.taxpayers.message")}
          </DropdownMenuItem>
        ) : null}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

type RowActions = {
  canRequest: boolean;
  onRequest: (row: TaxpayerRow) => void;
  onMessage: (row: TaxpayerRow) => void;
};

function useTaxpayerColumns(
  members: Member[],
  canWrite: boolean,
  actions: RowActions,
) {
  const { slug } = useTenant();
  const { t } = useLocale();
  const { filterTo: setPeriod } = useOfficePeriod();
  // Atananlar tek istekte gelir; satır başına istek yok (#639).
  const assignments = useOrgAssignments();
  const byEngagement = assignments.data;
  const assignmentsLoading = assignments.isLoading;
  return useMemo<ColumnDef<TaxpayerRow, unknown>[]>(
    () => [
      createColumn<TaxpayerRow>({
        id: "taxpayer_title",
        labelKey: "office.col_taxpayer",
        accessorKey: "taxpayer_title",
        gridPrimary: true,
        sortingFn: (a, b) =>
          a.original.taxpayer_title.localeCompare(
            b.original.taxpayer_title,
            "tr",
          ),
        meta: { cellClassName: "min-w-56" },
        // VKN / TCKN unvanın altında (#1167 UX): ayrı kolon yer kaplıyordu.
        cell: ({ row }) => (
          <div className="flex flex-col">
            <Link
              className="font-medium hover:underline"
              href={routes.tenant.engagement(
                slug,
                row.original.engagement_uuid,
              )}
            >
              {row.original.taxpayer_title}
            </Link>
            <span className="text-text-2 text-xs">
              <span className="me-1">
                {row.original.taxpayer_tax_id.length === 11 ? "TCKN" : "VKN"}
              </span>
              <Figure>{row.original.taxpayer_tax_id}</Figure>
            </span>
          </div>
        ),
      }),
      createColumn<TaxpayerRow>({
        // İletişim (#780, Oğuz: "telefon numarasını göremiyorum"): telefon ve
        // e-posta; düzenleme mükellef sayfasındaki İletişim kartında.
        id: "contact",
        labelKey: "office.col_contact",
        enableSorting: false,
        meta: { cellClassName: "min-w-44" },
        cell: ({ row }) => {
          const { taxpayer_phone: phone, taxpayer_email: email } = row.original;
          if (!phone && !email) {
            return (
              <span className="text-muted-foreground text-xs">
                {t("office.contact_missing")}
              </span>
            );
          }
          return (
            <div
              className="flex flex-col text-sm"
              data-testid="taxpayer-contact"
            >
              {phone && (
                <a
                  className="hover:underline"
                  href={`tel:${phone.replace(/[^0-9+]/g, "")}`}
                >
                  <Figure>{phone}</Figure>
                </a>
              )}
              {email && (
                <a
                  className="text-muted-foreground truncate text-xs hover:underline"
                  href={`mailto:${email}`}
                >
                  {email}
                </a>
              )}
            </div>
          );
        },
      }),
      createColumn<TaxpayerRow>({
        id: "current_period",
        labelKey: "office.col_current_period",
        enableSorting: false,
        // Beyan dönemi: bir önceki ay.
        // Rozet o dönemin işine götürür (#710): Komuta Merkezi'yle aynı kural.
        cell: ({ row }) => {
          const cell = row.original.cells[0];
          if (!cell) return null;
          const target = cellTarget(cell);
          return (
            <Link
              href={cellHref(slug, row.original.engagement_uuid, target)}
              data-target={target}
              onClick={() => setPeriod(cell.period)}
              className="focus-visible:ring-ring inline-block rounded-md transition-opacity hover:opacity-85 focus-visible:ring-2 focus-visible:outline-none"
            >
              <CellBadge
                cell={cell}
                hint={t(`office.command.goes_${target}`)}
              />
            </Link>
          );
        },
      }),
      createColumn<TaxpayerRow>({
        id: "signals",
        labelKey: "office.taxpayers.col_signals",
        accessorFn: (r) => attentionScore(r.signals),
        enableSorting: false,
        meta: { cellClassName: "min-w-48" },
        cell: ({ row }) => <SignalChips s={row.original.signals} />,
      }),
      createColumn<TaxpayerRow>({
        id: "assignees",
        labelKey: "office.col_assignees",
        enableSorting: false,
        meta: { cellClassName: "min-w-56" },
        cell: ({ row }) => (
          <Assignees
            engagement={row.original.engagement_uuid}
            items={byEngagement?.get(row.original.engagement_uuid) ?? []}
            isLoading={assignmentsLoading}
            members={members}
            canWrite={canWrite}
          />
        ),
      }),
      createColumn<TaxpayerRow>({
        id: "actions",
        labelKey: "office.taxpayers.col_actions",
        enableSorting: false,
        enableHiding: false,
        meta: { align: "end" },
        cell: ({ row }) => (
          <RowMenu
            row={row.original}
            canRequest={actions.canRequest}
            canMessage={canWrite}
            onRequest={actions.onRequest}
            onMessage={actions.onMessage}
          />
        ),
      }),
    ],
    [
      canWrite,
      members,
      slug,
      byEngagement,
      assignmentsLoading,
      t,
      setPeriod,
      actions,
    ],
  );
}

/** Adresteki "Dikkat ister" süzgeci (geri tuşu korur). */
const ATTENTION_PARAM = "dikkat";

/**
 * Office taxpayers (active engagements). Rows come from the period matrix
 * (issue #32), which also gives the current period's state; assignments are
 * read for the whole office in one request (#639) and changed per engagement.
 * #1167 UX: per row the period's open work (deadline, failed transfer,
 * missing documents, unreadable receipts, pending approvals), a "Dikkat
 * ister" filter that also sorts by urgency, a row menu (Ayı aç, Belge iste,
 * Mesaj), multi-taxpayer "Belge iste", search by title / VKN / short name
 * and keyboard navigation (↑ ↓ rows, Enter opens, / searches).
 */
export function TaxpayersPage() {
  return (
    <Suspense fallback={null}>
      <TaxpayersList />
    </Suspense>
  );
}

function TaxpayersList() {
  const { t } = useLocale();
  const { slug, permissions: perms } = useTenant();
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const matrix = usePeriodMatrix(2);
  const members = useAssignableMembers();
  const canWrite = perms.includes(permissions.tenant.engagements.write);
  const canRequest = perms.includes(permissions.tenant.docTasks.write);
  const [query, setQuery] = useState("");
  const attentionOnly = params.get(ATTENTION_PARAM) === "1";
  const setAttention = (on: boolean) => {
    const next = new URLSearchParams(params.toString());
    if (on) next.set(ATTENTION_PARAM, "1");
    else next.delete(ATTENTION_PARAM);
    const qs = next.toString();
    router.replace(qs ? `${pathname}?${qs}` : pathname, { scroll: false });
  };
  // Seçili satırlara toplu SMS / e-posta (#780 B); en fazla 500 mükellef.
  const [messageTo, setMessageTo] = useState<string[] | null>(null);
  // "Belge iste": seçili (ya da menüden tek) mükellefler.
  const [requestFor, setRequestFor] = useState<TaxpayerRow[] | null>(null);
  const actions = useMemo<RowActions>(
    () => ({
      canRequest,
      onRequest: (r) => setRequestFor([r]),
      onMessage: (r) => setMessageTo([r.engagement_uuid]),
    }),
    [canRequest],
  );
  const baseColumns = useTaxpayerColumns(members, canWrite, actions);
  // Seçim kutusu: toplu mesaj (#780 B) ya da toplu belge isteği için.
  const selectable = canWrite || canRequest;
  const columns = useMemo(
    () =>
      selectable
        ? [createSelectColumnDef<TaxpayerRow>(), ...baseColumns]
        : baseColumns,
    [baseColumns, selectable],
  );

  // Satırın işleri: beyan takvimi (beyannameler ekranıyla aynı sorgu), pano
  // dikkat listesi ve mükellef başına onay bekleyenler.
  const today = todayInOffice();
  const range = useMemo(() => agendaRange(today, 30), [today]);
  const deadlines = useOfficeDeadlines(range);
  const dashboard = useOfficeDashboard();
  const review = useReviewTaxpayers({}, !!dashboard.data?.review?.pending);
  const all = useMemo<TaxpayerRow[]>(() => {
    const byEngagement = <T,>(xs: readonly T[], key: (x: T) => string) => {
      const m = new Map<string, T[]>();
      for (const x of xs) m.set(key(x), [...(m.get(key(x)) ?? []), x]);
      return m;
    };
    const agenda = byEngagement<AgendaItem>(
      deadlines.data ? deadlineItems(deadlines.data.items, today) : [],
      (i) => i.engagement,
    );
    const attention = byEngagement(
      dashboard.data?.attention ?? [],
      (a) => a.engagement_uuid,
    );
    const pending = new Map(
      (review.data?.items ?? []).map((r) => [r.engagement_uuid, r.total]),
    );
    return (matrix.data?.items ?? []).map((r) => ({
      ...r,
      signals: rowSignals({
        cell: r.cells[0],
        review: pending.get(r.engagement_uuid),
        attention: attention.get(r.engagement_uuid),
        deadlines: agenda.get(r.engagement_uuid),
      }),
    }));
  }, [matrix.data, deadlines.data, dashboard.data, review.data, today]);
  const attentionCount = useMemo(
    () => all.filter((r) => needsAttention(r.signals)).length,
    [all],
  );

  // Arama: unvan (Türkçe harf duyarsız), VKN/TCKN, kısa ad. "Dikkat ister"
  // açıkken en acil iş önce; değilse unvan sırası.
  const rows = useMemo(() => {
    const list = all.filter(
      (r) =>
        matchesTaxpayer(r, query) &&
        (!attentionOnly || needsAttention(r.signals)),
    );
    return list.sort((a, b) =>
      attentionOnly
        ? attentionScore(b.signals) - attentionScore(a.signals) ||
          a.taxpayer_title.localeCompare(b.taxpayer_title, "tr")
        : a.taxpayer_title.localeCompare(b.taxpayer_title, "tr"),
    );
  }, [all, query, attentionOnly]);
  const period = matrix.data?.items[0]?.cells[0]?.period ?? "";

  // Klavye: "/" aramaya gider; ↑ ↓ satırlar arasında, Enter satırı açar.
  const search = useRef<HTMLInputElement>(null);
  useEffect(() => {
    const onKey = (e: globalThis.KeyboardEvent) => {
      if (e.key !== "/" || e.metaKey || e.ctrlKey || e.altKey) return;
      const el = e.target as HTMLElement | null;
      if (
        el &&
        (el.isContentEditable ||
          ["INPUT", "TEXTAREA", "SELECT"].includes(el.tagName))
      )
        return;
      e.preventDefault();
      search.current?.focus();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, []);
  const tableRef = useRef<HTMLDivElement>(null);
  const rowEls = () =>
    Array.from(
      tableRef.current?.querySelectorAll<HTMLElement>("tr[data-vrow]") ?? [],
    );
  const onTableKey = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
    const target = e.target as HTMLElement;
    if (target.tagName !== "TR") return;
    const els = rowEls();
    const i = els.indexOf(target);
    const next = els[e.key === "ArrowDown" ? i + 1 : i - 1];
    if (!next) return;
    e.preventDefault();
    next.focus();
  };
  const onSearchKey = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "ArrowDown") {
      const first = rowEls()[0];
      if (first) {
        e.preventDefault();
        first.focus();
      }
    } else if (e.key === "Enter" && rows.length === 1) {
      router.push(routes.tenant.engagement(slug, rows[0].engagement_uuid));
    }
  };

  return (
    <div className="space-y-4">
      <PageHeader
        title={t("office.taxpayers_title")}
        description={t("office.taxpayers_description")}
        icon={<Building2 className="size-6" />}
        actions={
          <Button asChild size="sm">
            <Link href={routes.tenant.taxpayerRequests(slug)}>
              <Plus className="size-4" />
              {t("office.taxpayers_add")}
            </Link>
          </Button>
        }
      />
      <div className="flex flex-wrap items-center gap-2">
        <Input
          ref={search}
          className="h-9 w-72 max-w-full px-2 max-md:h-11"
          placeholder={t("office.command.search")}
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={onSearchKey}
          aria-label={t("office.command.search")}
          aria-describedby="taxpayers-keys"
        />
        <div
          role="group"
          aria-label={t("office.taxpayers.filter_label")}
          className="flex flex-wrap gap-2"
        >
          <FilterChip
            pressed={!attentionOnly}
            onPressedChange={() => setAttention(false)}
            data-testid="taxpayers-all-filter"
          >
            {t("office.taxpayers.filter_all", { count: all.length })}
          </FilterChip>
          <FilterChip
            pressed={attentionOnly}
            onPressedChange={() => setAttention(true)}
            data-testid="taxpayers-attention-filter"
          >
            {t("office.taxpayers.filter_attention", { count: attentionCount })}
          </FilterChip>
        </div>
        <p id="taxpayers-keys" className="text-text-3 text-xs max-md:hidden">
          {t("office.taxpayers.keys_hint")}
        </p>
      </div>
      <div ref={tableRef} onKeyDown={onTableKey}>
        <EntityTable<TaxpayerRow>
          columns={columns}
          data={rows}
          getRowId={(r) => r.engagement_uuid}
          // Satırın tamamı mükellefe götürür (#567).
          onRowClick={(r) =>
            router.push(routes.tenant.engagement(slug, r.engagement_uuid))
          }
          isLoading={matrix.isLoading}
          isError={matrix.isError}
          errorTitle={t("office.load_failed")}
          onRetry={() => void matrix.refetch()}
          emptyTitle={
            attentionOnly && !query.trim()
              ? t("office.taxpayers.attention_empty")
              : t("office.taxpayers_empty")
          }
          emptyDescription=""
          manual={{ sorting: false, filtering: false, pagination: false }}
          initialState={{ pagination: { pageIndex: 0, pageSize: 50 } }}
          pageSizeOptions={[25, 50, 100]}
          // Arama yukarıdaki kutuda (Türkçe harf ve VKN). Seçili satırlara
          // "Toplu mesaj" (#780 B), mükellef yazma yetkisiyle.
          // Seçili satırlara "Belge iste" (#1167 UX, belge toplamayla aynı uç)
          // ve "Toplu mesaj" (#780 B); iki ayrı düğme, menüde saklanmaz.
          bulkActions={(selected) =>
            selected.length ? (
              <div className="flex flex-wrap gap-2">
                {canRequest ? (
                  <Button
                    type="button"
                    size="sm"
                    variant="secondary"
                    className="h-8 gap-1.5"
                    data-testid="taxpayers-bulk-request"
                    onClick={() => setRequestFor(selected)}
                  >
                    <FolderInput className="size-3.5" aria-hidden />
                    {t("office.taxpayers.request_documents")}
                  </Button>
                ) : null}
                {canWrite ? (
                  <Button
                    type="button"
                    size="sm"
                    variant="secondary"
                    className="h-8 gap-1.5"
                    onClick={() => {
                      if (selected.length > 500) {
                        appToast.error(t("communication.bulk_too_many"));
                        return;
                      }
                      setMessageTo(selected.map((r) => r.engagement_uuid));
                    }}
                  >
                    <MessageSquareText className="size-3.5" aria-hidden />
                    {t("communication.bulk_action")}
                  </Button>
                ) : null}
              </div>
            ) : null
          }
          features={{
            globalFilter: false,
            columnFilters: false,
            facetedFilters: false,
            rowSelection: selectable,
            viewMode: false,
            persistKey: "office.taxpayers.table",
          }}
        />
      </div>
      <p className="text-muted-foreground text-xs">
        {t("office.taxpayers_footnote_api")}
      </p>
      <BulkDocumentRequestDialog
        rows={requestFor}
        period={period}
        onClose={() => setRequestFor(null)}
      />
      <Dialog
        open={messageTo !== null}
        onOpenChange={(o) => (!o ? setMessageTo(null) : null)}
      >
        <DialogContent className="max-h-[90vh] max-w-2xl overflow-y-auto">
          <DialogHeader>
            <DialogTitle>
              {t("communication.bulk_dialog_title", {
                count: messageTo?.length ?? 0,
              })}
            </DialogTitle>
            <DialogDescription>
              {t("communication.bulk_dialog_description")}
            </DialogDescription>
          </DialogHeader>
          {messageTo ? (
            <BulkComposer
              target={{ kind: "selection", engagement_uuids: messageTo }}
            />
          ) : null}
        </DialogContent>
      </Dialog>
    </div>
  );
}
