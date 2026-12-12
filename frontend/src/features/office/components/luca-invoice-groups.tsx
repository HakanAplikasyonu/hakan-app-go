"use client";

import { ChevronRight, Loader2 } from "lucide-react";

import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import { useLucaInvoiceGroups } from "../hooks/use-journals";
import { formatAmount } from "../lib/decimal";
import { journalErrorText } from "../lib/journal-error";
import { invoiceGroupsSummary } from "../lib/luca-line-mode";

/** 2026-11-30 → 30.11.2026. */
function dateLabel(iso: string) {
  const [y, m, d] = iso.split("-");
  return y && m && d ? `${d}.${m}.${y}` : iso;
}

/** The invoice lists of the Luca transfer (agent task kinds). */
export type InvoiceListKind = "incoming_invoices" | "outgoing_invoices";

const LIST_OF: Record<InvoiceListKind, string> = {
  incoming_invoices: "incoming-invoices",
  outgoing_invoices: "outgoing-invoices",
};

/**
 * Aylık toplu fiş önizlemesi (#1167): the grouped fişler the month's
 * invoices go to Luca as (one per direction + kind + currency, dated the
 * month's last day), each with its invoice count, number range, totals
 * and, opened, its lines. Read only: a dry run of the transfer, nothing is
 * recorded or sent. `kinds` limits it to the chosen invoice lists.
 */
export function LucaInvoiceGroupsPreview({
  engagement,
  period,
  kinds,
}: {
  engagement: string;
  period: string;
  kinds?: InvoiceListKind[];
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const q = useLucaInvoiceGroups(slug, engagement, period, true);

  if (q.isLoading)
    return (
      <p className="text-muted-foreground flex items-center gap-2 text-xs">
        <Loader2 className="size-3.5 animate-spin" aria-hidden />
        {t("office.luca_groups.loading")}
      </p>
    );
  if (q.isError)
    return (
      <p className="text-status-blocking text-xs">
        {journalErrorText(t, q.error, t("office.luca_groups.error"))}
      </p>
    );
  if (!q.data) return null;
  const lists = kinds?.map((k) => LIST_OF[k]);
  const data = lists
    ? {
        ...q.data,
        groups: q.data.groups.filter((g) => lists.includes(g.list)),
        lists: q.data.lists.filter((l) => lists.includes(l.list)),
      }
    : q.data;
  const s = invoiceGroupsSummary(data);
  const money = (v: string) => formatAmount(v);

  return (
    <div className="space-y-2 text-xs" data-testid="luca-invoice-groups">
      <p
        data-testid="luca-invoice-groups-summary"
        data-entries={s.entries}
        data-invoices={s.invoices}
      >
        {s.entries
          ? t("office.luca_groups.summary", {
              entries: s.entries,
              invoices: s.invoices,
              date: dateLabel(data.date),
            })
          : t("office.luca_groups.empty")}
        {s.skipped
          ? ` ${t("office.luca_groups.skipped", { count: s.skipped })}`
          : ""}
        {s.alreadyExported
          ? ` ${t("office.luca_groups.already", { count: s.alreadyExported })}`
          : ""}
      </p>
      {s.groups.length ? (
        <ul className="border-line max-h-80 divide-y overflow-auto rounded-md border">
          {s.groups.map((g) => (
            <li
              key={`${g.list}|${g.key}`}
              data-testid="luca-invoice-group"
              data-balanced={g.balanced}
            >
              <Collapsible className="group">
                <CollapsibleTrigger className="flex w-full cursor-pointer items-start gap-2 px-3 py-2 text-left">
                  <ChevronRight
                    className="mt-0.5 size-3.5 shrink-0 transition-transform group-data-[state=open]:rotate-90"
                    aria-hidden
                  />
                  <span className="min-w-0 flex-1">
                    <span className="block font-medium">{g.label}</span>
                    <span className="text-muted-foreground block truncate">
                      {g.description}
                    </span>
                  </span>
                  <span className="shrink-0 text-right tabular-nums">
                    <span className="block">{money(g.debit)}</span>
                    <span
                      className={cn(
                        "block",
                        g.balanced
                          ? "text-muted-foreground"
                          : "text-status-blocking",
                      )}
                    >
                      {g.balanced
                        ? t("office.luca_groups.balanced")
                        : t("office.luca_groups.unbalanced")}
                    </span>
                  </span>
                </CollapsibleTrigger>
                <CollapsibleContent className="px-3 pb-2">
                  <Table className="text-xs">
                    <TableHeader>
                      <TableRow>
                        <TableHead className="py-1 text-left font-normal">
                          {t("office.luca_groups.col_account")}
                        </TableHead>
                        <TableHead className="py-1 text-left font-normal">
                          {t("office.luca_groups.col_description")}
                        </TableHead>
                        <TableHead className="py-1 text-right font-normal">
                          {t("office.luca_groups.col_debit")}
                        </TableHead>
                        <TableHead className="py-1 text-right font-normal">
                          {t("office.luca_groups.col_credit")}
                        </TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {g.lines.map((l, i) => (
                        <TableRow key={`${l.account}-${i}`}>
                          <TableCell className="py-1 pr-2 tabular-nums">
                            {l.account}
                            {l.check ? (
                              <span className="text-status-warning ml-1">
                                {t("office.luca_groups.check")}
                              </span>
                            ) : null}
                          </TableCell>
                          <TableCell className="max-w-64 truncate py-1 pr-2">
                            {l.description}
                          </TableCell>
                          <TableCell className="py-1 text-right tabular-nums">
                            {Number(l.debit) ? money(l.debit) : ""}
                          </TableCell>
                          <TableCell className="py-1 text-right tabular-nums">
                            {Number(l.credit) ? money(l.credit) : ""}
                          </TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                </CollapsibleContent>
              </Collapsible>
            </li>
          ))}
        </ul>
      ) : null}
      <p className="text-muted-foreground">
        {t("office.luca_groups.nothing_sent")}
      </p>
    </div>
  );
}
