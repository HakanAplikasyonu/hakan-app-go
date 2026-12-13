"use client";

import { useQueries } from "@tanstack/react-query";
import { useDeferredValue, useState, type KeyboardEvent } from "react";

import { Loading } from "@/components/common/loading";
import { Button } from "@/components/ui/button";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Popover,
  PopoverAnchor,
  PopoverContent,
} from "@/components/ui/popover";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import { ACCOUNT_CODE_RE, useAccountPlanAccounts } from "../hooks/use-review";
import type { PreviewKind } from "../lib/luca-preview";
import {
  QUICK_PREFIXES,
  quickGroups,
  recentCodes,
  rememberCode,
  type QuickAccount,
} from "../lib/quick-codes";
import { reviewKeys, reviewService } from "../services/review.service";
import { Figure } from "./office-ui";

const DATE_FIELDS = new Set(["date"]);
const AMOUNT_FIELDS = new Set(["total", "tax", "cash_amount", "card_amount"]);

/**
 * Fiş alanı düzeltme (#569): belgede yazan doğru değer yazılır; sunucu
 * tarih ve tutarı Türkçe biçimden çevirir, geçersizse nedenini söyler.
 */
export function ValueEditor({
  field,
  initial,
  open,
  onOpenChange,
  onSave,
  children,
}: {
  field: string;
  initial: string;
  open: boolean;
  onOpenChange: (v: boolean) => void;
  onSave: (value: string) => void;
  children: React.ReactNode;
}) {
  const { t } = useLocale();
  const [value, setValue] = useState(initial);
  const [error, setError] = useState(false);
  const hint = DATE_FIELDS.has(field)
    ? t("office.review.value_hint_date")
    : AMOUNT_FIELDS.has(field)
      ? t("office.review.value_hint_amount")
      : t("office.review.value_hint_text");
  return (
    <Popover
      open={open}
      onOpenChange={(v) => {
        if (v) {
          setValue(initial);
          setError(false);
        }
        onOpenChange(v);
      }}
    >
      <PopoverAnchor asChild>{children}</PopoverAnchor>
      <PopoverContent className="w-80" align="start">
        <form
          className="flex flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            const v = value.trim();
            if (!v) {
              setError(true);
              return;
            }
            onSave(v);
          }}
        >
          <Label htmlFor="review-value-input">
            {t("office.review.value_label")}
          </Label>
          <Input
            id="review-value-input"
            autoFocus
            value={value}
            onChange={(e) => {
              setValue(e.target.value);
              setError(false);
            }}
            aria-invalid={error || undefined}
            aria-describedby="review-value-hint"
          />
          <p
            id="review-value-hint"
            className={cn(
              "text-xs",
              error ? "text-danger" : "text-muted-foreground",
            )}
          >
            {error ? t("office.review.value_required") : hint}
          </p>
          <div className="flex justify-end gap-2">
            <Button
              type="button"
              variant="ghost"
              onClick={() => onOpenChange(false)}
            >
              {t("office.review.value_cancel")}
            </Button>
            <Button type="submit">{t("office.review.value_save")}</Button>
          </div>
        </form>
      </PopoverContent>
    </Popover>
  );
}

/** Kaydın türüne uyan hesaplar (hazır liste; seçici açıkken istenir). */
function useQuickAccounts(
  engagement: string | undefined,
  kind: PreviewKind | undefined,
  enabled: boolean,
) {
  const { slug } = useTenant();
  const prefixes = kind ? QUICK_PREFIXES[kind] : [];
  const results = useQueries({
    queries: prefixes.map((p) => ({
      queryKey: [...reviewKeys.accounts(slug, engagement ?? "", p), "quick"],
      queryFn: () => reviewService.accounts(slug, engagement ?? "", p, 500),
      enabled: enabled && !!engagement,
      staleTime: 5 * 60_000,
      retry: false,
    })),
  });
  const accounts: QuickAccount[] = results.flatMap((r) => r.data?.items ?? []);
  return {
    groups: quickGroups(accounts, prefixes),
    names: new Map(accounts.map((a) => [a.code, a.name])),
    loading: results.some((r) => r.isLoading),
  };
}

/**
 * Hesap kodu seçici: mükellefin etkin hesap planında kod ya da adla arar;
 * plan yoksa ya da okunamıyorsa kod elle yazılır. Önerilen kod listede
 * işaretlidir; alt hesabı olan grup hesapları soluk ve "grup" yazılıdır.
 * Kaydın türü verilirse aramadan önce hazır liste gelir (#1167 UX):
 * önerilen kod, bu mükellefte son kullanılanlar ve türün hesapları ana
 * hesaba göre gruplu; tek tıkla seçilir. Tab vurgulanan kodu seçip
 * sıradakine geçer (`onTab`).
 */
export function CodePicker({
  engagement,
  current,
  open,
  onOpenChange,
  onPick,
  footer,
  initialQuery,
  kind,
  onTab,
  children,
}: {
  engagement?: string;
  /** Önerilen kod (listede işaretlenir). */
  current?: string;
  open: boolean;
  onOpenChange: (v: boolean) => void;
  onPick: (code: string, name?: string) => void;
  /** Listenin altında (ör. "bu karşı taraf için kural yap"). */
  footer?: React.ReactNode;
  /** Açılınca arama kutusunda (tabloda yazılan ilk harf). */
  initialQuery?: string;
  /** Kaydın türü: aramadan önce türün hazır hesap listesi. */
  kind?: PreviewKind;
  /** Tab: vurgulanan kod seçilir, ardından bu çağrılır (sıradaki kayıt). */
  onTab?: () => void;
  children: React.ReactNode;
}) {
  const { t } = useLocale();
  const [q, setQ] = useState(initialQuery ?? "");
  // Dışarıdan açılınca (tablo hücresi) arama kutusu baştan başlar.
  const [wasOpen, setWasOpen] = useState(open);
  if (open !== wasOpen) {
    setWasOpen(open);
    if (open) setQ(initialQuery ?? "");
  }
  const search = useDeferredValue(q.trim());
  const accounts = useAccountPlanAccounts(engagement, search, open);
  const items = accounts.data?.items ?? [];
  const planMissing =
    accounts.isError || (accounts.isSuccess && !search && items.length === 0);
  const typed = q.trim();
  const custom =
    ACCOUNT_CODE_RE.test(typed) && !items.some((a) => a.code === typed);
  // Hazır liste: arama boşken (türü verilmişse).
  const quickOn = !!kind && !typed;
  const quick = useQuickAccounts(engagement, kind, open && !!kind);
  const [recent, setRecent] = useState(() => recentCodes(engagement));
  const [recentOpen, setRecentOpen] = useState(open);
  if (open !== recentOpen) {
    setRecentOpen(open);
    if (open) setRecent(recentCodes(engagement));
  }
  const pick = (code: string, name?: string) => {
    rememberCode(engagement, code, name ?? quick.names.get(code) ?? "");
    onPick(code, name);
  };
  // Hazır listenin öğeleri: değer → kod (Tab ve Enter aynı öğeyi seçer).
  const quickItems: { value: string; code: string; name: string }[] = [];
  if (quickOn) {
    if (current)
      quickItems.push({
        value: `s:${current}`,
        code: current,
        name: quick.names.get(current) ?? "",
      });
    for (const r of recent)
      if (r.code !== current)
        quickItems.push({ value: `r:${r.code}`, code: r.code, name: r.name });
    for (const g of quick.groups)
      for (const a of g.items)
        quickItems.push({ value: `q:${a.code}`, code: a.code, name: a.name });
  }
  // Arama sunucudan sonradan gelir; o arada önceki sonuçlar görünür
  // (keepPreviousData). Enter yazılan kodu işlesin (#397): tam eşleşen hesap
  // en üstte (cmdk yazınca ilk öğeyi seçer), liste her değiştiğinde de ilk
  // öğe yeniden seçilir; yoksa eski seçim yeni listede kalmaz, Enter boşa
  // düşer ya da eski listenin ilk hesabını ("100 KASA") işler.
  const exact = items.find((a) => a.code === typed);
  const shown = exact ? [exact, ...items.filter((a) => a !== exact)] : items;
  const first = quickOn
    ? (quickItems[0]?.value ?? "")
    : custom
      ? `custom-${typed}`
      : (shown[0]?.code ?? "");
  const listKey = quickOn
    ? `quick|${quickItems.map((x) => x.value).join(",")}`
    : `${first}|${shown.map((a) => a.code).join(",")}`;
  const [selected, setSelected] = useState(first);
  const [shownKey, setShownKey] = useState(listKey);
  if (listKey !== shownKey) {
    setShownKey(listKey);
    setSelected(first);
  }
  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key !== "Tab" || e.shiftKey || !onTab) return;
    e.preventDefault();
    const q = quickItems.find((x) => x.value === selected);
    if (q) pick(q.code, q.name || undefined);
    else if (selected === `custom-${typed}` && custom) pick(typed);
    else {
      const a = shown.find((x) => x.code === selected);
      if (!a) return;
      pick(a.code, a.name);
    }
    onTab();
  };
  const quickRow = (x: { value: string; code: string; name: string }) => (
    <CommandItem
      key={x.value}
      value={x.value}
      onSelect={() => pick(x.code, x.name || undefined)}
      data-testid="code-picker-quick-item"
      data-code={x.code}
    >
      <Figure className="w-28 shrink-0 font-semibold">{x.code}</Figure>
      <span className="min-w-0 flex-1 truncate">{x.name}</span>
      {x.code === current ? (
        <span className="text-brand-text shrink-0 text-xs">
          {t("office.review.picker_proposed")}
        </span>
      ) : null}
    </CommandItem>
  );
  return (
    <Popover
      open={open}
      onOpenChange={(v) => {
        if (v) setQ("");
        onOpenChange(v);
      }}
    >
      <PopoverAnchor asChild>{children}</PopoverAnchor>
      <PopoverContent
        className="w-[28rem] max-w-[calc(100vw-2rem)] p-0"
        align="start"
      >
        <Command
          shouldFilter={false}
          value={selected}
          onValueChange={setSelected}
          onKeyDown={onKeyDown}
          data-testid="code-picker"
        >
          <CommandInput
            value={q}
            onValueChange={setQ}
            placeholder={t("office.studio.code_search")}
          />
          <CommandList className="max-h-80">
            {quickOn ? (
              <>
                {current ? (
                  <CommandGroup heading={t("office.code_picker.suggested")}>
                    {quickItems
                      .filter((x) => x.value.startsWith("s:"))
                      .map(quickRow)}
                  </CommandGroup>
                ) : null}
                {quickItems.some((x) => x.value.startsWith("r:")) ? (
                  <CommandGroup heading={t("office.code_picker.recent")}>
                    {quickItems
                      .filter((x) => x.value.startsWith("r:"))
                      .map(quickRow)}
                  </CommandGroup>
                ) : null}
                {quick.groups.map((g) => (
                  <CommandGroup
                    key={g.main}
                    heading={g.title ? `${g.main} ${g.title}` : g.main}
                    data-testid="code-picker-group"
                    data-main={g.main}
                  >
                    {g.items.map((a) =>
                      quickRow({
                        value: `q:${a.code}`,
                        code: a.code,
                        name: a.name,
                      }),
                    )}
                  </CommandGroup>
                ))}
                {quick.loading && !quick.groups.length ? (
                  <Loading className="py-3" label={t("common.loading")} />
                ) : null}
                {!quick.loading && !quickItems.length ? (
                  <p className="text-muted-foreground px-3 py-2 text-xs">
                    {planMissing
                      ? t("office.review_api.plan_missing")
                      : t("office.code_picker.type_to_search")}
                  </p>
                ) : null}
              </>
            ) : null}
            {quickOn ? null : planMissing ? (
              <p className="text-muted-foreground px-3 py-2 text-xs">
                {t("office.review_api.plan_missing")}
              </p>
            ) : null}
            {!quickOn && accounts.isFetching && !items.length ? (
              <Loading className="py-3" label={t("common.loading")} />
            ) : null}
            {!quickOn && !custom && !accounts.isFetching ? (
              <CommandEmpty>{t("office.studio.code_empty")}</CommandEmpty>
            ) : null}
            {!quickOn && custom ? (
              <CommandGroup heading={t("office.studio.code_custom")}>
                <CommandItem
                  value={`custom-${typed}`}
                  onSelect={() => pick(typed)}
                >
                  <Figure className="font-semibold">{typed}</Figure>
                </CommandItem>
              </CommandGroup>
            ) : null}
            {!quickOn && items.length ? (
              <CommandGroup heading={t("office.review_api.plan_accounts")}>
                {shown.map((a) => (
                  <CommandItem
                    key={a.code}
                    value={a.code}
                    onSelect={() => pick(a.code, a.name)}
                    className={cn(!a.is_leaf && "opacity-60")}
                  >
                    <Figure className="w-28 shrink-0 font-semibold">
                      {a.code}
                    </Figure>
                    <span className="min-w-0 flex-1 truncate">{a.name}</span>
                    {a.code === current ? (
                      <span className="text-brand-text shrink-0 text-xs">
                        {t("office.review.picker_proposed")}
                      </span>
                    ) : !a.is_leaf ? (
                      <span className="text-muted-foreground shrink-0 text-xs">
                        {t("office.review.picker_group")}
                      </span>
                    ) : null}
                  </CommandItem>
                ))}
              </CommandGroup>
            ) : null}
          </CommandList>
        </Command>
        {footer ? <div className="border-t p-3">{footer}</div> : null}
      </PopoverContent>
    </Popover>
  );
}
