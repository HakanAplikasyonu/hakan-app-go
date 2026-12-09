"use client";

import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";

import { ALL_PERIODS, isPeriod, type PeriodChoice } from "./period";

type PeriodState = {
  /** Ofis (slug, küçük harf) başına seçili dönem. */
  byOffice: Record<string, PeriodChoice>;
  /**
   * Dönemi seçici değil bir gezinme (komuta merkezi hücresi, bağlantıdaki
   * `?period=`) mi değiştirdi: üst çubukta "… dönemine süzüldü · temizle"
   * görünür. Saklanmaz; yalnız bu oturumda.
   */
  navigated: Record<string, boolean>;
  setPeriod: (slug: string, choice: PeriodChoice, navigated?: boolean) => void;
};

/**
 * Seçim tarayıcıda ofis başına saklanır (localStorage): sayfa yenilense de
 * dönem korunur, başka ofise geçince o ofisin seçimi gelir.
 */
export const usePeriodStore = create<PeriodState>()(
  persist(
    (set) => ({
      byOffice: {},
      navigated: {},
      setPeriod: (slug, choice, navigated = false) =>
        set((s) => {
          const key = slug.toLowerCase();
          const next =
            choice === ALL_PERIODS || isPeriod(choice) ? choice : ALL_PERIODS;
          return {
            byOffice: { ...s.byOffice, [key]: next },
            navigated: {
              ...s.navigated,
              [key]: navigated && next !== ALL_PERIODS,
            },
          };
        }),
    }),
    {
      name: "hakan.office-period",
      version: 1,
      storage: createJSONStorage(() => localStorage),
      partialize: (s) => ({ byOffice: s.byOffice }),
    },
  ),
);
