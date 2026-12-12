"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Coins, Landmark, ReceiptText, Wheat } from "lucide-react";
import Link from "next/link";
import { Suspense, useMemo } from "react";

import { formatCellDate } from "@/components/tables";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableFooter,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { permissions } from "@/config/permissions";
import { routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import {
  makbuzRow,
  makbuzTotals,
  MUSTAHSIL_CLASS,
  withholdingRate,
} from "../lib/mustahsil";
import { useUrlOfficePeriod } from "../period";
import {
  type InvoiceFilter,
  officeInvoiceKeys,
  officeInvoiceService,
  type OfficeInvoice,
} from "../services/office-invoices.service";
import { InvoicePostings } from "./invoice-postings";
import { LucaSendButton } from "./luca-send-button";
import { Money } from "./office-ui";
import { SummaryCards } from "./receipts-ui";
import { SmartDropZone } from "./smart-drop-zone";
import { useSmartDropProcessor } from "./smart-drop-routes";

/** Sunucunun en büyük sayfası; ayın bütün makbuzları sayfa sayfa alınır. */
const PAGE = 200;
/** En çok bu kadar sayfa (10.000 makbuz). */
const MAX_PAGES = 50;

/** Ayın bütün makbuzları (toplamlar hepsinden). */
async function allMakbuzlar(
  slug: string,
  engagement: string,
  period: string,
): Promise<OfficeInvoice[]> {
  const items: OfficeInvoice[] = [];
  for (let n = 0; n < MAX_PAGES; n++) {
    const filter: InvoiceFilter = {
      period,
      document_class: MUSTAHSIL_CLASS,
      limit: PAGE,
      offset: items.length,
    };
    const page = await officeInvoiceService.invoices(slug, engagement, filter);
    items.push(...page.items);
    if (page.items.length < PAGE || items.length >= page.total) break;
  }
  return items;
}

const makbuzKey = (slug: string, engagement: string, period: string) =>
  [
    ...officeInvoiceKeys.invoices(slug, engagement, {
      period,
      document_class: MUSTAHSIL_CLASS,
      limit: PAGE,
      offset: 0,
    }),
    "all",
  ] as const;

/**
 * `/t/{slug}/engagements/{uuid}/e-mustahsil` (#1167): ayın e-Müstahsil
 * makbuzları. Makbuz XML'i (ya da ZIP'i) ortak bırakma alanından yüklenir
 * ve "mustahsil" sınıfında alış faturası olarak saklanır; liste brüt,
 * stopaj, diğer kesintiler ve net ödeneni gösterir. "Fişe işle" ayın
 * makbuzlarını taslak fişe çevirir (153 / 7xx B brüt, 360 A stopaj, 361 /
 * 360 A kesintiler, 320 A net); Luca'ya alış faturalarıyla gider.
 */
export function EngagementMustahsilPage({
  engagement,
}: {
  engagement: string;
}) {
  return (
    <Suspense fallback={<Skeleton className="h-64 w-full" />}>
      <MustahsilInner engagement={engagement} />
    </Suspense>
  );
}

function MustahsilInner({ engagement }: { engagement: string }) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const qc = useQueryClient();
  const { focus } = useUrlOfficePeriod();
  const canUpload = can(permissions.tenant.invoices.write);
  const canPost = can(permissions.tenant.journals.write);

  const list = useQuery({
    queryKey: makbuzKey(slug, engagement, focus),
    queryFn: () => allMakbuzlar(slug, engagement, focus),
    enabled: !!focus,
  });
  const rows = useMemo(() => (list.data ?? []).map(makbuzRow), [list.data]);
  const totals = useMemo(() => makbuzTotals(rows), [rows]);
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: makbuzKey(slug, engagement, focus) });
  };
  const processDrop = useSmartDropProcessor(engagement, { onRecords: refresh });

  return (
    <div className="space-y-5" data-testid="mustahsil-page">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <h2 className="font-display truncate text-xl font-bold">
            {t("office.mustahsil.title")}
          </h2>
          <p className="text-text-2 text-sm">
            {t("office.mustahsil.description")}
          </p>
        </div>
        <div className="flex flex-col items-end gap-1">
          {/* Luca'ya aktar (#1165): makbuzlar alış faturası fişleriyle. */}
          <LucaSendButton
            engagement={engagement}
            period={focus}
            page="mustahsil"
          />
        </div>
      </div>

      <SmartDropZone
        page="mustahsil"
        canUpload={canUpload}
        hint={t("office.smart_drop.hint_mustahsil")}
        process={processDrop}
        onSettled={refresh}
      />

      <SummaryCards
        cards={[
          {
            label: t("office.mustahsil.total_gross"),
            value: list.data ? <Money value={totals.gross} /> : "–",
            icon: Wheat,
            box: "bg-brand-tint text-brand-text",
          },
          {
            label: t("office.mustahsil.total_withholding"),
            value: list.data ? <Money value={totals.withholding} /> : "–",
            icon: Landmark,
            box: "bg-warn-tint text-warn",
          },
          {
            label: t("office.mustahsil.total_other"),
            value: list.data ? <Money value={totals.other} /> : "–",
            icon: ReceiptText,
            box: "bg-surface-3 text-text-2",
          },
          {
            label: t("office.mustahsil.total_net"),
            value: list.data ? <Money value={totals.net} /> : "–",
            icon: Coins,
            box: "bg-ok-tint text-ok",
          },
        ]}
      />

      {canPost && rows.length > 0 ? (
        <div className="space-y-1">
          <InvoicePostings
            slug={slug}
            engagement={engagement}
            period={focus}
            documentClass={MUSTAHSIL_CLASS}
            runKey="office.invoice_posting.run_mustahsil"
          />
          <p className="text-text-2 text-xs">
            {t("office.mustahsil.accounts_hint")}{" "}
            <Link
              href={routes.tenant.engagementSettings(slug, engagement)}
              className="text-brand-text hover:underline"
            >
              {t("office.mustahsil.open_settings")}
            </Link>
          </p>
        </div>
      ) : null}

      {list.isError ? (
        <p role="alert" className="text-danger text-sm">
          {t("office.mustahsil.load_failed")}
        </p>
      ) : list.isLoading ? (
        <Skeleton className="h-40 w-full" />
      ) : rows.length === 0 ? (
        <p
          className="bg-surface border-line text-text-2 rounded-xl border p-6 text-center text-sm"
          data-testid="mustahsil-empty"
        >
          {t("office.mustahsil.empty")}
        </p>
      ) : (
        <Table data-testid="mustahsil-table">
          <TableHeader>
            <TableRow>
              <TableHead>{t("office.mustahsil.col_date")}</TableHead>
              <TableHead>{t("office.mustahsil.col_number")}</TableHead>
              <TableHead>{t("office.mustahsil.col_producer")}</TableHead>
              <TableHead className="text-right">
                {t("office.mustahsil.col_gross")}
              </TableHead>
              <TableHead className="text-right">
                {t("office.mustahsil.col_withholding")}
              </TableHead>
              <TableHead className="text-right">
                {t("office.mustahsil.col_other")}
              </TableHead>
              <TableHead className="text-right">
                {t("office.mustahsil.col_net")}
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((r) => {
              const rate = withholdingRate(r);
              return (
                <TableRow
                  key={r.uuid}
                  data-testid="mustahsil-row"
                  className={r.cancelled ? "text-text-3 line-through" : ""}
                >
                  <TableCell className="text-sm whitespace-nowrap">
                    {formatCellDate(r.date, locale)}
                  </TableCell>
                  <TableCell className="font-mono text-sm">
                    <Link
                      href={routes.tenant.engagementInvoice(
                        slug,
                        engagement,
                        r.uuid,
                      )}
                      className="text-brand-text hover:underline"
                    >
                      {r.number}
                    </Link>
                    {r.cancelled ? (
                      <span className="ms-1 font-sans text-xs">
                        {t("office.mustahsil.cancelled")}
                      </span>
                    ) : null}
                  </TableCell>
                  <TableCell className="text-sm">
                    <div>{r.producer || "—"}</div>
                    {r.producerId ? (
                      <div className="text-text-3 font-mono text-xs">
                        {r.producerId}
                      </div>
                    ) : null}
                  </TableCell>
                  <TableCell className="text-right">
                    <Money value={r.gross} />
                  </TableCell>
                  <TableCell className="text-right">
                    <Money value={r.withholding} />
                    {rate && rate !== "0" ? (
                      <div className="text-text-3 text-xs">%{rate}</div>
                    ) : null}
                  </TableCell>
                  <TableCell className="text-right">
                    <Money value={r.other} />
                  </TableCell>
                  <TableCell className="text-right font-semibold">
                    <Money value={r.net} />
                  </TableCell>
                </TableRow>
              );
            })}
          </TableBody>
          <TableFooter>
            <TableRow>
              <TableCell colSpan={3} className="text-sm">
                {t("office.mustahsil.count", { count: totals.count })}
              </TableCell>
              <TableCell className="text-right">
                <Money value={totals.gross} />
              </TableCell>
              <TableCell className="text-right">
                <Money value={totals.withholding} />
              </TableCell>
              <TableCell className="text-right">
                <Money value={totals.other} />
              </TableCell>
              <TableCell className="text-right font-semibold">
                <Money value={totals.net} />
              </TableCell>
            </TableRow>
          </TableFooter>
        </Table>
      )}

      <p className="text-text-3 text-xs">{t("office.mustahsil.luca_note")}</p>
    </div>
  );
}
