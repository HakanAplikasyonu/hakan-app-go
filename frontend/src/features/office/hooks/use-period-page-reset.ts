"use client";

import type { PaginationState, Updater } from "@tanstack/react-table";
import { useEffect, useState } from "react";

/**
 * Üst çubuktaki dönem adres dışında değişir; liste ilk sayfaya döner. Dönem
 * değişince sorgu hemen ilk sayfayla gider (önce eski sayfa, sonra ilk sayfa
 * diye iki istek ve titreme olmaz); adresteki sayfa arkadan sıfırlanır.
 * Dönüş: sorguya gidecek `offset`.
 */
export function usePeriodPageReset(
  period: string | undefined,
  offset: number,
  onPaginationChange: (updater: Updater<PaginationState>) => void,
): number {
  // Adresteki sayfalamanın ait olduğu dönem.
  const [pagedFor, setPagedFor] = useState(period);
  const changed = pagedFor !== period;
  // Adres ilk sayfaya döndüyse yeni dönem artık kendi sayfalamasındadır.
  if (changed && offset === 0) setPagedFor(period);
  useEffect(() => {
    if (changed) onPaginationChange((p) => ({ ...p, pageIndex: 0 }));
  }, [changed, onPaginationChange]);
  return changed ? 0 : offset;
}
