"use client";

import { Check, ChevronsUpDown } from "lucide-react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useMemo, useState } from "react";

import { Button } from "@/components/ui/button";
import {
  Command,
  CommandEmpty,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import { useEngagementDirectory } from "../hooks/use-engagement-directory";
import { useEngagementOptions } from "../hooks/use-office-invoices";
import {
  engagementLabel,
  pickEngagement,
  sortEngagementOptions,
  type EngagementOption,
} from "../lib/engagement-options";

/** URL parameter holding the selected engagement (taxpayer) uuid. */
export const ENGAGEMENT_PARAM = "taxpayer";

/**
 * The selected engagement of the office's active ones. It lives in the URL
 * (?taxpayer=<engagement uuid>) so links keep it; without one the first of
 * the picker's (alphabetical) list is shown. The default is chosen while
 * rendering and is not written to the address: no extra navigation and no
 * re-render after the list loads.
 */
export function useSelectedEngagement(
  slug: string,
  /** Mükellef bağlamında sabit mükellef: URL'ye yazılmaz (#468). */
  fixed?: string | null,
  /**
   * Adreste seçim yokken ilk mükellef yerine açılacak olan (#780: ilk
   * açılış boş ekran olmasın).
   */
  preferred?: { engagement: string | null; waiting: boolean },
) {
  const params = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();
  // Sabit mükellefte liste istenmez; ad ofis dizininden (ortak sorgu).
  const { options, isLoading, isError } = useEngagementOptions(slug, !fixed);
  const directory = useEngagementDirectory(!!fixed);
  const sorted = useMemo(() => sortEngagementOptions(options), [options]);
  const known = fixed ? directory.entries.get(fixed) : undefined;
  const selected: EngagementOption | null = fixed
    ? {
        engagement: fixed,
        title: known?.title ?? "",
        taxId: known?.taxId ?? "",
      }
    : pickEngagement(
        sorted,
        params.get(ENGAGEMENT_PARAM) ?? "",
        preferred?.engagement,
      );

  const select = (engagement: string) => {
    const next = new URLSearchParams(params);
    next.set(ENGAGEMENT_PARAM, engagement);
    // Mükellef değişince liste sayfası başa döner (#381).
    next.delete("page");
    next.delete("offset");
    router.replace(`${pathname}?${next.toString()}`, { scroll: false });
  };

  // Varsayılan adrese de yazılır (bağlantı aynı mükellefi açsın), ama
  // gezinme olmadan: tarayıcı geçmişi yerinde güncellenir, sayfa yeniden
  // istenmez ve ekrandaki seçim zaten aynıdır.
  const wanted = params.get(ENGAGEMENT_PARAM);
  const fallback =
    !fixed && !wanted && !preferred?.waiting ? selected?.engagement : undefined;
  useEffect(() => {
    if (!fallback) return;
    const url = new URL(window.location.href);
    if (url.searchParams.get(ENGAGEMENT_PARAM)) return;
    url.searchParams.set(ENGAGEMENT_PARAM, fallback);
    window.history.replaceState(window.history.state, "", url);
  }, [fallback]);

  return { options: sorted, selected, select, isLoading, isError };
}

/**
 * Mükellef seçici (#573): unvan ya da VKN ile aranır; seçili mükellef
 * düğmede açıkça yazar. Seçim adreste (?taxpayer=) tutulur.
 */
export function EngagementPicker({
  options,
  selected,
  onSelect,
  className,
  ariaLabel,
}: {
  options: EngagementOption[];
  selected: EngagementOption | null;
  onSelect: (engagement: string) => void;
  /** Düğmenin genişliği (ör. mükellef başlığındaki geçişte dar). */
  className?: string;
  /**
   * Erişilebilir ad; verilmezse "Mükellef: …". Mükellef başlığındaki geçiş
   * kendi adını verir: sayfanın mükellef seçicisiyle karışmasın.
   */
  ariaLabel?: string;
}) {
  const { t } = useLocale();
  const [open, setOpen] = useState(false);
  const label = engagementLabel;
  const sorted = useMemo(() => sortEngagementOptions(options), [options]);
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          variant="outline"
          role="combobox"
          aria-expanded={open}
          aria-label={
            ariaLabel ??
            `${t("office.col_taxpayer")}: ${selected ? label(selected) : ""}`
          }
          className={cn(
            "h-9 max-w-full min-w-64 justify-between gap-2 font-normal",
            className,
          )}
        >
          <span className="flex min-w-0 items-baseline gap-2">
            <span className="text-muted-foreground shrink-0 text-xs">
              {t("office.col_taxpayer")}
            </span>
            <span className="truncate font-medium">
              {selected ? label(selected) : t("office.picker.choose")}
            </span>
            {selected?.taxId && selected.title ? (
              <span className="text-muted-foreground shrink-0 font-mono text-xs">
                {selected.taxId}
              </span>
            ) : null}
          </span>
          <ChevronsUpDown className="size-4 shrink-0 opacity-50" aria-hidden />
        </Button>
      </PopoverTrigger>
      <PopoverContent className="w-80 p-0" align="start">
        <Command
          filter={(value, search) => {
            const o = options.find((x) => x.engagement === value);
            if (!o) return 0;
            const q = search.toLocaleLowerCase("tr").trim();
            return o.title.toLocaleLowerCase("tr").includes(q) ||
              o.taxId.includes(q)
              ? 1
              : 0;
          }}
        >
          <CommandInput placeholder={t("office.picker.search")} />
          <CommandList>
            <CommandEmpty>{t("office.picker.empty")}</CommandEmpty>
            {sorted.map((o) => (
              <CommandItem
                key={o.engagement}
                value={o.engagement}
                onSelect={() => {
                  onSelect(o.engagement);
                  setOpen(false);
                }}
              >
                <Check
                  className={cn(
                    "size-4",
                    o.engagement === selected?.engagement
                      ? "opacity-100"
                      : "opacity-0",
                  )}
                  aria-hidden
                />
                <span className="min-w-0 flex-1 truncate">{label(o)}</span>
                {o.title && o.taxId ? (
                  <span className="text-muted-foreground font-mono text-xs">
                    {o.taxId}
                  </span>
                ) : null}
              </CommandItem>
            ))}
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  );
}
