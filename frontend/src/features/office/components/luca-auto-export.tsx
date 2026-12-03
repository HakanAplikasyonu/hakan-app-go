"use client";

import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { permissions } from "@/config/permissions";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useDialogs } from "@/providers/dialog-provider";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import { useLucaAutoExports } from "../hooks/use-agent-tasks";
import type { LucaAutoExport } from "../services/agent-tasks.service";

/** Sunucunun "Yapılacak: " öneki; düğmede yalnız adım yazar. */
export function todoStep(reason: string): string {
  return reason.replace(/^Yapılacak:\s*/, "").trim();
}

/** "Otomatik" etiketi (arka planda açılan aktarım). */
export function AutoBadge() {
  const { t } = useLocale();
  return (
    <Badge variant="outline" className="ml-1 text-[10px]" data-testid="luca-auto-badge">
      {t("office.luca_auto.badge")}
    </Badge>
  );
}

/** Askıdaki otomatik aktarımın kırmızı nedeni ve (yöneticiye) "Yeniden başlat". */
export function AutoPausedLine({
  item,
  canWrite,
}: {
  item: LucaAutoExport;
  canWrite: boolean;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { query, set } = useLucaAutoExports(slug, false);
  const locked = !!query.data?.locked_reason;
  return (
    <div className="flex flex-wrap items-center gap-2" data-testid="luca-auto-paused">
      <span className="text-status-blocking text-xs font-medium">
        {item.paused_reason || t("office.luca_auto.paused")}
      </span>
      {canWrite && !locked ? (
        <Button
          size="sm"
          variant="outline"
          disabled={set.isPending}
          onClick={() =>
            set.mutate(
              { engagement: item.engagement_uuid, enabled: true },
              {
                onSuccess: () => toast.success(t("office.luca_auto.resumed")),
                onError: () => toast.error(t("office.luca_auto.save_failed")),
              },
            )
          }
          data-testid="luca-auto-resume"
        >
          {t("office.luca_auto.resume")}
        </Button>
      ) : null}
    </div>
  );
}

/**
 * Mükellef ayarı (Bağlantılar): "Onaylanan belgeleri Luca'ya kendiliğinden
 * aktar". Yalnız ofis yöneticisine görünür; açarken uyarı onaylanır.
 * Varsayılan kapalı.
 */
export function LucaAutoExportSection({ engagement }: { engagement: string }) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const { confirm } = useDialogs();
  const admin = can(permissions.tenant.settings.write);
  const { query, set } = useLucaAutoExports(slug, admin);
  if (!admin) return null;
  const item = query.data?.items.find((i) => i.engagement_uuid === engagement) ?? null;
  const on = !!item?.enabled;
  // Sunucu kilidi (#1031): kimsede açılamaz, açık olan kapatılabilir.
  const locked = query.data?.locked_reason ?? "";

  const toggle = async (next: boolean) => {
    if (next) {
      const ok = await confirm({
        title: t("office.luca_auto.confirm_title"),
        description: t("office.luca_auto.confirm_description"),
        confirmLabel: t("office.luca_auto.confirm_on"),
      });
      if (!ok) return;
    }
    set.mutate(
      { engagement, enabled: next },
      {
        onSuccess: () =>
          toast.success(t(next ? "office.luca_auto.turned_on" : "office.luca_auto.turned_off")),
        onError: () => toast.error(t("office.luca_auto.save_failed")),
      },
    );
  };

  return (
    <section aria-labelledby="luca-auto-title" className="space-y-3" data-testid="luca-auto-section">
      <div className="min-w-0">
        <h3 id="luca-auto-title" className="font-display text-lg font-semibold">
          {t("office.luca_auto.title")}
        </h3>
        <p className="text-text-3 text-sm">{t("office.luca_auto.description")}</p>
      </div>
      <div className="space-y-2 rounded-lg border p-4">
        <Label className="flex items-center gap-3 text-sm font-medium">
          <Switch
            checked={on}
            disabled={query.isLoading || set.isPending || (!!locked && !on)}
            onCheckedChange={(v) => void toggle(v)}
            data-testid="luca-auto-switch"
          />
          {t("office.luca_auto.switch")}
        </Label>
        <p className="text-text-3 text-xs">{t("office.luca_auto.hint")}</p>
        {locked && !item?.paused ? (
          <p className="text-xs font-medium text-amber-700 dark:text-amber-400" data-testid="luca-auto-locked">
            {locked}
          </p>
        ) : null}
        {item?.paused ? <AutoPausedLine item={item} canWrite /> : null}
        {on && !item?.paused && item?.display_reason ? (
          <p className="text-xs font-medium text-amber-700 dark:text-amber-400" data-testid="luca-auto-todo">
            {item.display_reason}
          </p>
        ) : null}
      </div>
    </section>
  );
}
