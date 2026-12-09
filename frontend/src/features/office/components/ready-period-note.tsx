"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { LockKeyhole } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { ConfirmDialog } from "@/components/dialogs/confirm-dialog";
import { Button } from "@/components/ui/button";
import { permissions } from "@/config/permissions";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";

import { periodText } from "../lib/change-request-text";
import { periodService } from "../services/periods.service";

/** Bugünün ayı (İstanbul saatiyle) "YYYY-MM". */
function currentPeriod(now = new Date()): string {
  const parts = new Intl.DateTimeFormat("en-CA", {
    timeZone: "Europe/Istanbul",
    year: "numeric",
    month: "2-digit",
  }).formatToParts(now);
  const y = parts.find((p) => p.type === "year")?.value ?? "";
  const m = parts.find((p) => p.type === "month")?.value ?? "";
  return `${y}-${m}`;
}

/**
 * Seçili dönem kapanmaya hazırken (engel, işlenmemiş kayıt ve açık talep
 * yok; ay bitmiş): "Dönemi kilitle" tek tıkla, onayla kilitler. Kilitli
 * dönemde kayıt değişmez; gerekirse fişler ekranından gerekçeyle açılır.
 */
export function ReadyPeriodNote({
  engagement,
  period,
}: {
  engagement: string;
  period: string;
}) {
  const { t, locale } = useLocale();
  const { slug, permissions: perms } = useTenant();
  const qc = useQueryClient();
  const [confirming, setConfirming] = useState(false);
  const month = periodText(period, locale);
  const lock = useMutation({
    mutationFn: () => periodService.lock(slug, engagement, period),
    onSuccess: () => {
      setConfirming(false);
      toast.success(t("office.ready_period.locked", { month }));
      // Şerit, komuta merkezi ve beyan sırası yenilenir.
      void qc.invalidateQueries({ queryKey: ["tenant", slug.toLowerCase()] });
    },
    onError: () => toast.error(t("office.ready_period.failed", { month })),
  });

  if (!perms.includes(permissions.tenant.periods.lock)) return null;
  if (period >= currentPeriod()) return null;

  return (
    <section
      data-testid="ready-period-note"
      aria-labelledby="ready-period-title"
      className="border-line bg-surface flex flex-wrap items-center gap-3 rounded-xl border p-3"
    >
      <LockKeyhole aria-hidden className="text-status-approved size-5 shrink-0" />
      <div className="min-w-0 flex-1">
        <h2 id="ready-period-title" className="text-sm font-semibold">
          {t("office.ready_period.title", { month })}
        </h2>
        <p className="text-text-2 text-sm">{t("office.ready_period.body")}</p>
      </div>
      <Button size="sm" onClick={() => setConfirming(true)}>
        {t("office.ready_period.lock")}
      </Button>
      <ConfirmDialog
        open={confirming}
        title={t("office.ready_period.confirm_title", { month })}
        description={t("office.ready_period.confirm_body")}
        confirmLabel={t("office.ready_period.lock")}
        isPending={lock.isPending}
        onConfirm={() => lock.mutate()}
        onCancel={() => setConfirming(false)}
      />
    </section>
  );
}
