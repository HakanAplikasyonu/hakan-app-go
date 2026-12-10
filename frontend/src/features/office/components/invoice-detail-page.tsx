"use client";

import { ArrowLeft, FileText, Sparkles } from "lucide-react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Suspense, useMemo } from "react";

import { EmptyState } from "@/components/common/empty-state";
import { DataTable } from "@/components/tables";
import { PageHeader } from "@/components/layout/page-header";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";
import { toast } from "sonner";

import {
  useEngagementInvoice,
  useInvoiceUBL,
} from "../hooks/use-office-invoices";
import {
  useDecisionErrorText,
  useSuggestInvoiceAccounts,
} from "../hooks/use-review";
import { toPanelInvoice } from "../lib/from-api";
import { invoiceKindText } from "../lib/ubl-codes";
import { AmountWaterfall } from "./amount-waterfall";
import type { InvoiceLine } from "../types";
import { carryListParams, useEngagementScope } from "../engagement-scope";
import { useEngagementDirectory } from "../hooks/use-engagement-directory";
import { ENGAGEMENT_PARAM } from "./engagement-picker";
import { LateDocumentNote } from "./late-documents";
import { sourceSystemLabel } from "@/lib/source-label";
import { LINE_TABLE_FEATURES, useInvoiceLineColumns } from "./invoice-drawer";
import { InvoiceAccountCodes } from "./invoice-account-codes";
import { OperatingCategoryPanel } from "./engagement-operating-account-page";
import { useLedgerType } from "./ledger-type";
import { InvoicePreview } from "./invoice-preview";
import { InvoicePdfButton } from "./invoice-quick-view";
import { RelatedRecordsPanel } from "./related-records";
import { InvoiceExclusion } from "./invoice-exclusion";
import { InvoiceRealization } from "./invoice-realization";
import { InvoicePassengerCar } from "./invoice-passenger-car";
import { VatDeductionPeriod } from "./vat-deduction-period";
import { ApiWarningActions } from "./warning-actions";
import { InvoiceStateBadge } from "./invoices-page";
import {
  Figure,
  Money,
  Panel,
  SeverityBadge,
  WarningStatusLabel,
  useWarningText,
} from "./office-ui";

function Field({
  label,
  children,
}: {
  label: string;
  children: React.ReactNode;
}) {
  return (
    <div className="min-w-0">
      <dt className="text-muted-foreground text-xs">{label}</dt>
      <dd className="truncate text-sm">{children}</dd>
    </div>
  );
}

/** `POST .../account-suggestions` needs this (OpenAPI). */
const REVIEW_DECIDE_PERMISSION = "tenant.review.decide";

function InvoiceDetailInner({ id }: { id: string }) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const search = useSearchParams();
  // Mükellef detayında (#468) mükellef rotadan; genel sayfada ?taxpayer=.
  const scope = useEngagementScope();
  const engagement = scope ?? search.get(ENGAGEMENT_PARAM) ?? "";
  const { singleEntry } = useLedgerType(engagement);
  const detail = useEngagementInvoice(slug, engagement, id);
  const ubl = useInvoiceUBL(slug, engagement, id, !!detail.data?.has_ubl);
  // Unvan ofis dizininden (ortak sorgu); mükellef listesi istenmez.
  const taxpayer = useEngagementDirectory().entries.get(engagement);
  const warningText = useWarningText();
  const { can } = usePermission();
  const suggest = useSuggestInvoiceAccounts();
  const suggestError = useDecisionErrorText();
  // Geri dönüş listenin süzgeç ve sayfa durumunu korur (URL parametreleri).
  const backHref = scope
    ? `${routes.tenant.engagementInvoices(slug, scope)}${carryListParams(search)}`
    : `${routes.tenant.invoices(slug)}${engagement ? `?${ENGAGEMENT_PARAM}=${encodeURIComponent(engagement)}` : ""}`;

  const invoice = useMemo(
    () =>
      detail.data ? toPanelInvoice(detail.data, engagement, ubl.data) : null,
    [detail.data, engagement, ubl.data],
  );
  const lineColumns = useInvoiceLineColumns(
    detail.data?.currency ?? "TRY",
    true,
  );

  if (detail.isLoading) {
    return (
      <div className="space-y-3">
        <Skeleton className="h-8 w-64" />
        <Skeleton className="h-64 w-full" />
      </div>
    );
  }
  if (!engagement || !detail.data || !invoice) {
    return (
      <EmptyState
        title={t("office.invoice_not_found")}
        action={
          <Button asChild variant="outline">
            <Link href={backHref}>{t("office.back_to_invoices")}</Link>
          </Button>
        }
      />
    );
  }
  const d = detail.data;

  return (
    <div className="space-y-4">
      <PageHeader
        title={d.invoice_number}
        description={`${d.counterparty_name ?? ""} · ${taxpayer?.title ?? ""}`}
        icon={<FileText className="size-6" />}
        headingLevel={scope ? 2 : 1}
        breadcrumbs={[
          { label: t("office.nav_invoices"), href: backHref },
          { label: d.invoice_number },
        ]}
        actions={
          <div className="flex items-center gap-2">
            <InvoiceStateBadge status={d.status} />
            {can(REVIEW_DECIDE_PERMISSION) ? (
              <Button
                size="sm"
                variant="outline"
                disabled={suggest.isPending}
                onClick={() =>
                  suggest.mutate(
                    { engagement, invoice: id },
                    {
                      onSuccess: (res) => {
                        const n = res.items.length;
                        if (n === 0) {
                          toast.info(t("office.suggest_accounts_none"));
                          return;
                        }
                        // Öneriler bu sayfada, Hesap kodları bölümünde
                        // (#669 F): kullanıcı kuyruğa gönderilmez.
                        toast.success(
                          t("office.suggest_accounts_done", { count: n }),
                        );
                        document
                          .getElementById("hesap-kodlari")
                          ?.scrollIntoView({ block: "start" });
                      },
                      onError: (err) => toast.error(suggestError(err)),
                    },
                  )
                }
              >
                <Sparkles className="size-4" />
                {t("office.suggest_accounts")}
              </Button>
            ) : null}
            <Button asChild size="sm" variant="ghost">
              <Link href={backHref}>
                <ArrowLeft className="size-4" />
                {t("office.back_to_invoices")}
              </Link>
            </Button>
          </div>
        }
      />
      {/* Kapanmış döneme kapanıştan sonra geldiyse uyarı ve karar (#780 C). */}
      <LateDocumentNote engagement={engagement} documentUuid={id} />
      <div className="grid gap-4 xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <div className="min-w-0 space-y-4">
          <Panel title={t("office.invoice_info")}>
            <dl className="grid grid-cols-2 gap-x-4 gap-y-3 p-4 sm:grid-cols-3">
              <Field label="ETTN">
                <Figure className="text-xs">{d.ettn ?? "—"}</Figure>
              </Field>
              <Field label={t("office.col_date")}>
                <Figure>{d.issue_date}</Figure>
              </Field>
              <Field label={t("office.col_direction")}>
                {t(`office.direction_${invoice.direction}`)}
              </Field>
              <Field label={t("office.col_type")}>
                {invoiceKindText(d.type, d.profile, t)}
              </Field>
              <Field label={t("office.col_counterparty")}>
                {d.counterparty_name ?? "—"}
              </Field>
              <Field
                label={
                  (d.counterparty_tax_id ?? "").length === 11 ? "TCKN" : "VKN"
                }
              >
                <Figure>{d.counterparty_tax_id || "—"}</Figure>
              </Field>
              <Field label={t("office.col_currency")}>
                <Figure>{d.currency}</Figure>
              </Field>
              <Field label={t("office.col_source")}>
                {d.sources.length
                  ? d.sources
                      .map((s) => sourceSystemLabel(s.source_system, t))
                      .join(", ")
                  : sourceSystemLabel(d.source_system, t)}
              </Field>
              <Field label={t("office.api.col_period")}>
                <Figure>{d.period}</Figure>
              </Field>
            </dl>
          </Panel>

          <Panel
            title={t("office.warnings_on_invoice")}
            description={
              d.warnings.length ? undefined : t("office.no_warnings")
            }
          >
            {d.warnings.length ? (
              <ul className="divide-y">
                {d.warnings.map((w) => (
                  <li
                    key={w.uuid}
                    className="flex flex-wrap items-center gap-3 px-4 py-2.5"
                  >
                    <SeverityBadge severity={w.severity} />
                    <div className="min-w-0 flex-1">
                      <div className="text-sm">
                        {warningText({
                          code: w.code,
                          params: Object.fromEntries(
                            Object.entries(w.params ?? {}).map(([k, v]) => [
                              k,
                              String(v),
                            ]),
                          ),
                        })}
                      </div>
                      <div className="flex gap-2">
                        <WarningStatusLabel status={w.status} />
                      </div>
                    </div>
                    {/* Fatura risk uyarısı burada da kapatılır ("incelendi,
                        doğru"): uyarı ekranındaki karar düğmeleri. */}
                    {w.status === "open" ? (
                      <ApiWarningActions
                        warning={{
                          uuid: w.uuid,
                          engagement_uuid: engagement,
                          period: d.period ?? null,
                          entity_type: w.entity_type,
                          entity_uuid: null,
                          code: w.code,
                          severity: w.severity,
                          params: w.params ?? {},
                          producer: "",
                          status: w.status,
                          resolved_at: null,
                          resolved_by_name: null,
                          resolution_note: null,
                          created_at: w.created_at,
                          updated_at: w.created_at,
                        }}
                        onDecided={() => void detail.refetch()}
                      />
                    ) : null}
                  </li>
                ))}
              </ul>
            ) : null}
          </Panel>

          <InvoiceExclusion engagement={engagement} invoice={d} />

          <VatDeductionPeriod engagement={engagement} invoice={d} />

          <InvoiceRealization engagement={engagement} invoice={d} />
          <InvoicePassengerCar engagement={engagement} invoice={id} />

          <RelatedRecordsPanel
            engagement={engagement}
            kind="invoice"
            uuid={id}
          />

          <Panel title={t("office.lines")}>
            <DataTable<InvoiceLine>
              columns={lineColumns}
              data={invoice.lines}
              getRowId={(l) => l.id}
              features={LINE_TABLE_FEATURES}
              bordered={false}
              emptyDescription=""
            />
          </Panel>

          {/* İşletme defteri / serbest meslekte hesap kodu yok (#780). */}
          {singleEntry ? (
            <OperatingCategoryPanel
              engagement={engagement}
              period={d.period}
              source="invoice"
              record={id}
            />
          ) : (
            <InvoiceAccountCodes engagement={engagement} invoice={id} />
          )}

          <Panel
            title={t("office.waterfall.title")}
            description={t("office.waterfall.description")}
          >
            <AmountWaterfall invoice={invoice} />
          </Panel>

          <Panel title={t("office.totals")}>
            <dl className="space-y-1.5 p-4 text-sm">
              {invoice.taxes.map((tx, i) => (
                <div key={i} className="flex justify-between gap-4">
                  <dt className="text-muted-foreground">
                    {t(`office.tax_code.${tx.code}`) ===
                    `office.tax_code.${tx.code}`
                      ? tx.code
                      : t(`office.tax_code.${tx.code}`)}{" "}
                    <Figure>%{tx.percent}</Figure>
                  </dt>
                  <dd>
                    <Money value={tx.amount} currency={d.currency} />
                  </dd>
                </div>
              ))}
              <div className="flex justify-between gap-4 border-t pt-2">
                <dt className="text-muted-foreground">
                  {t("office.col_base")}
                </dt>
                <dd>
                  <Money value={d.tax_exclusive_amount} currency={d.currency} />
                </dd>
              </div>
              <div className="flex justify-between gap-4 font-semibold">
                <dt>{t("office.col_payable")}</dt>
                <dd>
                  <Money value={d.payable_amount} currency={d.currency} />
                </dd>
              </div>
            </dl>
          </Panel>
        </div>

        <Panel
          title={t("office.preview_title")}
          className="min-w-0 xl:sticky xl:top-4 xl:self-start"
          actions={
            <InvoicePdfButton
              engagement={engagement}
              invoice={id}
              number={d.invoice_number}
            />
          }
        >
          {d.has_ubl && ubl.isLoading ? (
            <Skeleton className="m-4 h-96" />
          ) : (
            <InvoicePreview invoice={invoice} />
          )}
        </Panel>
      </div>
    </div>
  );
}

export function InvoiceDetailPage({ id }: { id: string }) {
  return (
    <Suspense fallback={<Skeleton className="h-64 w-full" />}>
      <InvoiceDetailInner id={id} />
    </Suspense>
  );
}
