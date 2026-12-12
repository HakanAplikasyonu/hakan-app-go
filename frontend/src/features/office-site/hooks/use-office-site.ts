"use client";

import { useQueries, useQuery, useQueryClient } from "@tanstack/react-query";

import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useAppMutation } from "@/lib/query/mutation";

import {
  officeSiteKeys,
  officeSiteService,
  type ApplicationStatus,
  type OfficeSiteSaveInput,
  type OfficeSiteView,
} from "../services/office-site.service";

export function useOfficeSite() {
  const { slug } = useTenant();
  return useQuery({
    queryKey: officeSiteKeys.site(slug),
    queryFn: () => officeSiteService.get(slug),
  });
}

/** Her değişiklik sunucunun döndürdüğü görünümü önbelleğe yazar. */
function useSiteMutation<V>(
  fn: (slug: string, v: V) => Promise<OfficeSiteView>,
) {
  const { slug } = useTenant();
  const qc = useQueryClient();
  return useAppMutation({
    mutationFn: (v: V) => fn(slug, v),
    onSuccess: (view) => qc.setQueryData(officeSiteKeys.site(slug), view),
  });
}

export const useSaveOfficeSite = () =>
  useSiteMutation((slug, body: OfficeSiteSaveInput) =>
    officeSiteService.save(slug, body),
  );
export const usePublishOfficeSite = () =>
  useSiteMutation((slug, _: void) => officeSiteService.publish(slug));
export const useUnpublishOfficeSite = () =>
  useSiteMutation((slug, _: void) => officeSiteService.unpublish(slug));
export const useUploadOfficeSiteLogo = () =>
  useSiteMutation((slug, file: File) =>
    officeSiteService.uploadLogo(slug, file),
  );
export const useDeleteOfficeSiteLogo = () =>
  useSiteMutation((slug, _: void) => officeSiteService.deleteLogo(slug));

/** Blok görseli yükler; dönen uuid bloğa yazılır. */
export function useUploadSiteImage() {
  const { slug } = useTenant();
  return useAppMutation({
    mutationFn: (file: File) => officeSiteService.uploadImage(slug, file),
  });
}

/**
 * Paneldeki önizleme: görseller ofis başlığıyla indirilir ve nesne adresi
 * olarak verilir (img etiketi başlık gönderemez). Görsel değişmez; adres
 * oturum boyunca önbellekte kalır. Dönen: uuid → adres.
 */
export function useSiteImageSrcs(ids: string[]): Record<string, string> {
  const { slug } = useTenant();
  const unique = Array.from(new Set(ids.filter(Boolean)));
  return useQueries({
    queries: unique.map((id) => ({
      queryKey: officeSiteKeys.image(slug, id),
      queryFn: async () =>
        URL.createObjectURL(await officeSiteService.imageBlob(slug, id)),
      staleTime: Infinity,
      gcTime: Infinity,
    })),
    combine: (results) => {
      const out: Record<string, string> = {};
      results.forEach((r, i) => {
        if (r.data) out[unique[i]] = r.data;
      });
      return out;
    },
  });
}

export function useSiteApplications(offset: number) {
  const { slug } = useTenant();
  return useQuery({
    queryKey: officeSiteKeys.applications(slug, offset),
    queryFn: () => officeSiteService.applications(slug, offset),
  });
}

export function useSetApplicationStatus() {
  const { slug } = useTenant();
  const qc = useQueryClient();
  return useAppMutation({
    mutationFn: (v: { id: string; status: ApplicationStatus }) =>
      officeSiteService.setApplicationStatus(slug, v.id, v.status),
    onSuccess: () =>
      qc.invalidateQueries({ queryKey: officeSiteKeys.applicationsAll(slug) }),
  });
}
