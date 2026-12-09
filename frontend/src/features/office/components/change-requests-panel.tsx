"use client";

import { AlertTriangle, ChevronDown, ChevronUp, FileClock } from "lucide-react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useState } from "react";
import { toast } from "sonner";

import { StatusPill, formatCellDate } from "@/components/tables";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { MonthPicker } from "@/components/ui/month-picker";
import {
  Table,
  TableBody,
  TableCaption,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Permission } from "@/config/permissions";
import { routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { isApiError } from "@/lib/api";
import { useLocale } from "@/providers/locale-provider";
import { sourceText } from "@/lib/source-label";
import { usePermission } from "@/providers/permission-provider";

import {
  readDiff,
  useChangeRequests,
  useDecidedChangeRequests,
  type ChangeRequest,
  type DecideChoice,
} from "../hooks/use-change-requests";
import { shiftPeriod, useOfficePeriod } from "../period";
import {
  canChooseTargetMonth,
  changeEntity,
  changeEntityLabel,
  changeFieldLabel,
  changeFieldOrder,
  changeFieldValue,
  changeNumberLabel,
  changeSentence,
  decisionText,
  periodText,
  type ChangeEntity,
} from "../lib/change-request-text";
import { Panel } from "./office-ui";

/**
 * Kilitli döneme gelen değişiklik talepleri (#518, B2): dönem şeridinin
 * altında. Kilitli bir döneme yeni ya da değişmiş fatura gelince kayıt
 * değişmez, talep bekler; müşavir farkı görüp uygular ya da reddeder.
 * Uygularken kayıt kendi dönemine (varsayılan), geçmiş döneme düzeltme
 * olarak ya da seçilen aya işlenebilir (Oğuz'un demo geri bildirimi).
 * Masraf, Z raporu ve finansal hareket de talebe düşer (#1130); onlar
 * yalnız kendi dönemine uygulanır, "seçilen aya uygula" yoktur.
 */
export function ChangeRequestsPanel({
  engagement,
  open,
}: {
  engagement: string;
  /** Dönem şeridindeki açık talep toplamı; 0 iken panel hiç sorgu atmaz. */
  open: number;
}) {
  const { t, locale } = useLocale();
  const { can } = usePermission();
  const canRead = can(Permission.TenantPeriodsRead);
  const canDecide = can(Permission.TenantChangeRequestsDecide);
  // Komuta Merkezi / Mükellefler'den "?talepler=ac" ile gelinince liste açık
  // gelir (#710). Adres Next'in arama parametrelerinden okunur: istemci
  // tarafı geçişte sayfa adres güncellenmeden çizilebilir, window.location
  // o an eski adresi gösterir. Kullanıcı düğmeye basınca onun seçimi geçer.
  const wantOpen = useSearchParams()?.get("talepler") === "ac";
  const [toggled, setToggled] = useState<boolean | null>(null);
  const expanded = toggled ?? wantOpen;
  const cr = useChangeRequests(engagement, canRead && open > 0 && expanded);

  if (!canRead || open === 0) return null;
  const items = cr.list.data?.items ?? [];
  const doneText = (choice: DecideChoice) =>
    choice.action === "reject"
      ? t("office.change_requests.reject_done")
      : choice.mode === "correction"
        ? t("office.change_requests.correction_done")
        : choice.mode === "target_period"
          ? t("office.change_requests.target_done", {
              target: periodText(choice.target_period ?? "", locale),
            })
          : t("office.change_requests.apply_done");

  return (
    <section
      aria-labelledby="change-requests-title"
      className="border-warn bg-warn-tint rounded-xl border p-4"
    >
      <div className="flex flex-wrap items-center gap-3">
        <FileClock aria-hidden className="text-warn size-5 shrink-0" />
        <div className="min-w-0 flex-1">
          <h2
            id="change-requests-title"
            className="font-display text-base font-semibold"
          >
            {t("office.change_requests.title", { count: open })}
          </h2>
          <p className="text-text-2 text-sm">
            {t("office.change_requests.hint")}
          </p>
        </div>
        <Button
          variant="outline"
          aria-expanded={expanded}
          aria-controls="change-requests-list"
          onClick={() => setToggled(!expanded)}
        >
          {expanded ? (
            <ChevronUp aria-hidden className="size-4" />
          ) : (
            <ChevronDown aria-hidden className="size-4" />
          )}
          {expanded
            ? t("office.change_requests.hide")
            : t("office.change_requests.show")}
        </Button>
      </div>
      {expanded ? (
        <div id="change-requests-list" className="mt-4 space-y-3">
          {cr.list.isLoading ? (
            <p className="text-text-3 text-sm">{t("common.loading")}</p>
          ) : cr.list.isError ? (
            <p role="alert" className="text-danger text-sm">
              {cr.list.error.message}
            </p>
          ) : items.length === 0 ? (
            <p className="text-text-3 text-sm">
              {t("office.change_requests.none")}
            </p>
          ) : (
            items.map((c) => (
              <RequestCard
                key={c.uuid}
                req={c}
                engagement={engagement}
                canDecide={canDecide}
                pending={
                  cr.decide.isPending && cr.decide.variables?.uuid === c.uuid
                }
                onDecide={(choice) =>
                  cr.decide.mutate(
                    { uuid: c.uuid, ...choice },
                    {
                      onSuccess: () => toast.success(doneText(choice)),
                      onError: (err) =>
                        toast.error(
                          isApiError(err) &&
                            choice.action === "apply" &&
                            choice.mode === "target_period" &&
                            (err.status === 409 || err.status === 400)
                            ? t("office.change_requests.target_failed", {
                                target: periodText(
                                  choice.target_period ?? "",
                                  locale,
                                ),
                              })
                            : isApiError(err) && err.status === 409
                              ? t("office.change_requests.stale")
                              : isApiError(err)
                                ? err.message
                                : t("office.change_requests.failed"),
                        ),
                    },
                  )
                }
              />
            ))
          )}
        </div>
      ) : null}
    </section>
  );
}

/** Talebin kaydının dönem listesi: fatura, masraf, Z raporu, Easytrade. */
function periodRoute(entity: ChangeEntity, slug: string, engagement: string) {
  switch (entity) {
    case "expense":
      return routes.tenant.engagementExpenses(slug, engagement);
    case "retail_sale":
      return routes.tenant.engagementZReports(slug, engagement);
    case "financial_transaction":
      return routes.tenant.engagementEasytrade(slug, engagement);
    default:
      return routes.tenant.engagementInvoices(slug, engagement);
  }
}

function RequestCard({
  req,
  engagement,
  canDecide,
  pending,
  onDecide,
}: {
  req: ChangeRequest;
  engagement: string;
  canDecide: boolean;
  pending: boolean;
  onDecide: (choice: DecideChoice) => void;
}) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const d = readDiff(req.diff);
  const entity = changeEntity(req.entity_type);
  const invoice = entity === "invoice";
  const record = t(`office.change_requests.record_${entity}`);
  const fields = [...d.fields].sort(
    (a, b) => changeFieldOrder(a.field) - changeFieldOrder(b.field),
  );
  const cur = d.fields.find((f) => f.field === "currency");
  const currency =
    cur && cur.new !== "—"
      ? cur.new
      : cur && cur.old !== "—"
        ? cur.old
        : d.summary.currency || "TRY";
  // Ofisin kendi kararı (#546): kaynaktan gelen bir değişiklik değil.
  const decision = req.kind === "exclude" || req.kind === "include";
  const source = decision ? "" : sourceText(d.source, d.method, t);
  const month = periodText(req.period, locale);
  const kind = req.kind;
  const targetAllowed = canChooseTargetMonth(entity, kind);
  const router = useRouter();
  const { filterTo: setPeriod } = useOfficePeriod();
  // Ek seçenekler: düzeltme (uyarıyla) ya da seçilen ay (ay seçiciyle).
  const [choice, setChoice] = useState<"correction" | "target_period" | null>(
    null,
  );
  const [target, setTarget] = useState(() => shiftPeriod(req.period, 1));
  const targetMonth = periodText(target, locale);
  return (
    <article
      data-testid="change-request"
      className="bg-surface border-line space-y-3 rounded-lg border p-3"
    >
      <p className="text-sm font-medium">
        {changeSentence(
          req.kind,
          req.period,
          d.summary,
          d.fields.length,
          t,
          locale,
          entity,
        )}
      </p>
      <p className="text-text-2 text-sm">{t("office.change_requests.why")}</p>
      <div className="flex flex-wrap items-center gap-2 text-sm">
        <StatusPill tone="neutral">{changeEntityLabel(entity, t)}</StatusPill>
        <StatusPill tone={req.kind === "create" ? "info" : "warn"}>
          {invoice || (kind !== "create" && kind !== "update")
            ? t(`office.change_requests.kind_${req.kind}`)
            : t(`office.change_requests.kind_record_${kind}`)}
        </StatusPill>
        {d.summary.number ? (
          <span className="text-text-2">
            {changeNumberLabel(entity, t)}:{" "}
            <span className="text-foreground font-medium">
              {d.summary.number}
            </span>
          </span>
        ) : null}
        {source ? (
          <span className="text-text-3">
            {t("office.change_requests.from", { source })}
          </span>
        ) : null}
        <span className="text-text-3 ml-auto text-xs">
          {formatCellDate(req.created_at, locale, "datetime")}
        </span>
      </div>
      {fields.length > 0 ? (
        <Table className="w-full text-sm">
          <TableCaption className="sr-only">
            {t("office.change_requests.fields")}
          </TableCaption>
          <TableHeader className="text-xs">
            <TableRow className="border-line hover:bg-transparent">
              <TableHead
                scope="col"
                className="text-text-3 h-auto px-0 py-1 pr-3 font-medium"
              >
                {t("office.change_requests.col_field")}
              </TableHead>
              <TableHead
                scope="col"
                className="text-text-3 h-auto px-0 py-1 pr-3 font-medium"
              >
                {t("office.change_requests.col_old")}
              </TableHead>
              <TableHead
                scope="col"
                className="text-text-3 h-auto px-0 py-1 font-medium"
              >
                {t("office.change_requests.col_new")}
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {fields.map((f) => (
              <TableRow
                key={f.field}
                className="border-line hover:bg-transparent"
              >
                <TableHead
                  scope="row"
                  className="text-foreground h-auto px-0 py-1.5 pr-3 text-sm font-normal"
                >
                  {changeFieldLabel(f.field, t)}
                </TableHead>
                <TableCell className="text-text-3 px-0 py-1.5 pr-3 break-all whitespace-normal line-through">
                  {changeFieldValue(f.field, f.old, t, locale, currency)}
                </TableCell>
                <TableCell className="px-0 py-1.5 font-medium break-all">
                  {changeFieldValue(f.field, f.new, t, locale, currency)}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      ) : (
        <p className="text-text-3 text-sm">
          {req.kind !== "create"
            ? t("office.change_requests.no_fields")
            : invoice
              ? t("office.change_requests.new_invoice")
              : t("office.change_requests.new_record", { record })}
        </p>
      )}
      {canDecide ? (
        <ul className="text-text-2 list-disc space-y-1 pl-5 text-sm">
          <li>
            {invoice
              ? t(`office.change_requests.apply_effect_${kind}`, { month })
              : t(`office.change_requests.apply_effect_record_${kind}`, {
                  month,
                  record,
                })}
          </li>
          <li>
            {invoice
              ? t(`office.change_requests.reject_effect_${kind}`, { month })
              : t(`office.change_requests.reject_effect_record_${kind}`, {
                  month,
                  record,
                })}
          </li>
          <li>{t("office.change_requests.correction_effect", { month })}</li>
          {targetAllowed ? (
            <li>{t("office.change_requests.target_effect")}</li>
          ) : decision ? null : (
            <li data-testid="change-request-target-unavailable">
              {t("office.change_requests.target_unavailable", { record })}
            </li>
          )}
        </ul>
      ) : null}
      <div className="flex flex-wrap items-center gap-2">
        <Button
          variant="ghost"
          size="sm"
          onClick={() => {
            setPeriod(req.period);
            router.push(periodRoute(entity, slug, engagement));
          }}
        >
          {invoice
            ? t("office.change_requests.open_period", { month })
            : t(`office.change_requests.open_period_${entity}`, { month })}
        </Button>
        {req.invoice_uuid ? (
          <Button asChild variant="ghost" size="sm">
            <Link
              href={routes.tenant.engagementInvoice(
                slug,
                engagement,
                req.invoice_uuid,
              )}
            >
              {t("office.change_requests.open_invoice")}
            </Link>
          </Button>
        ) : null}
        {canDecide ? (
          <span className="ml-auto flex flex-wrap gap-2">
            <Button
              variant="outline"
              size="sm"
              disabled={pending}
              onClick={() => onDecide({ action: "reject" })}
            >
              {t("office.change_requests.reject")}
            </Button>
            <Button
              variant="outline"
              size="sm"
              disabled={pending}
              aria-expanded={choice === "correction"}
              onClick={() =>
                setChoice(choice === "correction" ? null : "correction")
              }
            >
              {t("office.change_requests.correction")}
            </Button>
            {targetAllowed ? (
              <Button
                variant="outline"
                size="sm"
                disabled={pending}
                aria-expanded={choice === "target_period"}
                onClick={() =>
                  setChoice(choice === "target_period" ? null : "target_period")
                }
              >
                {t("office.change_requests.target")}
              </Button>
            ) : null}
            <Button
              size="sm"
              disabled={pending}
              onClick={() => onDecide({ action: "apply" })}
            >
              {t("office.change_requests.apply")}
            </Button>
          </span>
        ) : null}
      </div>
      {canDecide && choice === "correction" ? (
        <div
          data-testid="change-request-correction"
          className="border-warn bg-warn-tint space-y-2 rounded-lg border p-3"
        >
          <p className="flex items-start gap-2 text-sm">
            <AlertTriangle
              aria-hidden
              className="text-warn mt-0.5 size-4 shrink-0"
            />
            <span>
              {t("office.change_requests.correction_warning", { month })}
            </span>
          </p>
          <div className="flex flex-wrap justify-end gap-2">
            <Button variant="ghost" size="sm" onClick={() => setChoice(null)}>
              {t("office.change_requests.cancel")}
            </Button>
            <Button
              size="sm"
              disabled={pending}
              onClick={() => onDecide({ action: "apply", mode: "correction" })}
            >
              {t("office.change_requests.correction_confirm", { month })}
            </Button>
          </div>
        </div>
      ) : null}
      {canDecide && targetAllowed && choice === "target_period" ? (
        <div
          data-testid="change-request-target"
          className="border-line space-y-2 rounded-lg border p-3"
        >
          <p className="text-text-2 text-sm">
            {t("office.change_requests.target_hint", { month })}
          </p>
          <div className="flex flex-wrap items-end gap-2">
            <div className="space-y-1">
              <Label htmlFor={`cr-target-${req.uuid}`}>
                {t("office.change_requests.target_label")}
              </Label>
              <MonthPicker
                id={`cr-target-${req.uuid}`}
                aria-label={t("office.change_requests.target_label")}
                value={target}
                onChange={setTarget}
                className="w-48"
              />
            </div>
            <span className="ml-auto flex gap-2">
              <Button variant="ghost" size="sm" onClick={() => setChoice(null)}>
                {t("office.change_requests.cancel")}
              </Button>
              <Button
                size="sm"
                disabled={pending || !target || target === req.period}
                onClick={() =>
                  onDecide({
                    action: "apply",
                    mode: "target_period",
                    target_period: target,
                  })
                }
              >
                {t("office.change_requests.target_confirm", {
                  target: targetMonth,
                })}
              </Button>
            </span>
          </div>
        </div>
      ) : null}
    </article>
  );
}

/**
 * Karar verilmiş kilitli dönem talepleri (Oğuz'un demo geri bildirimi):
 * hangi seçenekle işlendiği ve hangi aya yazıldığı. Geçmiş dönem takibi
 * sekmesinde; karar yoksa görünmez.
 */
export function ChangeRequestDecisions({ engagement }: { engagement: string }) {
  const { t, locale } = useLocale();
  const { can } = usePermission();
  const canRead = can(Permission.TenantPeriodsRead);
  const q = useDecidedChangeRequests(engagement, canRead);
  const items = q.data ?? [];
  if (!canRead || items.length === 0) return null;
  return (
    <Panel
      title={t("office.change_requests.decisions_title")}
      description={t("office.change_requests.decisions_description")}
    >
      <Table data-testid="change-request-decisions" className="w-full text-sm">
        <TableCaption className="sr-only">
          {t("office.change_requests.decisions_title")}
        </TableCaption>
        <TableHeader>
          <TableRow>
            <TableHead scope="col">
              {t("office.change_requests.col_request")}
            </TableHead>
            <TableHead scope="col">
              {t("office.change_requests.col_decision")}
            </TableHead>
            <TableHead scope="col">
              {t("office.change_requests.col_decided_at")}
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {items.map((c) => {
            const d = readDiff(c.diff);
            return (
              <TableRow key={c.uuid} data-testid="change-request-decision">
                <TableCell className="whitespace-normal">
                  {changeSentence(
                    c.kind,
                    c.period,
                    d.summary,
                    d.fields.length,
                    t,
                    locale,
                    changeEntity(c.entity_type),
                  )}
                </TableCell>
                <TableCell>
                  <StatusPill
                    tone={
                      c.status === "rejected"
                        ? "neutral"
                        : c.decision === "correction"
                          ? "warn"
                          : "info"
                    }
                  >
                    {decisionText(c, t, locale)}
                  </StatusPill>
                </TableCell>
                <TableCell className="text-text-3">
                  {c.decided_at
                    ? formatCellDate(c.decided_at, locale, "datetime")
                    : ""}
                </TableCell>
              </TableRow>
            );
          })}
        </TableBody>
      </Table>
    </Panel>
  );
}
