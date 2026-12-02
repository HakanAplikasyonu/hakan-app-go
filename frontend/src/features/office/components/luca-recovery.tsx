"use client";

import { Download, RotateCcw, Wrench } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { ApiError } from "@/lib/api/errors";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useDialogs } from "@/providers/dialog-provider";
import { useLocale } from "@/providers/locale-provider";

import {
  useAgentTaskActions,
  useAgentTasks,
  useDesktopHelperSettings,
} from "../hooks/use-agent-tasks";
import {
  canCompleteManually,
  canRetry,
  filesToUpload,
  isPartial,
  lucaNotReady,
  recoveryReason,
  splitDocuments,
  suggestsManual,
  waitingLucaTasks,
  type DocLine,
} from "../lib/luca-recovery";
import { agentTaskService, type AgentTask } from "../services/agent-tasks.service";

/**
 * Biten Luca aktarımında hata yönetimi (sözleşme §11): sade Türkçe neden,
 * gönderilen / gönderilmeyen belgeler ve iki çıkış: "Tekrar dene" (yalnız
 * Luca'nın almadığı dosyalar) ve "Elle yap" (aynı dosyayı indirip Luca'ya
 * kendin yükle, sonra "Elle tamamlandı"). Elle tamamlanan belgeler bir daha
 * gönderilmez.
 */
export function LucaRecovery({ task, canAct }: { task: AgentTask; canAct: boolean }) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const { retry } = useAgentTaskActions(slug);
  const [manualOpen, setManualOpen] = useState(false);
  // Rapor görevlerinde yalnız "Yardımcı almadı" nedeni ve "Tekrar dene".
  if (task.kind !== "luca_bulk_export" && !canRetry(task)) return null;

  const reason = recoveryReason(task);
  const docs = splitDocuments(task);
  const ended = !["queued", "claimed", "waiting_user", "running"].includes(task.status);
  const showLists = ended && (docs.notSent.length > 0 || docs.manual.length > 0);
  const retryable = canAct && canRetry(task);
  const manualable = canAct && canCompleteManually(task);

  return (
    <section className="space-y-2" data-testid="luca-recovery">
      {/* Yardımcı bu görevi alamaz (harita yer tutucu): görev beklerken elle yol. */}
      {!ended ? <LucaNotReadyNotice tasks={[task]} /> : null}
      {ended && reason && task.status !== "done" ? (
        <div className="border-status-warning/40 space-y-1 rounded-lg border p-3 text-xs">
          <p className="font-semibold">{t(`office.luca_recovery.reason_${reason}`)}</p>
          {task.error_message ? (
            <p className="text-muted-foreground">{task.error_message}</p>
          ) : null}
          {suggestsManual(task) ? (
            <p>{t("office.luca_recovery.screen_hint")}</p>
          ) : null}
        </div>
      ) : null}

      {task.manual_completed_at ? (
        <p className="text-xs" data-testid="luca-recovery-manual-done">
          {t("office.luca_recovery.manual_done", {
            name: task.manual_completed_by_name || "—",
            time: new Date(task.manual_completed_at).toLocaleString(locale, {
              dateStyle: "short",
              timeStyle: "short",
            }),
          })}
        </p>
      ) : null}

      {showLists ? (
        <>
          <DocList title={t("office.luca_recovery.sent")} rows={docs.sent} />
          <DocList title={t("office.luca_recovery.not_sent")} rows={docs.notSent} danger />
          <DocList title={t("office.luca_recovery.manual")} rows={docs.manual} />
        </>
      ) : null}

      {retryable || manualable ? (
        <div className="flex flex-wrap gap-2">
          {retryable ? (
            <Button
              size="sm"
              variant="outline"
              disabled={retry.isPending}
              onClick={() =>
                retry.mutate(task.uuid, {
                  onSuccess: () => toast.success(t("office.luca_recovery.retried")),
                  onError: () => toast.error(t("office.luca_recovery.retry_failed")),
                })
              }
              data-testid="luca-recovery-retry"
            >
              <RotateCcw className="size-4" aria-hidden />
              {t("office.luca_recovery.retry")}
            </Button>
          ) : null}
          {manualable ? (
            <Button
              size="sm"
              variant="outline"
              onClick={() => setManualOpen(true)}
              data-testid="luca-recovery-manual"
            >
              <Wrench className="size-4" aria-hidden />
              {t("office.luca_recovery.manual_open")}
            </Button>
          ) : null}
        </div>
      ) : null}
      {manualable ? (
        <ManualDialog task={task} open={manualOpen} onOpenChange={setManualOpen} />
      ) : null}
    </section>
  );
}

/**
 * "Luca otomatik aktarımı henüz açılmadı": aktarıcı bilgisayarın Luca ekran
 * haritası yer tutucu, yardımcı görev almaz. Görev bekler kalmasın diye
 * bekleyen aktarımların dosyaları "Elle yap"taki aynı indirme ucundan
 * (/files/{id}/download) indirilir; dosyası henüz yoksa sunucu bir kez
 * hazırlar. Elle yükleyen "Luca'ya elle yükledim, tamamlandı" der; belgeler
 * aktarıldı sayılır, görev kapanır. Harita gerçekse hiçbir şey çizilmez.
 */
export function LucaNotReadyNotice({
  tasks,
  engagement,
  onlyWithFiles,
}: {
  tasks: AgentTask[];
  engagement?: string;
  /** Bekleyen aktarım yoksa hiç gösterme (mükellef ekranı). */
  onlyWithFiles?: boolean;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { confirm } = useDialogs();
  const { query: settings } = useDesktopHelperSettings(slug);
  const { prepareManual, manualComplete } = useAgentTaskActions(slug);
  if (!lucaNotReady(settings.data)) return null;
  const waiting = waitingLucaTasks(tasks, engagement);
  if (onlyWithFiles && !waiting.length) return null;
  const failed = (err: unknown, fallback: string) =>
    toast.error(
      err instanceof ApiError && err.code === "TASK_RUNNING"
        ? t("office.luca_recovery.not_ready_running")
        : t(fallback),
    );
  const download = (taskId: string, fileId: string, name: string) =>
    void agentTaskService
      .downloadFile(slug, taskId, fileId, name)
      .catch(() => toast.error(t("office.luca_recovery.download_failed")));
  const prepare = (taskId: string) =>
    prepareManual.mutate(taskId, {
      onError: (err) => failed(err, "office.luca_recovery.not_ready_prepare_failed"),
    });
  const complete = async (taskId: string) => {
    const ok = await confirm({
      title: t("office.luca_recovery.complete_title"),
      description: t("office.luca_recovery.not_ready_complete_description"),
      confirmLabel: t("office.luca_recovery.not_ready_complete"),
    });
    if (!ok) return;
    manualComplete.mutate(taskId, {
      onSuccess: () => toast.success(t("office.luca_recovery.completed")),
      onError: (err) => failed(err, "office.luca_recovery.complete_failed"),
    });
  };
  return (
    <div
      className="border-status-warning/40 space-y-2 rounded-lg border p-3 text-xs"
      role="status"
      data-testid="luca-not-ready"
    >
      <p className="font-semibold">{t("office.luca_recovery.not_ready")}</p>
      {waiting.length ? (
        <>
          <p className="text-muted-foreground">{t("office.luca_recovery.not_ready_files")}</p>
          <ul className="divide-y rounded-lg border">
            {waiting.map((w) => (
              <li key={w.taskId} className="space-y-1 p-2" data-testid="luca-not-ready-task">
                <span className="text-muted-foreground">{w.taxpayer}</span>
                {w.files.map((f) => (
                  <div key={f.fileId} className="flex flex-wrap items-center gap-2">
                    <span className="font-medium">{f.name}</span>
                    <Button
                      size="sm"
                      variant="outline"
                      className="ml-auto"
                      onClick={() => download(w.taskId, f.fileId, f.name)}
                      data-testid="luca-not-ready-download"
                    >
                      <Download className="size-4" aria-hidden />
                      {t("office.luca_recovery.not_ready_download")}
                    </Button>
                  </div>
                ))}
                <div className="flex flex-wrap justify-end gap-2">
                  {w.canPrepare && !w.files.length ? (
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={prepareManual.isPending}
                      onClick={() => prepare(w.taskId)}
                      data-testid="luca-not-ready-prepare"
                    >
                      <Download className="size-4" aria-hidden />
                      {t("office.luca_recovery.not_ready_prepare")}
                    </Button>
                  ) : null}
                  {w.canComplete ? (
                    <Button
                      size="sm"
                      disabled={manualComplete.isPending}
                      onClick={() => void complete(w.taskId)}
                      data-testid="luca-not-ready-complete"
                    >
                      {t("office.luca_recovery.not_ready_complete")}
                    </Button>
                  ) : null}
                </div>
              </li>
            ))}
          </ul>
        </>
      ) : null}
    </div>
  );
}

/** Mükellefin aktarım ekranı: bu mükellefin bekleyen Luca aktarımı varsa. */
export function EngagementLucaNotReady({ engagement }: { engagement: string }) {
  const { slug } = useTenant();
  const { query: settings } = useDesktopHelperSettings(slug);
  const notReady = lucaNotReady(settings.data);
  const tasks = useAgentTasks(slug, notReady);
  if (!notReady) return null;
  return (
    <LucaNotReadyNotice tasks={tasks.data?.items ?? []} engagement={engagement} onlyWithFiles />
  );
}

function DocList({
  title,
  rows,
  danger,
}: {
  title: string;
  rows: DocLine[];
  danger?: boolean;
}) {
  if (!rows.length) return null;
  return (
    <Collapsible className="rounded-lg border text-xs" defaultOpen={danger}>
      <CollapsibleTrigger
        className={`w-full cursor-pointer p-2 text-left font-semibold ${danger ? "text-status-blocking" : ""}`}
      >
        {title} ({rows.length})
      </CollapsibleTrigger>
      <CollapsibleContent>
      <ul className="divide-y border-t">
        {rows.map((d, i) => (
          <li key={`${d.key}-${i}`} className="flex flex-col p-2">
            <span className="font-medium">
              {d.no || d.key}
              {d.date ? ` · ${d.date}` : ""}
              <span className="text-muted-foreground font-normal"> · {d.file}</span>
            </span>
            {d.reason ? <span className="text-muted-foreground">{d.reason}</span> : null}
          </li>
        ))}
      </ul>
      </CollapsibleContent>
    </Collapsible>
  );
}

/** "Elle yap": aynı dosyalar, üç adım ve "Elle tamamlandı". */
function ManualDialog({
  task,
  open,
  onOpenChange,
}: {
  task: AgentTask;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { confirm } = useDialogs();
  const { manualComplete } = useAgentTaskActions(slug);
  const files = filesToUpload(task);

  const download = (fileId: string, name: string) =>
    void agentTaskService
      .downloadFile(slug, task.uuid, fileId, name)
      .catch(() => toast.error(t("office.luca_recovery.download_failed")));

  const complete = async () => {
    const ok = await confirm({
      title: t("office.luca_recovery.complete_title"),
      description: t("office.luca_recovery.complete_description"),
      confirmLabel: t("office.luca_recovery.complete"),
    });
    if (!ok) return;
    manualComplete.mutate(task.uuid, {
      onSuccess: () => {
        toast.success(t("office.luca_recovery.completed"));
        onOpenChange(false);
      },
      onError: () => toast.error(t("office.luca_recovery.complete_failed")),
    });
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[85svh] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t("office.luca_recovery.manual_title")}</DialogTitle>
          <DialogDescription>{t("office.luca_recovery.manual_hint")}</DialogDescription>
        </DialogHeader>
        <ol className="list-decimal space-y-1 pl-5 text-sm">
          <li>{t("office.luca_recovery.step_download")}</li>
          <li>{t("office.luca_recovery.step_luca")}</li>
          <li>{t("office.luca_recovery.step_done")}</li>
        </ol>
        <ul className="divide-y rounded-lg border text-xs">
          {files.map((f) => (
            <li key={f.uuid} className="flex flex-wrap items-center gap-2 p-2">
              <span className="font-medium">{f.name}</span>
              <Button
                size="sm"
                variant="outline"
                className="ml-auto"
                onClick={() => download(f.uuid, f.name)}
              >
                <Download className="size-4" aria-hidden />
                {t("office.luca_recovery.download")}
              </Button>
              {isPartial(f) ? (
                <span className="text-status-warning w-full">
                  {t("office.luca_recovery.partial_warning", { count: f.imported_count ?? 0 })}
                </span>
              ) : null}
            </li>
          ))}
        </ul>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            {t("office.luca_helper.cancel")}
          </Button>
          <Button
            onClick={() => void complete()}
            disabled={manualComplete.isPending}
            data-testid="luca-recovery-complete"
          >
            {t("office.luca_recovery.complete")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
