"use client";

import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";

import {
  whatsappKeys,
  whatsappService,
  type WhatsAppCapture,
  type WhatsAppCaptureQuery,
} from "@/features/office/services/whatsapp.service";

export function useWhatsAppCaptures(
  slug: string,
  params: WhatsAppCaptureQuery,
) {
  return useQuery({
    queryKey: whatsappKeys.captures(slug, params),
    queryFn: () => whatsappService.captures(slug, params),
    placeholderData: keepPreviousData,
    // Uzantıdan gelen kayıtlar sayfa açıkken de görünsün.
    refetchInterval: 60_000,
  });
}

export function useWhatsAppLinks(
  slug: string,
  params: { limit: number; offset: number },
) {
  return useQuery({
    queryKey: whatsappKeys.links(slug, params),
    queryFn: () => whatsappService.links(slug, params),
    placeholderData: keepPreviousData,
  });
}

export function useCreateWhatsAppPairing(slug: string) {
  return useMutation({
    mutationFn: () => whatsappService.createPairing(slug),
  });
}

export function useDeleteWhatsAppLink(slug: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (uuid: string) => whatsappService.deleteLink(slug, uuid),
    onSuccess: () => qc.invalidateQueries({ queryKey: whatsappKeys.all(slug) }),
  });
}

/**
 * Kayıt kararları (#780): yeniden dene, işlendi, başka mükellefe taşı.
 * Sonra WhatsApp listesi ve gelen kutusu yenilenir.
 */
export function useWhatsAppCaptureActions(slug: string) {
  const qc = useQueryClient();
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: whatsappKeys.all(slug) });
    void qc.invalidateQueries({
      queryKey: ["tenant", slug.toLowerCase(), "inbox"],
    });
  };
  const retry = useMutation({
    mutationFn: (c: WhatsAppCapture) => whatsappService.retry(slug, c),
    onSettled: refresh,
  });
  const handled = useMutation({
    mutationFn: (c: WhatsAppCapture) => whatsappService.markHandled(slug, c),
    onSettled: refresh,
  });
  const move = useMutation({
    mutationFn: (v: { capture: WhatsAppCapture; engagement: string }) =>
      whatsappService.move(slug, v.capture, v.engagement),
    onSettled: refresh,
  });
  return { retry, handled, move };
}
