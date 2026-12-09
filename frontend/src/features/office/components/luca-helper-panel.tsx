"use client";

import { Link2, Upload } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { toast } from "sonner";
import type { ColumnDef } from "@tanstack/react-table";

import { EntityTable } from "@/components/entity";
import {
  createColumn,
  createDateColumn,
  createStatusColumn,
  StatusPill,
  type StatusVariant,
} from "@/components/tables";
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
import { FieldLegend, FieldSet } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { MonthPicker } from "@/components/ui/month-picker";
import { Switch } from "@/components/ui/switch";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { permissions } from "@/config/permissions";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { isApiError } from "@/lib/api";
import { cn } from "@/lib/utils";
import { useDialogs } from "@/providers/dialog-provider";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import {
  useAgentTaskActions,
  useLucaAutoExports,
  useLucaPreflight,
  useAgentTasks,
  useDesktopHelperSettings,
} from "../hooks/use-agent-tasks";
import { useEngagementDirectory } from "../hooks/use-engagement-directory";
import { isCancellable } from "../lib/agent-task-cancel";
import { displayStatus } from "../lib/agent-task-status";
import { cariNoticeLine, cariNoticeManyTaxpayers } from "../lib/cari-notice";
import { runnerOnline, seenAgo } from "../lib/last-seen";
import { needsFirmChoice } from "../lib/luca-match";
import { canStartExport, needsInvoiceSkip, offersResend } from "../lib/luca-preflight";
import { queueReason, type QueueReason } from "../lib/luca-queue";
import { canCompleteManually, canRetry, discoveryPaused } from "../lib/luca-recovery";
import { runnerReason, type RunnerReason } from "../lib/runner-reason";
import { declarationPeriod, useOfficePeriod, usePeriodText } from "../period";
import {
  AGENT_FILE_KINDS,
  DEFAULT_AGENT_FILE_KINDS,
  OPEN_TASK_STATUSES,
  type AgentTask,
  type AgentTaskFileKind,
  type AgentTaskReportRow,
  type DesktopHelperSettings,
  type LucaCariNotice,
  type LucaHelperConsent,
  type LucaHelperRunner,
} from "../services/agent-tasks.service";
import { LucaCompanyMatchDialog, LucaFirmChoice } from "./luca-company-match";
import { LucaOnboardingCard } from "./luca-onboarding-card";
import { AutoBadge, AutoPausedLine, todoStep } from "./luca-auto-export";
import { LucaPreflightView } from "./luca-preflight";
import { LucaNotReadyNotice, LucaRecovery } from "./luca-recovery";
import { Panel } from "./office-ui";

type Translate = (
  key: string,
  vars?: Record<string, string | number>,
) => string;


export const AGENT_TASK_STATUS: Record<string, StatusVariant> = {
  queued: { labelKey: "office.luca_helper.status_queued", tone: "info" },
  claimed: { labelKey: "office.luca_helper.status_claimed", tone: "info" },
  waiting_user: { labelKey: "office.luca_helper.status_waiting_user", tone: "warn" },
  running: { labelKey: "office.luca_helper.status_running", tone: "info" },
  done: { labelKey: "office.luca_helper.status_done", tone: "ok" },
  partial: { labelKey: "office.luca_helper.status_partial", tone: "warn" },
  failed: { labelKey: "office.luca_helper.status_failed", tone: "danger" },
  needs_check: { labelKey: "office.luca_helper.status_needs_check", tone: "warn" },
  cancelled: { labelKey: "office.luca_helper.status_cancelled", tone: "neutral" },
  // Gösterilen durumlar (displayStatus): belgesiz bitti, yardımcı almadı.
  empty: { labelKey: "office.luca_helper.status_empty", tone: "neutral" },
  preparing: { labelKey: "office.luca_helper.status_preparing", tone: "info" },
  waiting_helper: { labelKey: "office.luca_helper.status_waiting_helper", tone: "info" },
  uploading: { labelKey: "office.luca_helper.status_uploading", tone: "info" },
  not_taken: { labelKey: "office.luca_helper.status_not_taken", tone: "warn" },
};

const FILE_TONE = {
  pending: "neutral",
  ok: "ok",
  failed: "danger",
  unknown: "warn",
  manual: "ok",
} as const;

const CARI_TONE = {
  pending: "neutral",
  found: "ok",
  created: "ok",
  failed: "danger",
  conflict: "warn",
} as const;

/** Aktarımın Luca hesap planında açtırdığı hesapların durumu. */
const ACCOUNT_TONE = {
  pending: "neutral",
  opened: "ok",
  failed: "danger",
} as const;

/** Sunucu hata kodu → Türkçe ileti; bilinmeyen kodda sunucu metni. */
function apiErrorText(t: Translate, err: unknown, fallback: string) {
  if (!isApiError(err)) return fallback;
  const key = `office.luca_helper.error_${err.code}`;
  const msg = t(key);
  // Ön kontrol: her kırmızı satırın sunucudaki Türkçe metni eklenir.
  if (err.code === "PRECHECK_FAILED" && err.details.length) {
    const rows = err.details.map((d) => d.message).filter(Boolean).join(" ");
    return `${msg === key ? err.message : msg} ${rows}`.trim();
  }
  return msg === key ? err.message || fallback : msg;
}

/** Sıradaki görevin nedeni ve tek adım ("Yardımcı bekleniyor: …"). */
function queueText(t: Translate, reason: QueueReason) {
  if (reason === "map_placeholder") return t("office.luca_recovery.not_ready");
  return t("office.luca_helper.queue_waiting", {
    reason: t(`office.luca_helper.queue_reason_${reason}`),
    step: t(`office.luca_helper.queue_step_${reason}`),
  });
}

/** Görev satırının kısa özeti: ilerleme, hata ya da dosya sonucu. */
function summary(t: Translate, task: AgentTask, settings?: DesktopHelperSettings | null) {
  if (task.kind === "luca_cari_sync" && !task.approved && task.status === "queued")
    return t("office.luca_helper.summary_needs_approval", {
      count: task.counterparties.length,
    });
  if (OPEN_TASK_STATUSES.has(task.status)) {
    // Sırada: aktarıcının heartbeat'inden bilinen neden ve tek adım önce;
    // yoksa sunucunun sade nedeni (display_reason).
    if (task.status === "queued") {
      const reason = queueReason(task, settings);
      if (reason) return queueText(t, reason);
      return task.display_reason || t("office.luca_helper.summary_waiting_agent");
    }
    if (task.display_reason) return task.display_reason;
    if (task.progress?.message) return task.progress.message;
    if (task.status === "waiting_user") return t("office.luca_helper.summary_waiting_user");
    return task.progress
      ? t("office.luca_helper.summary_step", {
          step: task.progress.step,
          steps: task.progress.steps,
        })
      : "";
  }
  if (task.resolution === "manual") return t("office.luca_recovery.summary_manual");
  // Biten satır: sunucunun sade nedeni ("8 fiş aktarıldı.", hata nedeni).
  if (task.display_reason) return task.display_reason;
  if (displayStatus(task) === "empty") return t("office.luca_helper.summary_empty");
  if (task.status === "failed" || task.status === "cancelled")
    return task.error_message || task.error_code || "";
  if (task.kind === "luca_cari_sync") {
    const ok = task.counterparties.filter(
      (c) => c.status === "found" || c.status === "created",
    ).length;
    return t("office.luca_helper.summary_cari", { ok, total: task.counterparties.length });
  }
  const failed = task.files.filter((f) => f.status !== "ok").length;
  return failed
    ? t("office.luca_helper.summary_files_failed", {
        failed,
        total: task.files.length,
      })
    : t("office.luca_helper.summary_files_ok", { count: task.files.length });
}

/**
 * Masaüstü yardımcısıyla Luca'ya tek tık aktarım (tasarım: masaüstü
 * yardımcısı, Luca). Yardımcı ofisin Luca hesabına o bilgisayarda kayıtlı
 * girişle (ya da kullanıcı girerek) girer; şifre sunucuya gelmez. Ofis ayarı
 * varsayılan kapalıdır; ofisin açık izni olmadan görev alınmaz.
 */
export function LucaHelperPanel() {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const canExport = can(permissions.tenant.journals.export);
  const { query: settings, save } = useDesktopHelperSettings(slug);
  const enabled = settings.data?.luca_enabled ?? false;
  const tasks = useAgentTasks(slug);
  const { hideOld, retry } = useAgentTaskActions(slug);
  const periodText = usePeriodText();
  const [startOpen, setStartOpen] = useState(false);
  const [selected, setSelected] = useState<string | null>(null);
  const items = tasks.data?.items ?? [];
  // "Yapılacak": ön kontrol o mükellef için doğrudan açılır; key her
  // açılışta pencereyi baştan kurar.
  const [startFor, setStartFor] = useState<{ engagement: string; action: string } | null>(null);
  const [startKey, setStartKey] = useState(0);
  const openStart = (target: { engagement: string; action: string } | null) => {
    setStartFor(target);
    setStartKey((k) => k + 1);
    setStartOpen(true);
  };
  const canAdmin = can(permissions.tenant.settings.write);
  const auto = useLucaAutoExports(slug, enabled);
  const autoItems = (auto.query.data?.items ?? []).filter(
    (i) => i.enabled && (i.paused || !!i.display_reason),
  );
  const autoDirectory = useEngagementDirectory(autoItems.length > 0);
  const onTodo = (engagement: string, action: string) => {
    if (action === "confirm_first_import") {
      // İlk aktarım onay bekliyor: o mükellefin "Kontrol gerekli" satırı açılır.
      const task = items.find(
        (x) => x.engagement_uuid === engagement && x.status === "needs_check",
      );
      if (task) {
        setSelected(task.uuid);
        return;
      }
    }
    openStart({ engagement, action });
  };
  const loginRequired = enabled && !!settings.data?.luca_runner?.helper?.login_required;
  const [matchOpen, setMatchOpen] = useState(false);
  const current = items.find((x) => x.uuid === selected) ?? null;

  const columns = useMemo<ColumnDef<AgentTask, unknown>[]>(
    () => [
      createColumn<AgentTask>({
        id: "taxpayer",
        labelKey: "office.col_taxpayer",
        accessorFn: (r) => r.taxpayer.title,
        gridPrimary: true,
        cell: ({ row }) => (
          <span className="font-medium">{row.original.taxpayer.title}</span>
        ),
      }),
      createColumn<AgentTask>({
        id: "period",
        labelKey: "office.api.col_period",
        accessorFn: (r) => r.period ?? "",
        cell: ({ row }) =>
          row.original.period ? periodText(row.original.period) : "—",
      }),
      createColumn<AgentTask>({
        id: "kind",
        labelKey: "office.luca_helper.col_kind",
        accessorFn: (r) => t(`office.luca_helper.kind_${r.kind}`),
        cell: ({ row }) => (
          <span>
            {t(`office.luca_helper.kind_${row.original.kind}`)}
            {row.original.auto ? <AutoBadge /> : null}
          </span>
        ),
      }),
      createStatusColumn<AgentTask>({
        id: "status",
        labelKey: "office.col_status",
        accessor: (r) => displayStatus(r),
        variants: AGENT_TASK_STATUS,
        gridSecondary: true,
      }),
      createColumn<AgentTask>({
        id: "summary",
        labelKey: "office.luca_helper.col_summary",
        enableSorting: false,
        cell: ({ row }) => (
          <span className="text-muted-foreground text-xs">
            {summary(t, row.original, settings.data)}
          </span>
        ),
      }),
      createColumn<AgentTask>({
        id: "actions",
        labelKey: "office.luca_helper.col_actions",
        enableSorting: false,
        cell: ({ row }) => {
          const task = row.original;
          const retryable = canExport && canRetry(task);
          const manualable = canExport && canCompleteManually(task);
          if (!retryable && !manualable) return null;
          return (
            <div className="flex flex-wrap gap-1">
              {retryable ? (
                <Button
                  size="sm"
                  variant="outline"
                  disabled={retry.isPending}
                  onClick={(e) => {
                    e.stopPropagation();
                    retry.mutate(task.uuid, {
                      onSuccess: () => toast.success(t("office.luca_recovery.retried")),
                      onError: () => toast.error(t("office.luca_recovery.retry_failed")),
                    });
                  }}
                  data-testid="luca-row-retry"
                >
                  {t("office.luca_recovery.retry")}
                </Button>
              ) : null}
              {manualable ? (
                <Button
                  size="sm"
                  variant="outline"
                  onClick={(e) => {
                    e.stopPropagation();
                    setSelected(task.uuid);
                  }}
                  data-testid="luca-row-manual"
                >
                  {t("office.luca_recovery.manual_open")}
                </Button>
              ) : null}
            </div>
          );
        },
      }),
      createDateColumn<AgentTask>({
        id: "created_at",
        labelKey: "office.journals.transfer_col_requested",
        accessor: (r) => r.created_at,
        style: "datetime",
      }),
    ],
    [t, periodText, settings.data, canExport, retry],
  );

  return (
    <Panel
      title={t("office.luca_helper.title")}
      description={t("office.luca_helper.description")}
      actions={
        <div className="flex flex-wrap items-center gap-3">
          {canExport ? (
            <Label className="flex items-center gap-2 text-xs font-normal">
              <Switch
                checked={enabled}
                disabled={settings.isLoading || save.isPending}
                onCheckedChange={(v) =>
                  save.mutate(
                    // PUT iki anahtarı birlikte yazar: SGK anahtarı korunur.
                    { luca_enabled: v, sgk_enabled: settings.data?.sgk_enabled === true },
                    {
                      onError: () => toast.error(t("office.luca_helper.settings_failed")),
                    },
                  )
                }
                data-testid="luca-helper-switch"
              />
              {t("office.luca_helper.switch")}
            </Label>
          ) : null}
          {canExport ? (
            <Button
              size="sm"
              variant="outline"
              disabled={!enabled}
              onClick={() => setMatchOpen(true)}
              data-testid="luca-helper-match"
            >
              <Link2 className="size-4" aria-hidden />
              {t("office.luca_match.open")}
            </Button>
          ) : null}
          {canExport ? (
            <Button
              size="sm"
              variant="outline"
              disabled={hideOld.isPending}
              onClick={() =>
                hideOld.mutate(undefined, {
                  onSuccess: (r) =>
                    toast.success(t("office.luca_helper.hide_old_done", { count: r.hidden })),
                  onError: () => toast.error(t("office.luca_helper.action_failed")),
                })
              }
              data-testid="luca-helper-hide-old"
            >
              {t("office.luca_helper.hide_old")}
            </Button>
          ) : null}
          {canExport ? (
            <Button
              size="sm"
              disabled={!enabled}
              onClick={() => openStart(null)}
              data-testid="luca-helper-start"
            >
              <Upload className="size-4" aria-hidden />
              {t("office.luca_helper.start")}
            </Button>
          ) : null}
        </div>
      }
    >
      <div className="space-y-3 p-4">
        {!enabled && !settings.isLoading ? (
          <p className="text-muted-foreground text-xs">{t("office.luca_helper.off_hint")}</p>
        ) : null}
        {loginRequired ? (
          <div
            role="alert"
            className="border-status-blocking bg-status-blocking/10 text-status-blocking rounded-lg border-2 p-3"
            data-testid="luca-login-required"
          >
            <p className="text-base font-semibold">{t("office.luca_auto.login_required")}</p>
            <p className="text-sm">{t("office.luca_auto.login_required_hint")}</p>
          </div>
        ) : null}
        {autoItems.length ? (
          <section className="space-y-1 rounded-lg border p-3" data-testid="luca-auto-list">
            <h3 className="text-xs font-semibold">{t("office.luca_auto.list_title")}</h3>
            <ul className="divide-y text-sm">
              {autoItems.map((i) => (
                <li key={i.engagement_uuid} className="flex flex-col gap-1 py-2">
                  <span className="font-medium">
                    {autoDirectory.entries.get(i.engagement_uuid)?.title ??
                      items.find((x) => x.engagement_uuid === i.engagement_uuid)
                        ?.taxpayer.title ??
                      "—"}
                    <AutoBadge />
                  </span>
                  {i.paused ? (
                    <AutoPausedLine item={i} canWrite={canAdmin} />
                  ) : (
                    <div>
                      <Button
                        size="sm"
                        variant="outline"
                        disabled={!canExport}
                        onClick={() => onTodo(i.engagement_uuid, i.todo_action)}
                        data-testid="luca-auto-todo"
                      >
                        {t("office.luca_auto.todo", { step: todoStep(i.display_reason) })}
                      </Button>
                    </div>
                  )}
                </li>
              ))}
            </ul>
          </section>
        ) : null}
        {discoveryPaused(settings.data?.luca_runner) ? (
          <div
            role="alert"
            className="border-status-blocking bg-status-blocking/10 text-status-blocking rounded-lg border-2 p-3"
            data-testid="luca-discovery-paused"
          >
            <p className="text-base font-semibold">{t("office.luca_helper.discovery_paused")}</p>
            <p className="text-sm">{t("office.luca_helper.discovery_paused_hint")}</p>
          </div>
        ) : null}
        {settings.data ? (
          <HelperOfficeStatus
            t={t}
            locale={locale}
            enabled={enabled}
            consent={settings.data.luca_consent ?? null}
            runner={settings.data.luca_runner ?? null}
          />
        ) : null}
        <LucaOnboardingCard enabled={enabled} canAct={canExport} />
        <LucaNotReadyNotice tasks={items} />
        <EntityTable<AgentTask>
          columns={columns}
          data={items}
          getRowId={(r) => r.uuid}
          onRowClick={(r) => setSelected(r.uuid)}
          isLoading={tasks.isLoading}
          isError={tasks.isError}
          errorTitle={t("office.load_failed")}
          onRetry={() => void tasks.refetch()}
          emptyTitle={t("office.luca_helper.empty")}
          emptyDescription=""
          manual={{ sorting: false, filtering: false, pagination: false }}
          initialState={{ pagination: { pageIndex: 0, pageSize: 25 } }}
          pageSizeOptions={[25, 50, 100]}
          features={{
            globalFilter: true,
            columnFilters: false,
            facetedFilters: false,
            rowSelection: false,
            viewMode: false,
            persistKey: "office.transfers.luca_helper",
          }}
        />
      </div>
      <LucaExportDialog
        key={startKey}
        open={startOpen}
        onOpenChange={setStartOpen}
        initial={startFor}
      />
      {canExport ? (
        <LucaCompanyMatchDialog open={matchOpen} onOpenChange={setMatchOpen} />
      ) : null}
      <AgentTaskDialog
        task={current}
        canAct={canExport}
        onOpenChange={(o) => (o ? null : setSelected(null))}
      />
    </Panel>
  );
}

/** "Luca'ya aktar": mükellef(ler) + dönem + aktarılacak dosya türleri. */
function LucaExportDialog({
  open,
  onOpenChange,
  initial,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** "Yapılacak": mükellef seçili, ön kontrol açık, ilgili satır vurgulu. */
  initial?: { engagement: string; action: string } | null;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { period: officePeriod } = useOfficePeriod();
  const directory = useEngagementDirectory(open);
  const periodText = usePeriodText();
  const { start } = useAgentTaskActions(slug);
  const [period, setPeriod] = useState(officePeriod ?? declarationPeriod());
  const [chosen, setChosen] = useState<Set<string>>(
    () => new Set(initial ? [initial.engagement] : []),
  );
  const [kinds, setKinds] = useState<Set<AgentTaskFileKind>>(
    new Set(DEFAULT_AGENT_FILE_KINDS),
  );
  const [filter, setFilter] = useState("");
  // Hesap planı okunamazken aktarım cari görevi açmaz; not ve yeni cari
  // gerektiren faturalar aktarımdan sonra bu pencerede gösterilir.
  const [notice, setNotice] = useState<LucaCariNotice | null>(null);
  // Ön kontrol adımı: "Devam" görev oluşturmaz, önce kontrol satırları gelir.
  const [checking, setChecking] = useState(!!initial);
  const [skipAccepted, setSkipAccepted] = useState(false);
  // "Yine de aktar": daha önce aktarılan belgeler yeniden gönderilir.
  const [resend, setResend] = useState(false);
  const chosenKinds = AGENT_FILE_KINDS.filter((k) => kinds.has(k));
  const preflight = useLucaPreflight(
    slug,
    open && checking
      ? { period, engagements: [...chosen], kinds: chosenKinds, includeExported: resend }
      : null,
  );
  const pf = preflight.data ?? null;
  const startable = !!pf && canStartExport(pf, skipAccepted);

  const visible = useMemo(() => {
    const q = filter.trim().toLocaleLowerCase("tr");
    return q
      ? directory.list.filter(
          (e) =>
            e.title.toLocaleLowerCase("tr").includes(q) || e.taxId.includes(q),
        )
      : directory.list;
  }, [directory.list, filter]);

  const toggle = <T,>(set: Set<T>, v: T, on: boolean) => {
    const next = new Set(set);
    if (on) next.add(v);
    else next.delete(v);
    return next;
  };

  const submit = () =>
    start.mutate(
      {
        engagement_uuids: [...chosen],
        period,
        kinds: chosenKinds,
        ...(pf && needsInvoiceSkip(pf) ? { skip_invoices: true } : {}),
        ...(resend ? { include_exported: true } : {}),
      },
      {
        onSuccess: (run) => {
          toast.success(t("office.luca_helper.started", { count: run.items.length }));
          if (run.cari_notice) setNotice(run.cari_notice);
          else onOpenChange(false);
        },
        onError: (e) => {
          toast.error(apiErrorText(t, e, t("office.luca_helper.start_failed")));
          // Durum değişmiş olabilir (yardımcı kapandı, tanıtma açıldı).
          void preflight.refetch();
        },
      },
    );

  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        if (o) {
          setPeriod(officePeriod ?? declarationPeriod());
          setChosen(new Set());
          setKinds(new Set(DEFAULT_AGENT_FILE_KINDS));
          setFilter("");
          setNotice(null);
          setChecking(false);
          setSkipAccepted(false);
          setResend(false);
        }
        onOpenChange(o);
      }}
    >
      <DialogContent className="max-h-[85svh] overflow-y-auto sm:max-w-lg">
        {notice ? (
          <CariNoticeView notice={notice} onClose={() => onOpenChange(false)} />
        ) : checking ? (
          <>
            <DialogHeader>
              <DialogTitle>
                {t("office.luca_preflight.title", {
                  who:
                    chosen.size === 1
                      ? (directory.entries.get([...chosen][0])?.title ?? "")
                      : t("office.luca_preflight.many", { count: chosen.size }),
                  period: periodText(period),
                })}
              </DialogTitle>
              <DialogDescription>{t("office.luca_preflight.hint")}</DialogDescription>
            </DialogHeader>
            {pf ? (
              <LucaPreflightView
                preflight={pf}
                focusAction={initial?.action}
                skipAccepted={skipAccepted}
                onSkipAccepted={setSkipAccepted}
                onRefresh={() => void preflight.refetch()}
                refreshing={preflight.isFetching}
              />
            ) : preflight.isError ? (
              <p className="text-status-blocking text-sm">
                {apiErrorText(t, preflight.error, t("office.luca_preflight.load_failed"))}
              </p>
            ) : (
              <p className="text-muted-foreground text-xs">{t("common.loading")}</p>
            )}
            {offersResend(pf, resend) ? (
              <div className="flex flex-col gap-1 rounded-lg border p-2">
                <Label className="flex items-center gap-2 text-sm font-normal">
                  <Checkbox
                    checked={resend}
                    onCheckedChange={(v) => setResend(v === true)}
                    data-testid="luca-preflight-resend"
                  />
                  {!resend && pf?.already_exported
                    ? t("office.luca_preflight.resend", { count: pf.already_exported })
                    : t("office.luca_preflight.resend_on")}
                </Label>
                <p className="text-status-warning text-xs">
                  {t("office.luca_preflight.resend_warning")}
                </p>
              </div>
            ) : null}
            <DialogFooter>
              <Button
                variant="outline"
                onClick={() => {
                  setChecking(false);
                  setResend(false);
                }}
              >
                {t("office.luca_preflight.back")}
              </Button>
              <Button
                onClick={submit}
                disabled={!startable || start.isPending}
                data-testid="luca-helper-submit"
              >
                {t("office.luca_preflight.start")}
              </Button>
            </DialogFooter>
          </>
        ) : (
          <>
            <DialogHeader>
              <DialogTitle>{t("office.luca_helper.start_title")}</DialogTitle>
              <DialogDescription>{t("office.luca_helper.start_hint")}</DialogDescription>
            </DialogHeader>
            <div className="flex flex-col gap-1">
              <Label
                htmlFor="luca-helper-period"
                className="text-xs leading-normal font-normal"
              >
                {t("office.luca_helper.period")}
              </Label>
              <MonthPicker
                id="luca-helper-period"
                className="w-48"
                value={period}
                onChange={setPeriod}
              />
            </div>
            <div className="flex flex-col gap-2">
              <div className="flex items-center justify-between gap-2">
                <span className="text-xs">
                  {t("office.luca_helper.taxpayers", { count: chosen.size })}
                </span>
                <Button
                  variant="link"
                  size="sm"
                  onClick={() =>
                    setChosen(
                      chosen.size === visible.length && visible.length
                        ? new Set()
                        : new Set(visible.map((e) => e.engagementUuid)),
                    )
                  }
                >
                  {chosen.size === visible.length && visible.length
                    ? t("office.luca_helper.select_none")
                    : t("office.luca_helper.select_all")}
                </Button>
              </div>
              <Input
                value={filter}
                onChange={(e) => setFilter(e.target.value)}
                placeholder={t("office.luca_helper.search")}
                aria-label={t("office.luca_helper.search")}
              />
              <div className="max-h-56 overflow-y-auto rounded-lg border p-2">
                {directory.isLoading ? (
                  <p className="text-muted-foreground text-xs">
                    {t("common.loading")}
                  </p>
                ) : (
                  visible.map((e) => (
                    <Label
                      key={e.engagementUuid}
                      className="flex items-center gap-2 py-1 text-sm font-normal"
                    >
                      <Checkbox
                        checked={chosen.has(e.engagementUuid)}
                        onCheckedChange={(v) =>
                          setChosen(toggle(chosen, e.engagementUuid, v === true))
                        }
                      />
                      <span className="truncate">{e.title}</span>
                      <span className="text-muted-foreground ml-auto text-xs">
                        {e.taxId}
                      </span>
                    </Label>
                  ))
                )}
              </div>
            </div>
            <FieldSet className="gap-1">
              <FieldLegend variant="label" className="mb-1 text-xs font-normal">
                {t("office.luca_helper.kinds")}
              </FieldLegend>
              {AGENT_FILE_KINDS.map((k) => (
                <Label
                  key={k}
                  className="flex items-center gap-2 text-sm font-normal"
                >
                  <Checkbox
                    checked={kinds.has(k)}
                    onCheckedChange={(v) => setKinds(toggle(kinds, k, v === true))}
                  />
                  {t(`office.luca_helper.file_${k}`)}
                </Label>
              ))}
            </FieldSet>
            <p className="text-muted-foreground text-xs">
              {t("office.luca_helper.responsibility")}
            </p>
            <DialogFooter>
              <Button variant="outline" onClick={() => onOpenChange(false)}>
                {t("office.luca_helper.cancel")}
              </Button>
              <Button
                onClick={() => setChecking(true)}
                disabled={!chosen.size || !kinds.size}
                data-testid="luca-helper-check"
              >
                {t("office.luca_preflight.check", { count: chosen.size })}
              </Button>
            </DialogFooter>
          </>
        )}
      </DialogContent>
    </Dialog>
  );
}

/**
 * Hesap planı tanıtılmadan aktarım: sade not ve yeni cari gerektiren
 * faturalar. Bu faturaların aktarımı değişmez; yalnız görünür olurlar.
 */
function CariNoticeView({
  notice,
  onClose,
}: {
  notice: LucaCariNotice;
  onClose: () => void;
}) {
  const { t } = useLocale();
  const many = cariNoticeManyTaxpayers(notice.documents);
  return (
    <div className="flex flex-col gap-3" data-testid="luca-cari-notice">
      <DialogHeader>
        <DialogTitle>{t("office.luca_helper.start_title")}</DialogTitle>
        <DialogDescription>{t("office.luca_helper.cari_notice")}</DialogDescription>
      </DialogHeader>
      {notice.documents.length ? (
        <section className="space-y-1">
          <h3 className="text-xs font-semibold">
            {t("office.luca_helper.cari_notice_title")} ({notice.documents.length})
          </h3>
          <ul className="max-h-56 divide-y overflow-y-auto rounded-lg border text-xs">
            {notice.documents.map((d, i) => (
              <li key={`${d.taxpayer_title}-${d.document_no}-${i}`} className="p-2">
                {cariNoticeLine(d, many)}
              </li>
            ))}
          </ul>
          {notice.more ? (
            <p className="text-muted-foreground text-xs">
              {t("office.luca_helper.cari_notice_more")}
            </p>
          ) : null}
        </section>
      ) : (
        <p className="text-muted-foreground text-xs">
          {t("office.luca_helper.cari_notice_none")}
        </p>
      )}
      <DialogFooter>
        <Button onClick={onClose}>{t("office.luca_helper.cari_notice_close")}</Button>
      </DialogFooter>
    </div>
  );
}

function ReportRows({
  title,
  rows,
}: {
  title: string;
  rows: AgentTaskReportRow[];
}) {
  const { t, locale } = useLocale();
  const lang = locale.startsWith("en") ? "en" : "tr";
  if (!rows.length) return null;
  return (
    <section className="space-y-1">
      <h3 className="text-xs font-semibold">
        {title} ({rows.length})
      </h3>
      <ul className="divide-y rounded-lg border text-xs">
        {rows.map((r, i) => (
          <li key={`${r.document_no}-${i}`} className="flex flex-col p-2">
            <span className="font-medium">
              {r.document_no || "—"}
              {r.date ? ` · ${r.date}` : ""}
              {r.kind ? ` · ${t(`office.luca_helper.file_${r.kind}`)}` : ""}
            </span>
            <span className="text-muted-foreground">
              {/* Sunucunun sade nedeni ve yapılacak adım; yoksa kod. */}
              {r.hint ? (
                r.hint[lang]
              ) : (
                <>
                  {r.reason === "NOT_EXPORTABLE"
                    ? t("office.luca_helper.reason_not_exportable")
                    : r.reason}
                  {r.account ? ` (${r.account})` : ""}
                </>
              )}
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}

/**
 * Görev ayrıntısı ve hatalı satır raporu: dosya başına Luca sonucu, hata
 * veren fişler (belge numarasıyla), cari eşitleme sonucu ve sunucunun
 * dosyaya almadığı belgeler.
 */
function AgentTaskDialog({
  task,
  canAct,
  onOpenChange,
}: {
  task: AgentTask | null;
  canAct: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { confirm } = useDialogs();
  const { approve, cancel, resolve } = useAgentTaskActions(slug);
  const { query: settings } = useDesktopHelperSettings(slug);
  const periodText = usePeriodText();
  if (!task) return null;

  const fail = (e: unknown) =>
    toast.error(apiErrorText(t, e, t("office.luca_helper.action_failed")));
  const status = AGENT_TASK_STATUS[displayStatus(task)];
  const needsApproval =
    task.kind === "luca_cari_sync" && !task.approved && task.status === "queued";
  // Çalışan görev yalnızca masaüstü uygulaması sessizse (denetim K5).
  const cancellable = isCancellable(task);
  const report = task.server_report;
  const failedEntries = task.files.flatMap((f) =>
    f.entry_results
      .filter((e) => e.status === "failed")
      .map((e) => ({ file: f.name, ...e })),
  );

  return (
    <Dialog open onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[85svh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>
            {task.taxpayer.title}
            {task.period ? ` · ${periodText(task.period)}` : ""}
          </DialogTitle>
          <DialogDescription>
            {t(`office.luca_helper.kind_${task.kind}`)}
            {task.agent?.name ? ` · ${task.agent.name}` : ""}
            {task.requested_by_name
              ? ` · ${t("office.luca_helper.requested_by", { name: task.requested_by_name })}`
              : ""}
          </DialogDescription>
        </DialogHeader>
        <div className="flex flex-wrap items-center gap-2">
          <StatusPill tone={status?.tone}>
            {status ? t(status.labelKey) : task.status}
          </StatusPill>
          <span className="text-muted-foreground text-xs">
            {summary(t, task, settings.data)}
          </span>
        </div>
        {task.status === "needs_check" ? (
          <p className="text-status-warning text-xs">
            {t("office.luca_helper.needs_check_hint")}
          </p>
        ) : null}
        <TransferSummary rows={task.summary ?? []} />
        {needsApproval ? (
          <p className="text-xs">{t("office.luca_helper.approve_hint")}</p>
        ) : null}
        {needsFirmChoice(task) ? (
          <LucaFirmChoice
            engagementUuid={task.engagement_uuid}
            title={task.taxpayer.title}
            canAct={canAct}
          />
        ) : null}

        {task.counterparties.length ? (
          <section className="space-y-1">
            <h3 className="text-xs font-semibold">
              {t("office.luca_helper.counterparties")} ({task.counterparties.length})
            </h3>
            <ul className="divide-y rounded-lg border text-xs">
              {task.counterparties.map((c) => (
                <li
                  key={`${c.tax_id}-${c.main_code}`}
                  className="flex flex-wrap items-center gap-2 p-2"
                >
                  <span className="font-medium">{c.title || c.tax_id}</span>
                  <span className="text-muted-foreground">
                    {c.tax_id} · {c.main_code}
                  </span>
                  {c.account_code ? (
                    <span className="font-mono">{c.account_code}</span>
                  ) : null}
                  <StatusPill tone={CARI_TONE[c.status]} className="ml-auto">
                    {t(`office.luca_helper.cari_${c.status}`)}
                  </StatusPill>
                  {c.message ? (
                    <span className="text-muted-foreground w-full">
                      {c.message}
                    </span>
                  ) : null}
                </li>
              ))}
            </ul>
          </section>
        ) : null}

        {task.accounts?.length ? (
          <section className="space-y-1" data-testid="luca-helper-accounts">
            <h3 className="text-xs font-semibold">
              {t("office.luca_helper.accounts")} ({task.accounts.length})
            </h3>
            <p className="text-muted-foreground text-xs">
              {t("office.luca_helper.accounts_hint")}
            </p>
            <Table className="text-xs" containerClassName="rounded-lg border">
              <TableHeader>
                <TableRow>
                  <TableHead>{t("office.luca_helper.accounts_code")}</TableHead>
                  <TableHead>{t("office.luca_helper.accounts_name")}</TableHead>
                  <TableHead className="text-right">
                    {t("office.luca_helper.accounts_status")}
                  </TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {task.accounts.map((a) => (
                  <TableRow key={a.code}>
                    <TableCell className="font-mono">{a.code}</TableCell>
                    <TableCell>
                      {a.name}
                      {a.message ? (
                        <span className="text-muted-foreground block">
                          {a.message}
                        </span>
                      ) : null}
                    </TableCell>
                    <TableCell className="text-right">
                      <StatusPill tone={ACCOUNT_TONE[a.status]}>
                        {t(`office.luca_helper.account_${a.status}`)}
                      </StatusPill>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </section>
        ) : null}

        {task.files.length ? (
          <section className="space-y-1">
            <h3 className="text-xs font-semibold">
              {t("office.luca_helper.files")} ({task.files.length})
            </h3>
            <ul className="divide-y rounded-lg border text-xs">
              {task.files.map((f) => (
                <li
                  key={f.uuid}
                  className="flex flex-wrap items-center gap-2 p-2"
                >
                  <span className="font-medium">{f.name}</span>
                  <span className="text-muted-foreground">
                    {t(`office.luca_helper.file_${f.kind}`)}
                  </span>
                  <StatusPill tone={FILE_TONE[f.status]} className="ml-auto">
                    {t(`office.luca_helper.file_status_${f.status}`)}
                  </StatusPill>
                  {f.luca_message ? (
                    <span className="text-muted-foreground w-full">
                      {f.luca_message}
                    </span>
                  ) : null}
                </li>
              ))}
            </ul>
          </section>
        ) : null}

        {failedEntries.length ? (
          <section className="space-y-1" data-testid="luca-helper-errors">
            <h3 className="text-status-blocking text-xs font-semibold">
              {t("office.luca_helper.failed_rows")} ({failedEntries.length})
            </h3>
            <ul className="divide-y rounded-lg border text-xs">
              {failedEntries.map((e, i) => (
                <li key={`${e.file}-${i}`} className="flex flex-col p-2">
                  <span className="font-medium">
                    {e.document_no ||
                      (e.row
                        ? t("office.luca_helper.row", { row: e.row })
                        : t("office.luca_helper.unknown_document"))}
                    <span className="text-muted-foreground font-normal">
                      {" "}
                      · {e.file}
                    </span>
                  </span>
                  <span className="text-muted-foreground">
                    {e.reason || t("office.luca_helper.no_reason")}
                  </span>
                </li>
              ))}
            </ul>
          </section>
        ) : null}

        <LucaRecovery task={task} canAct={canAct} />

        {report ? (
          <>
            <ReportRows title={t("office.luca_helper.report_check")} rows={report.check} />
            <ReportRows
              title={t("office.luca_helper.report_skipped")}
              rows={report.skipped}
            />
            <ReportRows
              title={t("office.luca_helper.report_already")}
              rows={report.already_exported}
            />
          </>
        ) : null}

        {canAct && (needsApproval || cancellable || task.status === "needs_check") ? (
          <DialogFooter className="flex-wrap gap-2">
            {cancellable ? (
              <Button
                variant="outline"
                disabled={cancel.isPending}
                onClick={async () => {
                  const ok = await confirm({
                    title: t("office.luca_helper.cancel_title"),
                    description: t("office.luca_helper.cancel_description"),
                    confirmLabel: t("office.luca_helper.cancel_task"),
                    variant: "destructive",
                  });
                  if (ok) cancel.mutate(task.uuid, { onError: fail });
                }}
              >
                {t("office.luca_helper.cancel_task")}
              </Button>
            ) : null}
            {task.status === "needs_check" ? (
              <>
                <Button
                  variant="outline"
                  disabled={resolve.isPending}
                  onClick={() =>
                    resolve.mutate(
                      { id: task.uuid, imported: false },
                      { onError: fail },
                    )
                  }
                >
                  {t("office.luca_helper.resolve_not_imported")}
                </Button>
                <Button
                  disabled={resolve.isPending}
                  onClick={async () => {
                    const ok = await confirm({
                      title: t("office.luca_helper.resolve_title"),
                      description: t("office.luca_helper.resolve_description"),
                      confirmLabel: t("office.luca_helper.resolve_imported"),
                    });
                    if (ok)
                      resolve.mutate(
                        { id: task.uuid, imported: true },
                        { onError: fail },
                      );
                  }}
                >
                  {t("office.luca_helper.resolve_imported")}
                </Button>
              </>
            ) : null}
            {needsApproval ? (
              <Button
                disabled={approve.isPending}
                onClick={() => approve.mutate(task.uuid, { onError: fail })}
                data-testid="luca-helper-approve"
              >
                {t("office.luca_helper.approve", { count: task.counterparties.length })}
              </Button>
            ) : null}
          </DialogFooter>
        ) : null}
      </DialogContent>
    </Dialog>
  );
}

function shortDateTime(iso: string | null | undefined, locale: string): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  return d.toLocaleString(locale, { dateStyle: "short", timeStyle: "short" });
}

/**
 * Ofis izni ve aktarıcı bilgisayar (sözleşme 1.3): izin masaüstünde verilir;
 * izin yoksa yardımcı görev almaz. Aktarıcı, son yoklayan masaüstüdür.
 */
/** Aktarıcının neden görev yapamadığı: çevrimdışı, yardımcı kapalı, Edge kapandı. */
function RunnerReasonLine({ t, reason }: { t: Translate; reason: RunnerReason | null }) {
  if (!reason) return null;
  let text: string;
  if (reason.kind === "offline") {
    text = reason.detail
      ? t("office.luca_helper.runner_reason_offline_detail", { detail: reason.detail })
      : t("office.luca_helper.runner_reason_offline");
  } else if (reason.kind === "error") {
    text = reason.detail;
  } else {
    text = t(`office.luca_helper.runner_reason_${reason.kind}`);
  }
  return (
    <p className="text-amber-700 dark:text-amber-400" data-testid="luca-helper-runner-reason">
      {text}
    </p>
  );
}

function HelperOfficeStatus({
  t,
  locale,
  enabled,
  consent,
  runner,
}: {
  t: Translate;
  locale: string;
  enabled: boolean;
  consent: LucaHelperConsent | null;
  runner: LucaHelperRunner | null;
}) {
  // "Son görülme X dk önce" ve çevrimiçi durumu kendi kendine yenilenir.
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), 15_000);
    return () => window.clearInterval(id);
  }, []);
  const online = runner ? runnerOnline(runner, now) : false;
  const seen = runner?.last_seen_at ? seenAgo(runner.last_seen_at, now) : null;
  return (
    <div className="flex flex-col gap-1 text-xs" data-testid="luca-helper-office">
      {runner ? (
        <div className="flex flex-wrap items-center gap-2" data-testid="luca-helper-runner">
          <span>
            {t("office.luca_helper.runner", { name: runner.name || "—" })}
          </span>
          <StatusPill tone={online ? "ok" : "neutral"}>
            {t(online ? "office.luca_helper.runner_online" : "office.luca_helper.runner_offline")}
          </StatusPill>
          {runner.last_seen_at && seen ? (
            <span className="text-muted-foreground" data-testid="luca-helper-runner-seen">
              {seen.unit === "date"
                ? t("office.luca_helper.runner_seen", { time: shortDateTime(runner.last_seen_at, locale) })
                : t(`office.luca_helper.runner_seen_${seen.unit}`, { count: seen.count })}
            </span>
          ) : null}
        </div>
      ) : (
        <p className="text-muted-foreground">{t("office.luca_helper.runner_none")}</p>
      )}
      <RunnerReasonLine t={t} reason={runnerReason(runner)} />
      {consent ? (
        <p className="text-muted-foreground" data-testid="luca-helper-consent">
          {t("office.luca_helper.consent_given", {
            name: consent.given_by_name || "—",
            time: shortDateTime(consent.given_at, locale),
          })}
        </p>
      ) : enabled ? (
        <p className="text-amber-700 dark:text-amber-400" data-testid="luca-helper-consent-missing">
          {t("office.luca_helper.consent_missing")}
        </p>
      ) : null}
    </div>
  );
}

type KindSummary = NonNullable<AgentTask["summary"]>[number];

const SUMMARY_COLUMNS = [
  "found",
  "left_out",
  "sent",
  "cut",
  "failed",
  "unknown",
  "waiting",
] as const;

/** Aktarımın sade özeti: belge türü başına dönemde olan, giden, kesilen. */
function TransferSummary({ rows }: { rows: KindSummary[] }) {
  const { t } = useLocale();
  const shown = rows.filter((r) => SUMMARY_COLUMNS.some((c) => r[c] > 0));
  if (!shown.length) return null;
  const has = (c: (typeof SUMMARY_COLUMNS)[number]) => shown.some((r) => r[c] > 0);
  const columns = SUMMARY_COLUMNS.filter(
    (c) => c === "sent" || c === "cut" || has(c),
  );
  const tone: Partial<Record<(typeof SUMMARY_COLUMNS)[number], string>> = {
    failed: "text-status-blocking",
    unknown: "text-status-warning",
    left_out: "text-status-warning",
  };
  return (
    <section className="space-y-1" data-testid="luca-helper-summary">
      <h3 className="text-xs font-semibold">
        {t("office.luca_helper.summary_title")}
      </h3>
      <Table className="text-xs" containerClassName="rounded-lg border">
        <TableHeader>
          <TableRow>
            <TableHead>{t("office.luca_helper.summary_kind")}</TableHead>
            {columns.map((c) => (
              <TableHead key={c} className="text-right">
                {t(`office.luca_helper.summary_${c}`)}
              </TableHead>
            ))}
          </TableRow>
        </TableHeader>
        <TableBody>
          {shown.map((r) => (
            <TableRow key={r.kind}>
              <TableCell className="font-medium">
                {t(`office.luca_helper.file_${r.kind}`)}
              </TableCell>
              {columns.map((c) => (
                <TableCell
                  key={c}
                  className={cn(
                    "text-right tabular-nums",
                    r[c] > 0 ? tone[c] : "text-muted-foreground",
                  )}
                >
                  {r[c]}
                </TableCell>
              ))}
            </TableRow>
          ))}
        </TableBody>
      </Table>
      {has("unknown") ? (
        <p className="text-muted-foreground text-xs">
          {t("office.luca_helper.summary_note_unknown")}
        </p>
      ) : null}
      {has("failed") ? (
        <p className="text-muted-foreground text-xs">
          {t("office.luca_helper.summary_note_failed")}
        </p>
      ) : null}
      {has("left_out") ? (
        <p className="text-muted-foreground text-xs">
          {t("office.luca_helper.summary_note_left_out")}
        </p>
      ) : null}
    </section>
  );
}
