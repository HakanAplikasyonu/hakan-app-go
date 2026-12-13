"use client";

import { ArrowLeft, ChevronDown, X } from "lucide-react";
import Link, { useLinkStatus } from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import {
  Fragment,
  memo,
  Suspense,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
  useTransition,
  type KeyboardEvent,
  type ReactNode,
} from "react";

import { Button } from "@/components/ui/button";
import { Hint } from "@/components/ui/hint";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import { ErrorState } from "@/components/common/error-state";
import { TacRozeti, type TacDurumu } from "@/components/hakan";
import { Skeleton } from "@/components/ui/skeleton";
import { Permission } from "@/config/permissions";
import { routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";
import { useAuth } from "@/providers/auth-provider";
import { usePermission } from "@/providers/permission-provider";

import { ENGAGEMENT_MONTHS } from "../lib/ledger-type";
import { visibleTabs } from "../lib/visible-tabs";

import { EngagementScopeProvider } from "../engagement-scope";

import { ChangeRequestsPanel } from "./change-requests-panel";
import { EngagementSwitcher } from "./engagement-switcher";
import { LedgerBadge, useLedgerType } from "./ledger-type";
import { useEngagementMatrix } from "../hooks/use-office-data";
import { useForeignServiceKinds } from "../hooks/use-foreign-invoices";
import { tabState } from "../lib/engagement-nav";
import {
  matchesTab,
  neighborAfterClose,
  normalizePinned,
  pinnedTabsKey,
  pinTab,
  readPinned,
  tabId,
  unpinTab,
  writePinned,
} from "../lib/pinned-tabs";
import { taxReturnBackHref } from "../lib/related-href";
import {
  EffortPrivacyNote,
  EffortTimer,
  useEffortHeartbeat,
} from "./effort-timer";
import { FocusedRecord } from "./related-records";
import { LatePeriodNote } from "./late-documents";
import { LockedPeriodNote } from "./locked-period-note";
import { ReadyPeriodNote } from "./ready-period-note";
import { ALL_PERIODS, dayLabel, periodLabel, useOfficePeriod } from "../period";
import type { PeriodMatrixRow } from "../services/periods.service";

type Cell = PeriodMatrixRow["cells"][number];
/** Dönem şeridindeki ay sayısı (genel bakışla aynı sorgu, önbellekten). */
export { ENGAGEMENT_MONTHS };

/** Dönemde işlenmemiş kayıt sayısı (#575). */
export function pendingTotal(cell: Cell): number {
  const p = cell.pending;
  return p ? p.bank_transactions + p.expenses + p.retail_sales : 0;
}

/** Dönem hücresi → taç ve etiket (veri · onay · aktarım). */
export function periodCrown(cell: Cell): {
  durum: TacDurumu;
  key: string;
} {
  if (cell.locked) return { durum: "aktarildi", key: "locked" };
  if (cell.open_blockers > 0) return { durum: "sorun", key: "blocked" };
  // İşlenmemiş banka hareketi, fiş ya da Z raporu varsa hazır değil (#575).
  if (pendingTotal(cell) > 0) return { durum: "yuklendi", key: "pending" };
  // Dönemde hiç veri yok (#34 denetim): "Beyana hazır" değil, "Veri yok".
  if (cell.has_data === false && cell.open_change_requests === 0)
    return { durum: "bekleniyor", key: "no_data" };
  if (cell.ready) return { durum: "onaylandi", key: "ready" };
  if (cell.open_change_requests > 0)
    return { durum: "yuklendi", key: "changes" };
  return { durum: "bekleniyor", key: "open" };
}

function initials(title: string) {
  const parts = title
    .replace(/[^\p{L}\p{N}\s]/gu, " ")
    .trim()
    .split(/\s+/)
    .filter(Boolean);
  return ((parts[0]?.[0] ?? "") + (parts[1]?.[0] ?? "")).toLocaleUpperCase(
    "tr-TR",
  );
}

/** Dönem kapalı: kilitli ya da bir beyanı verilmiş (#780 C). */
function isClosed(cell: Cell | undefined): boolean {
  if (!cell) return false;
  return cell.locked || cell.returns.some((r) => r.status === "filed");
}

/**
 * `more`: günlük işte seyrek açılan sekme; çubukta "Diğer" altında durur
 * (açıksa çubukta da görünür).
 */
type EngagementTab = {
  href: string;
  label: string;
  exact?: boolean;
  more?: boolean;
};

/** Mükellef ayrıntısının sekmeleri (tuval OfisMukellefler). */
export function useEngagementTabs(engagement: string): EngagementTab[] {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  // İşletme defteri / serbest meslek (#780): mizan ve fiş yerine işletme
  // hesabı.
  const { singleEntry } = useLedgerType(engagement);
  // Ofis "Yabancı hizmet faturaları" bölümünü kapattıysa sekme gizlenir.
  const foreignKinds = useForeignServiceKinds(
    can(Permission.TenantTaxReturnsRead),
  );
  const foreignOn = foreignKinds.data?.enabled === true;
  // Her sekme ana listesinin okuma iznine bağlı (#382, #390, #518 E2):
  // izni olmayan rol sekmeyi görmez, boş ya da hatalı ekrana düşmez.
  // Liste yalnız girdileri değişince yeniden kurulur (sekme çubuğu, başlık
  // yolu ve ay kartları her çizimde yeni dizi almasın).
  return useMemo(() => {
    const tabs: (EngagementTab & {
      permission?: string;
      balanceOnly?: boolean;
      singleEntryOnly?: boolean;
    })[] = [
      // Ay ekranı (#1167): ayın fişleri, sorunları, yükleme ve aktarım tek
      // ekranda; mükellefin ilk sekmesi.
      {
        href: routes.tenant.engagementMonth(slug, engagement),
        label: t("office.engagement.tab_month"),
        permission: Permission.TenantJournalsRead,
        balanceOnly: true,
      },
      {
        href: routes.tenant.engagement(slug, engagement),
        label: t("office.engagement.tab_overview"),
        exact: true,
      },
      {
        href: routes.tenant.engagementInvoices(slug, engagement),
        label: t("office.nav_invoices"),
        permission: Permission.TenantInvoicesRead,
      },
      // Uyarılar, İnceleme ve Yüklemeler (#1167): bilanço defterinde Ay
      // ekranının "Sorunlu" süzgeci ve yükleme alanı aynı işi görür; sekmeler
      // "Diğer"de. İşletme defterinde Ay ekranı yok, çubukta kalırlar.
      {
        href: routes.tenant.engagementWarnings(slug, engagement),
        more: !singleEntry,
        label: t("office.engagement.tab_warnings"),
        permission: Permission.TenantWarningsRead,
      },
      {
        href: routes.tenant.engagementReview(slug, engagement),
        more: !singleEntry,
        label: t("office.engagement.tab_review"),
        permission: Permission.TenantReviewRead,
      },
      {
        href: routes.tenant.engagementBank(slug, engagement),
        label: t("office.engagement.tab_bank"),
        permission: Permission.TenantBankRead,
      },
      // Maaş verisi hassas: izni olmayan (stajyer) sekmeyi görmez (#382).
      {
        href: routes.tenant.engagementPayroll(slug, engagement),
        more: true,
        label: t("office.engagement.tab_payroll"),
        permission: Permission.TenantPayrollRead,
      },
      {
        href: routes.tenant.engagementEasytrade(slug, engagement),
        more: true,
        label: t("sources.easytrade.tab"),
      },
      {
        href: routes.tenant.engagementExpenses(slug, engagement),
        label: t("office.engagement.tab_expenses"),
        permission: Permission.TenantReceiptsRead,
      },
      {
        href: routes.tenant.engagementZReports(slug, engagement),
        label: t("office.engagement.tab_zreports"),
        permission: Permission.TenantReceiptsRead,
      },
      // e-Müstahsil makbuzları (#1167): Faturalar / Masraflar / Z raporları
      // yanında; makbuz "mustahsil" sınıfında alış faturasıdır.
      {
        href: routes.tenant.engagementMustahsil(slug, engagement),
        more: true,
        label: t("office.engagement.tab_mustahsil"),
        permission: Permission.TenantInvoicesRead,
      },
      {
        href: routes.tenant.engagementReconciliation(slug, engagement),
        more: true,
        label: t("office.engagement.tab_reconciliation"),
        permission: Permission.TenantReconciliationRead,
      },
      // İşletme hesabı: gelir / gider defteri (#780).
      {
        href: routes.tenant.engagementOperatingAccount(slug, engagement),
        label: t("office.engagement.tab_operating_account"),
        permission: Permission.TenantInvoicesRead,
        singleEntryOnly: true,
      },
      // Mükellef mizanı (#669 E).
      {
        href: routes.tenant.engagementTrialBalance(slug, engagement),
        more: true,
        label: t("office.engagement.tab_trial_balance"),
        permission: Permission.TenantAccountPlanRead,
        balanceOnly: true,
      },
      // Fişler (#1167): ayın fişleri Ay ekranında; tam liste "Diğer"de.
      {
        href: routes.tenant.engagementJournals(slug, engagement),
        more: true,
        label: t("office.engagement.tab_journals"),
        permission: Permission.TenantJournalsRead,
        balanceOnly: true,
      },
      // Beyannameler mutabakat ve fişlerin hemen ardında: ayın işi bu sırayla
      // yürür (kayıtlar → mutabakat → beyan).
      // MUHSGK bordrodan beslenir: izni olmayan (stajyer) sekmeyi görmez (#390).
      {
        href: routes.tenant.engagementTaxReturns(slug, engagement),
        label: t("office.engagement.tab_tax_returns"),
        permission: Permission.TenantTaxReturnsRead,
      },
      {
        href: routes.tenant.engagementDocuments(slug, engagement),
        label: t("office.engagement.tab_documents"),
        permission: Permission.TenantDocumentsRead,
      },
      {
        href: routes.tenant.engagementArchive(slug, engagement),
        more: true,
        label: t("office.engagement.tab_archive"),
        permission: Permission.TenantDocumentsRead,
      },
      // Defterler (#780): Luca işletme defteri ve e-defter dosyaları.
      {
        href: routes.tenant.engagementLedgers(slug, engagement),
        more: true,
        label: t("office.engagement.tab_ledgers"),
        permission: Permission.TenantDocumentsRead,
      },
      {
        href: routes.tenant.engagementUpload(slug, engagement),
        more: !singleEntry,
        label: t("office.engagement.tab_upload"),
      },
      // Genel Excel / CSV içe aktarma (#518 B1).
      {
        href: routes.tenant.engagementExcelImports(slug, engagement),
        more: true,
        label: t("office.engagement.tab_excel"),
        permission: Permission.TenantExcelImportsRead,
      },
      // Geçmiş dönem takibi (#780 C).
      {
        href: routes.tenant.engagementLateDocuments(slug, engagement),
        more: true,
        label: t("office.engagement.tab_late_documents"),
        permission: Permission.TenantPeriodsRead,
      },
      // Yabancı faturalar / KDV2 (#780 A1): ofis ayarından kapatılabilir.
      ...(foreignOn
        ? [
            {
              href: routes.tenant.engagementForeignInvoices(slug, engagement),
              more: true,
              label: t("office.engagement.tab_foreign_invoices"),
              permission: Permission.TenantTaxReturnsRead,
            },
          ]
        : []),
      {
        href: routes.tenant.engagementPetitions(slug, engagement),
        more: true,
        label: t("office.engagement.tab_petitions"),
      },
      {
        href: routes.tenant.engagementReport(slug, engagement),
        more: true,
        label: t("office.engagement.tab_report"),
      },
      // İletişim geçmişi (#780 D): "bana söylemediniz" diyene gösterilecek kanıt.
      {
        href: routes.tenant.engagementCommunications(slug, engagement),
        more: true,
        label: t("office.engagement.tab_communications"),
      },
      // Banka, entegratör ve diğer dış bağlantılar (#518).
      {
        href: routes.tenant.engagementConnections(slug, engagement),
        more: true,
        label: t("office.engagement.tab_connections"),
      },
      // KVKK ilgili kişi talepleri (#518 B3).
      {
        href: routes.tenant.engagementPrivacy(slug, engagement),
        more: true,
        label: t("office.engagement.tab_privacy"),
        permission: Permission.TenantPrivacyRequest,
      },
      // Mükellef ayarları (#1167): dağınık mükellef ayarları tek sekmede.
      {
        href: routes.tenant.engagementSettings(slug, engagement),
        more: true,
        label: t("office.engagement.tab_settings"),
      },
      // SGK borcu yoktur yazısı (#925): mobil ofisteki akışın web karşılığı.
      {
        href: routes.tenant.engagementSgk(slug, engagement),
        more: true,
        label: t("office.engagement.tab_sgk"),
        permission: Permission.TenantJournalsRead,
      },
    ];
    return visibleTabs(
      tabs.filter((x) => (singleEntry ? !x.balanceOnly : !x.singleEntryOnly)),
      can,
    );
  }, [t, slug, engagement, can, singleEntry, foreignOn]);
}

/** Ok tuşları, Home ve End sekmeler arasında odağı taşır. */
function onTabsKeyDown(e: KeyboardEvent<HTMLElement>) {
  // Alt+← / Alt+→ mükellef değiştirir (EngagementSwitcher); odak kaymaz.
  if (e.altKey) return;
  const links = Array.from(
    e.currentTarget.querySelectorAll<HTMLAnchorElement>("a[href]"),
  );
  const i = links.indexOf(document.activeElement as HTMLAnchorElement);
  if (i < 0) return;
  const next =
    e.key === "ArrowRight"
      ? (i + 1) % links.length
      : e.key === "ArrowLeft"
        ? (i - 1 + links.length) % links.length
        : e.key === "Home"
          ? 0
          : e.key === "End"
            ? links.length - 1
            : -1;
  if (next < 0) return;
  e.preventDefault();
  links[next]?.focus();
}

/**
 * Beyanname kontrol listesinden gelinen sekmede (`?from=tax-returns`) dönüş
 * bağlantısı: açık beyan türüne geri götürür. Her sekmede aynı yerde durur.
 */
function BackToTaxReturns({ engagement }: { engagement: string }) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const params = useSearchParams();
  const href = taxReturnBackHref(slug, engagement, params);
  if (!href) return null;
  return (
    <div>
      <Link
        href={href}
        data-testid="back-to-tax-returns"
        className="text-brand-text inline-flex min-h-11 items-center gap-1.5 text-sm hover:underline md:min-h-0"
      >
        <ArrowLeft className="size-4" aria-hidden />
        {t("office.tax_returns.back_to_return")}
      </Link>
    </div>
  );
}

/** Açılmış "Diğer" sekmeleri: kullanıcı başına localStorage, sekmeler arası canlı. */
const pinnedListeners = new Set<() => void>();

function subscribePinned(cb: () => void) {
  pinnedListeners.add(cb);
  window.addEventListener("storage", cb);
  return () => {
    pinnedListeners.delete(cb);
    window.removeEventListener("storage", cb);
  };
}

function usePinnedTabs() {
  const { user } = useAuth();
  const uid = user?.uuid ?? null;
  // Ham metin (kararlı değer) okunur; ayrıştırma useMemo'da.
  const raw = useSyncExternalStore(
    subscribePinned,
    () => {
      try {
        return window.localStorage.getItem(pinnedTabsKey(uid));
      } catch {
        return null;
      }
    },
    () => null,
  );
  const pinned = useMemo(() => {
    try {
      return normalizePinned(raw ? JSON.parse(raw) : []);
    } catch {
      return [];
    }
  }, [raw]);
  const update = useCallback(
    (fn: (list: string[]) => string[]) => {
      const storage = typeof window === "undefined" ? null : localStorage;
      writePinned(storage, uid, fn(readPinned(storage, uid)));
      pinnedListeners.forEach((cb) => cb());
    },
    [uid],
  );
  return { pinned, update };
}

/** Sekmeye geçiş sürerken altında ince bir çizgi (yalnız içerik bekler). */
function TabPending() {
  const { pending } = useLinkStatus();
  return pending ? (
    <span
      aria-hidden
      data-testid="engagement-tab-pending"
      className="bg-brand/60 absolute inset-x-3 bottom-0 h-0.5 animate-pulse rounded-full"
    />
  ) : null;
}

/**
 * Sekme çubuğu (Luca gibi): sık sekmeler hep çubukta; seyrek olanlar
 * "Diğer" menüsünde. Menüden seçilen sekme hemen açılır ve çubukta "×" ile
 * kapanan gerçek bir sekme olarak kalır (en çok PINNED_TABS_MAX, kullanıcı
 * başına hatırlanır). Dar ekranda çubuk alta kaymaz, yana kayar.
 */
export const EngagementTabs = memo(function EngagementTabs({
  engagement,
}: {
  engagement: string;
}) {
  const { t } = useLocale();
  const pathname = usePathname();
  const router = useRouter();
  const tabs = useEngagementTabs(engagement);
  const { pinned, update } = usePinnedTabs();
  const [open, setOpen] = useState(false);
  const [navigating, startNav] = useTransition();
  const scroller = useRef<HTMLDivElement>(null);
  const moreButton = useRef<HTMLButtonElement>(null);

  // Sekme kimliği genel bakış adresine göre (kayıtlı sabitlemeler); Ay
  // ekranı ilk sekme olsa da taban mükellefin kök adresi.
  const overview = (tabs[0]?.href ?? "").replace(/\/month$/, "");
  const idOf = useCallback(
    (tab: EngagementTab) => tabId(overview, tab.href),
    [overview],
  );
  const moreTabs = tabs.filter((tab) => tab.more);
  const activeMore = moreTabs.find((tab) => tabState(pathname, tab));
  const activeMoreId = activeMore ? idOf(activeMore) : null;
  // Açık sekmeler açılış sırasıyla; adres bir "Diğer" sekmesindeyse o da
  // (henüz kaydedilmemiş olsa bile) çubukta.
  const opened = [
    ...pinned
      .map((id) => moreTabs.find((tab) => idOf(tab) === id))
      .filter((tab): tab is EngagementTab => !!tab),
    ...(activeMore && !pinned.includes(idOf(activeMore)) ? [activeMore] : []),
  ];
  const openedIds = new Set(opened.map(idOf));
  const main = tabs.filter((tab) => !tab.more);
  const menu = moreTabs.filter((tab) => !openedIds.has(idOf(tab)));

  // Adresle (bağlantı, yenileme) açılan "Diğer" sekmesi de açık kalır.
  useEffect(() => {
    if (activeMoreId) update((list) => pinTab(list, activeMoreId));
  }, [activeMoreId, update]);

  // Dar ekranda etkin sekme görünür alana kayar (sayfa dikey kaymaz).
  useEffect(() => {
    const el = scroller.current;
    const cur = el?.querySelector<HTMLElement>("[aria-current]");
    if (!el || !cur) return;
    const left = cur.offsetLeft - el.offsetLeft;
    if (left < el.scrollLeft) el.scrollLeft = left;
    else if (left + cur.offsetWidth > el.scrollLeft + el.clientWidth)
      el.scrollLeft = left + cur.offsetWidth - el.clientWidth;
  }, [pathname, opened.length]);

  // Üzerine gelince ya da odaklanınca sekme tam önceden yüklenir (yönlendirici
  // aynı isteği yinelemez; süresi dolan önbellek yeniden doldurulur).
  const prefetch = useCallback(
    (href: string | undefined) => {
      if (href) router.prefetch(href, { kind: "full" });
    },
    [router],
  );

  const select = (tab: EngagementTab) => {
    setOpen(false);
    update((list) => pinTab(list, idOf(tab)));
    startNav(() => router.push(tab.href));
  };

  const close = (tab: EngagementTab) => {
    const id = idOf(tab);
    if (tabState(pathname, tab)) {
      const next = neighborAfterClose([...openedIds], id);
      const target = opened.find((x) => idOf(x) === next)?.href ?? overview;
      startNav(() => router.push(target));
    }
    update((list) => unpinTab(list, id));
    moreButton.current?.focus();
  };

  const link = (tab: EngagementTab, closable = false) => {
    const state = tabState(pathname, tab);
    return (
      <Link
        href={tab.href}
        aria-current={state}
        onMouseEnter={() => prefetch(tab.href)}
        onFocus={() => prefetch(tab.href)}
        className={cn(
          "focus-visible:ring-ring relative flex min-h-11 shrink-0 items-center text-sm whitespace-nowrap focus-visible:ring-2 focus-visible:outline-none focus-visible:ring-inset",
          closable ? "ps-3 pe-1" : "px-3",
          "after:absolute after:inset-x-3 after:bottom-0 after:h-0.5 after:rounded-full",
          state
            ? "text-foreground after:bg-brand font-semibold"
            : "text-text-2 hover:text-foreground",
        )}
      >
        {tab.label}
        <TabPending />
      </Link>
    );
  };

  return (
    <nav
      aria-label={t("office.engagement.tabs")}
      onKeyDown={onTabsKeyDown}
      className="border-line relative border-b"
      data-testid="engagement-tabs"
    >
      <div className="flex items-center gap-1">
        <div
          ref={scroller}
          className="flex min-w-0 flex-1 [scrollbar-width:thin] items-center gap-1 overflow-x-auto"
        >
          {main.map((tab) => (
            <Fragment key={tab.href}>{link(tab)}</Fragment>
          ))}
          {opened.map((tab) => (
            <span
              key={tab.href}
              data-testid="engagement-tab-opened"
              className="border-line flex shrink-0 items-center border-s"
            >
              {link(tab, true)}
              <Button
                type="button"
                variant="ghost"
                size="icon-xs"
                data-testid="engagement-tab-close"
                aria-label={t("office.engagement.tab_close", {
                  label: tab.label,
                })}
                onClick={() => close(tab)}
                className="text-text-3 hover:text-foreground max-md:size-11"
              >
                <X aria-hidden className="size-3.5" />
              </Button>
            </span>
          ))}
        </div>
        {menu.length > 0 ? (
          <Popover open={open} onOpenChange={setOpen}>
            <PopoverTrigger asChild>
              <Button
                ref={moreButton}
                type="button"
                variant="ghost"
                size="sm"
                className="text-text-2 min-h-11 shrink-0 gap-1 px-3 font-normal md:min-h-9"
                aria-haspopup="dialog"
                data-testid="engagement-tabs-more"
                onKeyDown={(e) => {
                  if (e.key === "ArrowDown") {
                    e.preventDefault();
                    setOpen(true);
                  }
                }}
              >
                {t("office.engagement.tabs_more", { count: menu.length })}
                <ChevronDown
                  aria-hidden
                  className={cn(
                    "size-4 transition-transform",
                    open && "rotate-180",
                  )}
                />
              </Button>
            </PopoverTrigger>
            <PopoverContent
              align="end"
              className="w-64 p-0"
              data-testid="engagement-tabs-menu"
              aria-label={t("office.engagement.tabs_more_label")}
            >
              <Command
                label={t("office.engagement.tabs_more_label")}
                filter={(value, search, keywords) =>
                  matchesTab(keywords?.[0] ?? value, search) ? 1 : 0
                }
                onValueChange={(href) => prefetch(href)}
              >
                <CommandInput
                  placeholder={t("office.engagement.tabs_more_search")}
                />
                <CommandList>
                  <CommandEmpty>
                    {t("office.engagement.tabs_more_empty")}
                  </CommandEmpty>
                  <CommandGroup>
                    {menu.map((tab) => (
                      <CommandItem
                        key={tab.href}
                        value={tab.href}
                        keywords={[tab.label]}
                        onSelect={() => select(tab)}
                        onMouseEnter={() => prefetch(tab.href)}
                        className="min-h-11 md:min-h-8"
                      >
                        {tab.label}
                      </CommandItem>
                    ))}
                  </CommandGroup>
                </CommandList>
              </Command>
            </PopoverContent>
          </Popover>
        ) : null}
      </div>
      {navigating ? (
        <span
          aria-hidden
          data-testid="engagement-tabs-progress"
          className="bg-brand/60 absolute inset-x-0 -bottom-px h-0.5 animate-pulse"
        />
      ) : null}
    </nav>
  );
});

/**
 * Dönem şeridi: son altı dönem, her biri bir taç (veri · onay · aktarım).
 * Bir döneme basınca ofisin global dönemi o olur; seçili dönem vurgulu.
 */
/**
 * Dönem şeridi. "Tüm dönemler" seçiliyken hiçbir ay seçili görünmez (#710):
 * eskiden beyan ayı seçili gibi duruyor, ama sekmeler bütün dönemleri
 * listeliyordu (şeritte "3 açık uyarı", listede 17). Seçim satırı ne
 * gösterildiğini söyler ve seçim tek tıkla kaldırılır.
 */
const PeriodStrip = memo(function PeriodStrip({
  cells,
  selected,
  onPick,
  onAll,
}: {
  cells: Cell[];
  selected: string | undefined;
  onPick: (period: string) => void;
  onAll: () => void;
}) {
  const { t, locale } = useLocale();
  // Dönemin ayı: UTC gece yarısı, tarayıcının saat dilimi ayı kaydırmaz.
  const month = (p: string) =>
    dayLabel(`${p}-01`, locale, {
      month: "short",
      year: "2-digit",
    });
  return (
    <section
      aria-labelledby="period-strip-title"
      className="bg-surface border-line rounded-xl border p-4 md:p-5"
    >
      <div className="mb-3 flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <h2
          id="period-strip-title"
          className="font-display text-base font-bold"
        >
          {t("office.engagement.strip_title")}
        </h2>
        <span className="text-text-3 text-xs">
          {t("office.engagement.strip_hint")}
        </span>
        <span
          className="text-text-2 ms-auto flex items-center gap-2 text-xs"
          data-testid="period-strip-scope"
        >
          {selected ? (
            <>
              {t("office.engagement.strip_scope_one", {
                period: periodLabel(selected, locale),
              })}
              <Button
                variant="ghost"
                size="sm"
                className="h-7 px-2 max-md:min-h-11"
                onClick={onAll}
              >
                {t("office.engagement.strip_show_all")}
              </Button>
            </>
          ) : (
            t("office.engagement.strip_scope_all")
          )}
        </span>
      </div>
      <ol className="grid grid-cols-3 gap-2 sm:grid-cols-6">
        {cells.map((cell) => {
          const { durum, key } = periodCrown(cell);
          const on = cell.period === selected;
          const label = t(`office.engagement.state_${key}`);
          return (
            <li key={cell.period}>
              <Button
                variant="ghost"
                aria-pressed={on}
                onClick={() => onPick(cell.period)}
                className={cn(
                  "h-auto min-h-11 w-full flex-col gap-2 rounded-xl px-1.5 py-3 font-normal whitespace-normal transition-colors",
                  on
                    ? "bg-brand-tint hover:bg-brand-tint outline-brand outline-[1.5px]"
                    : "hover:bg-surface-2",
                )}
              >
                <span className="font-mono text-xs tabular-nums">
                  {month(cell.period)}
                </span>
                {/* Ad görünür metinden gelir (ay · durum); rozet tekrar okunmaz. */}
                <span aria-hidden>
                  <TacRozeti durum={durum} boyut={30} />
                </span>
                <span
                  className={cn(
                    "text-center text-xs leading-tight",
                    key === "blocked"
                      ? "text-danger font-semibold"
                      : "text-text-2",
                  )}
                >
                  {label}
                  {cell.open_blockers ? ` · ${cell.open_blockers}` : ""}
                </span>
                {/* Dönemde kalan açık uyarı (engelleyenler dâhil, #529). */}
                {cell.open_warnings > 0 ? (
                  <span className="text-text-3 text-center text-[11px] leading-tight tabular-nums">
                    {t("office.engagement.strip_open_warnings", {
                      count: cell.open_warnings,
                    })}
                  </span>
                ) : null}
              </Button>
            </li>
          );
        })}
      </ol>
    </section>
  );
});

/** Ay çipinin durum rengi (taçla aynı anlam). */
const CHIP_DOT: Record<string, string> = {
  locked: "bg-step-done",
  blocked: "bg-status-blocking",
  pending: "bg-status-warning",
  changes: "bg-status-warning",
  ready: "bg-status-approved",
  open: "bg-step-pending",
  no_data: "bg-step-pending",
};

/**
 * Ay ekranındaki dönem şeridi (#1167 UX): tek satır ay çipleri. Çip ayın
 * kısa adı ve durum noktasıdır; durum ve açık uyarı sayısı adında okunur
 * ve ipucunda görünür. Seçim üst çubuktaki ofis dönemidir (tek kaynak).
 */
const CompactPeriodStrip = memo(function CompactPeriodStrip({
  cells,
  current,
  onPick,
}: {
  cells: Cell[];
  current: string | undefined;
  onPick: (period: string) => void;
}) {
  const { t, locale } = useLocale();
  const month = (p: string) =>
    dayLabel(`${p}-01`, locale, { month: "short", year: "2-digit" });
  return (
    <section
      aria-labelledby="period-strip-title"
      className="flex min-w-0 items-center gap-2"
      data-testid="period-strip-compact"
    >
      <h2 id="period-strip-title" className="sr-only">
        {t("office.engagement.strip_title")}
      </h2>
      <ol className="flex min-w-0 items-center gap-1 overflow-x-auto pb-0.5">
        {cells.map((cell) => {
          const { key } = periodCrown(cell);
          const on = cell.period === current;
          const label = t(`office.engagement.state_${key}`);
          const warnings =
            cell.open_warnings > 0
              ? t("office.engagement.strip_open_warnings", {
                  count: cell.open_warnings,
                })
              : "";
          const name = [periodLabel(cell.period, locale), label, warnings]
            .filter(Boolean)
            .join(" · ");
          return (
            <li key={cell.period} className="shrink-0">
              <Hint label={name}>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  aria-pressed={on}
                  aria-label={name}
                  onClick={() => onPick(cell.period)}
                  className={cn(
                    "h-8 gap-1.5 rounded-full border px-3 text-xs font-medium max-md:min-h-11",
                    on
                      ? "border-brand bg-brand-tint text-brand-text hover:bg-brand-tint"
                      : "border-line bg-surface hover:bg-surface-2",
                  )}
                >
                  <span
                    className={cn("size-2 rounded-full", CHIP_DOT[key])}
                    aria-hidden
                  />
                  <span className="font-mono tabular-nums">
                    {month(cell.period)}
                  </span>
                  {cell.open_warnings > 0 ? (
                    <span
                      className="bg-warn-tint text-warn rounded-full px-1.5 text-[10px] leading-4 tabular-nums"
                      aria-hidden
                    >
                      {cell.open_warnings}
                    </span>
                  ) : null}
                </Button>
              </Hint>
            </li>
          );
        })}
      </ol>
    </section>
  );
});

/**
 * Mükellef detayının ortak düzeni (#468): başlık (unvan, VKN), sekme çubuğu
 * ve dönem şeridi her alt sayfada tek kaynaktan çizilir; alt sayfalar
 * mükellef bağlamını (`useEngagementScope`) görür.
 */
export function EngagementLayout({
  engagement,
  children,
}: {
  engagement: string;
  children: ReactNode;
}) {
  const { t } = useLocale();
  const { focus, period: selected, setPeriod } = useOfficePeriod();
  // Ay ekranında şerit tek satırlık çiplerdir (#1167 UX).
  const onMonth = (usePathname() ?? "").endsWith("/month");
  // Efor (#1167): sayfa görünür ve çalışan etkinken süre tutulur.
  useEffortHeartbeat(engagement);
  // Yalnız bu mükellefin satırı: ofis matrisi önbellekteyse başlık
  // ondan hemen çizilir; alt sayfa başlığı beklemez.
  const matrix = useEngagementMatrix(engagement, ENGAGEMENT_MONTHS);
  const row = matrix.data?.items.find((r) => r.engagement_uuid === engagement);
  // Matris yeniden eskiye gelir; şerit soldan sağa eskiden yeniye.
  const data = matrix.data;
  const cells = useMemo(
    () =>
      [
        ...(data?.items.find((r) => r.engagement_uuid === engagement)?.cells ??
          []),
      ].sort((a, b) => a.period.localeCompare(b.period)),
    [data, engagement],
  );
  const showAll = useCallback(() => setPeriod(ALL_PERIODS), [setPeriod]);
  // Ay ekranı "Tüm dönemler"de bu ayı gösterir; notlar da o ay için.
  const shown = onMonth ? (selected ?? cells.at(-1)?.period) : focus;
  const period = (cells.find((c) => c.period === shown) ?? cells.at(-1))
    ?.period;
  const selectedCell = cells.find((c) => c.period === period);

  // Bulunamayan mükellefin sekmesi açılmaz (boşuna istek atmasın).
  if (!matrix.isLoading && !matrix.isError && !row) {
    return (
      <ErrorState
        title={t("office.engagement.not_found")}
        description={t("office.engagement.not_found_hint")}
      />
    );
  }

  return (
    <EngagementScopeProvider engagement={engagement}>
      <div className="space-y-5">
        {matrix.isLoading ? (
          <Skeleton className="h-12 w-80" />
        ) : !row ? (
          // Yükleme hatası "mükellef bulunamadı" değildir (#710): yeniden denenir.
          <ErrorState
            title={t("office.api.load_error")}
            onRetry={() => void matrix.refetch()}
            retryLabel={t("common.retry")}
          />
        ) : (
          <div className="flex flex-wrap items-center gap-4">
            <span
              aria-hidden
              className="bg-brand text-on-brand flex size-12 items-center justify-center rounded-xl text-base font-bold"
            >
              {initials(row.taxpayer_title)}
            </span>
            <div className="min-w-0 flex-1">
              <h1 className="font-display truncate text-2xl font-bold">
                {row.taxpayer_title}
              </h1>
              <p className="text-text-2 flex flex-wrap items-center gap-2 text-sm">
                <span>
                  {row.taxpayer_tax_id.length === 11 ? "TCKN" : "VKN"}{" "}
                  <span className="font-mono">{row.taxpayer_tax_id}</span>
                </span>
                {/* Defter türü (#780). */}
                <LedgerBadge ledgerType={row.ledger_type ?? "bilanco"} />
              </p>
            </div>
            {/* Süre başlat / durdur ve kendi süreleri (#1167). */}
            <EffortTimer engagement={engagement} />
            {/* Mükellefler arası geçiş: aynı sekme ve dönem (#1167 Faz 5). */}
            <EngagementSwitcher engagement={engagement} />
          </div>
        )}
        <EffortPrivacyNote />
        <EngagementTabs engagement={engagement} />
        {row && onMonth ? (
          // Ay ekranı tek bir ayı gösterir: seçim yoksa bu ay (son çip).
          <CompactPeriodStrip
            cells={cells}
            current={selected ?? cells.at(-1)?.period}
            onPick={setPeriod}
          />
        ) : row ? (
          <PeriodStrip
            cells={cells}
            selected={selected}
            onPick={setPeriod}
            onAll={showAll}
          />
        ) : matrix.isLoading ? (
          <Skeleton className={onMonth ? "h-8 w-full" : "h-24 w-full"} />
        ) : null}
        {period && cells.find((c) => c.period === period)?.locked ? (
          <LockedPeriodNote engagement={engagement} period={period} />
        ) : null}
        {period && selectedCell && periodCrown(selectedCell).key === "ready" ? (
          <ReadyPeriodNote engagement={engagement} period={period} />
        ) : null}
        {period ? (
          <LatePeriodNote
            engagement={engagement}
            period={period}
            closed={isClosed(cells.find((c) => c.period === period))}
          />
        ) : null}
        {/* Panel ?talepler=ac'yi arama parametrelerinden okur (#710). */}
        <Suspense fallback={null}>
          <ChangeRequestsPanel
            engagement={engagement}
            open={cells.reduce((n, c) => n + (c.open_change_requests ?? 0), 0)}
          />
        </Suspense>
        {/* Seçili kayıt (?kayit=tür:uuid) ve ilişkili kayıtları (#469). */}
        <Suspense fallback={null}>
          <FocusedRecord engagement={engagement} />
        </Suspense>
        {/* Beyannameden gelindiyse geri dönüş (`?from=tax-returns`). */}
        <Suspense fallback={null}>
          <BackToTaxReturns engagement={engagement} />
        </Suspense>
        {children}
      </div>
    </EngagementScopeProvider>
  );
}
