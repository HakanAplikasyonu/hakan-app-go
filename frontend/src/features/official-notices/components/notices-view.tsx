"use client";

import { useQuery } from "@tanstack/react-query";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useState, type ReactNode } from "react";

import { ErrorState } from "@/components/common/error-state";
import { Button } from "@/components/ui/button";
import { FilterChip } from "@/components/ui/filter-chip";
import { Skeleton } from "@/components/ui/skeleton";
import { date } from "@/lib/utils/format";
import { useLocale } from "@/providers/locale-provider";

import type {
  NoticeRow,
  NoticesApi,
  OfficialNoticeFilter,
} from "../services/official-notices.service";
import { NoticeDetailDialog, NoticeStatusPill } from "./notice-detail-dialog";
import { NoticeFormDialog } from "./notice-form-dialog";

const FILTERS: OfficialNoticeFilter[] = ["open", "closed", "all"];
const PAGE = 50;

type Params = Record<string, string | null>;

/**
 * Tebligat listesi; ofis (bütün mükellefler) ve mükellef paneli ortak
 * kullanır. Açık kayıt adreste tutulur (`?notice=`): bildirimdeki bağlantı
 * doğrudan tebligatı açar.
 */
export function NoticesView({
  api,
  canWrite,
  engagement,
  header,
  filter,
  taxpayerField,
  newEngagement,
}: {
  api: NoticesApi;
  canWrite: boolean;
  /** Ofiste seçili mükellef süzgeci. */
  engagement?: string;
  header: (action: ReactNode) => ReactNode;
  filter?: ReactNode;
  taxpayerField?: ReactNode;
  /** Ofiste yeni kaydın mükellefi. */
  newEngagement?: string;
}) {
  const { t, locale } = useLocale();
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const openUuid = params.get("notice") ?? "";
  const [status, setStatus] = useState<OfficialNoticeFilter>("open");
  const [offset, setOffset] = useState(0);
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<NoticeRow | null>(null);
  const q = useQuery({
    queryKey: [...api.key, "list", status, engagement ?? "", offset],
    queryFn: () => api.list({ status, limit: PAGE, offset, engagement }),
  });
  const items = q.data?.items ?? [];
  const total = q.data?.total ?? 0;
  const openRow = items.find((n) => n.uuid === openUuid);
  const openEngagement = openRow?.engagement_uuid ?? engagement;

  const go = (patch: Params) => {
    const next = new URLSearchParams(params);
    for (const [k, v] of Object.entries(patch)) {
      if (v) next.set(k, v);
      else next.delete(k);
    }
    const s = next.toString();
    router.replace(s ? `${pathname}?${s}` : pathname, { scroll: false });
  };
  const day = (v: string) => date(v, undefined, locale);

  if (q.data && !q.data.enabled)
    return (
      <div className="space-y-5">
        {header(null)}
        <p className="text-text-2 text-sm" data-testid="notices-off">
          {t("notices.api_off")}
        </p>
      </div>
    );

  return (
    <div className="space-y-5" data-testid="official-notices">
      {header(
        canWrite ? (
          <Button
            className="max-md:min-h-11"
            onClick={() => setCreating(true)}
            data-testid="notice-new"
          >
            {t("notices.new")}
          </Button>
        ) : null,
      )}
      <p className="bg-surface-2 text-text-2 rounded-lg px-4 py-3 text-sm">
        {t("notices.responsibility")} {t("notices.not_watching")}
      </p>
      <div className="flex flex-wrap items-center gap-3">
        <div
          role="group"
          aria-label={t("notices.filter")}
          className="flex flex-wrap gap-2"
        >
          {FILTERS.map((f) => (
            <FilterChip
              key={f}
              pressed={status === f}
              onPressedChange={() => {
                setStatus(f);
                setOffset(0);
              }}
            >
              {t(`notices.filter_${f}`)}
            </FilterChip>
          ))}
        </div>
        {filter}
      </div>
      {q.isLoading ? (
        <Skeleton className="h-32 w-full" />
      ) : q.isError ? (
        <ErrorState
          title={t("notices.load_failed")}
          onRetry={() => void q.refetch()}
          retryLabel={t("common.retry")}
        />
      ) : items.length === 0 ? (
        <p
          className="bg-surface border-line text-text-2 rounded-xl border p-6 text-sm"
          data-testid="notices-empty"
        >
          {t(`notices.empty_${status}`)}
        </p>
      ) : (
        <ul className="bg-surface border-line divide-line divide-y rounded-xl border">
          {items.map((n) => (
            <li
              key={n.uuid}
              className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between"
              data-testid="notice-row"
            >
              <div className="min-w-0 space-y-0.5">
                <p className="font-semibold break-words">{n.subject}</p>
                {n.taxpayer_title ? (
                  <p className="text-sm break-words">{n.taxpayer_title}</p>
                ) : null}
                <p className="text-text-2 text-sm break-words">
                  {n.institution}
                </p>
                <p className="text-text-2 text-sm">
                  {t("notices.row_served", { date: day(n.served_on) })}
                  {n.due_on
                    ? `. ${t("notices.row_due", { date: day(n.due_on) })}`
                    : ""}
                </p>
              </div>
              <div className="flex shrink-0 flex-wrap items-center gap-3">
                <NoticeStatusPill notice={n} />
                <Button
                  variant="outline"
                  size="sm"
                  className="max-md:min-h-11"
                  aria-label={t("notices.open_label", { subject: n.subject })}
                  onClick={() => go({ notice: n.uuid })}
                >
                  {t("notices.open")}
                </Button>
              </div>
            </li>
          ))}
        </ul>
      )}
      {total > PAGE ? (
        <div className="flex items-center gap-2">
          <Button
            variant="outline"
            size="sm"
            disabled={offset === 0}
            onClick={() => setOffset((o) => Math.max(0, o - PAGE))}
          >
            {t("notices.previous")}
          </Button>
          <span className="text-text-2 text-sm">
            {t("notices.page", {
              from: offset + 1,
              to: Math.min(offset + PAGE, total),
              total,
            })}
          </span>
          <Button
            variant="outline"
            size="sm"
            disabled={offset + PAGE >= total}
            onClick={() => setOffset((o) => o + PAGE)}
          >
            {t("notices.next")}
          </Button>
        </div>
      ) : null}

      {creating ? (
        <NoticeFormDialog
          api={api}
          engagement={newEngagement}
          taxpayerField={taxpayerField}
          onClose={() => setCreating(false)}
          onSaved={() => setCreating(false)}
        />
      ) : null}
      {editing ? (
        <NoticeFormDialog
          api={api}
          notice={editing}
          engagement={openEngagement}
          onClose={() => setEditing(null)}
          onSaved={() => setEditing(null)}
        />
      ) : openUuid && !q.isLoading ? (
        <NoticeDetailDialog
          key={openUuid}
          api={api}
          uuid={openUuid}
          engagement={openEngagement}
          taxpayerTitle={openRow?.taxpayer_title}
          canWrite={canWrite}
          onEdit={setEditing}
          onClose={() => go({ notice: null })}
        />
      ) : null}
    </div>
  );
}
