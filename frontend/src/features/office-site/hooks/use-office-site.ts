"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";

import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useAppMutation } from "@/lib/query/mutation";

import {
  officeSiteKeys,
  officeSiteService,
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
