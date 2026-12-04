"use client";

import { useMemo } from "react";

import { useLocale } from "@/providers/locale-provider";

import { taxpayerNoticesApi } from "../services/official-notices.service";
import { NoticesView } from "./notices-view";

/** `/m/{uuid}/official-notices`: şirketin tebligatları (#955). */
export function TaxpayerNoticesPage({ taxpayer }: { taxpayer: string }) {
  const { t } = useLocale();
  const api = useMemo(() => taxpayerNoticesApi(taxpayer), [taxpayer]);
  return (
    <NoticesView
      api={api}
      canWrite
      header={(action) => (
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0">
            <h1 className="font-display text-[26px] leading-tight font-bold tracking-tight md:text-[30px]">
              {t("notices.title")}
            </h1>
            <p className="text-text-2 mt-1 text-sm">
              {t("notices.taxpayer_description")}
            </p>
          </div>
          {action}
        </div>
      )}
    />
  );
}
