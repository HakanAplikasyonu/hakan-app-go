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
  title,
  hint,
  testId = "setup-section",
}: {
  children: React.ReactNode;
  defaultOpen?: boolean;
  className?: string;
  /** Başlık (varsayılan "Ayarlar ve kurulum"). */
  title?: React.ReactNode;
  /** Başlığın altındaki kısa satır. */
  hint?: React.ReactNode;
  testId?: string;
}) {
  const { t } = useLocale();
  const [open, setOpen] = useState(defaultOpen);
  return (
    <Collapsible
      open={open}
      onOpenChange={setOpen}
      className={cn("rounded-lg border", className)}
      data-testid={testId}
    >
      <CollapsibleTrigger
        className="hover:bg-muted/50 flex w-full cursor-pointer items-center gap-2 rounded-lg px-4 py-3 text-left text-sm font-medium"
        data-testid={`${testId}-toggle`}
      >
        <Settings2 className="text-muted-foreground size-4" aria-hidden />
        <span className="flex-1">
          {title ?? t("office.setup_section.title")}
          <span className="text-muted-foreground block text-xs font-normal">
            {hint ?? t("office.setup_section.hint")}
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
