"use client";

import {
  CalendarDays,
  Download,
  FileCheck2,
  FolderInput,
  Table2,
} from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useMemo, useState } from "react";
import { toast } from "sonner";
import { useQueryClient } from "@tanstack/react-query";
import type { ColumnDef } from "@tanstack/react-table";

import { EntityTable } from "@/components/entity";
import { PageHeader } from "@/components/layout/page-header";
import {
  createColumn,
  createSelectColumnDef,
  StatusPill,
} from "@/components/tables";
import type { StatusTone } from "@/components/tables";
import { Button } from "@/components/ui/button";
import { FilterChip } from "@/components/ui/filter-chip";
import { permissions } from "@/config/permissions";
import { routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { cn } from "@/lib/utils";
import { useAuth } from "@/providers/auth-provider";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import { usePeriodMatrixAt } from "../hooks/use-office-data";
import {
  dayLabel,
  daysUntil,
  usePeriodText,
  useUrlOfficePeriod,
} from "../period";
import {
  ASSIGNEE_PARAM,
  assigneeOptions,
  matchesAssignee,
  parseAssigneeFilter,
} from "../lib/assignee-filter";
import { downloadSheet } from "../lib/download-sheet";
import { documentCollectionService } from "../services/document-collection.service";
import {
  periodKeys,
  type PeriodMatrix,
  type PeriodMatrixCell,
  type PeriodMatrixRow,
} from "../services/periods.service";
import {
  OFFICE_RETURN_KINDS,
  obligation,
  parseFilter,
  parseStage,
  officeReturnKind,
  QUEUE_KIND_PARAM,
  QUEUE_STAGES,
  queueHref,
  queueRows,
  rowReturnKind,
  SHOW_PARAM,
  STAGE_PARAM,
  stageCounts,
  unrequestedItems,
  waitsForDocuments,
  type Obligation,
  type OfficeReturnKind,
  type QueueFilter,
} from "../lib/tax-return-queue";
import { FilterSelect, Figure, Money } from "./office-ui";
import { StatementRequest } from "./statement-request";
import { LateDocumentsOfficeBanner } from "./late-documents";
import { DocumentCollectionBanner, missingLabel } from "./document-collection";
import { OfficeDeadlineAgenda } from "./office-deadline-agenda";

/**
 * Ofis görünümünde izlenen aylık beyanlar: KDV1, MUHSGK ve Ba/Bs. Beyan
 * türlerinin tek listesi `TAX_RETURN_KINDS`; bu tablo onun bir alt kümesini,
 * aynı sırayla gösterir.
 */
type Kind = OfficeReturnKind;
const KINDS = OFFICE_RETURN_KINDS;

type Filter = QueueFilter;

/** Belge isteğinin satırdaki sonucu (toplu istekte her satır için). */
type RequestResult = "sending" | "created" | "existing" | "failed";

type Row = PeriodMatrixRow & { cell?: PeriodMatrixCell };
type Deadline = PeriodMatrix["deadlines"][number];

/**
 * Son güne kalan gün (bugün 0, geçmişse eksi), ofis saatiyle
 * (Europe/Istanbul): tarayıcının saat dilimi günü kaydırmaz.
 */
export function daysLeft(due: string, now = new Date()): number {
  return daysUntil(due, now);
}

/** Görünüm: tablo (dönemin iş sırası) ya da takvim (bütün son günler). */
const VIEW_PARAM = "view";
type View = "table" | "calendar";

const statusTone: Record<string, StatusTone> = {
  draft: "warn",
  prepared: "info",
  filed: "ok",
};

function returnOf(cell: PeriodMatrixCell | undefined, kind: Kind) {
  return cell?.returns.find((r) => r.kind === kind);
}

/**
 * Ofis beyan tablosu Excel'i (#669 H): ekrandaki (süzülmüş, sıralı)
 * satırlar; her beyan için durum ve ödenecek tutar (sayı), belgeler ve
 * engeller. İlk satır başlıklar.
 */
export function taxReturnsSheet(
  rows: Row[],
  t: (key: string, vars?: Record<string, string | number>) => string,
  late: Kind[],
): (string | number)[][] {
  const head: string[] = [
    t("office.col_taxpayer"),
    t("office.tax_returns.office.col_tax_id"),
  ];
  for (const k of KINDS) {
    const kind = t(`office.tax_returns.kind_${k}`);
    head.push(kind, `${kind} · ${t("office.tax_returns.office.col_payable")}`);
  }
  head.push(
    t("office.tax_returns.office.col_documents"),
    t("office.tax_returns.office.col_blockers"),
  );
  const out: (string | number)[][] = [head];
  for (const r of rows) {
    const c = r.cell;
    const line: (string | number)[] = [r.taxpayer_title, r.taxpayer_tax_id];
    for (const k of KINDS) {
      const ret = returnOf(c, k);
      const ob = obligation(r, k, c);
      let status = ret
        ? t(`office.tax_returns.status_${ret.status}`)
        : ob === "no"
          ? t("office.tax_returns.office.untracked")
          : ob === "unknown" && late.includes(k)
            ? t("office.tax_returns.office.no_record")
            : t("office.tax_returns.office.not_started");
      // Gecikme yalnız mükellefin verdiği beyanda (#1145).
      if (ob === "yes" && late.includes(k) && ret?.status !== "filed")
        status = `${status} (${t("office.tax_returns.office.late")})`;
      const payable =
        ret?.payable_amount && ret.status !== "draft"
          ? Number(ret.payable_amount)
          : "";
      line.push(status, payable);
    }
    const docs: string[] = [];
    if (c) {
      for (const name of c.missing_bank_statements)
        docs.push(t("office.tax_returns.office.statement_missing", { name }));
      if (c.open_document_tasks)
        docs.push(
          t("office.tax_returns.office.documents_open", {
            count: c.open_document_tasks,
          }),
        );
      if (c.submitted_documents)
        docs.push(
          t("office.tax_returns.office.documents_submitted", {
            count: c.submitted_documents,
          }),
        );
    }
    const blockers: string[] = [];
    if (c?.open_blockers)
      blockers.push(
        t("office.tax_returns.office.blockers", { count: c.open_blockers }),
      );
    blockers.push(...pendingLines(c, t));
    line.push(docs.join("; "), blockers.join("; "));
    out.push(line);
  }
  return out;
}

/**
 * Beyandan önce işlenmesi gereken kayıtlar (#575): banka hareketi, KDV'li
 * fiş, Z raporu; Engel sütununda açık engellerle birlikte görünür.
 */
function pendingLines(
  c: PeriodMatrixCell | undefined,
  t: (key: string, vars?: Record<string, string | number>) => string,
): string[] {
  const p = c?.pending;
  if (!p) return [];
  const out: string[] = [];
  if (p.bank_transactions)
    out.push(
      t("office.tax_returns.office.pending_bank", {
        count: p.bank_transactions,
      }),
    );
  if (p.expenses)
    out.push(
      t("office.tax_returns.office.pending_expenses", { count: p.expenses }),
    );
  if (p.retail_sales)
    out.push(
      t("office.tax_returns.office.pending_retail", {
        count: p.retail_sales,
      }),
    );
  return out;
}

/** Verilmemiş beyanı, belge bekleyeni ve engeli olanı öne alır. */
/**
 * Tahakkuk ödemesi (#575): verilmiş KDV1 / MUHSGK beyanının ödenecek tutarı
 * son günde ödenir (beyan son günü aynı zamanda ödeme son günü); son gün
 * geçip ödeme günü yoksa gecikmiştir.
 */
function paymentOverdue(r: NonNullable<ReturnType<typeof returnOf>>) {
  return (
    r.status === "filed" &&
    r.kind !== "babs" &&
    !r.paid_on &&
    Number(r.payable_amount ?? 0) > 0
  );
}

function ReturnCell({
  cell,
  kind,
  late: deadlinePassed,
  ob,
}: {
  cell?: PeriodMatrixCell;
  kind: Kind;
  /** Son gün geçti: verilmemiş beyan "gecikti" görünür. */
  late: boolean;
  /** Mükellef bu beyanı veriyor mu (#1145); yalnız `yes` gecikebilir. */
  ob: Obligation;
}) {
  const { t } = useLocale();
  const r = returnOf(cell, kind);
  const late = deadlinePassed && ob === "yes";
  if (!r) {
    // Mükellefin bu türde hiç kaydı yok: beyanı vermiyor sayılır.
    if (ob === "no")
      return (
        <span
          className="text-muted-foreground text-xs"
          title={t("office.tax_returns.office.untracked")}
        >
          —
          <span className="sr-only">
            {t("office.tax_returns.office.untracked")}
          </span>
        </span>
      );
    return (
      <StatusPill tone={late ? "danger" : "neutral"}>
        {t(
          late
            ? "office.tax_returns.office.late"
            : ob === "unknown" && deadlinePassed
              ? "office.tax_returns.office.no_record"
              : "office.tax_returns.office.not_started",
        )}
      </StatusPill>
    );
  }
  return (
    <span className="flex flex-wrap items-center gap-1.5">
      <StatusPill
        tone={
          late && r.status !== "filed"
            ? "danger"
            : (statusTone[r.status] ?? "neutral")
        }
      >
        {t(`office.tax_returns.status_${r.status}`)}
      </StatusPill>
      {late && r.status !== "filed" ? (
        <span className="text-text-2 text-xs font-medium">
          {t("office.tax_returns.office.late")}
        </span>
      ) : null}
      {r.payable_amount && r.status !== "draft" ? (
        <Money value={r.payable_amount} className="text-xs" />
      ) : null}
      {late && paymentOverdue(r) ? (
        <StatusPill tone="danger">
          {t("office.tax_returns.office.payment_overdue")}
        </StatusPill>
      ) : null}
    </span>
  );
}

/** Dönemin beyan son günleri; yaklaşan uyarı, geçen kırmızı görünür. */
function DeadlineStrip({
  deadlines,
}: {
  deadlines: Partial<Record<Kind, Deadline>>;
}) {
  const { t, locale } = useLocale();
  const items = KINDS.flatMap((k) => {
    const d = deadlines[k];
    return d ? [{ kind: k, d, left: daysLeft(d.due_date) }] : [];
  });
  if (!items.length) return null;
  return (
    <ul
      className="flex flex-wrap gap-x-5 gap-y-1 text-xs"
      aria-label={t("office.tax_returns.office.deadlines")}
    >
      {items.map(({ kind, d, left }) => (
        <li key={kind} className="flex items-baseline gap-1.5">
          <span className="font-medium">
            {t(`office.tax_returns.kind_${kind}`)}
          </span>
          <span className="text-muted-foreground">
            {t("office.tax_returns.office.due", {
              date: dayLabel(d.due_date, locale, {
                day: "numeric",
                month: "long",
                weekday: "short",
              }),
            })}
          </span>
          <span
            className={cn(
              left < 0
                ? "text-status-blocking"
                : left <= 3
                  ? "text-status-warning"
                  : "text-muted-foreground",
            )}
          >
            {left < 0
              ? t("office.tax_returns.office.due_passed", { count: -left })
              : left === 0
                ? t("office.tax_returns.office.due_today")
                : t("office.tax_returns.office.due_left", { count: left })}
          </span>
          {d.rolled_forward ? (
            <span className="text-muted-foreground">
              {t("office.tax_returns.office.due_rolled")}
            </span>
          ) : null}
        </li>
      ))}
    </ul>
  );
}

/**
 * `/t/{slug}/tax-returns` (#575): ofisin beyan dönemi tek tabloda. Her
 * mükellefin KDV1, MUHSGK ve Ba/Bs durumu ve son günler, ödenecek tutar, mükelleften beklenen
 * belgeler ve açık engeller; satır mükellefin beyan ekranını açar. Dönem
 * üst çubuktaki ofis dönemidir.
 */
export function OfficeTaxReturnsPage() {
  const { t } = useLocale();
  const { slug } = useTenant();
  const router = useRouter();
  const periodText = usePeriodText();
  const { focus: period } = useUrlOfficePeriod();
  const matrix = usePeriodMatrixAt(period);
  const { can } = usePermission();
  const canRequest = can(permissions.tenant.docTasks.write);
  const qc = useQueryClient();
  // Sıranın durumu adreste (geri / ileri tuşu korur): aşama, beyan türü ve
  // süzgeç. Mükellefin beyan ekranı aynı değerlerle sırayı yeniden kurar.
  const params = useSearchParams();
  const pathname = usePathname();
  const stage = parseStage(params.get(STAGE_PARAM));
  const queueKind = officeReturnKind(params.get(QUEUE_KIND_PARAM));
  const filter = parseFilter(params.get(SHOW_PARAM));
  const view: View =
    params.get(VIEW_PARAM) === "calendar" ? "calendar" : "table";
  const setQuery = (patch: Record<string, string | null>) => {
    const next = new URLSearchParams(params.toString());
    for (const [k, v] of Object.entries(patch)) {
      if (v) next.set(k, v);
      else next.delete(k);
    }
    const qs = next.toString();
    router.replace(qs ? `${pathname}?${qs}` : pathname, { scroll: false });
  };
  const setFilter = (v: Filter) =>
    setQuery({ [SHOW_PARAM]: v === "all" ? null : v });
  // Belge isteği: satır satır, sırayla; her satırın sonucu tabloda görünür.
  const [results, setResults] = useState<Record<string, RequestResult>>({});
  const [progress, setProgress] = useState<{
    done: number;
    total: number;
  } | null>(null);

  const all = useMemo<Row[]>(
    () =>
      (matrix.data?.items ?? []).map((r) => ({
        ...r,
        cell: r.cells.find((c) => c.period === period),
      })),
    [matrix.data, period],
  );
  // Sorumlu süzgeci (denetim 49): takvimle aynı adres değeri.
  const assignee = parseAssigneeFilter(params.get(ASSIGNEE_PARAM));
  const { user } = useAuth();
  const self = user?.uuid ?? null;
  const members = useMemo(() => assigneeOptions(all), [all]);
  const scoped = useMemo(
    () => all.filter((r) => matchesAssignee(r.assignees, assignee, self)),
    [all, assignee, self],
  );
  const rows = useMemo(
    () => queueRows(scoped, { kind: queueKind, stage, filter }),
    [scoped, queueKind, stage, filter],
  );
  // Aşama sayıları yalnız bu beyanı veren mükelleflerden (#1145).
  const stages = useMemo(
    () =>
      stageCounts(
        scoped
          .filter((r) => obligation(r, queueKind, r.cell) !== "no")
          .map((r) => r.cell),
        queueKind,
      ),
    [scoped, queueKind],
  );

  /**
   * Seçili mükelleflerin istenmemiş eksik belgelerini ister: sırayla, tek
   * tek (toplu patlama yok). Biri düşerse kalanlar sürer; sonuç satırda.
   */
  const requestMissing = async (picked: Row[], after?: () => void) => {
    if (progress) return;
    const targets = picked.filter((r) => unrequestedItems(r.cell).length > 0);
    if (targets.length === 0) {
      toast.info(t("office.tax_returns.office.request_none"));
      return;
    }
    let created = 0;
    let existing = 0;
    let failed = 0;
    setProgress({ done: 0, total: targets.length });
    for (const [i, r] of targets.entries()) {
      const id = r.engagement_uuid;
      setResults((x) => ({ ...x, [id]: "sending" }));
      try {
        const res = await documentCollectionService.request(slug, id, {
          period,
        });
        created += res.created.length;
        existing += res.existing.length;
        setResults((x) => ({
          ...x,
          [id]: res.created.length > 0 ? "created" : "existing",
        }));
      } catch {
        failed++;
        setResults((x) => ({ ...x, [id]: "failed" }));
      }
      setProgress({ done: i + 1, total: targets.length });
    }
    setProgress(null);
    after?.();
    void qc.invalidateQueries({ queryKey: periodKeys.matrixRoot(slug) });
    void qc.invalidateQueries({
      queryKey: ["tenant", slug.toLowerCase(), "doc-tasks"],
    });
    const summary = t("office.tax_returns.office.request_done", {
      created,
      existing,
      failed,
    });
    if (failed > 0) toast.error(summary);
    else toast.success(summary);
  };
  const counts = useMemo(() => {
    const out = { filed: 0, prepared: 0, open: 0, documents: 0 };
    for (const r of all) {
      if (waitsForDocuments(r.cell)) out.documents++;
      // KDV1 sayıları yalnız KDV1 veren mükelleflerden (#1145).
      if (obligation(r, "kdv1", r.cell) === "no") continue;
      const k = returnOf(r.cell, "kdv1")?.status;
      if (k === "filed") out.filed++;
      else if (k === "prepared") out.prepared++;
      else out.open++;
    }
    return out;
  }, [all]);

  // Bu dönemin beyan son günleri (sunucudaki kural: hafta sonu → Pazartesi).
  const deadlines = useMemo(() => {
    const out: Partial<Record<Kind, Deadline>> = {};
    for (const d of matrix.data?.deadlines ?? []) {
      if (d.period === period) out[d.kind as Kind] = d;
    }
    return out;
  }, [matrix.data, period]);
  const lateKey = KINDS.map((k) => {
    const d = deadlines[k];
    return d && daysLeft(d.due_date) < 0 ? k : "";
  }).join(",");

  const columns = useMemo<ColumnDef<Row, unknown>[]>(
    () => [
      // Toplu belge isteği için satır seçimi (yalnız istek yetkisi varsa).
      ...(canRequest ? [createSelectColumnDef<Row>()] : []),
      createColumn<Row>({
        id: "taxpayer",
        labelKey: "office.col_taxpayer",
        accessorKey: "taxpayer_title",
        gridPrimary: true,
        enableSorting: false,
        cell: ({ row }) => (
          <span className="flex flex-col">
            <span className="font-medium">{row.original.taxpayer_title}</span>
            <Figure className="text-muted-foreground text-xs">
              {row.original.taxpayer_tax_id}
            </Figure>
          </span>
        ),
      }),
      ...KINDS.map((kind) =>
        createColumn<Row>({
          id: kind,
          labelKey: `office.tax_returns.kind_${kind}`,
          enableSorting: false,
          // Hücre o beyanın ekranını açar.
          cell: ({ row }) => (
            <Link
              href={queueHref(
                slug,
                row.original.engagement_uuid,
                kind,
                period,
                { stage, filter },
              )}
              data-testid={`tax-returns-cell-${kind}`}
              className="focus-visible:ring-ring block rounded-md transition-opacity hover:opacity-85 focus-visible:ring-2 focus-visible:outline-none"
            >
              {/* Ad görünen metni içerir (axe label-content-name-mismatch). */}
              <span className="sr-only">
                {`${row.original.taxpayer_title} · ${t(`office.tax_returns.kind_${kind}`)}: `}
              </span>
              <ReturnCell
                cell={row.original.cell}
                kind={kind}
                late={lateKey.split(",").includes(kind)}
                ob={obligation(row.original, kind, row.original.cell)}
              />
            </Link>
          ),
        }),
      ),
      createColumn<Row>({
        id: "documents",
        labelKey: "office.tax_returns.office.col_documents",
        enableSorting: false,
        cell: ({ row }) => {
          const c = row.original.cell;
          const id = row.original.engagement_uuid;
          // Ekstre dışındaki eksikler (ekstreler aşağıda hesap hesap).
          const missing = (c?.missing_items ?? []).filter(
            (i) => i.kind !== "bank_statement",
          );
          const open = unrequestedItems(c).length;
          const result = results[id];
          if (!c || (!waitsForDocuments(c) && !missing.length && !result))
            return <span className="text-muted-foreground text-xs">—</span>;
          return (
            <span className="flex flex-col text-xs">
              {missing.map((item) => (
                <span
                  key={`${item.kind}:${item.name}`}
                  className="text-text-2 flex flex-wrap items-center gap-x-2"
                >
                  <span
                    className="bg-warn size-1.5 shrink-0 rounded-full"
                    aria-hidden
                  />
                  {t("office.tax_returns.office.missing_item", {
                    name: missingLabel(item, t),
                  })}
                  {item.requested ? (
                    <span className="text-text-3">
                      {t("office.collection.requested")}
                    </span>
                  ) : null}
                </span>
              ))}
              {canRequest && open > 0 ? (
                <Button
                  size="sm"
                  variant="link"
                  className="h-auto justify-start p-0 text-xs"
                  data-no-row-click
                  data-testid="tax-returns-request-missing"
                  disabled={progress !== null}
                  onClick={(e) => {
                    e.stopPropagation();
                    void requestMissing([row.original]);
                  }}
                >
                  {t("office.tax_returns.office.request_missing", {
                    count: open,
                  })}
                </Button>
              ) : null}
              {result ? (
                <span
                  className={cn(
                    result === "failed"
                      ? "text-status-blocking"
                      : "text-text-3",
                  )}
                  data-testid="tax-returns-request-result"
                  data-result={result}
                >
                  {t(`office.tax_returns.office.result_${result}`)}
                </span>
              ) : null}
              {c.missing_bank_statements.map((name) => (
                <span
                  key={name}
                  className="text-text-2 flex flex-wrap items-center gap-x-2"
                >
                  <span
                    className="bg-warn size-1.5 shrink-0 rounded-full"
                    aria-hidden
                  />
                  {t("office.tax_returns.office.statement_missing", { name })}
                  <StatementRequest
                    engagement={row.original.engagement_uuid}
                    period={c.period}
                    account={name}
                  />
                </span>
              ))}
              {c.open_document_tasks ? (
                <span className="text-text-2 flex items-center gap-x-2">
                  <span
                    className="bg-warn size-1.5 shrink-0 rounded-full"
                    aria-hidden
                  />
                  {t("office.tax_returns.office.documents_open", {
                    count: c.open_document_tasks,
                  })}
                </span>
              ) : null}
              {c.submitted_documents ? (
                <span>
                  {t("office.tax_returns.office.documents_submitted", {
                    count: c.submitted_documents,
                  })}
                </span>
              ) : null}
            </span>
          );
        },
      }),
      createColumn<Row>({
        id: "blockers",
        labelKey: "office.tax_returns.office.col_blockers",
        enableSorting: false,
        cell: ({ row }) => {
          const n = row.original.cell?.open_blockers ?? 0;
          const pending = pendingLines(row.original.cell, t);
          if (!n && pending.length === 0)
            return <span className="text-muted-foreground text-xs">—</span>;
          return (
            <span className="flex flex-col items-start gap-1 text-xs">
              {n ? (
                <StatusPill tone="danger">
                  {t("office.tax_returns.office.blockers", { count: n })}
                </StatusPill>
              ) : null}
              {pending.map((line) => (
                <span
                  key={line}
                  className="text-text-2 flex items-center gap-x-2"
                  data-testid="tax-returns-pending"
                >
                  <span
                    className="bg-warn size-1.5 shrink-0 rounded-full"
                    aria-hidden
                  />
                  {line}
                </span>
              ))}
            </span>
          );
        },
      }),
    ],
    // requestMissing her çizimde yenilenir; kolonlar onun okuduğu durumla
    // (progress, results) birlikte yeniden kurulur.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [t, lateKey, slug, period, stage, filter, canRequest, progress, results],
  );

  return (
    <div className="space-y-4">
      <PageHeader
        title={t("office.tax_returns.title")}
        description={t("office.tax_returns.office.description", {
          period: periodText(period),
        })}
        icon={<FileCheck2 className="size-6" />}
      />
      {/* Kapanmış dönemlere sonradan gelen belgeler (#780 C). */}
      <LateDocumentsOfficeBanner />
      {/* Ay başı belge toplama (#780). */}
      <DocumentCollectionBanner
        rows={matrix.data?.items ?? []}
        period={period}
      />
      {/* Görünüm: dönemin iş sırası (tablo) ya da bütün mükelleflerin son
          günleri (takvim, #1145). Seçim adreste durur. */}
      <div
        role="group"
        aria-label={t("office.tax_returns.office.view")}
        className="flex flex-wrap items-center gap-2"
        data-testid="tax-returns-view"
      >
        {(
          [
            ["table", Table2],
            ["calendar", CalendarDays],
          ] as const
        ).map(([v, Icon]) => (
          <FilterChip
            key={v}
            pressed={view === v}
            data-testid={`tax-returns-view-${v}`}
            onPressedChange={() =>
              setQuery({ [VIEW_PARAM]: v === "calendar" ? v : null })
            }
          >
            <Icon className="me-1.5 inline size-4" aria-hidden />
            {t(`office.tax_returns.office.view_${v}`)}
          </FilterChip>
        ))}
      </div>
      {view === "calendar" ? (
        <OfficeDeadlineAgenda />
      ) : (
        <>
          {/* İş sırası: belge → hazırla → ver. Sayılar seçili beyan türüne göre. */}
          <div
            role="group"
            aria-label={t("office.tax_returns.office.stages")}
            className="flex flex-wrap items-center gap-2"
            data-testid="tax-returns-stages"
          >
            {QUEUE_STAGES.map((s) => (
              <FilterChip
                key={s}
                pressed={stage === s}
                data-testid={`tax-returns-stage-${s}`}
                onPressedChange={() =>
                  setQuery({ [STAGE_PARAM]: stage === s ? null : s })
                }
              >
                {t(`office.tax_returns.office.stage_${s}`)}
                <span className="tabular-nums">
                  {matrix.data ? ` · ${stages[s]}` : ""}
                </span>
              </FilterChip>
            ))}
            {progress ? (
              <span
                className="text-text-2 text-xs"
                role="status"
                data-testid="tax-returns-request-progress"
              >
                {t("office.tax_returns.office.request_progress", progress)}
              </span>
            ) : null}
          </div>
          <div className="flex flex-wrap items-center gap-3 text-sm">
            <FilterSelect<Kind>
              label={t("office.tax_returns.office.kind_filter")}
              value={queueKind}
              onChange={(v) =>
                setQuery({ [QUEUE_KIND_PARAM]: v === "kdv1" ? null : v })
              }
              options={KINDS.map((k) => ({
                value: k,
                label: t(`office.tax_returns.kind_${k}`),
              }))}
            />
            <FilterSelect<Filter>
              label={t("office.tax_returns.office.filter")}
              value={filter}
              onChange={setFilter}
              options={[
                {
                  value: "all",
                  label: t("office.tax_returns.office.filter_all"),
                },
                {
                  value: "open",
                  label: t("office.tax_returns.office.filter_open"),
                },
                {
                  value: "documents",
                  label: t("office.tax_returns.office.filter_documents"),
                },
                {
                  value: "blocked",
                  label: t("office.tax_returns.office.filter_blocked"),
                },
              ]}
            />
            <FilterSelect<string>
              label={t("office.assignee_filter")}
              value={assignee}
              onChange={(v) =>
                setQuery({ [ASSIGNEE_PARAM]: v === "all" ? null : v })
              }
              options={[
                { value: "all", label: t("office.assignee_all") },
                { value: "me", label: t("office.assignee_me") },
                { value: "none", label: t("office.unassigned") },
                ...members.map((m) => ({ value: m.user_uuid, label: m.name })),
                ...(assignee !== "all" &&
                assignee !== "me" &&
                assignee !== "none" &&
                !members.some((m) => m.user_uuid === assignee)
                  ? [{ value: assignee, label: t("office.assignee_other") }]
                  : []),
              ]}
            />
            <Button
              size="sm"
              variant="outline"
              disabled={!matrix.data || rows.length === 0}
              onClick={() =>
                void downloadSheet(
                  taxReturnsSheet(
                    rows,
                    t,
                    KINDS.filter((k) => lateKey.split(",").includes(k)),
                  ),
                  `beyannameler_${period}.xlsx`,
                  "Beyannameler",
                ).catch(() =>
                  toast.error(t("office.tax_returns.export_failed")),
                )
              }
            >
              <Download className="size-4" aria-hidden />
              {t("office.tax_returns.export")}
            </Button>
            <Button asChild size="sm" variant="outline">
              <Link
                href={routes.tenant.documentCollection(slug, period)}
                data-testid="tax-returns-collection-link"
              >
                {t("office.collection.nav")}
              </Link>
            </Button>
            {matrix.data ? (
              <span className="text-muted-foreground text-xs">
                {t("office.tax_returns.office.summary", {
                  total: all.length,
                  filed: counts.filed,
                  prepared: counts.prepared,
                  open: counts.open,
                  documents: counts.documents,
                })}
              </span>
            ) : null}
          </div>
          <DeadlineStrip deadlines={deadlines} />
          <EntityTable<Row>
            columns={columns}
            data={rows}
            getRowId={(r) => r.engagement_uuid}
            // Satır seçili beyanı açar; mükellef o beyanı vermiyorsa verdiği
            // (önce verilmemiş) beyanı (#1145).
            onRowClick={(r) =>
              router.push(
                queueHref(
                  slug,
                  r.engagement_uuid,
                  rowReturnKind(r, r.cell, queueKind),
                  period,
                  { stage, filter },
                ),
              )
            }
            isLoading={matrix.isLoading}
            isError={matrix.isError}
            errorTitle={t("office.load_failed")}
            onRetry={() => void matrix.refetch()}
            emptyTitle={t("office.tax_returns.office.empty")}
            emptyDescription=""
            manual={{ sorting: false, filtering: false, pagination: false }}
            initialState={{ pagination: { pageIndex: 0, pageSize: 50 } }}
            pageSizeOptions={[25, 50, 100]}
            // Seçili mükelleflerden eksik belgeler sırayla istenir.
            bulkActions={
              canRequest
                ? [
                    {
                      id: "request-missing",
                      label: t("office.tax_returns.office.request_selected"),
                      icon: FolderInput,
                      showLabel: true,
                      disabled: progress !== null,
                      onClick: (selected, table) =>
                        void requestMissing(selected, () =>
                          table.resetRowSelection(),
                        ),
                    },
                  ]
                : undefined
            }
            features={{
              globalFilter: false,
              columnFilters: false,
              facetedFilters: false,
              rowSelection: canRequest,
              viewMode: false,
              persistKey: "office.tax_returns.table",
            }}
          />
        </>
      )}
    </div>
  );
}
