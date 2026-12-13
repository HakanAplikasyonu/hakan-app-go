"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Square } from "lucide-react";
import Link from "next/link";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";

import { clockLabel, durationLabel } from "../lib/effort";
import { effortKeys, effortService } from "../services/effort.service";
import { useNow } from "./effort-timer";

/**
 * Üst çubukta çalışan süre ölçer (#1167): "Süre başlat" ile başlayan süre
 * her sayfada geçen süreyle görünür; unutulmaz. Mükellef adına tıklayınca o
 * mükellefe gider, "Durdur" nerede olursa olsun durdurur. Süre ölçer yoksa
 * hiçbir şey çizilmez.
 */
export function EffortHeaderTimer() {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: effortKeys.timer(slug),
    queryFn: () => effortService.timer(slug),
    refetchInterval: 60_000,
    staleTime: 30_000,
  });
  const timer = q.data?.timer ?? null;
  const now = useNow(Boolean(timer));
  const stop = useMutation({
    mutationFn: () => effortService.stop(slug, timer?.engagement_uuid ?? ""),
    onSuccess: (e) => {
      void qc.invalidateQueries({ queryKey: effortKeys.all(slug) });
      toast.success(
        t("office.effort.stopped", {
          time: durationLabel(e.active_seconds, locale),
        }),
      );
    },
    onError: () => toast.error(t("office.effort.timer_error")),
  });
  if (!timer) return null;
  return (
    <div
      className="bg-brand/10 text-brand flex shrink-0 items-center gap-1 rounded-md ps-2"
      data-testid="effort-header-timer"
    >
      <Link
        href={routes.tenant.engagement(slug, timer.engagement_uuid)}
        className="flex min-w-0 items-center gap-1.5 py-1 text-sm hover:underline"
        title={t("office.effort.running_elsewhere", {
          title: timer.taxpayer_title,
        })}
      >
        <span
          className="bg-brand size-2 shrink-0 animate-pulse rounded-full"
          aria-hidden
        />
        <span
          className="font-mono font-medium tabular-nums"
          data-testid="effort-header-clock"
        >
          {clockLabel(timer.started_at, now)}
        </span>
        <span className="hidden max-w-40 truncate lg:inline">
          {timer.taxpayer_title}
        </span>
      </Link>
      <Button
        size="sm"
        variant="ghost"
        className="text-brand h-8 px-2"
        disabled={stop.isPending}
        aria-label={t("office.effort.stop_named", {
          title: timer.taxpayer_title,
        })}
        onClick={() => stop.mutate()}
      >
        <Square className="size-3.5" aria-hidden />
        <span className="hidden sm:inline">{t("office.effort.stop")}</span>
      </Button>
    </div>
  );
}
