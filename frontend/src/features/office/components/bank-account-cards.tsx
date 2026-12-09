"use client";

import { useQuery } from "@tanstack/react-query";
import { CheckCircle2, CircleAlert, CircleDashed } from "lucide-react";

import { formatCellDate } from "@/components/tables/cell-format";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import { balanceState, maskIban, monthsOfYear } from "../lib/bank-statement";
import { monthName, periodLabel } from "../period";
import {
  bankPostingService,
  type BankAccountCard,
} from "../services/bank-posting.service";
import { Money } from "./office-ui";

/** Hesap kartlarının sorgu anahtarı (yükleme ve geri alma tazeler). */
export const bankAccountCardsKey = (
  slug: string,
  engagement: string,
  year: string,
) => ["tenant", slug.toLowerCase(), "bank-account-cards", engagement, year];

/**
 * Banka ekranının üstündeki hesap şeridi (#53 denetim): her hesabın adı,
 * maskeli IBAN'ı, para birimi, son hareket tarihi, seçili yılda hareketi
 * olan aylar, kapanış bakiyesi ve bakiye kontrolü (açılış + giriş − çıkış
 * = kapanış; yeşil tutuyor, kırmızı fark). Karta tıklamak listeyi o hesaba
 * süzer; yeniden tıklamak süzgeci kaldırır.
 */
export function BankAccountCards({
  engagement,
  year,
  selected,
  onSelect,
}: {
  engagement: string;
  year: string;
  selected?: string;
  onSelect: (cashBox: string | null) => void;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const q = useQuery({
    queryKey: bankAccountCardsKey(slug, engagement, year),
    queryFn: () => bankPostingService.accountCards(slug, engagement, year),
  });
  if (q.isLoading) return <Skeleton className="h-28 w-full" />;
  const items = q.data?.items ?? [];
  // Hata ya da hesap yok: şerit gizlenir (liste ve yükleme çalışır).
  if (q.isError || items.length === 0) return null;
  return (
    <section
      aria-label={t("office.bank.cards.label", { year })}
      data-testid="bank-account-cards"
      className="flex gap-3 overflow-x-auto pb-1"
    >
      {items.map((c) => (
        <AccountCard
          key={c.cash_box_uuid}
          card={c}
          year={year}
          pressed={selected === c.cash_box_uuid}
          onToggle={() =>
            onSelect(selected === c.cash_box_uuid ? null : c.cash_box_uuid)
          }
        />
      ))}
    </section>
  );
}

function AccountCard({
  card: c,
  year,
  pressed,
  onToggle,
}: {
  card: BankAccountCard;
  year: string;
  pressed: boolean;
  onToggle: () => void;
}) {
  const { t, locale } = useLocale();
  const state = balanceState(c);
  const covered = new Set(c.months ?? []);
  const months = monthsOfYear(year);
  return (
    <Button
      variant="ghost"
      aria-pressed={pressed}
      onClick={onToggle}
      data-testid="bank-account-card"
      className={cn(
        "bg-surface border-line hover:border-line-strong hover:bg-surface h-auto w-72 shrink-0 flex-col items-stretch gap-2 rounded-xl border p-3 text-start font-normal whitespace-normal transition-colors",
        pressed && "border-brand ring-brand/30 ring-2",
        !c.active && "opacity-75",
      )}
    >
      <span className="flex items-baseline justify-between gap-2">
        <span className="min-w-0 truncate text-sm font-semibold">
          {c.cash_box_name || maskIban(c.iban)}
        </span>
        <span className="text-text-2 shrink-0 text-xs font-medium">
          {c.currency}
        </span>
      </span>
      <span className="text-text-3 figure -mt-1.5 truncate text-xs">
        {[
          c.bank_id ? t(`office.bank.banks.${c.bank_id}`) : "",
          maskIban(c.iban),
        ]
          .filter(Boolean)
          .join(" · ") || "—"}
      </span>

      <span className="flex items-baseline justify-between gap-2">
        <span className="text-text-3 text-xs">
          {t("office.bank.cards.closing")}
        </span>
        <span className="font-display text-base font-bold tabular-nums">
          {c.closing ? <Money value={c.closing} currency={c.currency} /> : "—"}
        </span>
      </span>

      {/* Yılın on iki ayı: hareketi olan ay dolu. */}
      <span className="flex flex-col gap-1">
        <span
          className="grid grid-cols-12 gap-0.5"
          role="img"
          aria-label={t("office.bank.cards.months_label", {
            count: covered.size,
            year,
          })}
        >
          {months.map((m) => (
            <span
              key={m}
              title={`${periodLabel(m, locale)}: ${t(
                covered.has(m)
                  ? "office.bank.cards.month_loaded"
                  : "office.bank.cards.month_empty",
              )}`}
              className={cn(
                "h-1.5 rounded-full",
                covered.has(m) ? "bg-brand" : "bg-surface-3",
              )}
            />
          ))}
        </span>
        <span className="text-text-3 flex justify-between text-[10px] uppercase">
          <span>{monthName(months[0], locale).slice(0, 3)}</span>
          <span>{monthName(months[11], locale).slice(0, 3)}</span>
        </span>
      </span>

      <span className="flex items-center justify-between gap-2 text-xs">
        <span className="text-text-3">
          {c.last_movement_date
            ? t("office.bank.cards.last", {
                date: formatCellDate(c.last_movement_date, locale),
              })
            : t("office.bank.cards.no_movement")}
        </span>
        <BalanceBadge card={c} state={state} />
      </span>
    </Button>
  );
}

function BalanceBadge({
  card: c,
  state,
}: {
  card: BankAccountCard;
  state: ReturnType<typeof balanceState>;
}) {
  const { t } = useLocale();
  if (state === "none") return null;
  const tone =
    state === "ok"
      ? "bg-ok-tint text-ok"
      : state === "diff"
        ? "bg-danger-tint text-danger"
        : "bg-surface-3 text-text-2";
  const Icon =
    state === "ok"
      ? CheckCircle2
      : state === "diff"
        ? CircleAlert
        : CircleDashed;
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1 rounded-full px-2 py-0.5 font-medium whitespace-nowrap",
        tone,
      )}
      data-testid="bank-account-balance"
      data-state={state}
      title={
        c.opening && c.expected_closing
          ? t("office.bank.cards.check_title", {
              opening: c.opening,
              in: c.in_total,
              out: c.out_total,
              expected: c.expected_closing,
              closing: c.closing ?? "—",
            })
          : undefined
      }
    >
      <Icon className="size-3.5" aria-hidden />
      {state === "diff" ? (
        <>
          {t("office.bank.cards.diff")}{" "}
          <Money value={c.difference ?? "0"} currency={c.currency} />
        </>
      ) : (
        t(`office.bank.cards.${state}`)
      )}
    </span>
  );
}
