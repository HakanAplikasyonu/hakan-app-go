"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";

import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useAppMutation } from "@/lib/query/mutation";

import {
  brandKitKeys,
  brandKitService,
  type BrandKitInput,
  type BrandKitView,
  type LogoVariant,
} from "../services/brand-kit.service";

export function useBrandKit() {
  const { slug } = useTenant();
  return useQuery({
    queryKey: brandKitKeys.kit(slug),
    queryFn: () => brandKitService.get(slug),
  });
}

/** Her değişiklik sunucunun döndürdüğü görünümü önbelleğe yazar. */
function useKitMutation<V>(fn: (slug: string, v: V) => Promise<BrandKitView>) {
  const { slug } = useTenant();
  const qc = useQueryClient();
  return useAppMutation({
    mutationFn: (v: V) => fn(slug, v),
    onSuccess: (view) => qc.setQueryData(brandKitKeys.kit(slug), view),
  });
}

export const useSaveBrandKit = () =>
  useKitMutation((slug, body: BrandKitInput) =>
    brandKitService.save(slug, body),
  );
export const useUploadBrandLogo = () =>
  useKitMutation((slug, v: { variant: LogoVariant; file: File }) =>
    brandKitService.uploadLogo(slug, v.variant, v.file),
  );
export const useDeleteBrandLogo = () =>
  useKitMutation((slug, variant: LogoVariant) =>
    brandKitService.deleteLogo(slug, variant),
  );
