"use client";

import { Sparkles } from "lucide-react";
import { usePathname, useSearchParams } from "next/navigation";
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";

import { Button } from "@/components/ui/button";
import { Hint } from "@/components/ui/hint";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetTitle,
} from "@/components/ui/sheet";
import { routes } from "@/config/routes";
import { useEngagementDirectory } from "@/features/office/hooks/use-engagement-directory";
import { useOfficePeriod } from "@/features/office/period";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import { useAsistanChat, type AsistanChat } from "../hooks/use-asistan-chat";
import { engagementFromPath, monthLabel, shortTitle } from "../lib/asistan";
import { AsistanPanel } from "./asistan-panel";

type AsistanContextValue = {
  open: () => void;
  close: () => void;
  chat: AsistanChat;
  contextLabel: string;
};

const AsistanContext = createContext<AsistanContextValue | null>(null);

const PERIOD_RE = /^\d{4}-(0[1-9]|1[0-2])$/;

/**
 * HAKAN Asistan everywhere in the office app (#1167): a right-side drawer
 * (⌘I / Ctrl+I, or the top bar button) that knows the taxpayer and month of
 * the open page. The chat state lives here, so closing and reopening keeps
 * uploads running. /copilot shows the same chat full screen.
 */
export function AsistanProvider({ children }: { children: ReactNode }) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const pathname = usePathname() ?? "";
  const search = useSearchParams();
  const { period: officePeriod } = useOfficePeriod();
  const [isOpen, setOpen] = useState(false);
  const fullPage = pathname.endsWith("/copilot");

  const engagementUuid = engagementFromPath(pathname);
  const urlPeriod = search?.get("period") ?? "";
  const period = PERIOD_RE.test(urlPeriod) ? urlPeriod : officePeriod;
  const directory = useEngagementDirectory(isOpen || fullPage);
  const title = engagementUuid
    ? directory.entries.get(engagementUuid)?.title
    : undefined;

  const chat = useAsistanChat(
    slug,
    { engagementUuid, period },
    isOpen || fullPage,
  );

  const contextLabel = [
    engagementUuid
      ? title
        ? shortTitle(title)
        : ""
      : t("office.asistan.context_office"),
    period ? monthLabel(period) : "",
  ]
    .filter(Boolean)
    .join(" · ");

  const open = useCallback(() => setOpen(true), []);
  const close = useCallback(() => setOpen(false), []);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (
        (e.metaKey || e.ctrlKey) &&
        !e.altKey &&
        !e.shiftKey &&
        e.key.toLowerCase() === "i"
      ) {
        e.preventDefault();
        if (fullPage) {
          document
            .querySelector<HTMLTextAreaElement>("[data-asistan-page] textarea")
            ?.focus();
          return;
        }
        setOpen((v) => !v);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [fullPage]);

  const value = useMemo(
    () => ({ open, close, chat, contextLabel }),
    [open, close, chat, contextLabel],
  );

  return (
    <AsistanContext.Provider value={value}>
      {children}
      <Sheet open={isOpen && !fullPage} onOpenChange={setOpen}>
        <SheetContent
          side="right"
          className="flex w-full flex-col gap-0 p-0 sm:max-w-[440px]"
          aria-describedby="asistan-desc"
          data-testid="asistan-drawer"
        >
          <SheetTitle className="sr-only">
            {t("office.asistan.title")}
          </SheetTitle>
          <SheetDescription id="asistan-desc" className="sr-only">
            {t("office.asistan.subtitle")}
          </SheetDescription>
          <AsistanPanel
            chat={chat}
            contextLabel={contextLabel}
            expandHref={routes.tenant.copilot(slug)}
          />
        </SheetContent>
      </Sheet>
    </AsistanContext.Provider>
  );
}

export function useAsistan() {
  const ctx = useContext(AsistanContext);
  if (!ctx) throw new Error("useAsistan must be used within AsistanProvider");
  return ctx;
}

export function useOptionalAsistan() {
  return useContext(AsistanContext);
}

/** The top bar button (⌘I; ⌘J is the taxpayer palette). */
export function AsistanButton({ className }: { className?: string }) {
  const { t } = useLocale();
  const asistan = useOptionalAsistan();
  if (!asistan) return null;
  return (
    <Hint label={t("office.asistan.open_hint")} side="bottom">
      <Button
        variant="outline"
        onClick={asistan.open}
        className={cn("gap-1.5 pointer-coarse:h-11", className)}
        aria-keyshortcuts="Meta+I Control+I"
        data-testid="asistan-open"
      >
        <Sparkles className="text-brand-text size-4" aria-hidden />
        <span className="max-lg:sr-only">{t("office.asistan.open")}</span>
      </Button>
    </Hint>
  );
}

/** /copilot: the same chat, full width (the page keeps the next-work list below). */
export function AsistanPage({ className }: { className?: string }) {
  const asistan = useOptionalAsistan();
  if (!asistan) return null;
  return (
    <section
      data-asistan-page
      aria-labelledby="asistan-page-title"
      className={cn(
        "bg-card flex h-[min(720px,calc(100dvh-10rem))] min-h-[480px] flex-col overflow-hidden rounded-xl border",
        className,
      )}
    >
      <AsistanPanel
        chat={asistan.chat}
        contextLabel={asistan.contextLabel}
        titleId="asistan-page-title"
      />
    </section>
  );
}
