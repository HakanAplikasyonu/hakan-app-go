"use client";

import {
  AlertTriangle,
  CircleCheck,
  Loader2,
  ScanSearch,
  XCircle,
} from "lucide-react";
import { toast } from "sonner";

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { permissions } from "@/config/permissions";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { isApiError } from "@/lib/api";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import {
  useEdefterChecks,
  useStartEdefterCheck,
} from "../hooks/use-agent-tasks";
import { edefterCheckState, latestEdefterCheck } from "../lib/edefter-check";
import { usePeriodText } from "../period";
import { Figure, Panel } from "./office-ui";

/**
 * "e-Defter uyumu kontrol et": ofis bilgisayarındaki Luca yardımcısı seçili
 * ay için Luca'da e-Defter'e uyumsuz fiş sayısını (varsa mükerrer kayıt
 * denetimini) okur. Salt okuma: Luca'da hiçbir şey yazılmaz. e-Defter
 * gönderimi Nilvera ile yapılır.
 */
export function EdefterCheckPanel({
  engagement,
  period,
}: {
  engagement: string;
  period: string;
}) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const periodText = usePeriodText();
  const checks = useEdefterChecks(slug, engagement);
  const start = useStartEdefterCheck(slug);

  if (!engagement) return null;
  const latest = latestEdefterCheck(
    checks.data?.items ?? [],
    engagement,
    period,
  );
  const view = edefterCheckState(latest);
  const canStart = can(permissions.tenant.journals.export);

  const onStart = () =>
    start.mutate(
      { engagement_uuid: engagement, period },
      {
        onSuccess: () => toast.success(t("office.edefter_check.started")),
        onError: (err) => {
          const key = isApiError(err)
            ? `office.edefter_check.error_${err.code}`
            : "";
          const msg = key ? t(key) : "";
          toast.error(
            msg && msg !== key
              ? msg
              : isApiError(err)
                ? err.message
                : t("office.edefter_check.start_error"),
          );
        },
      },
    );

  return (
    <Panel
      id="edefter-check"
      title={t("office.edefter_check.title")}
      description={t("office.edefter_check.description")}
      actions={
        canStart ? (
          <Button
            size="sm"
            variant="outline"
            disabled={start.isPending || view.state === "running"}
            onClick={onStart}
          >
            {start.isPending || view.state === "running" ? (
              <Loader2 className="size-4 animate-spin" />
            ) : (
              <ScanSearch className="size-4" />
            )}
            {t("office.edefter_check.action")}
          </Button>
        ) : null
      }
    >
      <div className="space-y-2 p-4 text-sm" data-testid="edefter-check">
        <p className="text-muted-foreground text-xs">
          {t("office.edefter_check.period", { period: periodText(period) })}
        </p>
        {view.state === "none" ? (
          <p className="text-muted-foreground">
            {t("office.edefter_check.none")}
          </p>
        ) : null}
        {view.state === "running" ? (
          <p className="text-muted-foreground flex items-center gap-2">
            <Loader2 className="size-4 animate-spin" />
            {t("office.edefter_check.running")}
          </p>
        ) : null}
        {view.state === "ok" ? (
          <p className="flex items-center gap-2 text-emerald-700 dark:text-emerald-400">
            <CircleCheck className="size-4" />
            {t("office.edefter_check.ok")}
          </p>
        ) : null}
        {view.state === "warning" ? (
          <Alert variant="destructive" data-testid="edefter-check-warning">
            <AlertTriangle className="size-4" aria-hidden />
            <AlertTitle>
              {t("office.edefter_check.warning_title", {
                count: view.uncompliant,
              })}
            </AlertTitle>
            <AlertDescription className="space-y-1">
              {view.duplicate !== null ? (
                <p>
                  {t("office.edefter_check.duplicates", {
                    count: view.duplicate,
                  })}
                </p>
              ) : null}
              <p>{t("office.edefter_check.warning_body")}</p>
            </AlertDescription>
          </Alert>
        ) : null}
        {view.state === "unsupported" ? (
          <p className="text-muted-foreground flex items-center gap-2">
            <AlertTriangle className="size-4" />
            {t("office.edefter_check.unsupported")}
          </p>
        ) : null}
        {view.state === "failed" ? (
          <p className="text-destructive flex items-center gap-2">
            <XCircle className="size-4" />
            {view.message || t("office.edefter_check.failed")}
          </p>
        ) : null}
        {view.state === "cancelled" ? (
          <p className="text-muted-foreground">
            {t("office.edefter_check.cancelled")}
          </p>
        ) : null}
        {latest?.finished_at ? (
          <p className="text-muted-foreground text-xs">
            {t("office.edefter_check.checked_at")}{" "}
            <Figure>
              {new Date(latest.finished_at).toLocaleString(
                locale === "tr" ? "tr-TR" : "en-GB",
              )}
            </Figure>
          </p>
        ) : null}
      </div>
    </Panel>
  );
}
