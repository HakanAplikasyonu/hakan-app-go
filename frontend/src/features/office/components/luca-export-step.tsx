"use client";

import { useState, type ReactNode } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import {
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";

import {
  useAgentTaskActions,
  useLucaPreflight,
} from "../hooks/use-agent-tasks";
import { useJournalSettings } from "../hooks/use-journals";
import { cariNoticeLine, cariNoticeManyTaxpayers } from "../lib/cari-notice";
import { isGroupedMode, lineModeOf } from "../lib/luca-line-mode";
import { lucaApiErrorText } from "../lib/luca-error";
import {
  canStartExport,
  needsInvoiceSkip,
  offersResend,
} from "../lib/luca-preflight";
import type {
  AgentTaskFileKind,
  AgentTaskRun,
  LucaCariNotice,
} from "../services/agent-tasks.service";
import {
  LucaInvoiceGroupsPreview,
  type InvoiceListKind,
} from "./luca-invoice-groups";
import { LucaPreflightView } from "./luca-preflight";

/**
 * "Luca'ya aktar"ın ön kontrol adımı: ana pencere ve sayfa düğmeleri
 * (Faturalar, Banka, Masraflar, Z raporları) aynı adımı kullanır. Satırlar
 * gelir, her tür kendi satırında sayılır; "Başlat" yalnız seçilen türleri
 * gönderir (#1165).
 */
export function LucaPreflightStep({
  title,
  engagements,
  period,
  kinds,
  focusAction,
  before,
  backLabel,
  onBack,
  onStarted,
}: {
  title: ReactNode;
  engagements: string[];
  period: string;
  kinds: AgentTaskFileKind[];
  focusAction?: string;
  /** Satırlardan önce (sayfa düğmesinde tür seçimi). */
  before?: ReactNode;
  backLabel: string;
  onBack: () => void;
  onStarted: (run: AgentTaskRun) => void;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { start } = useAgentTaskActions(slug);
  const [skipAccepted, setSkipAccepted] = useState(false);
  // "Yine de aktar": daha önce aktarılan belgeler yeniden gönderilir.
  const [resend, setResend] = useState(false);
  const preflight = useLucaPreflight(
    slug,
    kinds.length
      ? { period, engagements, kinds, includeExported: resend }
      : null,
  );
  const pf = kinds.length ? (preflight.data ?? null) : null;
  // Aylık toplu fiş (#1167): one taxpayer whose invoices go grouped sees
  // the grouped fişler before "Başlat".
  const invoiceKinds = kinds.filter(
    (k): k is InvoiceListKind =>
      k === "incoming_invoices" || k === "outgoing_invoices",
  );
  const single = engagements.length === 1 ? engagements[0]! : "";
  const settings = useJournalSettings(slug, invoiceKinds.length ? single : "");
  const grouped =
    !!single &&
    invoiceKinds.length > 0 &&
    isGroupedMode(lineModeOf(settings.data?.luca_invoice_line_mode));
  const startable = !!pf && canStartExport(pf, skipAccepted);

  const submit = () =>
    start.mutate(
      {
        engagement_uuids: engagements,
        period,
        kinds,
        ...(pf && needsInvoiceSkip(pf) ? { skip_invoices: true } : {}),
        ...(resend ? { include_exported: true } : {}),
      },
      {
        onSuccess: (run) => {
          toast.success(
            t("office.luca_helper.started", { count: run.items.length }),
          );
          onStarted(run);
        },
        onError: (e) => {
          toast.error(
            lucaApiErrorText(t, e, t("office.luca_helper.start_failed")),
          );
          // Durum değişmiş olabilir (yardımcı kapandı, tanıtma açıldı).
          void preflight.refetch();
        },
      },
    );

  return (
    <>
      <DialogHeader>
        <DialogTitle>{title}</DialogTitle>
        <DialogDescription>{t("office.luca_preflight.hint")}</DialogDescription>
      </DialogHeader>
      {before}
      {!kinds.length ? (
        <p className="text-muted-foreground text-xs">
          {t("office.luca_send.choose_kind")}
        </p>
      ) : pf ? (
        <LucaPreflightView
          preflight={pf}
          focusAction={focusAction}
          skipAccepted={skipAccepted}
          onSkipAccepted={setSkipAccepted}
          onRefresh={() => void preflight.refetch()}
          refreshing={preflight.isFetching}
        />
      ) : preflight.isError ? (
        <p className="text-status-blocking text-sm">
          {lucaApiErrorText(
            t,
            preflight.error,
            t("office.luca_preflight.load_failed"),
          )}
        </p>
      ) : (
        <p className="text-muted-foreground text-xs">{t("common.loading")}</p>
      )}
      {grouped ? (
        <Collapsible
          className="rounded-lg border p-2 text-sm"
          data-testid="luca-preflight-groups"
        >
          <CollapsibleTrigger className="cursor-pointer font-medium">
            {t("office.luca_groups.preflight")}
          </CollapsibleTrigger>
          <CollapsibleContent className="pt-2">
            <LucaInvoiceGroupsPreview
              engagement={single}
              period={period}
              kinds={invoiceKinds}
            />
          </CollapsibleContent>
        </Collapsible>
      ) : null}
      {offersResend(pf, resend) ? (
        <div className="flex flex-col gap-1 rounded-lg border p-2">
          <Label className="flex items-center gap-2 text-sm font-normal">
            <Checkbox
              checked={resend}
              onCheckedChange={(v) => setResend(v === true)}
              data-testid="luca-preflight-resend"
            />
            {!resend && pf?.already_exported
              ? t("office.luca_preflight.resend", {
                  count: pf.already_exported,
                })
              : t("office.luca_preflight.resend_on")}
          </Label>
          <p className="text-status-warning text-xs">
            {t("office.luca_preflight.resend_warning")}
          </p>
        </div>
      ) : null}
      <DialogFooter>
        <Button variant="outline" onClick={onBack}>
          {backLabel}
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
  );
}

/**
 * Hesap planı okunamazken aktarım cari görevi açmaz; not ve yeni cari
 * gerektiren faturalar aktarımdan sonra pencerede gösterilir.
 */
export function CariNoticeView({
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
        <DialogDescription>
          {t("office.luca_helper.cari_notice")}
        </DialogDescription>
      </DialogHeader>
      {notice.documents.length ? (
        <section className="space-y-1">
          <h3 className="text-xs font-semibold">
            {t("office.luca_helper.cari_notice_title")} (
            {notice.documents.length})
          </h3>
          <ul className="max-h-56 divide-y overflow-y-auto rounded-lg border text-xs">
            {notice.documents.map((d, i) => (
              <li
                key={`${d.taxpayer_title}-${d.document_no}-${i}`}
                className="p-2"
              >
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
        <Button onClick={onClose}>
          {t("office.luca_helper.cari_notice_close")}
        </Button>
      </DialogFooter>
    </div>
  );
}
