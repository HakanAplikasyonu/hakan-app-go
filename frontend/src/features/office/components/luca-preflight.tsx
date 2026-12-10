"use client";

import { AlertTriangle, CheckCircle2, RefreshCw, XCircle } from "lucide-react";
import Link from "next/link";
import { useState } from "react";

import { Button } from "@/components/ui/button";
import { routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";

import {
  needsInvoiceSkip,
  nothingToExport,
  preflightGroups,
  shownStatus,
  skipsTaxpayer,
  type KindCountLike,
  type PreflightCheckLike,
  type PreflightStatus,
} from "../lib/luca-preflight";
import type { LucaPreflight } from "../services/agent-tasks.service";
import { LucaCompanyMatchDialog } from "./luca-company-match";

const TONE: Record<PreflightStatus, string> = {
  ok: "text-status-approved",
  warn: "text-status-warning",
  error: "text-status-blocking",
};

function StatusIcon({ status }: { status: PreflightStatus }) {
  const cls = `size-4 shrink-0 ${TONE[status]}`;
  if (status === "ok") return <CheckCircle2 className={cls} aria-hidden />;
  if (status === "warn") return <AlertTriangle className={cls} aria-hidden />;
  return <XCircle className={cls} aria-hidden />;
}

/**
 * Belge sayısı satırının tür listesi (#1165): alış, satış, masraf, Z ve
 * banka her biri kendi satırında; kaç belge gidecek, kaçı neden gitmeyecek.
 */
function KindCountRows({ counts, lang }: { counts: KindCountLike[]; lang: "tr" | "en" }) {
  const { t } = useLocale();
  return (
    <ul className="ml-6 divide-y rounded-md border text-xs" data-testid="luca-preflight-kinds">
      {counts.map((k) => {
        const status: PreflightStatus =
          k.total === 0 ? "ok" : k.going === 0 ? "error" : k.going < k.total ? "warn" : "ok";
        return (
          <li
            key={k.kind}
            className="flex items-start gap-2 p-1.5"
            data-testid={`luca-preflight-kind-${k.kind}`}
            data-status={k.total === 0 ? "empty" : status}
          >
            {k.total === 0 ? (
              <span className="size-4 shrink-0" aria-hidden />
            ) : (
              <StatusIcon status={status} />
            )}
            <div className="min-w-0 flex-1">
              <p className="font-medium">{t(`office.luca_helper.file_${k.kind}`)}</p>
              <p className="text-muted-foreground">
                {k.total === 0 && !k.why
                  ? t("office.luca_preflight.kind_none")
                  : k.going === k.total
                    ? t("office.luca_preflight.kind_going", { count: k.going })
                    : t("office.luca_preflight.kind_count", {
                        going: k.going,
                        left: k.total - k.going,
                      })}
                {k.why ? ` ${k.why[lang]}` : ""}
              </p>
            </div>
          </li>
        );
      })}
    </ul>
  );
}

/**
 * Ön kontrol satırları (tasarım: Luca aktarım akışı §1): her satır yeşil /
 * sarı / kırmızı, sunucunun metni ve kırmızı ya da sarıysa tek adım.
 * Hesap planı sarıysa "Faturaları atla ve devam et" seçilir.
 */
export function LucaPreflightView({
  preflight,
  skipAccepted,
  onSkipAccepted,
  onRefresh,
  refreshing,
  focusAction,
}: {
  preflight: LucaPreflight;
  skipAccepted: boolean;
  onSkipAccepted: (on: boolean) => void;
  onRefresh: () => void;
  refreshing: boolean;
  /** "Yapılacak" düğmesinden gelindiyse ilgili adım vurgulanır. */
  focusAction?: string;
}) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const [matchOpen, setMatchOpen] = useState(false);
  const lang = locale.startsWith("en") ? "en" : "tr";
  const groups = preflightGroups(preflight);
  const empty = nothingToExport(preflight);

  const action = (c: PreflightCheckLike, status: PreflightStatus) => {
    if (status === "ok") return null;
    switch (c.action) {
      case "skip_invoices":
        return skipAccepted ? (
          <span className="text-status-approved text-xs" data-testid="luca-preflight-skip-on">
            {t("office.luca_preflight.skip_on")}
          </span>
        ) : (
          <Button
            size="sm"
            variant="outline"
            onClick={() => onSkipAccepted(true)}
            data-testid="luca-preflight-skip"
          >
            {t("office.luca_preflight.skip_invoices")}
          </Button>
        );
      case "choose_firm":
        return (
          <Button size="sm" variant="outline" onClick={() => setMatchOpen(true)}>
            {t("office.luca_preflight.choose_firm")}
          </Button>
        );
      case "set_doc_types":
        return (
          <Button asChild size="sm" variant="outline">
            <Link href={routes.tenant.settings(slug)}>{t("office.luca_doc_type_settings")}</Link>
          </Button>
        );
      default:
        return null;
    }
  };

  return (
    <div className="flex flex-col gap-3" data-testid="luca-preflight">
      {groups.map((g) => (
        <section key={g.engagement ?? "office"} className="space-y-1">
          {g.engagement ? (
            <h3 className="text-xs font-semibold">{g.title}</h3>
          ) : null}
          <ul className="divide-y rounded-lg border">
            {g.checks.map((c) => {
              const status = shownStatus(c, preflight);
              const focused = !!focusAction && status !== "ok" && c.action === focusAction;
              const rowClass = focused ? "ring-primary rounded-md ring-2" : "";
              return (
                <li
                  key={`${c.key}-${c.engagement_uuid ?? ""}`}
                  ref={focused ? (el) => el?.scrollIntoView({ block: "nearest" }) : undefined}
                  className={`flex flex-col gap-1 p-2 text-sm ${rowClass}`}
                  data-testid={`luca-preflight-${c.key}`}
                  data-status={status}
                  data-focus={focused ? "true" : undefined}
                >
                  <div className="flex items-start gap-2">
                    <StatusIcon status={status} />
                    <div className="min-w-0 flex-1">
                      <p className="font-medium">{t(`office.luca_preflight.row_${c.key}`)}</p>
                      <p className="text-muted-foreground text-xs">
                        {c.message[lang]}
                        {skipsTaxpayer(c) && status === "warn"
                          ? ` ${t("office.luca_preflight.taxpayer_skipped")}`
                          : ""}
                      </p>
                    </div>
                  </div>
                  {c.key === "doc_count" && c.counts?.length ? (
                    <KindCountRows counts={c.counts} lang={lang} />
                  ) : null}
                  {action(c, status) ? <div className="pl-6">{action(c, status)}</div> : null}
                </li>
              );
            })}
          </ul>
        </section>
      ))}
      {empty ? (
        <p
          role="status"
          className="border-status-blocking text-status-blocking rounded-lg border p-2 text-sm font-medium"
          data-testid="luca-preflight-empty"
        >
          {t("office.luca_preflight.nothing")}
        </p>
      ) : null}
      {needsInvoiceSkip(preflight) && !skipAccepted ? (
        <p className="text-muted-foreground text-xs">{t("office.luca_preflight.skip_hint")}</p>
      ) : null}
      <div>
        <Button size="sm" variant="ghost" disabled={refreshing} onClick={onRefresh}>
          <RefreshCw className="size-4" aria-hidden />
          {t("office.luca_preflight.refresh")}
        </Button>
      </div>
      <LucaCompanyMatchDialog
        open={matchOpen}
        onOpenChange={(o) => {
          setMatchOpen(o);
          if (!o) onRefresh();
        }}
      />
    </div>
  );
}
