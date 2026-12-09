"use client";

import { FileClock } from "lucide-react";
import Link from "next/link";

import { routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import { OPEN_CHANGE_REQUESTS } from "../lib/command";
import { heldText, type HeldCounts } from "../lib/held-records";

/**
 * Kilitli dönem nedeniyle onaya düşen kayıtlar (#1130): "2 masraf, 1 Z
 * raporu kilitli dönem nedeniyle onaya düştü" ve değişiklik taleplerine
 * bağlantı (mükellef ekranında talep listesi açık gelir). Bekleyen yoksa
 * hiçbir şey çizmez.
 */
export function HeldNotice({
  engagement,
  counts,
  compact,
}: {
  engagement: string;
  counts: HeldCounts;
  /** Tablo hücresinde: küçük yazı, çerçevesiz. */
  compact?: boolean;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const text = heldText(counts, t);
  if (!text) return null;
  const href = `${routes.tenant.engagement(slug, engagement)}?${OPEN_CHANGE_REQUESTS}`;
  return (
    <p
      data-testid="held-notice"
      className={cn(
        "text-sm",
        compact
          ? "text-warn text-xs"
          : "border-warn bg-warn-tint flex flex-wrap items-center gap-2 rounded-lg border px-3 py-2",
      )}
    >
      {compact ? null : (
        <FileClock aria-hidden className="text-warn size-4 shrink-0" />
      )}
      <span>{text}</span>{" "}
      <Link
        href={href}
        className="text-brand-text font-medium underline-offset-2 hover:underline"
      >
        {t("office.held.open_requests")}
      </Link>
    </p>
  );
}
