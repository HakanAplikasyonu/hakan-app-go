"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Check, Minus } from "lucide-react";
import Link from "next/link";
import { useState } from "react";

import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCaption,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { permissions } from "@/config/permissions";
import { routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import {
  cellsFor,
  coverageCounts,
  shortMonth,
  type BankCoverageMonth,
} from "../lib/bank-coverage-grid";
import { usePeriodText } from "../period/use-period-text";
import {
  bankCoverageKeys,
  bankCoverageService,
} from "../services/bank-coverage.service";
import { Panel } from "./office-ui";

/** Taxpayers per page (server cap 200). */
const PAGE = 25;

const cellClass: Record<BankCoverageMonth["status"], string> = {
  received: "bg-ok-tint text-ok",
  missing: "bg-danger-tint text-danger font-semibold",
  no_account: "bg-muted text-text-3",
};

function CoverageCell({
  month,
  period,
  label,
}: {
  month: BankCoverageMonth | null;
  period: string;
  label: string;
}) {
  const status = month?.status ?? "no_account";
  return (
    <span
      className={cn(
        "inline-flex size-7 items-center justify-center rounded-md text-xs tabular-nums",
        cellClass[status],
      )}
      data-testid="bank-coverage-cell"
      data-period={period}
      data-status={status}
      title={label}
    >
      <span className="sr-only">{label}</span>
      {status === "received" ? (
        <Check aria-hidden className="size-3.5" />
      ) : status === "missing" ? (
        <span aria-hidden>{month?.missing ?? ""}</span>
      ) : (
        <Minus aria-hidden className="size-3.5" />
      )}
    </span>
  );
}

/**
 * Ekstre kapsama tablosu (#1145): mükellef × son altı kapanmış ay; ekstre
 * geldi, eksik (kaç hesapta) ya da o ay banka hesabı yok. Hücre mükellefin
 * banka sayfasını açar. Ofis eksik ekstre takibini kapattıysa görünmez.
 * Statement coverage grid: taxpayers × the last six closed months.
 */
export function BankCoverageGrid() {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const periodText = usePeriodText();
  const canRead = can(permissions.tenant.bank.read);
  const [offset, setOffset] = useState(0);
  const grid = useQuery({
    queryKey: bankCoverageKeys.grid(slug, PAGE, offset),
    queryFn: () => bankCoverageService.grid(slug, PAGE, offset),
    enabled: canRead,
    placeholderData: keepPreviousData,
  });

  if (!canRead) return null;
  if (grid.isLoading) return <Skeleton className="h-40 w-full rounded-xl" />;
  const data = grid.data;
  if (!data?.enabled || (data.total === 0 && offset === 0)) return null;

  const counts = coverageCounts(data.items);
  const statusText = (m: BankCoverageMonth | null) =>
    !m || m.status === "no_account"
      ? t("office.bank.coverage.grid_no_account")
      : m.status === "missing"
        ? t("office.bank.coverage.grid_missing", {
            count: m.missing,
            total: m.expected,
          })
        : t("office.bank.coverage.grid_received");

  return (
    <Panel
      id="ekstre-kapsama"
      title={t("office.bank.coverage.grid_title")}
      description={t("office.bank.coverage.grid_description")}
    >
      <div className="overflow-x-auto" data-testid="bank-coverage-grid">
        <Table className="text-sm">
          <TableCaption className="sr-only">
            {t("office.bank.coverage.grid_title")}
          </TableCaption>
          <TableHeader>
            <TableRow className="text-text-2 text-xs hover:bg-transparent">
              <TableHead scope="col" className="px-4 text-start">
                {t("office.bank.coverage.grid_taxpayer")}
              </TableHead>
              {data.periods.map((p) => (
                <TableHead
                  key={p}
                  scope="col"
                  className="px-1 text-center whitespace-nowrap"
                >
                  <span aria-hidden>{shortMonth(p, locale)}</span>
                  <span className="sr-only">{periodText(p)}</span>
                </TableHead>
              ))}
            </TableRow>
          </TableHeader>
          <TableBody>
            {data.items.map((row) => {
              const href = routes.tenant.engagementBank(
                slug,
                row.engagement_uuid,
              );
              return (
                <TableRow
                  key={row.engagement_uuid}
                  data-testid="bank-coverage-row"
                >
                  <TableHead
                    scope="row"
                    className="h-auto max-w-56 px-4 py-1.5 text-start font-normal"
                  >
                    <Link
                      href={href}
                      className="text-foreground block truncate hover:underline"
                    >
                      {row.taxpayer_title}
                    </Link>
                  </TableHead>
                  {cellsFor(row, data.periods).map((m, i) => (
                    <TableCell
                      key={data.periods[i]}
                      className="px-1 py-1.5 text-center"
                    >
                      {/* Klavyede satır başına tek durak: mükellef adı. */}
                      <Link
                        href={href}
                        tabIndex={-1}
                        className="inline-block rounded-md"
                      >
                        <CoverageCell
                          month={m}
                          period={data.periods[i]}
                          label={`${row.taxpayer_title} · ${periodText(data.periods[i])}: ${statusText(m)}`}
                        />
                      </Link>
                    </TableCell>
                  ))}
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
      </div>
      <div className="text-text-2 flex flex-wrap items-center justify-between gap-2 border-t px-4 py-2 text-xs">
        <span>
          {t("office.bank.coverage.grid_legend", {
            received: counts.received,
            missing: counts.missing,
            none: counts.no_account,
          })}
        </span>
        {data.total > PAGE ? (
          <span className="flex items-center gap-1">
            <span>
              {t("office.bank.coverage.page", {
                from: offset + 1,
                to: Math.min(offset + PAGE, data.total),
                total: data.total,
              })}
            </span>
            <Button
              size="sm"
              variant="ghost"
              disabled={offset === 0}
              onClick={() => setOffset(Math.max(0, offset - PAGE))}
            >
              {t("office.bank.coverage.prev")}
            </Button>
            <Button
              size="sm"
              variant="ghost"
              disabled={offset + PAGE >= data.total}
              onClick={() => setOffset(offset + PAGE)}
            >
              {t("office.bank.coverage.next")}
            </Button>
          </span>
        ) : null}
      </div>
    </Panel>
  );
}
