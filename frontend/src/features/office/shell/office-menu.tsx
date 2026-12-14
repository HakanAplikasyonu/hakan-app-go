"use client";

import { ChevronDown } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useState } from "react";

import { MarkaLogosu } from "@/components/hakan";
import { Button } from "@/components/ui/button";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  useSidebar,
} from "@/components/ui/sidebar";
import { routes } from "@/config/routes";
import type { NavCatalog } from "@/features/nav-engine";
import { visibleNavItems } from "@/features/nav-engine/lib/access";
import { isNavHrefActive } from "@/features/nav-engine/lib/active";
import { OrganizationSwitcher } from "@/features/tenant/components/organization-switcher";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import type { ShellCounts } from "./use-shell-counts";

const fmt = (n: number) => (n > 999 ? "999+" : String(n));

/**
 * Açılıp kapanan bölüm ("Diğer"): varsayılanla başlar; içindeki sayfa
 * açıkken her zaman açıktır.
 */
function useOpenGroups(defaults: Record<string, boolean>) {
  const [open, setOpen] = useState<Record<string, boolean>>(defaults);
  const toggle = (id: string) => setOpen((o) => ({ ...o, [id]: !o[id] }));
  return { open, toggle };
}

/**
 * Ofis kenar menüsü (OfisNav): ≥1280 px 240 px tam menü, 768–1279 px 72 px
 * ikon rayı (aynı bileşen, `collapsible="icon"`), <768 px alt sekme
 * çubuğunun "Daha" düğmesiyle açılan çekmece.
 */
export function OfficeMenu({
  catalog,
  homeHref,
  counts,
}: {
  catalog: NavCatalog;
  homeHref: string;
  counts: ShellCounts;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const pathname = usePathname();
  const { can, canAny } = usePermission();
  const { isMobile, setOpenMobile, state } = useSidebar();
  const rail = !isMobile && state === "collapsed";
  const { open, toggle } = useOpenGroups(
    Object.fromEntries(
      catalog.groups
        .filter((g) => g.collapsible)
        .map((g) => [g.id, g.defaultOpen ?? false]),
    ),
  );

  return (
    <Sidebar collapsible="icon" aria-label={t("office.shell.menu_label")}>
      <SidebarHeader className="gap-3 px-3 pt-4">
        <Link
          href={homeHref}
          className={cn(
            "focus-visible:ring-ring flex h-11 items-center rounded-md px-2 outline-none focus-visible:ring-2",
            rail && "justify-center px-0",
          )}
          onClick={() => isMobile && setOpenMobile(false)}
        >
          <MarkaLogosu varyant={rail ? "isaret" : "tam"} boyut={24} />
          {rail ? <span className="sr-only">{t("layout.home")}</span> : null}
        </Link>
        {rail ? null : <OrganizationSwitcher />}
      </SidebarHeader>

      <SidebarContent className="px-1">
        {catalog.groups.map((group) => {
          const items = visibleNavItems(group, { can, canAny });
          if (!items.length) return null;
          // Açılıp kapanan bölüm ("Diğer"): içindeki sayfa açıkken hep açık.
          const holdsActive = items.some((item) =>
            isNavHrefActive(pathname, item.href, homeHref),
          );
          const expanded =
            !group.collapsible || holdsActive || !!open[group.id];
          const label = t(group.labelKey);
          const GroupIcon = group.icon;
          return (
            <SidebarGroup key={group.id} className="py-1">
              {group.collapsible ? (
                rail ? (
                  <>
                    <div
                      className="bg-border mx-auto my-1 h-px w-8"
                      aria-hidden
                    />
                    <SidebarMenu className="items-center">
                      <SidebarMenuItem>
                        <SidebarMenuButton
                          tooltip={label}
                          aria-expanded={expanded}
                          onClick={() => toggle(group.id)}
                          data-testid={`menu-group-${group.id}`}
                          className="group-data-[collapsible=icon]:h-11! group-data-[collapsible=icon]:w-12! group-data-[collapsible=icon]:justify-center group-data-[collapsible=icon]:rounded-xl"
                        >
                          {GroupIcon ? (
                            <GroupIcon
                              className="size-[18px]!"
                              strokeWidth={1.75}
                            />
                          ) : null}
                          <span className="sr-only">
                            {t("office.shell.group_more_toggle")}
                          </span>
                        </SidebarMenuButton>
                      </SidebarMenuItem>
                    </SidebarMenu>
                  </>
                ) : (
                  <Button
                    type="button"
                    variant="ghost"
                    aria-expanded={expanded}
                    onClick={() => toggle(group.id)}
                    data-testid={`menu-group-${group.id}`}
                    className="text-muted-foreground hover:text-foreground h-8 w-full justify-between rounded-md px-2 font-mono text-[10px] font-semibold tracking-[0.08em] uppercase hover:bg-transparent max-md:h-11 [&_svg]:size-3.5"
                  >
                    {label}
                    <ChevronDown
                      aria-hidden
                      className={cn(
                        "transition-transform",
                        expanded && "rotate-180",
                      )}
                    />
                  </Button>
                )
              ) : rail ? (
                <div className="bg-border mx-auto my-1 h-px w-8" aria-hidden />
              ) : (
                <SidebarGroupLabel className="text-muted-foreground font-mono text-[10px] font-semibold tracking-[0.08em] uppercase">
                  {label}
                </SidebarGroupLabel>
              )}
              {expanded ? (
                <SidebarGroupContent>
                  <SidebarMenu className={cn(rail && "items-center gap-1.5")}>
                    {items.map((item) => {
                      const active = isNavHrefActive(
                        pathname,
                        item.href,
                        homeHref,
                      );
                      const count = counts.items[item.id];
                      const title = t(item.titleKey);
                      // Uyarılar sayacı açık ENGELLEYİCİ sayısıdır (#576):
                      // sayfadaki "Açık" toplamıyla karışmasın diye birimiyle.
                      const countText = !count
                        ? ""
                        : item.id === "warnings"
                          ? t("office.shell.count_blockers", {
                              count: fmt(count),
                            })
                          : fmt(count);
                      const Icon = item.icon;
                      return (
                        <SidebarMenuItem key={item.id}>
                          <SidebarMenuButton
                            asChild
                            isActive={active}
                            tooltip={count ? `${title} · ${countText}` : title}
                            className={cn(
                              "h-9 gap-2.5 rounded-md max-md:h-11 pointer-coarse:h-11",
                              "data-[active=true]:bg-brand-tint data-[active=true]:text-brand-text",
                              "group-data-[collapsible=icon]:h-11! group-data-[collapsible=icon]:w-12! group-data-[collapsible=icon]:justify-center group-data-[collapsible=icon]:rounded-xl",
                            )}
                          >
                            <Link
                              href={item.href}
                              aria-current={active ? "page" : undefined}
                              data-tour={item.id}
                              onClick={() => isMobile && setOpenMobile(false)}
                            >
                              <Icon
                                className="size-[18px]!"
                                strokeWidth={1.75}
                              />
                              <span className={cn("flex-1", rail && "sr-only")}>
                                {title}
                              </span>
                              {count && !rail ? (
                                <span className="text-muted-foreground font-mono text-[11px] font-semibold tabular-nums">
                                  <span className="sr-only">, </span>
                                  {countText}
                                </span>
                              ) : null}
                            </Link>
                          </SidebarMenuButton>
                        </SidebarMenuItem>
                      );
                    })}
                  </SidebarMenu>
                </SidebarGroupContent>
              ) : null}
            </SidebarGroup>
          );
        })}
      </SidebarContent>

      <SidebarFooter className="px-3 pb-4">
        {counts.agents ? (
          <AgentStatus
            slug={slug}
            rail={rail}
            online={counts.agents.online}
            offline={counts.agents.offline}
          />
        ) : null}
      </SidebarFooter>
    </Sidebar>
  );
}

function AgentStatus({
  slug,
  rail,
  online,
  offline,
}: {
  slug: string;
  rail: boolean;
  online: number;
  offline: number;
}) {
  const { t } = useLocale();
  // Çevrimiçi ajan yokken kırmızı "0 ajan çevrimiçi" bozuk izlenimi
  // veriyordu (#780): sakin dille durum ve kurulum yolu.
  const label = online
    ? t("office.shell.agents_online", { count: online })
    : t("office.shell.agents_none");
  const off = online
    ? offline
      ? t("office.shell.agents_offline", { count: offline })
      : ""
    : t("office.shell.agents_setup");
  const dot = (
    <span
      aria-hidden
      className={cn(
        "size-2 shrink-0 rounded-full",
        online ? "bg-ok" : "bg-text-3",
      )}
    />
  );
  if (rail) {
    return (
      <Link
        href={routes.tenant.agents(slug)}
        className="hover:bg-sidebar-accent mx-auto flex size-11 items-center justify-center rounded-xl"
        title={[label, off].filter(Boolean).join(" · ")}
      >
        {dot}
        <span className="sr-only">
          {[label, off].filter(Boolean).join(", ")}
        </span>
      </Link>
    );
  }
  return (
    <Link
      href={routes.tenant.agents(slug)}
      className="bg-surface-2 hover:border-line-strong flex min-h-11 items-center gap-2 rounded-md border px-3 py-2 text-xs transition-colors"
    >
      {dot}
      <span className="font-semibold">{label}</span>
      {off ? (
        <span className="text-muted-foreground ms-auto">{off}</span>
      ) : null}
    </Link>
  );
}
