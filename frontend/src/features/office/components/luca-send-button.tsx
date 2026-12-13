"use client";

import { useQuery } from "@tanstack/react-query";
import { Upload } from "lucide-react";
import { useState } from "react";

import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Dialog, DialogContent } from "@/components/ui/dialog";
import { FieldLegend, FieldSet } from "@/components/ui/field";
import { Label } from "@/components/ui/label";
import { permissions } from "@/config/permissions";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import { useMonthTransfers } from "../hooks/use-agent-tasks";
import {
  browserStore,
  isOpenState,
  LUCA_KIND_ORDER,
  monthKindStates,
  orderKinds,
  PAGE_KINDS,
  rememberedPageKinds,
  rememberPageKinds,
  type KindMonthState,
  type LucaKind,
  type LucaPage,
} from "../lib/luca-kinds";
import { usePeriodText } from "../period";
import {
  agentTaskKeys,
  agentTaskService,
  type AgentTaskFileKind,
  type LucaCariNotice,
} from "../services/agent-tasks.service";
import { useLedgerType } from "./ledger-type";
import { CariNoticeView, LucaPreflightStep } from "./luca-export-step";

/**
 * Sayfadaki "Luca'ya aktar" (#1165): Faturalar, Banka, Masraflar ve Z
 * raporları sayfası kendi türünü (faturalarda alış / satış) bu mükellefin
 * seçili ayı için masaüstü yardımcısıyla Luca'ya gönderir. Ön kontrol her
 * türü kendi satırında sayar; daha önce gönderilen belge yeniden gitmez,
 * yalnız yeniler gider. Düğmenin yanında ayın o türü gittiyse yazar.
 * Her tür ayrı aktarılır: bir türün aktarımı sürerken başka tür gönderilir,
 * aynı türün açık aktarımı varken o türün kutusu kapalıdır; pencere ayın
 * bütün türlerinin durumunu (sırada, aktarılıyor, aktarıldı) gösterir.
 * Masaüstü yardımcısı kapalı ofiste ya da yetki yoksa görünmez.
 */
export function LucaSendButton({
  engagement,
  period,
  page,
  presetKinds,
  hideStates = false,
  label,
  variant = "outline",
}: {
  engagement: string;
  period: string;
  page: LucaPage;
  /**
   * Ay ekranı (#1167): seçili fişlerin ya da sekmenin türleri; boşsa son
   * seçim. Pencerede yine değiştirilebilir.
   */
  presetKinds?: readonly LucaKind[];
  /** Durumları ekran kendisi gösteriyorsa düğmenin altında yazılmaz. */
  hideStates?: boolean;
  label?: string;
  /** Ay ekranının yapışkan çubuğunda birincil düğme. */
  variant?: "outline" | "default";
}) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const { singleEntry } = useLedgerType(engagement);
  const canExport = can(permissions.tenant.journals.export);
  const settings = useQuery({
    queryKey: agentTaskKeys.settings(slug),
    queryFn: () => agentTaskService.settings(slug),
    enabled: canExport,
    staleTime: 60_000,
  });
  const shown = canExport && !singleEntry && !!settings.data?.luca_enabled;
  const month = useMonthTransfers(slug, engagement, period, shown);
  const periodText = usePeriodText();
  const [open, setOpen] = useState(false);
  const [kinds, setKinds] = useState<AgentTaskFileKind[]>([]);
  const [notice, setNotice] = useState<LucaCariNotice | null>(null);
  if (!shown || !period) return null;

  const allowed = PAGE_KINDS[page];
  const monthItems = month.data?.items ?? [];
  const states = monthKindStates(monthItems, period, allowed);
  const allStates = monthKindStates(monthItems, period, LUCA_KIND_ORDER);
  const dateText = (at: string | null) =>
    at
      ? new Date(at).toLocaleDateString(
          locale.startsWith("en") ? "en-GB" : "tr-TR",
        )
      : "";

  const openDialog = () => {
    const preset = presetKinds?.length ? orderKinds(presetKinds, allowed) : [];
    const remembered = preset.length
      ? preset
      : rememberedPageKinds(browserStore(), slug, page, engagement);
    // Açık aktarımı olan tür yeniden seçilmez; hepsi açıksa ön kontrol bunu
    // kırmızı satırla söyler.
    const free = remembered.filter(
      (k) => !isOpenState(states.find((s) => s.kind === k)),
    );
    setKinds(free.length ? free : remembered);
    setNotice(null);
    setOpen(true);
  };
  const toggle = (k: AgentTaskFileKind, on: boolean) => {
    const next = orderKinds(
      on ? [...kinds, k] : kinds.filter((x) => x !== k),
      allowed,
    );
    setKinds(next);
    rememberPageKinds(browserStore(), slug, page, engagement, next);
  };
  const stateOf = (k: AgentTaskFileKind) => states.find((s) => s.kind === k);

  return (
    <div className="flex flex-col items-start gap-1">
      <Button
        variant={variant}
        size="sm"
        className="max-md:min-h-11"
        onClick={openDialog}
        data-testid={`luca-send-${page}`}
      >
        <Upload className="size-4" aria-hidden />
        {label ?? t("office.luca_send.button")}
      </Button>
      {hideStates ? null : (
        <MonthStates states={states} dateText={dateText} page={page} />
      )}
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="max-h-[85svh] overflow-y-auto sm:max-w-lg">
          {notice ? (
            <CariNoticeView notice={notice} onClose={() => setOpen(false)} />
          ) : open ? (
            <LucaPreflightStep
              title={t("office.luca_send.title", {
                kind: t(`office.luca_send.page_${page}`),
                period: periodText(period),
              })}
              engagements={[engagement]}
              period={period}
              kinds={kinds}
              before={
                <>
                  <MonthOverview states={allStates} dateText={dateText} />
                  {allowed.length > 1 ? (
                    <FieldSet className="gap-1" data-testid="luca-send-kinds">
                      <FieldLegend
                        variant="label"
                        className="mb-1 text-xs font-normal"
                      >
                        {t(
                          page === "month"
                            ? "office.luca_send.kinds_month"
                            : "office.luca_send.kinds",
                        )}
                      </FieldLegend>
                      {allowed.map((k) => {
                        const s = stateOf(k);
                        return (
                          <Label
                            key={k}
                            className="flex items-center gap-2 text-sm font-normal"
                          >
                            <Checkbox
                              checked={kinds.includes(k)}
                              disabled={isOpenState(s) && !kinds.includes(k)}
                              onCheckedChange={(v) => toggle(k, v === true)}
                              data-testid={`luca-send-kind-${k}`}
                            />
                            {t(`office.luca_helper.file_${k}`)}
                            {s && s.state !== "none" ? (
                              <span className="text-muted-foreground text-xs">
                                ({stateText(t, s, dateText)})
                              </span>
                            ) : null}
                          </Label>
                        );
                      })}
                    </FieldSet>
                  ) : null}
                </>
              }
              backLabel={t("office.luca_send.cancel")}
              onBack={() => setOpen(false)}
              onStarted={(run) => {
                void month.refetch();
                if (run.cari_notice) setNotice(run.cari_notice);
                else setOpen(false);
              }}
            />
          ) : null}
        </DialogContent>
      </Dialog>
    </div>
  );
}

type Translate = (
  key: string,
  vars?: Record<string, string | number>,
) => string;

function stateText(
  t: Translate,
  s: KindMonthState,
  dateText: (at: string | null) => string,
) {
  if (s.state === "open") return t("office.luca_send.state_open");
  if (s.state === "running") return t("office.luca_send.state_running");
  if (s.state === "sent")
    return s.at
      ? t("office.luca_send.state_sent_at", { date: dateText(s.at) })
      : t("office.luca_send.state_sent");
  return "";
}

/** Düğmenin altında: ayın hangi türü gönderildi ya da gönderiliyor. */
function MonthStates({
  states,
  dateText,
  page,
}: {
  states: KindMonthState[];
  dateText: (at: string | null) => string;
  page: LucaPage;
}) {
  const { t } = useLocale();
  const shown = states.filter((s) => s.state !== "none");
  if (!shown.length) return null;
  return (
    <ul className="text-xs" data-testid={`luca-send-state-${page}`}>
      {shown.map((s) => (
        <li
          key={s.kind}
          className={
            isOpenState(s) ? "text-status-review" : "text-status-approved"
          }
          data-state={s.state}
        >
          {states.length > 1
            ? `${t(`office.luca_helper.file_${s.kind}`)}: `
            : ""}
          {stateText(t, s, dateText)}
        </li>
      ))}
    </ul>
  );
}

/**
 * Penceredeki ay özeti: ayın her türü sırada mı, aktarılıyor mu, aktarıldı
 * mı. Türler ayrı aktarıldığı için başka sayfanın türü de burada görünür.
 */
function MonthOverview({
  states,
  dateText,
}: {
  states: KindMonthState[];
  dateText: (at: string | null) => string;
}) {
  const { t } = useLocale();
  const shown = states.filter((s) => s.state !== "none");
  if (!shown.length) return null;
  return (
    <div className="mb-2 text-xs" data-testid="luca-send-month">
      <p className="text-muted-foreground mb-1">
        {t("office.luca_send.month_title")}
      </p>
      <ul className="space-y-0.5">
        {shown.map((s) => (
          <li
            key={s.kind}
            className={
              isOpenState(s) ? "text-status-review" : "text-status-approved"
            }
            data-kind={s.kind}
            data-state={s.state}
          >
            {t(`office.luca_helper.file_${s.kind}`)}:{" "}
            {stateText(t, s, dateText)}
          </li>
        ))}
      </ul>
      <p className="text-muted-foreground mt-1">
        {t("office.luca_send.month_hint")}
      </p>
    </div>
  );
}
