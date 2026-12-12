"use client";

import { ChevronDown, Settings2 } from "lucide-react";
import { useState } from "react";

import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

/**
 * "Ayarlar ve kurulum" (#1167): Luca yardımcısı, Luca'dan kurulum, çekme
 * ayarları, fatura satır düzeni, e-Defter kontrolü ve aktarım belgeleri gibi
 * arada bir açılan paneller. Kapalı gelir; günlük iş üstte kalır.
 */
export function SetupSection({
  children,
  defaultOpen = false,
  className,
}: {
  children: React.ReactNode;
  defaultOpen?: boolean;
  className?: string;
}) {
  const { t } = useLocale();
  const [open, setOpen] = useState(defaultOpen);
  return (
    <Collapsible
      open={open}
      onOpenChange={setOpen}
      className={cn("rounded-lg border", className)}
      data-testid="setup-section"
    >
      <CollapsibleTrigger
        className="hover:bg-muted/50 flex w-full cursor-pointer items-center gap-2 rounded-lg px-4 py-3 text-left text-sm font-medium"
        data-testid="setup-section-toggle"
      >
        <Settings2 className="text-muted-foreground size-4" aria-hidden />
        <span className="flex-1">
          {t("office.setup_section.title")}
          <span className="text-muted-foreground block text-xs font-normal">
            {t("office.setup_section.hint")}
          </span>
        </span>
        <ChevronDown
          className={cn("size-4 transition-transform", open && "rotate-180")}
          aria-hidden
        />
      </CollapsibleTrigger>
      <CollapsibleContent className="space-y-4 border-t p-4">
        {children}
      </CollapsibleContent>
    </Collapsible>
  );
}
