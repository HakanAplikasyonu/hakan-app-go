"use client";

import { FileText, TriangleAlert } from "lucide-react";
import Link from "next/link";
import { useEffect, useId, useState, type FormEvent } from "react";
import { toast } from "sonner";

import { ErrorState } from "@/components/common/error-state";
import { BosDurum } from "@/components/hakan";
import { StatusPill } from "@/components/tables";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { Permission } from "@/config/permissions";
import { routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { isApiError } from "@/lib/api";
import { datetime } from "@/lib/utils/format";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import { useDesktopHelperSettings } from "../hooks/use-agent-tasks";
import {
  useAnswerSgkCaptcha,
  useRequestSgk,
  useSgkCaptcha,
  useSgkTasks,
  useSgkWorkplaces,
} from "../hooks/use-sgk";
import {
  cleanCode,
  countdownLabel,
  isOpenTask,
  lastDocument,
  latestByWorkplace,
  maskedSicil,
  secondsLeft,
  SGK_STATUS_TONE,
  sgkApiErrorKey,
  sgkStatusKey,
  sgkTaskError,
  sgkWarnings,
  waitingCaptcha,
} from "../lib/sgk";
import { archiveService } from "../services/archive-documents.service";
import type { AgentTask } from "../services/agent-tasks.service";
import type { SgkWorkplace } from "../services/sgk.service";
import { SgkNoticesSection } from "./sgk-notices-section";

type Translate = (
  key: string,
  vars?: Record<string, string | number>,
) => string;

/** Uç hata kodu → Türkçe metin; bilinmeyende sunucunun iletisi. */
function apiErrorText(t: Translate, err: unknown): string {
  if (!isApiError(err)) return t("office.sgk.api_failed");
  const key = sgkApiErrorKey(err.code);
  return key ? t(key) : err.message || t("office.sgk.api_failed");
}

/**
 * `/t/{slug}/engagements/{uuid}/sgk`: mükellefin SGK bölümü. Mobil ofisteki
 * "SGK borcu yoktur yazısı" akışının web karşılığı: işyerleri (sicil son
 * haneleri), istek düğmesi, görev durumu, güvenlik kodu ve arşivdeki son
 * belge. Şifreler webde yoktur; yalnız ofis bilgisayarındaki masaüstü
 * yardımcısında durur.
 */
export function EngagementSgkPage({ engagement }: { engagement: string }) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const canRead = can(Permission.TenantJournalsRead);
  const canExport = can(Permission.TenantJournalsExport);
  const { query: settings, save } = useDesktopHelperSettings(slug);
  const workplaces = useSgkWorkplaces(slug, engagement, canRead);
  const tasks = useSgkTasks(slug, engagement, canRead);

  if (!canRead)
    // Giriş / çıkış bildirgeleri bordro yetkisiyle görünür.
    return can(Permission.TenantPayrollRead) ? (
      <div className="min-w-0 space-y-5" data-testid="engagement-sgk">
        <SgkNoticesSection engagement={engagement} />
      </div>
    ) : (
      <BosDurum
        baslik={t("office.sgk.forbidden_title")}
        aciklama={t("office.sgk.forbidden")}
      />
    );

  const warnings = sgkWarnings(settings.data);
  const helperOff = warnings.includes("disabled");
  const items = (tasks.data ?? []) as AgentTask[];
  const latest = latestByWorkplace(items);
  const doc = lastDocument(items);
  const wps = workplaces.data ?? [];

  return (
    <div className="min-w-0 space-y-5" data-testid="engagement-sgk">
      <div>
        <h2 className="font-display text-xl font-bold">
          {t("office.sgk.title")}
        </h2>
        <p className="text-text-2 text-sm">{t("office.sgk.description")}</p>
      </div>

      <SgkNoticesSection engagement={engagement} />

      {warnings.length > 0 ? (
        <div className="space-y-2" data-testid="sgk-warnings">
          {warnings.map((w) => (
            <Alert key={w} data-testid={`sgk-warning-${w}`}>
              <TriangleAlert aria-hidden />
              <AlertDescription className="text-foreground">
                {t(`office.sgk.warning_${w}`)}
                {w === "disabled" && canExport && settings.data ? (
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={save.isPending}
                    data-testid="sgk-enable"
                    onClick={() =>
                      save.mutate(
                        // PUT iki anahtarı birlikte yazar: Luca anahtarı korunur.
                        {
                          luca_enabled: settings.data?.luca_enabled === true,
                          sgk_enabled: true,
                        },
                        {
                          onError: () =>
                            toast.error(t("office.sgk.enable_failed")),
                        },
                      )
                    }
                  >
                    {t("office.sgk.enable")}
                  </Button>
                ) : null}
              </AlertDescription>
            </Alert>
          ))}
        </div>
      ) : null}

      <section
        aria-labelledby="sgk-document-title"
        className="bg-card space-y-2 rounded-xl border p-4"
        data-testid="sgk-last-document"
      >
        <h3 id="sgk-document-title" className="text-sm font-semibold">
          {t("office.sgk.last_document")}
        </h3>
        {doc?.task.sgk?.document ? (
          <LastDocument
            engagement={engagement}
            document={doc.task.sgk.document}
            at={datetime(doc.at, undefined, locale)}
          />
        ) : (
          <p className="text-text-2 text-sm">{t("office.sgk.no_document")}</p>
        )}
      </section>

      <section aria-labelledby="sgk-workplaces-title" className="space-y-3">
        <h3 id="sgk-workplaces-title" className="text-sm font-semibold">
          {t("office.sgk.workplaces")}
        </h3>
        {workplaces.isLoading ? (
          <Skeleton className="h-28 w-full" />
        ) : workplaces.isError ? (
          <ErrorState
            title={t("office.sgk.load_failed")}
            description={apiErrorText(t, workplaces.error)}
            onRetry={() => void workplaces.refetch()}
            retryLabel={t("common.retry")}
          />
        ) : wps.length === 0 ? (
          <BosDurum
            baslik={t("office.sgk.empty_title")}
            aciklama={t("office.sgk.empty")}
          />
        ) : (
          <ul className="space-y-3" data-testid="sgk-workplaces">
            {wps.map((w) => (
              <WorkplaceCard
                key={w.uuid}
                engagement={engagement}
                workplace={w}
                task={latest.get(w.uuid)}
                canExport={canExport}
                helperOff={helperOff}
              />
            ))}
          </ul>
        )}
        {tasks.isError ? (
          <p className="text-danger text-sm" role="alert">
            {apiErrorText(t, tasks.error)}
          </p>
        ) : null}
      </section>
    </div>
  );
}

function LastDocument({
  engagement,
  document,
  at,
}: {
  engagement: string;
  document: { uuid: string; title: string; file_name: string };
  at: string;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const [opening, setOpening] = useState(false);
  const open = async () => {
    setOpening(true);
    try {
      await archiveService.view(slug, engagement, {
        uuid: document.uuid,
        content_type: "application/pdf",
      });
    } catch (e) {
      toast.error(isApiError(e) ? e.message : t("office.sgk.open_failed"));
    } finally {
      setOpening(false);
    }
  };
  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
      <div className="min-w-0 flex-1">
        <p className="text-sm font-medium break-words">{document.title}</p>
        <p className="text-text-2 text-xs">
          {t("office.sgk.document_saved_at", { date: at })}
        </p>
      </div>
      <div className="flex flex-wrap gap-2">
        <Button
          size="sm"
          variant="outline"
          disabled={opening}
          onClick={() => void open()}
          data-testid="sgk-open-document"
        >
          <FileText aria-hidden />
          {t("office.sgk.open_document")}
        </Button>
        <Button size="sm" variant="ghost" asChild>
          <Link
            href={`${routes.tenant.engagementArchive(slug, engagement)}?kategori=sgk`}
          >
            {t("office.sgk.archive_link")}
          </Link>
        </Button>
      </div>
    </div>
  );
}

function WorkplaceCard({
  engagement,
  workplace: w,
  task,
  canExport,
  helperOff,
}: {
  engagement: string;
  workplace: SgkWorkplace;
  task: AgentTask | undefined;
  canExport: boolean;
  helperOff: boolean;
}) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const request = useRequestSgk(slug, engagement);
  const open = !!task && isOpenTask(task.status);
  const status = task ? sgkStatusKey(task) : null;
  const failure = task ? sgkTaskError(task) : null;
  const ask = () =>
    request.mutate(w.uuid, {
      onSuccess: (run) => {
        toast.success(
          t(
            run.runner_online
              ? "office.sgk.requested"
              : "office.sgk.requested_offline",
          ),
        );
      },
      onError: (e) => toast.error(apiErrorText(t, e)),
    });
  const disabledReason = !canExport
    ? t("office.sgk.no_permission")
    : helperOff
      ? t("office.sgk.warning_disabled")
      : open
        ? t("office.sgk.open_task")
        : null;

  return (
    <li
      className="bg-card min-w-0 space-y-3 rounded-xl border p-4"
      data-testid="sgk-workplace"
    >
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0">
          <p className="text-sm font-semibold break-words">
            {w.label || w.taxpayer_title}
          </p>
          <p className="text-text-2 text-xs">
            {t("office.sgk.sicil", { sicil: maskedSicil(w.sicil_suffix) })}
          </p>
          <p className="text-text-3 text-xs" data-testid="sgk-login-registered">
            {w.agent_name
              ? t("office.sgk.login_registered_on", { agent: w.agent_name })
              : t("office.sgk.login_registered")}
          </p>
        </div>
        {status ? (
          <StatusPill tone={SGK_STATUS_TONE[status]}>
            <span data-testid="sgk-status">
              {t(`office.sgk.status_${status}`)}
            </span>
          </StatusPill>
        ) : null}
      </div>

      {task ? (
        <p className="text-text-2 text-xs">
          {t("office.sgk.requested_at", {
            date: datetime(task.created_at, undefined, locale),
          })}
          {task.requested_by_name ? ` · ${task.requested_by_name}` : ""}
        </p>
      ) : null}

      {failure ? (
        <div
          className="border-danger/40 bg-danger-tint space-y-1 rounded-lg border p-3 text-sm"
          role="alert"
          data-testid="sgk-error"
        >
          <p className="text-danger font-medium">{t(failure.key)}</p>
          {failure.reason ? (
            <p className="text-foreground break-words">
              {t("office.sgk.reason", { reason: failure.reason })}
            </p>
          ) : null}
        </div>
      ) : null}

      {task && waitingCaptcha(task) && task.sgk?.captcha ? (
        <CaptchaBox
          key={task.sgk.captcha.uuid}
          engagement={engagement}
          task={task}
          captcha={task.sgk.captcha}
          canAnswer={canExport}
        />
      ) : null}

      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <Button
          size="sm"
          disabled={!!disabledReason || request.isPending}
          onClick={ask}
          data-testid="sgk-request"
        >
          {t("office.sgk.request")}
        </Button>
        {disabledReason ? (
          <span className="text-text-3 text-xs">{disabledReason}</span>
        ) : null}
      </div>
    </li>
  );
}

function CaptchaBox({
  engagement,
  task,
  captcha,
  canAnswer,
}: {
  engagement: string;
  task: AgentTask;
  captcha: { uuid: string; attempt: number; expires_at: string | null };
  canAnswer: boolean;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const id = useId();
  const image = useSgkCaptcha(
    slug,
    task.uuid,
    canAnswer ? captcha.uuid : undefined,
  );
  const answer = useAnswerSgkCaptcha(slug, engagement, task.uuid);
  const [code, setCode] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);

  const expiresAt = image.data?.expires_at ?? captcha.expires_at;
  const left = secondsLeft(expiresAt, now);
  const timeUp = !!expiresAt && left === 0;
  const send = (e: FormEvent) => {
    e.preventDefault();
    const v = cleanCode(code);
    if (!v.valid) {
      setError(t("office.sgk.code_invalid"));
      return;
    }
    setError(null);
    answer.mutate(
      { captcha: captcha.uuid, code: v.code },
      {
        onSuccess: () => setCode(""),
        onError: (err) => setError(apiErrorText(t, err)),
      },
    );
  };

  return (
    <form
      onSubmit={send}
      className="border-warn/40 bg-warn-tint space-y-2 rounded-lg border p-3"
      aria-labelledby={`${id}-title`}
      data-testid="sgk-captcha"
    >
      <p id={`${id}-title`} className="text-sm font-semibold">
        {t("office.sgk.captcha_title")}
      </p>
      <p className="text-text-2 text-xs">
        {t("office.sgk.captcha_hint")}
        {captcha.attempt > 1 ? ` ${t("office.sgk.captcha_retry")}` : ""}
      </p>
      {!canAnswer ? (
        <p className="text-text-2 text-xs">{t("office.sgk.no_permission")}</p>
      ) : image.isLoading ? (
        <Skeleton className="h-[72px] w-full max-w-[240px]" />
      ) : image.isError ? (
        <p className="text-danger text-sm" role="alert">
          {apiErrorText(t, image.error)}
        </p>
      ) : image.data ? (
        // Süreli kod resmi: veri adresi yalnız bu bileşende yaşar.
        // eslint-disable-next-line @next/next/no-img-element
        <img
          src={`data:${image.data.content_type};base64,${image.data.image_base64}`}
          alt={t("office.sgk.captcha_alt")}
          className="h-[72px] w-full max-w-[240px] rounded bg-white object-contain"
          data-testid="sgk-captcha-image"
        />
      ) : null}
      {canAnswer ? (
        <>
          <p className="text-text-2 text-xs" aria-live="polite">
            {timeUp
              ? t("office.sgk.captcha_time_up")
              : expiresAt
                ? t("office.sgk.captcha_left", { time: countdownLabel(left) })
                : null}
          </p>
          <div className="flex flex-wrap items-end gap-2">
            <div className="min-w-0 flex-1 space-y-1 sm:max-w-[200px]">
              <Label htmlFor={`${id}-code`}>{t("office.sgk.code")}</Label>
              <Input
                id={`${id}-code`}
                value={code}
                onChange={(e) => setCode(e.target.value)}
                autoComplete="off"
                autoCapitalize="none"
                autoCorrect="off"
                spellCheck={false}
                maxLength={20}
                aria-invalid={!!error}
                data-testid="sgk-captcha-code"
              />
            </div>
            <Button
              type="submit"
              size="sm"
              disabled={answer.isPending || timeUp}
              data-testid="sgk-captcha-send"
            >
              {t("office.sgk.code_send")}
            </Button>
          </div>
          {error ? (
            <p className="text-danger text-sm" role="alert">
              {error}
            </p>
          ) : null}
        </>
      ) : null}
    </form>
  );
}
