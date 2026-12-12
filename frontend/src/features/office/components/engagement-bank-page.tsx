"use client";

import { keepPreviousData, useQuery } from "@tanstack/react-query";
import type { ColumnDef } from "@tanstack/react-table";
import {
  ArrowDownLeft,
  ArrowUpRight,
  Download,
  Link2Off,
  Search,
  X,
} from "lucide-react";
import { useRouter } from "next/navigation";
import { type ReactNode, Suspense, useMemo, useRef } from "react";
import { toast } from "sonner";

import { EntityTable, useUrlListState } from "@/components/entity";
import { BolumSiniri } from "@/components/hakan";
import {
  createColumn,
  createDateColumn,
  createStatusColumn,
  MoneyCell,
  type StatusVariant,
} from "@/components/tables";
import { PageHeader } from "@/components/layout/page-header";
import { Button } from "@/components/ui/button";
import { DatePicker } from "@/components/ui/date-picker";
import { FilterChip } from "@/components/ui/filter-chip";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { SelectField } from "@/components/ui/select-field";
import { TabStrip, TabStripItem } from "@/components/ui/tab-strip";
import { Skeleton } from "@/components/ui/skeleton";
import type { components } from "@/generated/api";
import { EngagementNextWork } from "@/features/copilot";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { tenantRequest } from "@/lib/api/tenant-request";
import { formatAmount } from "@/lib/decimal";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";
import { permissions } from "@/config/permissions";

import { useEngagementScope } from "../engagement-scope";
import { useLedgerType } from "./ledger-type";
import { LucaListExport } from "./luca-list-export";
import { LucaSendButton } from "./luca-send-button";
import { downloadFile } from "../services/download";
import { usePeriodPageReset } from "../hooks/use-period-page-reset";
import {
  currencyTotals,
  maskIban,
  searchQuery,
  type CurrencyTotal,
} from "../lib/bank-statement";
import { currentPeriod, useUrlOfficePeriod } from "../period";
import { bankPostingService } from "../services/bank-posting.service";
import { BankAccountCards, bankAccountCardsKey } from "./bank-account-cards";
import { BankAliasPanel } from "./bank-alias-panel";
import { BankLedgerDifferencePanel } from "./bank-ledger-difference";
import { BankPostingPanel } from "./bank-posting-panel";
import {
  type BankDropHandle,
  BankStatementUpload,
} from "./bank-statement-upload";
import { BankStatementReviews } from "./bank-statement-reviews";
import { SmartDropZone } from "./smart-drop-zone";
import { useSmartDropProcessor } from "./smart-drop-routes";
import { LucaBankExportPanel } from "./luca-bank-export-panel";
import { Money } from "./office-ui";
import { useFocusHref, useRelatedColumn } from "./related-column";

type BankPage = components["schemas"]["BankTransactionPage"];
type BankRow = components["schemas"]["BankTransaction"];
type MatchFilter = "all" | "unmatched" | "suggested" | "matched" | "ignored";
type Direction = "all" | "in" | "out";
type Sort = "date_desc" | "date_asc" | "amount_desc" | "amount_asc";
const SORTS: Sort[] = ["date_desc", "date_asc", "amount_desc", "amount_asc"];
const DAY = /^\d{4}-\d{2}-\d{2}$/;
// #383: hareketler, hareket → mizan hesabı eşleştirme, karşı taraf takma adları.
// #465: Luca banka ekstresi CSV'si ve eşleme rehberi.
// #780 C: ekstre bakiyesi ile 102 bakiyesi farkı ve nedenleri.
type BankView = "movements" | "posting" | "difference" | "aliases" | "luca";
const VIEWS: BankView[] = [
  "movements",
  "posting",
  "difference",
  "aliases",
  "luca",
];
const MATCH_FILTERS: MatchFilter[] = [
  "all",
  "unmatched",
  "suggested",
  "matched",
  "ignored",
];
const PAGE = 50;

// Eşleşme rozetleri: önceki tint sınıflarıyla aynı tonlar.
const matchVariants: Record<string, StatusVariant> = {
  unmatched: { labelKey: "office.bank.match_unmatched", tone: "warn" },
  suggested: { labelKey: "office.bank.match_suggested", tone: "info" },
  matched: { labelKey: "office.bank.match_matched", tone: "ok" },
  // Faturası olmayan ama hesabı onaylanmış hareket (vergi, SGK, maaş,
  // masraf): iş bitmiştir, "Eşleşmedi" uyarısı gibi görünmez (#710).
  booked: { labelKey: "office.bank.match_booked", tone: "ok" },
  ignored: { labelKey: "office.bank.match_ignored", tone: "neutral" },
};

function useBankColumns() {
  const { t } = useLocale();
  return useMemo<ColumnDef<BankRow, unknown>[]>(
    () => [
      createDateColumn<BankRow>({
        id: "transaction_date",
        labelKey: "office.col_date",
        accessor: (x) => x.transaction_date,
        className: "text-sm",
        gridSecondary: true,
      }),
      createColumn<BankRow>({
        id: "description",
        labelKey: "office.bank.col_description",
        accessorFn: (x) => x.counterparty_name || x.description,
        gridPrimary: true,
        meta: { cellClassName: "min-w-64" },
        cell: ({ row }) => {
          const x = row.original;
          return (
            <>
              <div className="max-w-md truncate">
                {x.counterparty_name || x.description}
              </div>
              {/* Açıklama kısalır; "olası mükerrer" ve "Luca'ya N kez
                  aktarıldı" işaretleri hiç kesilmez (dar ekranda da). */}
              <div className="text-text-3 flex max-w-md min-w-0 flex-wrap items-baseline text-xs">
                {x.counterparty_name ? (
                  <span className="max-w-full min-w-0 truncate">
                    {x.description}
                  </span>
                ) : null}
                {x.possible_duplicate ? (
                  <span className="text-warn ms-1 font-semibold whitespace-nowrap">
                    · {t("office.bank.possible_duplicate")}
                  </span>
                ) : null}
                {x.luca_exports ? (
                  <span
                    className={cn(
                      "ms-1 whitespace-nowrap",
                      x.luca_exports > 1
                        ? "text-warn font-semibold"
                        : "text-text-3",
                    )}
                  >
                    ·{" "}
                    {x.luca_exports > 1
                      ? t("office.bank.luca.exported_again", {
                          count: x.luca_exports,
                        })
                      : t("office.bank.luca.exported_once")}
                  </span>
                ) : null}
              </div>
            </>
          );
        },
      }),
      createColumn<BankRow>({
        id: "cash_box_name",
        labelKey: "office.bank.col_account",
        accessorKey: "cash_box_name",
        meta: { cellClassName: "text-text-2 text-sm whitespace-nowrap" },
      }),
      // İşaretli tutar (+ giriş / − çıkış); yön ekran okuyucuya ayrıca okunur.
      createColumn<BankRow>({
        id: "amount",
        labelKey: "office.bank.col_amount",
        accessorKey: "amount",
        meta: { align: "end" },
        cell: ({ row }) => {
          const x = row.original;
          return (
            <span
              className={cn(
                "font-semibold whitespace-nowrap",
                x.direction === "in" ? "text-ok" : "text-foreground",
              )}
            >
              <span className="sr-only">
                {t(`office.bank.direction_${x.direction}`)}:{" "}
              </span>
              {x.direction === "in" ? "+" : "−"}
              <MoneyCell value={x.amount} currency={x.currency} />
            </span>
          );
        },
      }),
      // Karşı hesabı onaylanmış hareket (#565): faturayla eşleşmese de
      // hangi hesaba işlendiği listede görünür.
      createColumn<BankRow>({
        id: "booked_account",
        labelKey: "office.bank.col_booked",
        accessorFn: (x) => x.booked_account_code ?? "",
        meta: { cellClassName: "whitespace-nowrap" },
        cell: ({ row }) => {
          const x = row.original;
          if (!x.booked_account_code)
            return <span className="text-text-3">—</span>;
          // Uzun hesap adı (dar ekranda kart) taşmaz: kısalır, tamamı ipucunda.
          return (
            <span className="inline-flex max-w-full min-w-0 items-baseline">
              <span className="font-mono text-sm font-semibold">
                {x.booked_account_code}
              </span>
              {x.booked_account_name ? (
                <span
                  className="text-text-2 ms-1.5 max-w-48 min-w-0 truncate text-xs"
                  title={x.booked_account_name}
                >
                  {x.booked_account_name}
                </span>
              ) : null}
            </span>
          );
        },
      }),
      createStatusColumn<BankRow>({
        id: "match_status",
        labelKey: "office.bank.col_match",
        accessor: (x) =>
          x.match_status === "unmatched" && x.booked_account_code
            ? "booked"
            : x.match_status,
        variants: matchVariants,
        fallback: matchVariants.ignored,
      }),
    ],
    [t],
  );
}

/**
 * `/t/{slug}/engagements/{uuid}/bank` (arayüz 6/9, #329): mükellefin banka
 * hareketleri. Dönem ofisin global seçicisinden; üstte giriş / çıkış ve
 * eşleşme özeti, eşleşme süzgeci ve sayfalama.
 */
export function EngagementBankPage({ engagement }: { engagement: string }) {
  return (
    <Suspense fallback={<Skeleton className="h-64 w-full" />}>
      <BankBoundary>
        <EngagementBankInner engagement={engagement} />
      </BankBoundary>
    </Suspense>
  );
}

/**
 * Banka ekranının hata sınırı: bir bölüm (tablo, panel, önizleme) beklenmedik
 * veride düşerse tüm ofis ekranı yerine yalnızca o bölüm Türkçe hata kartı
 * gösterir. `resetKeys` değişince (sekme, dönem) yeniden denenir.
 */
function BankBoundary({
  children,
  resetKeys,
}: {
  children: ReactNode;
  resetKeys?: unknown[];
}) {
  const { t } = useLocale();
  return (
    <BolumSiniri
      baslik={t("office.bank.crash_title")}
      aciklama={t("office.bank.crash_description")}
      resetKeys={resetKeys}
      className="mx-auto w-full max-w-lg py-6"
    >
      {children}
    </BolumSiniri>
  );
}

function EngagementBankInner({ engagement }: { engagement: string }) {
  const { singleEntry } = useLedgerType(engagement);
  const { t } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  // Bırakma alanı (#1167) ekstreleri yükleyicinin kendi akışına verir.
  const bankDrop = useRef<BankDropHandle>(null);
  const processDrop = useSmartDropProcessor(engagement, { bank: bankDrop });
  // Dönem adreste (`?period=`): uyarıdan gelen bağlantı o ayı açar (#710).
  const { period, focus } = useUrlOfficePeriod();
  // Sayfa, sayfa boyutu ve eşleşme süzgeci URL'de (#381).
  const listState = useUrlListState({ initialPageSize: PAGE });
  const rawMatch = listState.getParam("match") as MatchFilter | null;
  const match: MatchFilter =
    rawMatch && MATCH_FILTERS.includes(rawMatch) ? rawMatch : "all";
  const setMatch = (m: MatchFilter) =>
    listState.setParams({ match: m === "all" ? null : m });
  // Arama, hesap, yön, tarih aralığı ve sıralama da adreste (#52 denetim):
  // sunucu süzer; özet (sayılar, para birimi toplamları) aynı süzgeçle.
  // Arama kutusu anında yanıt verir; adrese (q) gecikmeli yazılır.
  const q = searchQuery(listState.params.q);
  const rawDir = listState.getParam("dir");
  const dir: Direction = rawDir === "in" || rawDir === "out" ? rawDir : "all";
  const cashBox = listState.getParam("box") || undefined;
  const rawFrom = listState.getParam("from") ?? "";
  const rawTo = listState.getParam("to") ?? "";
  const from = DAY.test(rawFrom) ? rawFrom : undefined;
  const to = DAY.test(rawTo) ? rawTo : undefined;
  const rawSort = listState.getParam("sort") as Sort | null;
  const sort: Sort = rawSort && SORTS.includes(rawSort) ? rawSort : "date_desc";
  const filtered = !!(q || dir !== "all" || cashBox || from || to);
  const { limit } = listState.params;
  const baseColumns = useBankColumns();
  // Satıra tıklayınca hareket seçili açılır: ayrıntı ve fatura eşleştirme (#528).
  const scope = useEngagementScope();
  const focusHref = useFocusHref();
  const router = useRouter();
  // Satırın ilişkili kayıtları: mükellef detayında seçili açılır (#469).
  const relatedColumn = useRelatedColumn<BankRow>(
    "bank_transaction",
    (x) => x.uuid,
    (x) => x.description,
  );
  const columns = useMemo<ColumnDef<BankRow, unknown>[]>(
    () => [...baseColumns, ...relatedColumn],
    [baseColumns, relatedColumn],
  );
  const rawView = listState.getParam("view") as BankView | null;
  const view: BankView =
    rawView && VIEWS.includes(rawView) ? rawView : "movements";

  // Üst çubuktaki dönem URL dışında değişir; liste ilk sayfaya döner.
  const offset = usePeriodPageReset(
    period,
    listState.params.offset,
    listState.onPaginationChange,
  );

  // Liste ve dışa aktarmanın ortak süzgeci.
  const filter = {
    period,
    match_status: match === "all" ? undefined : match,
    cash_box_uuid: cashBox,
    direction: dir === "all" ? undefined : dir,
    date_from: from,
    date_to: to,
    q,
  };
  const list = useQuery({
    queryKey: [
      "tenant",
      slug.toLowerCase(),
      "bank-transactions",
      engagement,
      { ...filter, sort, limit, offset },
    ],
    queryFn: () =>
      tenantRequest<BankPage>(
        slug,
        "GET",
        `/v1/tenant/engagements/${encodeURIComponent(engagement)}/bank-transactions`,
        {
          query: {
            ...filter,
            sort: sort === "date_desc" ? undefined : sort,
            limit,
            offset,
          },
        },
      ),
    placeholderData: keepPreviousData,
  });
  const items = list.data?.items ?? [];
  const sum = list.data?.summary;
  // Özet eşleşme süzgecinden bağımsız sayar; seçili süzgecin toplamı oradan.
  const total = sum ? (match === "all" ? sum.total : (sum[match] ?? 0)) : 0;
  const totals = currencyTotals(sum);
  const year = (period ?? focus ?? currentPeriod()).slice(0, 4);
  // Hesap süzgecinin seçenekleri: şeritle aynı sorgu (önbellekten).
  const cards = useQuery({
    queryKey: bankAccountCardsKey(slug, engagement, year),
    queryFn: () => bankPostingService.accountCards(slug, engagement, year),
  });
  const filters: { key: MatchFilter; label: string; count?: number }[] = [
    { key: "all", label: t("office.bank.filter_all"), count: sum?.total },
    {
      key: "unmatched",
      label: t("office.bank.match_unmatched"),
      count: sum?.unmatched,
    },
    {
      key: "suggested",
      label: t("office.bank.match_suggested"),
      count: sum?.suggested,
    },
    {
      key: "matched",
      label: t("office.bank.match_matched"),
      count: sum?.matched,
    },
    {
      key: "ignored",
      label: t("office.bank.filter_ignored"),
      count: sum?.ignored,
    },
  ];

  const header = (
    <>
      {/* Ortak sekme başlığı (#710): başlık, kısa açıklama; eylemlerde tek
          birincil (ekstre yükle), dışa aktarma ikincil. */}
      <PageHeader
        headingLevel={2}
        title={t("office.bank.title")}
        description={t("office.bank.description")}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            {/* #395: süzgece (dönem, eşleşme, arama, hesap, yön, tarih) uyan
                hareketler .xlsx olarak. */}
            <Button
              variant="outline"
              size="sm"
              className="max-md:min-h-11"
              onClick={() =>
                void downloadFile(
                  slug,
                  `/v1/tenant/engagements/${encodeURIComponent(engagement)}/bank-transactions/export`,
                  filter,
                  "banka-hareketleri.xlsx",
                ).catch(() => toast.error(t("office.bank.export_failed")))
              }
            >
              <Download className="size-4" aria-hidden />
              {t("office.bank.export")}
            </Button>
            {/* Excel indir (elle yükleme): dönemin hareketleri Luca fiş dosyası. */}
            <LucaListExport
              engagement={engagement}
              period={focus}
              lists={["bank-transactions"]}
            />
            {/* Luca'ya aktar (#1165): ayın banka hareketleri yardımcıyla. */}
            <LucaSendButton
              engagement={engagement}
              period={focus}
              page="bank"
            />
            <BankStatementUpload
              engagement={engagement}
              variant="default"
              allowUndo
              dropHandle={bankDrop}
            />
          </div>
        }
      />
      {/* WhatsApp'tan gelip kontrol bekleyen ekstreler (#1167). */}
      <BankStatementReviews engagement={engagement} handle={bankDrop} />
      {can(permissions.tenant.bank.write) ? (
        <SmartDropZone
          page="bank"
          canUpload
          hint={t("office.smart_drop.hint_bank")}
          process={processDrop}
        />
      ) : null}
      <EngagementNextWork engagement={engagement} />
      <TabStrip aria-label={t("office.bank.view_label")}>
        {VIEWS.filter(
          // İşletme defteri / serbest meslek (#780): hesap kodu ve Luca yok.
          (v) => !singleEntry || (v !== "posting" && v !== "luca"),
        ).map((v) => (
          <TabStripItem
            key={v}
            selected={view === v}
            onClick={() =>
              listState.setParams({ view: v === "movements" ? null : v })
            }
          >
            {t(`office.bank.view_${v}`)}
          </TabStripItem>
        ))}
      </TabStrip>
    </>
  );

  if (view !== "movements") {
    return (
      <div className="space-y-5">
        {header}
        <BankBoundary resetKeys={[view, period]}>
          {singleEntry && (view === "posting" || view === "luca") ? (
            <p
              className="text-text-2 bg-surface border-line rounded-xl border p-4 text-sm"
              data-testid="bank-single-entry-note"
            >
              {t("office.bookkeeping.bank_note")}
            </p>
          ) : view === "posting" ? (
            <BankPostingPanel engagement={engagement} period={period} />
          ) : view === "difference" ? (
            <BankLedgerDifferencePanel
              engagement={engagement}
              period={period ?? ""}
            />
          ) : view === "luca" ? (
            <LucaBankExportPanel engagement={engagement} period={period} />
          ) : (
            <BankAliasPanel engagement={engagement} />
          )}
        </BankBoundary>
      </div>
    );
  }

  return (
    <div className="space-y-5">
      {header}

      {/* Hesap şeridi (#53 denetim): yılın ayları, kapanış, bakiye kontrolü;
          karta tıklamak listeyi o hesaba süzer. */}
      <BankBoundary resetKeys={[year]}>
        <BankAccountCards
          engagement={engagement}
          year={year}
          selected={cashBox}
          onSelect={(b) => listState.setParams({ box: b })}
        />
      </BankBoundary>

      <BankBoundary
        resetKeys={[view, period, match, offset, q, dir, cashBox, from, to]}
      >
        {/* Giriş / çıkış para birimine göre (#35 denetim): USD ya da EUR
            TL toplamına eklenmez. */}
        <div className="grid gap-3 sm:grid-cols-3">
          {[
            {
              key: "in",
              label: t("office.bank.in_total"),
              value: (c: CurrencyTotal) => c.in_total,
              icon: ArrowDownLeft,
              box: "bg-ok-tint text-ok",
            },
            {
              key: "out",
              label: t("office.bank.out_total"),
              value: (c: CurrencyTotal) => c.out_total,
              icon: ArrowUpRight,
              box: "bg-surface-3 text-text-2",
            },
          ].map((c) => (
            <div
              key={c.key}
              className="bg-surface border-line flex items-center gap-3.5 rounded-xl border p-4"
              data-testid={`bank-total-${c.key}`}
            >
              <span
                aria-hidden
                className={cn(
                  "flex size-10 shrink-0 items-center justify-center rounded-lg",
                  c.box,
                )}
              >
                <c.icon className="size-5" />
              </span>
              <span className="flex min-w-0 flex-col">
                {totals.length === 0 ? (
                  <span className="font-display text-xl font-bold">–</span>
                ) : (
                  totals.map((x, i) => (
                    <span
                      key={x.currency || "all"}
                      className={cn(
                        "font-display truncate font-bold tabular-nums",
                        i === 0 ? "text-xl" : "text-text-2 text-sm",
                      )}
                    >
                      {x.currency ? (
                        <Money value={c.value(x)} currency={x.currency} />
                      ) : (
                        <span className="figure">
                          {formatAmount(c.value(x))}
                        </span>
                      )}
                    </span>
                  ))
                )}
                <span className="text-text-2 text-sm">{c.label}</span>
              </span>
            </div>
          ))}
          <div className="bg-surface border-line flex items-center gap-3.5 rounded-xl border p-4">
            <span
              aria-hidden
              className="bg-warn-tint text-warn flex size-10 shrink-0 items-center justify-center rounded-lg"
            >
              <Link2Off className="size-5" />
            </span>
            <span className="flex min-w-0 flex-col">
              <span className="font-display truncate text-xl font-bold tabular-nums">
                {sum ? sum.unmatched - sum.unmatched_booked : "–"}
              </span>
              <span className="text-text-2 text-sm">
                {t("office.bank.unmatched_count")}
              </span>
            </span>
          </div>
        </div>

        {/* Arama ve süzgeçler (#52 denetim): sunucuda; adreste durur. */}
        <div
          role="search"
          aria-label={t("office.bank.search.label")}
          className="flex flex-wrap items-end gap-2"
          data-testid="bank-movement-filters"
        >
          <div className="relative w-full sm:w-72">
            <Search
              className="text-text-3 pointer-events-none absolute start-2.5 top-1/2 size-4 -translate-y-1/2"
              aria-hidden
            />
            <Input
              type="search"
              className="ps-8"
              value={listState.globalFilter}
              maxLength={100}
              aria-label={t("office.bank.search.label")}
              placeholder={t("office.bank.search.placeholder")}
              onChange={(e) => listState.onGlobalFilterChange(e.target.value)}
            />
          </div>
          <SelectField
            size="sm"
            aria-label={t("office.bank.search.account")}
            value={cashBox ?? ""}
            onValueChange={(v) => listState.setParams({ box: v || null })}
            options={[
              { value: "", label: t("office.bank.search.all_accounts") },
              ...(cards.data?.items ?? []).map((b) => ({
                value: b.cash_box_uuid,
                label: `${b.cash_box_name || maskIban(b.iban)} · ${b.currency}`,
              })),
            ]}
          />
          <SelectField
            size="sm"
            aria-label={t("office.bank.search.direction")}
            value={dir}
            onValueChange={(v) =>
              listState.setParams({ dir: v === "all" ? null : v })
            }
            options={(["all", "in", "out"] as const).map((d) => ({
              value: d,
              label: t(`office.bank.search.direction_${d}`),
            }))}
          />
          <div className="flex items-center gap-1">
            <Label htmlFor="bank-date-from" className="sr-only">
              {t("office.bank.search.from")}
            </Label>
            <DatePicker
              id="bank-date-from"
              className="w-36"
              value={from ?? ""}
              placeholder={t("office.bank.search.from")}
              onChange={(v) => listState.setParams({ from: v || null })}
            />
            <span aria-hidden className="text-text-3">
              –
            </span>
            <Label htmlFor="bank-date-to" className="sr-only">
              {t("office.bank.search.to")}
            </Label>
            <DatePicker
              id="bank-date-to"
              className="w-36"
              value={to ?? ""}
              placeholder={t("office.bank.search.to")}
              onChange={(v) => listState.setParams({ to: v || null })}
            />
          </div>
          <SelectField
            size="sm"
            aria-label={t("office.bank.search.sort")}
            value={sort}
            onValueChange={(v) =>
              listState.setParams({ sort: v === "date_desc" ? null : v })
            }
            options={SORTS.map((x) => ({
              value: x,
              label: t(`office.bank.search.sort_${x}`),
            }))}
          />
          {filtered ? (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                listState.onGlobalFilterChange("");
                listState.setParams({
                  q: null,
                  dir: null,
                  box: null,
                  from: null,
                  to: null,
                });
              }}
            >
              <X className="size-4" aria-hidden />
              {t("office.bank.search.clear")}
            </Button>
          ) : null}
        </div>

        <div
          role="group"
          aria-label={t("office.bank.filter_label")}
          className="flex flex-wrap gap-2"
        >
          {filters.map((f) => (
            <FilterChip
              key={f.key}
              pressed={match === f.key}
              onPressedChange={() => setMatch(f.key)}
            >
              {f.label}
              {f.count !== undefined ? (
                <span className="ms-1.5 tabular-nums">{f.count}</span>
              ) : null}
            </FilterChip>
          ))}
        </div>

        <EntityTable<BankRow>
          columns={columns}
          data={items}
          getRowId={(x) => x.uuid}
          onRowClick={
            scope
              ? (x) =>
                  router.push(focusHref("bank_transaction", x.uuid), {
                    scroll: false,
                  })
              : undefined
          }
          isLoading={list.isLoading}
          isError={list.isError}
          errorTitle={t("office.api.load_error")}
          errorDescription={list.error?.message}
          onRetry={() => void list.refetch()}
          emptyTitle={
            filtered
              ? t("office.bank.search.empty_title")
              : t("office.bank.empty_title")
          }
          emptyDescription={
            filtered ? t("office.bank.search.empty") : t("office.bank.empty")
          }
          state={listState.tableState}
          rowCount={total}
          pageSizeOptions={[25, 50, 100]}
          // Arama, süzgeç ve sıralama yukarıdaki çubukta (sunucuda); tablo
          // yalnız sayfalar.
          features={{
            sorting: false,
            globalFilter: false,
            columnFilters: false,
            rowSelection: false,
            facetedFilters: false,
            viewMode: false,
            persistKey: "office.bank.table",
          }}
        />
      </BankBoundary>
    </div>
  );
}
