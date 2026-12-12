"use client";

import { Building2, Mail, MessageSquare, Phone } from "lucide-react";
import { useState } from "react";

import { EmptyState } from "@/components/common/empty-state";
import { ErrorState } from "@/components/common/error-state";
import { Loading } from "@/components/common/loading";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { SelectField } from "@/components/ui/select-field";
import { useLocale } from "@/providers/locale-provider";

import {
  useSetApplicationStatus,
  useSiteApplications,
} from "../hooks/use-office-site";
import { telLink } from "../lib/blocks";
import type { ApplicationStatus } from "../services/office-site.service";

const PAGE = 20;
const STATUSES: ApplicationStatus[] = ["new", "contacted", "closed"];

/**
 * Başvurular (#1167): sitedeki "Mükellefimiz olun" formundan gelenler,
 * en yenisi üstte. Ofis aradığını ya da kapattığını işaretler.
 */
export function ApplicationsSection({ canWrite }: { canWrite: boolean }) {
  const { t, locale } = useLocale();
  const [offset, setOffset] = useState(0);
  const query = useSiteApplications(offset);
  const setStatus = useSetApplicationStatus();

  if (query.isLoading) return <Loading />;
  if (query.isError || !query.data) {
    return (
      <ErrorState
        title={t("site.applications.load_failed")}
        onRetry={() => void query.refetch()}
      />
    );
  }
  const page = query.data;
  if (page.total === 0) {
    return (
      <EmptyState
        title={t("site.applications.empty_title")}
        description={t("site.applications.empty")}
      />
    );
  }
  const when = (iso: string) =>
    new Date(iso).toLocaleString(locale === "en" ? "en-GB" : "tr-TR", {
      day: "numeric",
      month: "long",
      hour: "2-digit",
      minute: "2-digit",
    });

  return (
    <div className="flex flex-col gap-3" data-testid="site-applications">
      <ul className="divide-line border-line divide-y overflow-hidden rounded-xl border">
        {page.items.map((a) => (
          <li
            key={a.uuid}
            className="flex flex-col gap-3 px-4 py-4 sm:flex-row sm:items-start sm:gap-6"
            data-testid="site-application"
          >
            <div className="flex min-w-0 flex-1 flex-col gap-1.5">
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-semibold">{a.name}</span>
                {a.status === "new" ? (
                  <Badge>{t("site.applications.status.new")}</Badge>
                ) : (
                  <Badge variant="secondary">
                    {t(`site.applications.status.${a.status}`)}
                  </Badge>
                )}
                <span className="text-text-3 text-xs">
                  {when(a.created_at)}
                </span>
              </div>
              <div className="text-text-2 flex flex-wrap gap-x-4 gap-y-1 text-sm">
                {a.company ? (
                  <span className="inline-flex items-center gap-1">
                    <Building2 className="size-3.5" aria-hidden />
                    {a.company}
                  </span>
                ) : null}
                {a.phone ? (
                  <a
                    href={telLink(a.phone)}
                    className="text-brand-text inline-flex items-center gap-1 underline"
                  >
                    <Phone className="size-3.5" aria-hidden />
                    {a.phone}
                  </a>
                ) : null}
                {a.email ? (
                  <a
                    href={`mailto:${a.email}`}
                    className="text-brand-text inline-flex items-center gap-1 underline"
                  >
                    <Mail className="size-3.5" aria-hidden />
                    {a.email}
                  </a>
                ) : null}
              </div>
              {a.message ? (
                <p className="text-text-2 flex gap-1.5 text-sm whitespace-pre-line">
                  <MessageSquare
                    className="mt-0.5 size-3.5 shrink-0"
                    aria-hidden
                  />
                  {a.message}
                </p>
              ) : null}
              <p className="text-text-3 text-xs">
                {t("site.applications.consent", { date: when(a.consent_at) })}
              </p>
            </div>
            <div className="w-44 shrink-0">
              <SelectField
                aria-label={t("site.applications.status_label")}
                value={a.status}
                disabled={!canWrite || setStatus.isPending}
                onValueChange={(v) =>
                  setStatus.mutate({
                    id: a.uuid,
                    status: v as ApplicationStatus,
                  })
                }
                options={STATUSES.map((s) => ({
                  value: s,
                  label: t(`site.applications.status.${s}`),
                }))}
                data-testid="site-application-status"
              />
            </div>
          </li>
        ))}
      </ul>
      {page.total > PAGE ? (
        <div className="flex items-center justify-end gap-2">
          <Button
            variant="outline"
            size="sm"
            disabled={offset === 0}
            onClick={() => setOffset(Math.max(0, offset - PAGE))}
          >
            {t("site.applications.prev")}
          </Button>
          <Button
            variant="outline"
            size="sm"
            disabled={offset + page.items.length >= page.total}
            onClick={() => setOffset(offset + PAGE)}
          >
            {t("site.applications.next")}
          </Button>
        </div>
      ) : null}
    </div>
  );
}
