"use client";

import { Upload } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";

import { SupportButton } from "@/components/support";
import { AsistanButton } from "@/features/asistan";
import { Button } from "@/components/ui/button";
import { Separator } from "@/components/ui/separator";
import { routes } from "@/config/routes";
import type { NavCatalog } from "@/features/nav-engine";
import { NotificationInbox } from "@/features/notifications";
import { SearchTrigger } from "@/features/search-engine";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";

import { EffortHeaderTimer } from "../components/effort-header-timer";
import { pageUsesPeriod, PeriodFilterNote, PeriodPicker } from "../period";
import { OfficeBreadcrumb } from "./office-breadcrumb";
import { OfficeUserMenu } from "./office-user-menu";

/**
 * Ofis üst çubuğu (#521). Soldan sağa üç bölge:
 *
 * 1. **Bağlam:** ekmek kırıntısı (ofis → mükellef → sayfa) ve hemen yanında
 *    dönem seçici: dönem, görünen bağlamın süzgecidir.
 * 2. **Bulma:** arama (⌘K); geniş ekranda kısayol ipucuyla, dar ekranda ikon.
 * 3. **Eylemler:** ikincil ikon düğmeleri (destek, bildirim) bir grupta,
 *    birincil eylem (UBL yükle) belirgin, en sağda kullanıcı menüsü.
 *
 * Düzenler: ≥1024 px tam; 768–1023 px ofis adı gizli, arama ikon; <768 px
 * üst çubukta sayfa adı ile üç ikon (arama, bildirim, kullanıcı), altında
 * sayfayla birlikte kayan dönem şeridi (#928). Destek ve yükleme kullanıcı
 * menüsünde ve alt sekme çubuğunda. Telefonda yükseklik alt sekme çubuğuyla
 * aynı (56 px), dokunma hedefleri ≥44 px.
 */
export function OfficeTopbar({ catalog }: { catalog: NavCatalog }) {
  const { t } = useLocale();
  const { slug } = useTenant();
  // Mevzuat, Kurumsal kimlik, Web sitesi: dönemle ilgisiz, seçici yok.
  const pathname = usePathname() ?? "";
  const withPeriod = pageUsesPeriod(pathname);
  // Ay ekranı zaten tek ayı gösterir (dönem seçicide); "… dönemine
  // süzüldü · temizle" notu orada gösterilmez (#1167 UX). Listelerde kalır.
  const onMonth = /\/engagements\/[^/]+\/month$/.test(pathname);
  return (
    <>
      <header className="bg-background md:bg-background/90 md:supports-[backdrop-filter]:bg-background/75 sticky top-0 z-40 border-b pt-[env(safe-area-inset-top)] md:backdrop-blur">
        <div className="flex h-14 items-center gap-1 px-4 max-md:pe-2 md:h-16 md:gap-3 md:px-6">
          <div className="flex min-w-0 flex-1 items-center gap-2 md:gap-3">
            <OfficeBreadcrumb catalog={catalog} className="shrink" />
            {withPeriod ? (
              <PeriodPicker
                className="shrink-0"
                wrapperClassName="hidden shrink-0 md:flex"
              />
            ) : null}
          </div>

          {/* Çalışan süre ölçer her sayfada (#1167). */}
          <EffortHeaderTimer />

          <SearchTrigger className="hidden w-64 shrink-0 lg:flex" />
          <SearchTrigger
            compact
            className="shrink-0 max-md:size-11 max-md:border-transparent max-md:bg-transparent max-md:shadow-none lg:hidden pointer-coarse:size-11"
          />

          <div
            role="group"
            aria-label={t("office.shell.secondary_actions")}
            className="flex shrink-0 items-center"
          >
            <SupportButton className="hidden sm:inline-flex" />
            <NotificationInbox />
          </div>
          {/* HAKAN Asistan (#1167): dosya bırak, soru sor (⌘I). Telefonda üst çubuk üç ikonda kalır (#928); asistan Co-pilot sayfasında tam ekran. */}
          <AsistanButton className="shrink-0 max-md:hidden" />
          <Separator
            orientation="vertical"
            className="hidden h-6 md:block"
            decorative
          />
          <Button
            asChild
            className="bg-brand text-on-brand hover:bg-brand/90 hidden shrink-0 md:inline-flex pointer-coarse:h-11"
          >
            <Link href={routes.tenant.upload(slug)}>
              <Upload className="size-4" aria-hidden />
              {t("office.nav_upload")}
            </Link>
          </Button>
          <OfficeUserMenu />
        </div>
      </header>
      {withPeriod ? (
        <>
          <div className="border-b px-4 md:hidden" data-testid="period-strip">
            <PeriodPicker
              wrapperClassName="-mx-2 w-[calc(100%+1rem)]"
              className="min-w-0 flex-1 border-transparent bg-transparent px-2 shadow-none"
            />
          </div>
          {/* Gezinmenin seçtiği dönem: üst çubuğun altında tek satır; kırıntı
              ve dönem seçicinin yerini daraltmaz. */}
          {onMonth ? null : (
            <PeriodFilterNote className="mx-4 mt-2 inline-flex self-start md:mx-6" />
          )}
        </>
      ) : null}
    </>
  );
}
