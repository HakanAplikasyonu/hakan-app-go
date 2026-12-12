"use client";

import {
  CheckCircle2,
  Copy,
  ExternalLink,
  MessageCircle,
  Share2,
  Sparkles,
  X,
} from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { EmptyState } from "@/components/common/empty-state";
import { ErrorState } from "@/components/common/error-state";
import { Loading } from "@/components/common/loading";
import { EntityPage } from "@/components/entity";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { TabStrip, TabStripItem } from "@/components/ui/tab-strip";
import { permissions } from "@/config/permissions";
import { routes } from "@/config/routes";
import { TenantForbidden } from "@/features/tenant/components/tenant-forbidden";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import {
  PAGE_SIZE,
  useLegislation,
  useMarkLegislationSeen,
} from "../hooks/use-legislation";
import { formatIssueDate, groupByIssue, kindLabel } from "../lib/feed";
import type {
  LegislationFilter,
  LegislationItem,
} from "../services/legislation.service";
import { ApproveDialog } from "./approve-dialog";
import { PublishedPosts } from "./published-posts";
import { ShareDialog, useBulkShare } from "./share-dialog";

/**
 * `/t/{slug}/mevzuat` (#1167): Resmî Gazete'nin günlük maddeleri, yeniden
 * eskiye ve sayı sayı. Varsayılan "İlgili": vergi, SGK, e-belge gibi
 * ofisi ilgilendiren maddeler. "Yeni" rozeti kullanıcının son ziyaretinden
 * sonra gelenlerde; sayfa açılınca ziyaret kaydedilir (rozetler bu
 * ziyarette kalır, sonrakinde kalkar).
 */
export function LegislationPage() {
  const { t } = useLocale();
  const tenant = useTenant();
  return (
    <EntityPage
      title={t("legislation.title")}
      description={t("legislation.description")}
      permission={permissions.tenant.settings.read}
      forbiddenFallback={<TenantForbidden />}
      breadcrumbs={[
        {
          label: tenant.organization.name,
          href: routes.tenant.home(tenant.slug),
        },
        { label: t("legislation.title") },
      ]}
    >
      <Feed />
    </EntityPage>
  );
}

function Feed() {
  const { t, locale } = useLocale();
  const { can } = usePermission();
  const canWrite = can(permissions.tenant.settings.write);
  const [filter, setFilter] = useState<LegislationFilter>("relevant");
  const [offset, setOffset] = useState(0);
  const [approving, setApproving] = useState<LegislationItem | null>(null);
  const [sharing, setSharing] = useState<string | null>(null);
  const [selected, setSelected] = useState<string[]>([]);
  const bulk = useBulkShare();
  const query = useLegislation(filter, offset);
  const seen = useMarkLegislationSeen();
  const marked = useRef(false);

  // İlk yüklemeden sonra ziyaret kaydedilir: bu ziyarette "Yeni" rozetleri
  // görünür, sonraki ziyarette yalnız bundan sonra gelenler yeni olur.
  useEffect(() => {
    if (query.isSuccess && !marked.current) {
      marked.current = true;
      seen.mutate();
    }
  }, [query.isSuccess, seen]);

  const [view, setView] = useState<"feed" | "published">("feed");
  const choose = (f: LegislationFilter) => {
    setView("feed");
    setFilter(f);
    setOffset(0);
  };

  const page = query.data;
  const groups = page ? groupByIssue(page.items) : [];

  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <TabStrip aria-label={t("legislation.filter_label")}>
          <TabStripItem
            selected={view === "feed" && filter === "relevant"}
            onClick={() => choose("relevant")}
            data-testid="legislation-filter-relevant"
          >
            {t("legislation.filter_relevant")}
          </TabStripItem>
          <TabStripItem
            selected={view === "feed" && filter === "all"}
            onClick={() => choose("all")}
            data-testid="legislation-filter-all"
          >
            {t("legislation.filter_all")}
          </TabStripItem>
          <TabStripItem
            selected={view === "published"}
            onClick={() => setView("published")}
            data-testid="legislation-filter-published"
          >
            {t("legislation.filter_published")}
          </TabStripItem>
        </TabStrip>
        {page && page.new_count > 0 ? (
          <Badge variant="warning" data-testid="legislation-new-count">
            {t("legislation.new_count", { count: page.new_count })}
          </Badge>
        ) : null}
      </div>

      {view === "published" ? (
        <PublishedPosts onShare={(post) => setSharing(post)} />
      ) : query.isLoading ? (
        <Loading />
      ) : query.isError || !page ? (
        <ErrorState
          title={t("legislation.load_failed")}
          onRetry={() => void query.refetch()}
        />
      ) : page.items.length === 0 ? (
        <EmptyState
          title={
            filter === "relevant"
              ? t("legislation.empty_relevant_title")
              : t("legislation.empty_title")
          }
          description={
            filter === "relevant"
              ? t("legislation.empty_relevant")
              : t("legislation.empty")
          }
          action={
            filter === "relevant" ? (
              <Button variant="outline" onClick={() => choose("all")}>
                {t("legislation.show_all")}
              </Button>
            ) : undefined
          }
        />
      ) : (
        <>
          {groups.map((g) => (
            <section
              key={`${g.date}-${g.repeated}`}
              aria-labelledby={`issue-${g.date}-${g.repeated}`}
              className="flex flex-col gap-2"
            >
              <h2
                id={`issue-${g.date}-${g.repeated}`}
                className="text-text-2 flex items-center gap-2 text-sm font-semibold"
              >
                <span className="text-foreground">
                  {formatIssueDate(g.date, locale)}
                </span>
                <span aria-hidden>·</span>
                <span>{t("legislation.gazette")}</span>
                {g.repeated ? (
                  <Badge variant="secondary">{t("legislation.repeated")}</Badge>
                ) : null}
              </h2>
              <ul className="bg-card divide-line border-line divide-y overflow-hidden rounded-xl border">
                {g.items.map((it) => (
                  <Row
                    key={it.uuid}
                    item={it}
                    canWrite={canWrite}
                    onApprove={() => setApproving(it)}
                    onShare={(post) => setSharing(post)}
                    selected={!!it.post && selected.includes(it.post.uuid)}
                    onSelect={(post, on) =>
                      setSelected((s) =>
                        on
                          ? [...s.filter((x) => x !== post), post]
                          : s.filter((x) => x !== post),
                      )
                    }
                  />
                ))}
              </ul>
            </section>
          ))}
          <Pager
            offset={offset}
            count={page.items.length}
            total={page.total}
            onChange={setOffset}
          />
        </>
      )}

      {selected.length > 0 ? (
        <div
          className="bg-card sticky bottom-4 z-10 flex flex-wrap items-center gap-2 rounded-xl border px-4 py-3 shadow-lg"
          data-testid="legislation-bulk-bar"
        >
          <span className="mr-auto text-sm font-medium">
            {t("legislation.selected", { count: selected.length })}
          </span>
          <Button
            size="sm"
            className="bg-[#1f8f4e] text-white hover:bg-[#19773f]"
            onClick={() => void bulk.whatsapp(selected)}
          >
            <MessageCircle className="size-4" aria-hidden />
            {t("legislation.share_whatsapp")}
          </Button>
          <Button
            size="sm"
            variant="outline"
            onClick={() => void bulk.copy(selected)}
            data-testid="legislation-bulk-copy"
          >
            <Copy className="size-4" aria-hidden />
            {t("legislation.copy_text")}
          </Button>
          <Button
            size="sm"
            variant="ghost"
            onClick={() => setSelected([])}
            aria-label={t("legislation.clear_selection")}
          >
            <X className="size-4" aria-hidden />
          </Button>
        </div>
      ) : null}

      {approving ? (
        <ApproveDialog
          item={approving}
          summariesOn={page?.summaries_on ?? false}
          onClose={() => setApproving(null)}
          onApproved={(post) => setSharing(post)}
        />
      ) : null}
      {sharing ? (
        <ShareDialog post={sharing} onClose={() => setSharing(null)} />
      ) : null}
    </div>
  );
}

function Row({
  item,
  canWrite,
  onApprove,
  onShare,
  selected,
  onSelect,
}: {
  item: LegislationItem;
  canWrite: boolean;
  onApprove: () => void;
  onShare: (post: string) => void;
  selected: boolean;
  onSelect: (post: string, on: boolean) => void;
}) {
  const { t } = useLocale();
  const post = item.post?.status === "published" ? item.post : null;
  return (
    <li
      className="flex flex-col gap-3 px-4 py-4 sm:flex-row sm:items-start sm:gap-6 sm:px-5"
      data-testid="legislation-item"
    >
      {post ? (
        <Checkbox
          className="mt-1 hidden sm:flex"
          checked={selected}
          onCheckedChange={(v) => onSelect(post.uuid, v === true)}
          aria-label={t("legislation.select", { title: item.title })}
          data-testid="legislation-select"
        />
      ) : null}
      <div className="flex min-w-0 flex-1 flex-col gap-1.5">
        <div className="text-text-2 flex flex-wrap items-center gap-2 text-xs font-medium tracking-wide uppercase">
          <span>{kindLabel(item.kind) || t("legislation.kind_unknown")}</span>
          {item.new ? (
            <Badge variant="warning" className="normal-case">
              {t("legislation.new")}
            </Badge>
          ) : null}
        </div>
        <a
          href={item.url}
          target="_blank"
          rel="noopener noreferrer"
          className="group text-foreground hover:text-brand-text inline-flex items-start gap-1.5 text-[15px] leading-snug font-semibold"
        >
          <span>{item.title}</span>
          <ExternalLink
            className="text-text-2 mt-0.5 size-3.5 shrink-0 opacity-70 group-hover:opacity-100"
            aria-label={t("legislation.open_original")}
          />
        </a>
        {item.summary ? (
          <p className="text-text-2 flex gap-1.5 text-sm leading-relaxed">
            <Sparkles
              className="text-brand-text mt-0.5 size-3.5 shrink-0"
              aria-hidden
            />
            <span>{item.summary}</span>
          </p>
        ) : null}
        {item.tags.length > 0 ? (
          <ul
            className="flex flex-wrap gap-1.5 pt-0.5"
            aria-label={t("legislation.tags")}
          >
            {item.tags.map((tag) => (
              <li
                key={tag}
                className="bg-brand/10 text-brand-text rounded-full px-2 py-0.5 text-xs font-medium"
              >
                {tag}
              </li>
            ))}
          </ul>
        ) : null}
      </div>
      <div className="flex shrink-0 items-center gap-2 sm:pt-5">
        {post ? (
          <Button
            size="sm"
            variant="outline"
            onClick={() => onShare(post.uuid)}
            data-testid="legislation-share"
          >
            <Share2 className="size-4" aria-hidden />
            {t("legislation.share")}
          </Button>
        ) : null}
        {item.post ? (
          <span
            className="inline-flex items-center gap-1.5 text-sm font-medium text-emerald-800 dark:text-emerald-300"
            data-testid="legislation-approved"
          >
            <CheckCircle2 className="size-4" aria-hidden />
            {t("legislation.approved")}
          </span>
        ) : canWrite ? (
          <Button
            size="sm"
            variant={item.relevant ? "default" : "outline"}
            onClick={onApprove}
            data-testid="legislation-approve"
          >
            {t("legislation.approve")}
          </Button>
        ) : null}
      </div>
    </li>
  );
}

function Pager({
  offset,
  count,
  total,
  onChange,
}: {
  offset: number;
  count: number;
  total: number;
  onChange: (offset: number) => void;
}) {
  const { t } = useLocale();
  if (total <= PAGE_SIZE) return null;
  return (
    <div className="flex items-center justify-between gap-3 text-sm">
      <span className="text-text-2">
        {t("legislation.range", {
          from: offset + 1,
          to: offset + count,
          total,
        })}
      </span>
      <div className="flex gap-2">
        <Button
          variant="outline"
          size="sm"
          disabled={offset === 0}
          onClick={() => onChange(Math.max(0, offset - PAGE_SIZE))}
        >
          {t("legislation.prev")}
        </Button>
        <Button
          variant="outline"
          size="sm"
          disabled={offset + count >= total}
          onClick={() => onChange(offset + PAGE_SIZE)}
        >
          {t("legislation.next")}
        </Button>
      </div>
    </div>
  );
}
