"use client";

import { useQueryClient } from "@tanstack/react-query";

import { realtimeConfig } from "@/config/realtime";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useChannel } from "@/hooks/use-realtime";
import { RealtimeChannels } from "@/lib/realtime";

import { affectedByDesktopEvent, isDesktopEvent } from "../lib/desktop-live";

/**
 * Ofis kanalını dinler: masaüstü görevi üstlendiğinde, adım değiştiğinde ya
 * da bitirdiğinde açık ekrandaki satırlar sayfa yenilenmeden değişir (#1034).
 * Canlı bağlantı yoksa sorguların kendi yenileme aralığı çalışır.
 */
export function DesktopLiveBridge() {
  const { slug, organization } = useTenant();
  const qc = useQueryClient();
  useChannel(
    RealtimeChannels.organization(organization.uuid),
    (message) => {
      if (!isDesktopEvent(message.type)) return;
      void qc.invalidateQueries({
        predicate: (q) =>
          affectedByDesktopEvent(message.type, slug, q.queryKey),
      });
    },
    { enabled: realtimeConfig.enabled },
  );
  return null;
}
