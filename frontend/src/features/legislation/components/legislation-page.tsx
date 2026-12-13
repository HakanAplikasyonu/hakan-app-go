"use client";

import {
  CheckCircle2,
  Copy,
  ExternalLink,
  Flag,
  MessageCircle,
  Search,
  Share2,
  Sparkles,
  X,
} from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";

import { EmptyState } from "@/components/common/empty-state";
import { ErrorState } from "@/components/common/error-state";
import { EntityPage } from "@/components/entity";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { FilterChip } from "@/components/ui/filter-chip";
import { Input } from "@/components/ui/input";
import { SelectField } from "@/components/ui/select-field";
import { Skeleton } from "@/components/ui/skeleton";
import { TabStrip, TabStripItem } from "@/components/ui/tab-strip";
import { permissions } from "@/config/permissions";
import { TenantForbidden } from "@/features/tenant/components/tenant-forbidden";
import { useDebounce } from "@/hooks/use-debounce";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import {
  PAGE_SIZE,
  useLegislation,
  useMarkLegislationSeen,
} from "../hooks/use-legislation";
import {
  CATEGORIES,
  DATE_RANGES,
  STATUSES,
  formatIssueDate,
  groupByIssue,
  importance,
  istanbulToday,
  kindLabel,
  rangeFrom,
  relativeDay,
  summaryLead,
  type Category,
  type DateRange,
  type Status,
} from "../lib/feed";
import type {
  LegislationFilter,
  LegislationItem,
} from "../services/legislation.service";
import { ApproveDialog } from "./approve-dialog";
import { LegislationPreview, useAudienceLine } from "./legislation-preview";
import { PublishedPosts } from "./published-posts";
import { ShareDialog, useBulkShare } from "./share-dialog";

/**
 * `/t/{slug}/mevzuat` (#1167): Resmî Gazete'nin günlük maddeleri, gün gün
 * (Bugün, Dün, …). Varsayılan "İlgili": vergi, SGK, e-belge gibi ofisi
 * ilgilendiren maddeler. Arama, konu çipleri (Vergi, KDV, SGK…), durum
 * (okunmamış / onay bekleyen / onaylanan / yayında) ve tarih süzgeçleri
 * sunucuda uygulanır. "Yeni" rozeti kullanıcının son ziyaretinden sonra
 * gelenlerde; sayfa açılınca ziyaret kaydedilir.
 */
export function LegislationPage() {
  const { t } = useLocale();
  return (
    <EntityPage
      title={t("legislation.title")}
      description={t("legislation.description")}
      permission={permissions.tenant.settings.read}
      forbiddenFallback={<TenantForbidden />}
    >
      <Feed />
    </EntityPage>
  );
}

function Feed() {
  const { t, tp, locale } = useLocale();
  const { can } = usePermission();
  const canWrite = can(permissions.tenant.settings.write);
  const [filter, setFilter] = useState<LegislationFilter>("relevant");
  const [search, setSearch] = useState("");
  const [category, setCategory] = useState<Category | "">("");
  const [status, setStatus] = useState<Status | "">("");
  const [range, setRange] = useState<DateRange | "">("");
  const [approving, setApproving] = useState<LegislationItem | null>(null);
  const [sharing, setSharing] = useState<string | null>(null);
  const [previewing, setPreviewing] = useState<LegislationItem | null>(null);
  const [selected, setSelected] = useState<string[]>([]);
  const bulk = useBulkShare();
  const q = useDebounce(search.trim(), 300);
  const today = useMemo(() => istanbulToday(), []);
  const listQuery = useMemo(
    () => ({ filter, q, category, status, from: rangeFrom(range, today) }),
    [filter, q, category, status, range, today],
  );
  // Sayfa konumu süzgece bağlı: süzgeç değişince ilk sayfaya dönülür.
  const key = JSON.stringify(listQuery);
  const [paging, setPaging] = useState({ key, offset: 0 });
  const offset = paging.key === key ? paging.offset : 0;
  const setOffset = (o: number) => setPaging({ key, offset: o });
  const query = useLegislation(listQuery, offset);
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
  };
  const filtered = !!(q || category || status || range);
  const clearFilters = () => {
    setSearch("");
    setCategory("");
    setStatus("");
    setRange("");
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
      ) : (
        <>
          <div
            className="bg-card border-line flex flex-col gap-3 rounded-xl border p-3 sm:p-4"
            data-testid="legislation-toolbar"
          >
            <div className="flex flex-col gap-2 md:flex-row md:items-center">
              <div className="relative min-w-0 flex-1">
                <Search
                  className="text-text-3 pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2"
                  aria-hidden
                />
                <Input
                  type="search"
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                  placeholder={t("legislation.search_placeholder")}
                  aria-label={t("legislation.search_label")}
                  maxLength={100}
                  className="pl-9"
                  data-testid="legislation-search"
                />
              </div>
              <div className="grid grid-cols-2 gap-2 md:flex">
                <SelectField
                  value={status}
                  onValueChange={(v) => setStatus(v as Status | "")}
                  options={[
                    { value: "", label: t("legislation.state_any") },
                    ...STATUSES.map((s) => ({
                      value: s,
                      label: t(`legislation.state_${s}`),
                    })),
                  ]}
                  aria-label={t("legislation.state_label")}
                  className="w-full md:w-44"
                  data-testid="legislation-status"
                />
                <SelectField
                  value={range}
                  onValueChange={(v) => setRange(v as DateRange | "")}
                  options={[
                    { value: "", label: t("legislation.range_any") },
                    ...DATE_RANGES.map((r) => ({
                      value: r,
                      label: t(`legislation.range_${r}`),
                    })),
                  ]}
                  aria-label={t("legislation.range_label")}
                  className="w-full md:w-40"
                  data-testid="legislation-range"
                />
              </div>
            </div>
            <div
              role="group"
              aria-label={t("legislation.category_label")}
              className="-mx-1 flex [scrollbar-width:none] gap-1.5 overflow-x-auto px-1 pb-0.5"
            >
              <FilterChip
                pressed={category === ""}
                onPressedChange={() => setCategory("")}
                className="shrink-0 rounded-full px-3.5"
                data-testid="legislation-category-all"
              >
                {t("legislation.category_all")}
              </FilterChip>
              {CATEGORIES.map((c) => (
                <FilterChip
                  key={c}
                  pressed={category === c}
                  onPressedChange={(on) => setCategory(on ? c : "")}
                  className="shrink-0 rounded-full px-3.5"
                  data-testid={`legislation-category-${c}`}
                >
                  {t(`legislation.category_${c}`)}
                </FilterChip>
              ))}
            </div>
          </div>

          {page ? (
            <div className="-mt-1 flex items-center justify-between gap-3 text-sm">
              <p
                className="text-text-2"
                aria-live="polite"
                data-testid="legislation-result-count"
              >
                {tp("legislation.result_count", page.total)}
              </p>
              {filtered ? (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={clearFilters}
                  data-testid="legislation-clear-filters"
                >
                  <X className="size-4" aria-hidden />
                  {t("legislation.clear_filters")}
                </Button>
              ) : null}
            </div>
          ) : null}

          {query.isLoading ? (
            <FeedSkeleton />
          ) : query.isError || !page ? (
            <ErrorState
              title={t("legislation.load_failed")}
              onRetry={() => void query.refetch()}
            />
          ) : page.items.length === 0 ? (
            filtered ? (
              <EmptyState
                title={t("legislation.empty_filtered_title")}
                description={t("legislation.empty_filtered")}
                action={
                  <Button variant="outline" onClick={clearFilters}>
                    {t("legislation.clear_filters")}
                  </Button>
                }
              />
            ) : (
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
            )
          ) : (
            <div
              className={cn(
                "flex flex-col gap-6 transition-opacity",
                query.isPlaceholderData && "opacity-60",
              )}
            >
              {groups.map((g) => {
                const id = `issue-${g.date}-${g.repeated}`;
                const rel = relativeDay(g.date, today);
                return (
                  <section
                    key={id}
                    aria-labelledby={id}
                    className="flex flex-col gap-2.5"
                    data-testid="legislation-day"
                  >
                    <h2
                      id={id}
                      className="flex flex-wrap items-baseline gap-x-2 gap-y-1 px-1"
                    >
                      <span className="font-display text-foreground text-base font-bold">
                        {rel
                          ? t(`legislation.${rel}`)
                          : formatIssueDate(g.date, locale)}
                      </span>
                      {rel ? (
                        <span className="text-text-2 text-sm">
                          {formatIssueDate(g.date, locale)}
                        </span>
                      ) : null}
                      <span className="text-text-3 text-xs">
                        · {t("legislation.gazette")}
                      </span>
                      {g.repeated ? (
                        <Badge variant="secondary">
                          {t("legislation.repeated")}
                        </Badge>
                      ) : null}
                      <span className="text-text-3 ml-auto text-xs tabular-nums">
                        {tp("legislation.result_count", g.items.length)}
                      </span>
                    </h2>
                    <ul className="bg-card divide-line border-line divide-y overflow-hidden rounded-xl border">
                      {g.items.map((it) => (
                        <Row
                          key={it.uuid}
                          item={it}
                          canWrite={canWrite}
                          onApprove={() => setApproving(it)}
                          onPreview={() => setPreviewing(it)}
                          onShare={(post) => setSharing(post)}
                          selected={
                            !!it.post && selected.includes(it.post.uuid)
                          }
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
                );
              })}
              <Pager
                offset={offset}
                count={page.items.length}
                total={page.total}
                onChange={setOffset}
              />
            </div>
          )}
        </>
      )}

      {selected.length > 0 ? (
        <div
          className="bg-card sticky bottom-4 z-10 flex flex-wrap items-center gap-2 rounded-xl border px-4 py-3 shadow-lg"
          data-testid="legislation-bulk-bar"
        >
          <span className="mr-auto text-sm font-medium">
            {tp("legislation.selected", selected.length)}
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

      <LegislationPreview
        item={
          previewing
            ? (page?.items.find((x) => x.uuid === previewing.uuid) ??
              previewing)
            : null
        }
        canWrite={canWrite}
        summariesOn={page?.summaries_on ?? false}
        onClose={() => setPreviewing(null)}
        onApprove={(it) => {
          setPreviewing(null);
          setApproving(it);
        }}
        onShare={(post) => {
          setPreviewing(null);
          setSharing(post);
        }}
      />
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

const IMPORTANCE_BAR = {
  high: "bg-amber-500",
  medium: "bg-brand/45",
  low: "bg-transparent",
} as const;

function Row({
  item,
  canWrite,
  onApprove,
  onPreview,
  onShare,
  selected,
  onSelect,
}: {
  item: LegislationItem;
  canWrite: boolean;
  onApprove: () => void;
  onPreview: () => void;
  onShare: (post: string) => void;
  selected: boolean;
  onSelect: (post: string, on: boolean) => void;
}) {
  const { t } = useLocale();
  const audience = useAudienceLine()(item.tags);
  const post = item.post?.status === "published" ? item.post : null;
  const level = importance(item.tags, item.kind);
  const lead = summaryLead(item.summary);
  return (
    <li
      className="hover:bg-surface-2/60 relative flex cursor-pointer flex-col gap-3 py-4 pr-4 pl-5 transition-colors sm:flex-row sm:items-start sm:gap-5 sm:pr-5 sm:pl-6"
      data-testid="legislation-item"
      data-importance={level}
      onClick={(e) => {
        // Satırın boş yerine tıklayınca okuma görünümü; düğme ve bağlantılar kendi işini yapar.
        if ((e.target as HTMLElement).closest("a,button,[role=checkbox]"))
          return;
        onPreview();
      }}
    >
      <span
        aria-hidden
        className={cn(
          "absolute inset-y-3 left-0 w-1 rounded-r-full",
          IMPORTANCE_BAR[level],
        )}
      />
      {post ? (
        <Checkbox
          className="mt-1 hidden sm:flex"
          checked={selected}
          onCheckedChange={(v) => onSelect(post.uuid, v === true)}
          aria-label={t("legislation.select", { title: item.title })}
          data-testid="legislation-select"
        />
      ) : (
        // Seçilemeyen satır da aynı sütunu ayırır; böylece tüm satırlar hizalı.
        <span
          aria-hidden
          className="mt-1 hidden size-4 shrink-0 sm:block"
          data-testid="legislation-select-spacer"
        />
      )}
      <div className="flex min-w-0 flex-1 flex-col gap-1.5">
        <div className="flex flex-wrap items-center gap-2 text-xs">
          <span className="text-text-2 font-semibold tracking-wide uppercase">
            {kindLabel(item.kind) || t("legislation.kind_unknown")}
          </span>
          {level === "high" ? (
            <Badge
              variant="warning"
              className="gap-1"
              data-testid="legislation-priority"
            >
              <Flag className="size-3" aria-hidden />
              {t("legislation.importance_high")}
            </Badge>
          ) : null}
          {/* Onaylanan / yayımlanan madde artık "Yeni" değildir: yanında durum yazar. */}
          {item.new && !item.post ? (
            <span
              className="bg-brand-tint text-brand-text rounded-md px-2 py-0.5 font-medium"
              data-testid="legislation-new"
            >
              {t("legislation.new")}
            </span>
          ) : null}
        </div>
        <div className="flex min-w-0 items-start gap-1.5">
          <Button
            variant="ghost"
            onClick={onPreview}
            className="text-foreground hover:text-brand-text h-auto min-w-0 shrink justify-start rounded-sm p-0 text-left text-[15px] leading-snug font-semibold break-words whitespace-normal hover:bg-transparent max-md:min-h-0"
            data-testid="legislation-preview-open"
          >
            {item.title}
          </Button>
          <a
            href={item.url}
            target="_blank"
            rel="noopener noreferrer"
            className="text-text-2 hover:text-brand-text mt-0.5 shrink-0 rounded-sm opacity-70 hover:opacity-100"
            aria-label={t("legislation.open_original")}
          >
            <ExternalLink className="size-3.5" aria-hidden />
          </a>
        </div>
        {lead ? (
          <p
            className="text-text-2 flex gap-1.5 text-sm leading-relaxed"
            data-testid="legislation-summary"
          >
            <Sparkles
              className="text-brand-text mt-1 size-3.5 shrink-0"
              aria-hidden
            />
            <span className="line-clamp-2">{lead}</span>
          </p>
        ) : audience ? (
          <p className="text-text-2 text-sm" data-testid="legislation-audience">
            {audience}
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
      <div className="flex shrink-0 flex-wrap items-center gap-2 sm:flex-col sm:items-end sm:pt-5">
        {item.post ? (
          <span
            className="inline-flex items-center gap-1.5 text-sm font-medium text-emerald-800 dark:text-emerald-300"
            data-testid="legislation-approved"
          >
            <CheckCircle2 className="size-4" aria-hidden />
            {post
              ? t("legislation.status_published")
              : t("legislation.approved")}
          </span>
        ) : canWrite ? (
          <Button
            size="sm"
            variant="outline"
            onClick={onApprove}
            data-testid="legislation-approve"
          >
            {t("legislation.approve")}
          </Button>
        ) : null}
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
      </div>
    </li>
  );
}

/** Yüklenirken akışın iskeleti: bir gün başlığı ve üç satır. */
function FeedSkeleton() {
  return (
    <div className="flex flex-col gap-2.5" aria-hidden>
      <Skeleton className="h-5 w-48" />
      <div className="border-line divide-line divide-y overflow-hidden rounded-xl border">
        {[0, 1, 2].map((i) => (
          <div key={i} className="flex flex-col gap-2 px-5 py-4">
            <Skeleton className="h-3 w-24" />
            <Skeleton className="h-4 w-4/5" />
            <Skeleton className="h-3 w-3/5" />
          </div>
        ))}
      </div>
    </div>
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
