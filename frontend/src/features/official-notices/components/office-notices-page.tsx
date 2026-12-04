"use client";

import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useMemo, useState } from "react";

import { PageHeader } from "@/components/layout/page-header";
import { Button } from "@/components/ui/button";
import { Permission } from "@/config/permissions";
import { EngagementPicker } from "@/features/office/components/engagement-picker";
import { useEngagementOptions } from "@/features/office/hooks/use-office-invoices";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import { officeNoticesApi } from "../services/official-notices.service";
import { NoticesView } from "./notices-view";

/** `/t/{slug}/official-notices`: bütün mükelleflerin tebligatları (#955). */
export function OfficeNoticesPage() {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const api = useMemo(() => officeNoticesApi(slug), [slug]);
  const { options } = useEngagementOptions(slug);
  const engagement = params.get("engagement") ?? "";
  const [picked, setPicked] = useState("");
  const target = picked || engagement;
  const filterBy = (value: string) =>
    router.replace(
      value ? `${pathname}?engagement=${encodeURIComponent(value)}` : pathname,
      { scroll: false },
    );
  const find = (uuid: string) =>
    options.find((o) => o.engagement === uuid) ?? null;

  return (
    <NoticesView
      key={engagement}
      api={api}
      canWrite={can(Permission.TenantDocTasksWrite)}
      engagement={engagement || undefined}
      newEngagement={target || undefined}
      header={(action) => (
        <PageHeader
          title={t("notices.title")}
          description={t("notices.office_description")}
          actions={action}
        />
      )}
      filter={
        <div className="flex flex-wrap items-center gap-2">
          <EngagementPicker
            options={options}
            selected={find(engagement)}
            onSelect={filterBy}
          />
          {engagement ? (
            <Button
              variant="ghost"
              size="sm"
              className="max-md:min-h-11"
              onClick={() => filterBy("")}
            >
              {t("notices.all_taxpayers")}
            </Button>
          ) : null}
        </div>
      }
      taxpayerField={
        <EngagementPicker
          options={options}
          selected={find(target)}
          onSelect={setPicked}
        />
      }
    />
  );
}
