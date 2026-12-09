"use client";

import {
  AlertTriangle,
  ArrowLeft,
  Check,
  ChevronsDown,
  FileText,
  Keyboard,
  Pencil,
  ScrollText,
  Sparkles,
  Undo2,
  Wand2,
  X,
} from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import {
  memo,
  Suspense,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import { toast } from "sonner";

import { EmptyState } from "@/components/common/empty-state";
import { ErrorState } from "@/components/common/error-state";
import { GuvenOlcegi } from "@/components/hakan";
import type { GuvenKaynagi } from "@/components/hakan";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Hint } from "@/components/ui/hint";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { Slider } from "@/components/ui/slider";
import { TabStrip, TabStripItem } from "@/components/ui/tab-strip";
import { permissions } from "@/config/permissions";
import { routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useIsMobile } from "@/hooks/use-mobile";
import { useUrlParam } from "@/hooks/use-url-param";
import { formatMoney } from "@/lib/decimal";
import { cn } from "@/lib/utils";
import { date as formatDate } from "@/lib/utils/format";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import { useAccountMemoryActions } from "../hooks/use-account-memory";
import { useEngagementDirectory } from "../hooks/use-engagement-directory";
import {
  accountValue,
  confidenceOf,
  correctedAccountValue,
  suggestionContext,
  useCounterpartyCodeHistory,
  useDecisionErrorText,
  useReviewSuggestions,
  useReviewThreshold,
  valueLabel,
} from "../hooks/use-review";
import {
  usePlanChecks,
  usePrefetchReviewItem,
  useQueueDecision,
} from "../hooks/use-review-queue";
import {
  ACCOUNT_KIND,
  BANK_ACCOUNT_KIND,
  duplicateDocuments,
  effectiveCode,
  isBlocking,
  RECEIPT_KIND,
  reasonOf,
  shortcutAction,
  suggestionWarnings,
  tierOf,
  TIERS,
  type ReviewWarning,
  type Tier,
} from "../lib/review-queue";
import { invoiceTypeLabel } from "../lib/ubl-codes";
import { periodLabel, useOfficePeriod } from "../period";
import {
  REVIEW_PAGE_MAX,
  type ReviewSuggestion,
} from "../services/review.service";
import { useEngagementScope, useInvoiceHref } from "../engagement-scope";
import { ENGAGEMENT_PARAM } from "./engagement-picker";
import { InboxWorkspace } from "./inbox-workspace";
import { ReviewTaxpayers, useReviewTaxpayers } from "./review-taxpayers";
import { FilterSelect, Figure } from "./office-ui";
import { ReviewCounts } from "./review-counts";
import { ReviewGrid, ReviewHeading } from "./review-grid";
import { CodePicker, ValueEditor } from "./review-code-picker";
import {
  hasDocument,
  ReviewDocument,
  ReviewPosting,
  WarningList,
} from "./review-posting";
import {
  humanRationale,
  kindTitle,
  lineTypeLabel,
  matchSummary,
  suggestionTitle,
} from "../lib/suggestion-label";

/** Süzgeçte her zaman görünen öneri türleri (liste gelmeden de seçilebilir). */
const KNOWN_KINDS = [
  ACCOUNT_KIND,
  BANK_ACCOUNT_KIND,
  "bank_match",
  RECEIPT_KIND,
  "reconciliation",
];

/** Bulk decisions run a few at a time (not 100 requests at once). */
/** Önerinin dayanağı: kural, geçmiş kararlar, yapay zekâ, belge, girdi. */
const REASON_KEY: Record<ReturnType<typeof reasonOf>, string> = {
  rule: "office.review.reason_rule",
  history: "office.review.reason_history",
  ai: "office.review.reason_ai",
  document: "office.review.reason_document",
  input: "office.review.reason_input",
};

const BULK_CONCURRENCY = 4;
const DOC_PREF_KEY = "review.show-document";

type DecisionKind = "accepted" | "corrected" | "rejected";

type Decision = {
  suggestion: ReviewSuggestion;
  kind: DecisionKind;
  code: string;
  /** The server confirmed the decision (only then can it be undone). */
  settled: boolean;
  reverted: boolean;
};

const undoable = (d: Decision) => d.settled && !d.reverted;

/** Status of the suggestion after the decision (reopen needs it). */
const statusAfter = (k: DecisionKind) =>
  k === "accepted" ? "accepted" : k === "corrected" ? "corrected" : "rejected";

function Kbd({
  children,
  className,
  spoken = false,
}: {
  children: React.ReactNode;
  className?: string;
  /** Kısayol listesinde okunur; düğme içinde süs (ad "Onayla" kalır). */
  spoken?: boolean;
}) {
  return (
    <kbd
      aria-hidden={spoken ? undefined : true}
      className={cn(
        "bg-muted text-muted-foreground inline-flex h-5 min-w-5 items-center justify-center rounded border px-1 font-mono text-[10px] font-medium",
        className,
      )}
    >
      {children}
    </kbd>
  );
}

type Tone = "approved" | "review" | "warning";

function toneOf(c: number, threshold: number): Tone {
  return c >= threshold ? "approved" : c >= 0.6 ? "review" : "warning";
}

const toneBg = {
  approved: "bg-status-approved",
  review: "bg-status-review",
  warning: "bg-status-warning",
} as const;
const toneText = {
  approved: "text-status-approved",
  review: "text-amber-700 dark:text-status-review",
  warning: "text-status-warning",
} as const;

function ConfidenceMeter({
  value,
  threshold,
}: {
  value: number;
  threshold: number;
}) {
  const tone = toneOf(value, threshold);
  return (
    <div className="flex items-center gap-2">
      <div className="bg-muted relative h-2 w-40 overflow-hidden rounded-full">
        <div
          className={cn(
            "h-full rounded-full transition-[width] duration-300",
            toneBg[tone],
          )}
          style={{ width: `${Math.round(value * 100)}%` }}
        />
        <span
          className="bg-foreground/60 absolute top-[-3px] h-[14px] w-px"
          style={{ left: `${threshold * 100}%` }}
          aria-hidden
        />
      </div>
      <Figure className={cn("text-xs", toneText[tone])}>
        %{Math.round(value * 100)}
      </Figure>
    </div>
  );
}

function directionKey(direction?: string) {
  return direction === "incoming" || direction === "outgoing"
    ? `office.review_api.direction_${direction}`
    : undefined;
}

/** Önerinin kaynağı, güven ölçeğinin ipucu için. */
function kaynakOf(s: ReviewSuggestion): GuvenKaynagi | undefined {
  switch (reasonOf(s)) {
    case "history":
      return "gecmis";
    case "rule":
      return "kural";
    case "ai":
      return "model";
    case "input":
      return "girdi";
    default:
      return undefined;
  }
}

function counterpartyKeyOf(s: ReviewSuggestion) {
  const v = s.provenance.inputs?.counterparty_key;
  return typeof v === "string" && v ? v : undefined;
}

/** Önerinin kanıt zinciri (G12): kaynak satır → öneren → güven → eşik. */
function EvidenceChain({
  s,
  threshold,
}: {
  s: ReviewSuggestion;
  threshold: number;
}) {
  const { t } = useLocale();
  const ctx = suggestionContext(s);
  const lineBits = [
    lineTypeLabel(ctx.lineType, t)
      ? t("office.review_api.line_type", {
          type: lineTypeLabel(ctx.lineType, t) ?? "",
        })
      : undefined,
    ctx.taxRate ? `KDV %${ctx.taxRate}` : undefined,
    ctx.lineNo
      ? t("office.review_api.invoice_line", { line: ctx.lineNo })
      : undefined,
  ].filter(Boolean);
  // Kural anahtarı ("global:line_goods") ve model adı ("demo-ocr")
  // gösterilmez (#378, #576): müşavire teknik ad bir şey söylemez.
  const steps = [
    {
      icon: ScrollText,
      title: t("office.studio.ev_line"),
      body: (
        <>
          {ctx.itemName
            ? `“${ctx.itemName}”`
            : (matchSummary(s, t) ?? suggestionTitle(s, t))}
          {lineBits.length ? (
            <span className="text-muted-foreground block text-xs">
              {lineBits.join(" · ")}
            </span>
          ) : null}
        </>
      ),
    },
    {
      icon: Sparkles,
      title: `${t("office.studio.ev_source")}: ${t(REASON_KEY[reasonOf(s)])}`,
      body: (
        <>
          {humanRationale(s.rationale, t) ||
            t("office.review_api.no_rationale")}
        </>
      ),
    },
  ];
  return (
    <ol className="relative space-y-3">
      <span
        className="bg-border absolute top-2 bottom-2 left-[11px] w-px"
        aria-hidden
      />
      {steps.map((step) => (
        <li key={step.title} className="relative flex gap-3">
          <span className="bg-card relative z-10 flex size-6 shrink-0 items-center justify-center rounded-full border">
            <step.icon className="text-muted-foreground size-3.5" aria-hidden />
          </span>
          <div className="min-w-0 text-sm">
            <div className="text-muted-foreground text-xs">{step.title}</div>
            <div className="break-words">{step.body}</div>
          </div>
        </li>
      ))}
      <li className="relative flex gap-3">
        <span className="bg-card relative z-10 flex size-6 shrink-0 items-center justify-center rounded-full border">
          <span
            className={cn(
              "size-2 rounded-full",
              toneBg[toneOf(confidenceOf(s), threshold)],
            )}
          />
        </span>
        <div className="text-sm">
          <div className="text-muted-foreground text-xs">
            {t("office.studio.ev_confidence", {
              threshold: Math.round(threshold * 100),
            })}
          </div>
          <ConfidenceMeter value={confidenceOf(s)} threshold={threshold} />
        </div>
      </li>
    </ol>
  );
}

/**
 * "Bu karşı tarafla geçmiş": mükellefin kararlarında aynı karşı taraf için
 * uygulanan satır kodları (en çok kullanılan önce). Sunucu bütün kararlardan
 * sayar; kuyruğun ilk sayfasıyla sınırlı değil (#669 L).
 */
function useCounterpartyHistory(s: ReviewSuggestion | undefined) {
  const key = s ? counterpartyKeyOf(s) : undefined;
  const query = useCounterpartyCodeHistory(
    s?.engagement_uuid ?? undefined,
    key,
  );
  return useMemo(
    () =>
      key
        ? (query.data?.items ?? []).map(
            (x) => [x.account_code, x.uses] as const,
          )
        : [],
    [query.data, key],
  );
}

/** Kuyruk satırı: yalnız kendi önerisi ya da seçimi değişince çizilir. */
const QueueRow = memo(function QueueRow({
  s,
  index,
  on,
  checked,
  selectable,
  taxpayer,
  warned,
  onSelect,
  onCheck,
}: {
  s: ReviewSuggestion;
  index: number;
  on: boolean;
  checked: boolean;
  selectable: boolean;
  taxpayer?: string;
  warned: boolean;
  onSelect: (i: number) => void;
  onCheck: (uuid: string, on: boolean) => void;
}) {
  const { t } = useLocale();
  const c = suggestionContext(s);
  const title = suggestionTitle(s, t);
  return (
    <li data-index={index} className="flex items-stretch gap-1">
      {selectable ? (
        <span className="flex w-7 shrink-0 items-center justify-center">
          <Checkbox
            checked={checked}
            onCheckedChange={(v) => onCheck(s.uuid, v === true)}
            aria-label={t("office.review.select_item", { title })}
          />
        </span>
      ) : null}
      <Button
        variant="ghost"
        aria-current={on ? "true" : undefined}
        onClick={() => onSelect(index)}
        className={cn(
          "h-auto min-h-14 min-w-0 flex-1 justify-start gap-3 rounded-md px-3 py-2 text-start font-normal whitespace-normal has-[>svg]:px-3",
          on
            ? "bg-brand-tint hover:bg-brand-tint shadow-[inset_3px_0_0_var(--color-brand)]"
            : "hover:bg-surface-2",
        )}
      >
        <GuvenOlcegi deger={confidenceOf(s)} kaynak={kaynakOf(s)} />
        <span className="min-w-0 flex-1">
          <span className="flex items-center gap-1.5">
            <span className="block min-w-0 flex-1 truncate text-sm font-semibold">
              {title}
            </span>
            {warned ? (
              <AlertTriangle
                className="text-warn size-3.5 shrink-0"
                aria-hidden
              />
            ) : null}
          </span>
          <span className="text-text-2 flex gap-2 text-xs">
            <span className="min-w-0 flex-1 truncate">
              {[
                c.itemName ? c.counterparty : undefined,
                matchSummary(s, t),
                taxpayer,
              ]
                .filter(Boolean)
                .join(" · ")}
            </span>
            <Figure className="shrink-0 font-semibold">
              {valueLabel(s.proposed_value)}
            </Figure>
          </span>
          {warned ? (
            <span className="sr-only">
              {t("office.review.row_has_warning")}
            </span>
          ) : null}
        </span>
      </Button>
    </li>
  );
});

function QueueSkeleton() {
  return (
    <div className="space-y-1 p-2" aria-hidden>
      {Array.from({ length: 8 }, (_, i) => (
        <div key={i} className="flex items-center gap-3 px-2 py-2">
          <Skeleton className="size-4 rounded-full" />
          <div className="flex-1 space-y-1.5">
            <Skeleton className="h-3.5 w-3/4" />
            <Skeleton className="h-3 w-1/2" />
          </div>
        </div>
      ))}
    </div>
  );
}

function DetailSkeleton() {
  return (
    <div className="flex flex-col gap-4" aria-hidden>
      <Skeleton className="h-4 w-40" />
      <Skeleton className="h-8 w-2/3" />
      <div className="grid gap-3 xl:grid-cols-2">
        <Skeleton className="h-40 w-full" />
        <Skeleton className="h-40 w-full" />
      </div>
      <Skeleton className="h-11 w-96 max-w-full" />
    </div>
  );
}

/** Belge panelinin açık / kapalı tercihi (D tuşu), tarayıcıda saklanır. */
const docPrefListeners = new Set<() => void>();
function readDocPref() {
  try {
    return window.localStorage.getItem(DOC_PREF_KEY) !== "0";
  } catch {
    return true;
  }
}
function subscribeDocPref(fn: () => void) {
  docPrefListeners.add(fn);
  return () => {
    docPrefListeners.delete(fn);
  };
}

function useDocumentPreference() {
  const show = useSyncExternalStore(subscribeDocPref, readDocPref, () => true);
  const toggle = useCallback(() => {
    try {
      window.localStorage.setItem(DOC_PREF_KEY, readDocPref() ? "0" : "1");
    } catch {
      // storage unavailable: the panel stays as it is
    }
    docPrefListeners.forEach((fn) => fn());
  }, []);
  return [show, toggle] as const;
}

/** Keys the queue never takes over: typing, sliders, menus, dialogs. */
function ownsKeys(el: HTMLElement | null) {
  if (!el) return false;
  if (
    el.isContentEditable ||
    ["INPUT", "TEXTAREA", "SELECT"].includes(el.tagName)
  )
    return true;
  return !!el.closest(
    '[role="dialog"],[role="alertdialog"],[role="listbox"],[role="menu"],[role="slider"],[role="combobox"],[role="grid"]',
  );
}

type BulkPlan = {
  items: ReviewSuggestion[];
  source: "selection" | "threshold";
};

function ReviewWorkspaceInner() {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const invoiceHref = useInvoiceHref({ carry: false });
  const { can } = usePermission();
  // Karar yetkisi (#569): stajyer kuyruğu görür ama onaylayamaz, düzeltemez,
  // reddedemez; düğmeler yerine nedeni gösterilir.
  const canDecide = can(permissions.tenant.review.decide);
  const params = useSearchParams();
  const isMobile = useIsMobile();
  const threshold = useReviewThreshold();
  const directory = useEngagementDirectory();
  const { period } = useOfficePeriod();
  const invoiceFilter = params.get("invoice") ?? undefined;

  // ?taxpayer=<engagement> (co-pilot, #392) opens the queue on one taxpayer;
  // mükellef detayının İnceleme sekmesinde mükellef sabit (#468).
  const scope = useEngagementScope();
  // Süzgeçler adreste (#669 D): geri tuşuyla dönünce aynı kuyruk açılır.
  const [urlEngagement, setEngagement] = useUrlParam(ENGAGEMENT_PARAM, "all");
  const engagement = scope ?? urlEngagement;
  const [kind, setKind] = useUrlParam("kind", "all");
  const [tier, setTier] = useUrlParam<Tier>("tier", "all", TIERS);
  // Sayfalama (#669 B): kuyruk 100'er yüklenir; sunucu en düşük güveni önce
  // verir, sayfalar o sırayı sürdürür. Süzgeç değişince başa dönülür.
  const [page, setPage] = useState(0);
  const [selected, setSelected] = useState<ReadonlySet<string>>(new Set());
  const filterKey = `${engagement}|${kind}|${period ?? ""}|${invoiceFilter ?? ""}`;
  const [pageFor, setPageFor] = useState(filterKey);
  if (pageFor !== filterKey) {
    setPageFor(filterKey);
    setPage(0);
    setSelected(new Set());
  }
  const scopeFilter = {
    engagement: engagement === "all" ? undefined : engagement,
    kind: kind === "all" ? undefined : kind,
    period,
    invoice: invoiceFilter,
  };
  // Mükellef bazında sayılar (#710): seçili mükellefin işi bitince sıradaki.
  const byTaxpayer = useReviewTaxpayers({
    kind: scopeFilter.kind,
    period: scopeFilter.period,
  });
  const nextTaxpayer =
    scope || engagement === "all"
      ? undefined
      : byTaxpayer.data?.items.find(
          (x) => x.engagement_uuid !== engagement && x.total > 0,
        );
  const query = useReviewSuggestions({
    status: "pending",
    ...scopeFilter,
    limit: REVIEW_PAGE_MAX,
    offset: page * REVIEW_PAGE_MAX,
  });
  // Son sayfa kararlarla boşalınca bir önceki sayfaya dönülür.
  if (
    page > 0 &&
    query.data &&
    !query.isPlaceholderData &&
    query.data.items.length === 0
  )
    setPage(page - 1);
  const decision = useQueueDecision();
  const errorText = useDecisionErrorText();
  const prefetch = usePrefetchReviewItem();

  /** Kararı sunucuya gitmekte olan öneriler (çift Enter aynı öneriye gitmez). */
  const [inFlight, setInFlight] = useState<ReadonlySet<string>>(new Set());
  const [cursor, setCursor] = useState(0);
  // Tıklanan öneri kimliğiyle tutulur: liste yeniden gelip sıra değişince
  // (süzgeç, yenileme) seçim başka bir öneriye kaymaz (#397).
  const [pinned, setPinned] = useState<string>();
  const [log, setLog] = useState<Decision[]>([]);
  const [picking, setPicking] = useState(false);
  const [editing, setEditing] = useState(false);
  const [ruleOnCorrect, setRuleOnCorrect] = useState(false);
  const [help, setHelp] = useState(false);
  // Toplu onay eşiği açılışta %80 (#780): %95'te kuyruk doluyken "öneri
  // yok" görünüyordu.
  const [bulkAt, setBulkAt] = useState(80);
  const [bulkBusy, setBulkBusy] = useState(false);
  const [bulkPlan, setBulkPlan] = useState<BulkPlan | null>(null);
  const [undoBusy, setUndoBusy] = useState(false);
  const [ruleBusy, setRuleBusy] = useState(false);
  const [detailOpen, setDetailOpen] = useState(false);
  const [showDoc, toggleDoc] = useDocumentPreference();
  const listRef = useRef<HTMLDivElement>(null);
  const detailRef = useRef<HTMLHeadingElement>(null);
  const articleRef = useRef<HTMLElement>(null);
  const focusAfter = useRef(false);

  const items = useMemo(() => query.data?.items ?? [], [query.data]);
  // En düşük güven önce (OfisKuyruk).
  const pending = useMemo(
    () =>
      items
        .filter((s) => !inFlight.has(s.uuid))
        .sort((a, b) => confidenceOf(a) - confidenceOf(b)),
    [items, inFlight],
  );

  // Uyarılar: plan denetimi (mükellef başına), olası mükerrer.
  const checks = usePlanChecks(items);
  const duplicates = useMemo(() => duplicateDocuments(items), [items]);
  const warnings = useMemo(() => {
    const out = new Map<string, ReviewWarning[]>();
    for (const s of items) {
      const w = suggestionWarnings(
        s,
        s.engagement_uuid ? checks.get(s.engagement_uuid) : undefined,
        duplicates,
      );
      if (w.length) out.set(s.uuid, w);
    }
    return out;
  }, [items, checks, duplicates]);
  const warnedOf = useCallback(
    (s: ReviewSuggestion) => (warnings.get(s.uuid) ?? []).some(isBlocking),
    [warnings],
  );

  const tierCounts = useMemo(() => {
    const out = { low: 0, mid: 0, warn: 0 };
    for (const s of pending) {
      const k = tierOf(confidenceOf(s));
      if (k === "low" || k === "mid") out[k] += 1;
      if (warnedOf(s)) out.warn += 1;
    }
    return out;
  }, [pending, warnedOf]);
  const queue = useMemo(
    () =>
      tier === "all"
        ? pending
        : tier === "warn"
          ? pending.filter(warnedOf)
          : pending.filter((s) => tierOf(confidenceOf(s)) === tier),
    [pending, tier, warnedOf],
  );
  const pinnedAt = pinned ? queue.findIndex((s) => s.uuid === pinned) : -1;
  if (pinnedAt >= 0 && pinnedAt !== cursor) setCursor(pinnedAt);
  const index =
    pinnedAt >= 0 ? pinnedAt : Math.min(cursor, Math.max(queue.length - 1, 0));
  const current = queue[index];
  const next = queue[index + 1];
  const currentValue = current ? accountValue(current.proposed_value) : {};
  const isLineAccount = !!current && current.kind === ACCOUNT_KIND;
  const canCorrect =
    isLineAccount || (!!current && current.kind === BANK_ACCOUNT_KIND);
  const canCorrectValue = !!current && current.kind === RECEIPT_KIND;
  const canFix = (canCorrect || canCorrectValue) && canDecide;
  const cpKey = current ? counterpartyKeyOf(current) : undefined;
  const canRule =
    canCorrect &&
    canDecide &&
    !!cpKey &&
    can(permissions.tenant.accountRules.write);
  const thresholdPicked = useMemo(
    () => queue.filter((s) => confidenceOf(s) * 100 >= bulkAt),
    [queue, bulkAt],
  );
  const selectedItems = useMemo(
    () => queue.filter((s) => selected.has(s.uuid)),
    [queue, selected],
  );
  const history = useCounterpartyHistory(isLineAccount ? current : undefined);
  const memory = useAccountMemoryActions(slug, current?.engagement_uuid ?? "");
  const promote = memory.promote.mutateAsync;
  const currentCheck = current?.engagement_uuid
    ? checks.get(current.engagement_uuid)
    : undefined;
  const currentWarnings = current ? (warnings.get(current.uuid) ?? []) : [];
  const currentName =
    currentValue.code && currentCheck?.names[currentValue.code]
      ? currentCheck.names[currentValue.code]
      : currentValue.name;

  // Sıradaki önerinin belgesi önceden yüklenir.
  useEffect(() => {
    prefetch(current);
    prefetch(next);
  }, [current, next, prefetch]);

  const flight = useCallback(
    (uuid: string, on: boolean) =>
      setInFlight((h) => {
        const n = new Set(h);
        if (on) n.add(uuid);
        else n.delete(uuid);
        return n;
      }),
    [],
  );
  const patchLog = useCallback(
    (uuid: string, patch: Partial<Decision> | null) =>
      setLog((l) =>
        patch === null
          ? l.filter((d) => d.suggestion.uuid !== uuid)
          : l.map((d) => (d.suggestion.uuid === uuid ? { ...d, ...patch } : d)),
      ),
    [],
  );
  const { mutateAsync } = decision;

  /** Karardan sonra odak yeni kartın başlığına (klavye akışı kopmaz). */
  const keepFocus = useCallback(() => {
    const a = document.activeElement;
    focusAfter.current =
      !a || a === document.body || !!articleRef.current?.contains(a);
  }, []);

  const decide = useCallback(
    (
      kind: DecisionKind,
      override?: { code: string; name?: string; raw?: boolean },
    ) => {
      if (!current || inFlight.has(current.uuid)) return Promise.resolve(false);
      const s = current;
      const code = override?.code ?? valueLabel(s.proposed_value);
      keepFocus();
      flight(s.uuid, true);
      setLog((l) => [
        { suggestion: s, kind, code, settled: false, reverted: false },
        ...l.filter((d) => d.suggestion.uuid !== s.uuid),
      ]);
      // mutateAsync: per-call settlement (mutate's callbacks fire only for
      // the latest call when decisions overlap).
      return mutateAsync(
        kind === "corrected" && override
          ? {
              suggestion: s,
              action: "correct",
              // Fiş alanı düz metin değer alır (#569); hesap kodu öneri
              // biçimini korur.
              value: override.raw
                ? override.code
                : correctedAccountValue(
                    s.proposed_value,
                    override.code,
                    override.name,
                  ),
              reason: t("office.review_api.reason_correct"),
            }
          : kind === "rejected"
            ? {
                suggestion: s,
                action: "reject",
                reason: t("office.review_api.reason_reject"),
              }
            : { suggestion: s, action: "accept" },
      )
        .then(
          () => {
            patchLog(s.uuid, { settled: true });
            return true;
          },
          (err: unknown) => {
            patchLog(s.uuid, null);
            toast.error(errorText(err));
            return false;
          },
        )
        .finally(() => flight(s.uuid, false));
    },
    [current, inFlight, mutateAsync, flight, patchLog, errorText, keepFocus, t],
  );

  /**
   * "Kural yap": karar verilir, ardından bu karşı taraf hep bu koda işlensin
   * diye kural yazılır (kural adayı terfisiyle aynı uç, #310).
   */
  const decideWithRule = useCallback(
    async (override?: { code: string; name?: string }) => {
      if (!current || !cpKey || ruleBusy) return;
      const s = current;
      const ctx = suggestionContext(s);
      const code = override?.code ?? currentValue.code;
      if (!code) return;
      setRuleBusy(true);
      try {
        const ok = await decide(override ? "corrected" : "accepted", override);
        if (!ok) return;
        await promote({
          counterparty_key: cpKey,
          counterparty_name: ctx.counterparty,
          direction:
            ctx.direction === "incoming" || ctx.direction === "outgoing"
              ? ctx.direction
              : undefined,
          account_code: code,
        });
        toast.success(
          t("office.review.rule_created", {
            name: ctx.counterparty ?? "",
            code,
          }),
        );
      } catch (err) {
        toast.error(errorText(err));
      } finally {
        setRuleBusy(false);
      }
    },
    [
      current,
      cpKey,
      ruleBusy,
      currentValue.code,
      decide,
      promote,
      errorText,
      t,
    ],
  );

  // Geri al: kişinin son kararı (onay, düzeltme ya da ret) geri çevrilir,
  // öneri kuyruğa döner ve seçili olur; yeniden karar verilir.
  const undoTarget = log.find(undoable);
  const undo = useCallback(() => {
    if (undoBusy || !undoTarget) return;
    const s = undoTarget.suggestion;
    const code = undoTarget.code;
    setUndoBusy(true);
    mutateAsync({
      suggestion: s,
      action: "reopen",
      from: statusAfter(undoTarget.kind),
      reason: t("office.review_api.reason_revert"),
    })
      .then(
        () => {
          patchLog(s.uuid, { reverted: true });
          setPinned(s.uuid);
          focusAfter.current = true;
          toast.success(t("office.review.reopened_toast", { code }));
        },
        (err: unknown) => toast.error(errorText(err)),
      )
      .finally(() => setUndoBusy(false));
  }, [undoBusy, undoTarget, mutateAsync, patchLog, errorText, t, setPinned]);

  const runBulk = async (picked: ReviewSuggestion[]) => {
    if (!picked.length) return;
    setBulkBusy(true);
    let ok = 0;
    let failed = 0;
    let lastError: unknown;
    const work = [...picked];
    const one = async () => {
      for (let s = work.shift(); s; s = work.shift()) {
        const item = s;
        flight(item.uuid, true);
        try {
          await mutateAsync({ suggestion: item, action: "accept" });
          ok += 1;
          setLog((l) => [
            {
              suggestion: item,
              kind: "accepted",
              code: valueLabel(item.proposed_value),
              settled: true,
              reverted: false,
            },
            ...l,
          ]);
        } catch (err) {
          failed += 1;
          lastError = err;
        } finally {
          flight(item.uuid, false);
        }
      }
    };
    await Promise.all(
      Array.from({ length: Math.min(BULK_CONCURRENCY, picked.length) }, one),
    );
    setBulkBusy(false);
    setSelected(new Set());
    if (failed) {
      toast.error(
        t("office.review_api.bulk_partial", {
          ok,
          failed,
          reason: errorText(lastError),
        }),
      );
    } else {
      toast.success(t("office.review_api.bulk_done", { count: ok }));
    }
  };

  const select = useCallback(
    (i: number) => {
      setCursor(i);
      setPinned(queue[i]?.uuid);
      setPicking(false);
      setEditing(false);
      if (isMobile) setDetailOpen(true);
      requestAnimationFrame(() =>
        detailRef.current?.focus({ preventScroll: !isMobile }),
      );
    },
    [queue, isMobile, setCursor, setPinned],
  );
  const check = useCallback(
    (uuid: string, on: boolean) =>
      setSelected((cur) => {
        const n = new Set(cur);
        if (on) n.add(uuid);
        else n.delete(uuid);
        return n;
      }),
    [setSelected],
  );
  const move = useCallback(
    (delta: number) => {
      setPinned(undefined);
      setPicking(false);
      setEditing(false);
      setCursor((c) =>
        Math.max(
          0,
          Math.min(Math.min(c, queue.length - 1) + delta, queue.length - 1),
        ),
      );
    },
    [queue.length, setCursor, setPinned],
  );

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const el = e.target as HTMLElement | null;
      if (ownsKeys(el)) return;
      const action = shortcutAction(e);
      if (!action) return;
      // Enter on a link or button keeps its own meaning (open, press).
      if (
        e.key === "Enter" &&
        el?.closest("a,button,[role=button],[role=checkbox],[role=tab]")
      )
        return;
      if (picking || editing || bulkBusy || bulkPlan) return;
      switch (action) {
        case "next":
        case "skip":
          move(1);
          break;
        case "prev":
          move(-1);
          break;
        case "help":
          setHelp((h) => !h);
          break;
        case "toggle_document":
          toggleDoc();
          break;
        case "approve":
          if (!canDecide) return;
          void decide("accepted");
          break;
        case "approve_rule":
          if (!canDecide || !canRule) return;
          void decideWithRule();
          break;
        case "reject":
          if (!canDecide) return;
          void decide("rejected");
          break;
        case "edit":
          if (!canDecide) return;
          if (canCorrect) setPicking(true);
          else if (canCorrectValue) setEditing(true);
          else return;
          break;
        case "undo":
          if (!canDecide) return;
          undo();
          break;
        case "toggle_select":
          if (!canDecide || !current) return;
          check(current.uuid, !selected.has(current.uuid));
          break;
      }
      e.preventDefault();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [
    canDecide,
    decide,
    decideWithRule,
    undo,
    picking,
    editing,
    bulkBusy,
    bulkPlan,
    canCorrect,
    canCorrectValue,
    canRule,
    move,
    toggleDoc,
    check,
    current,
    selected,
  ]);

  useEffect(() => {
    listRef.current
      ?.querySelector(`[data-index="${index}"]`)
      ?.scrollIntoView({ block: "nearest" });
  }, [index]);

  // Karar ya da geri alma sonrası odak yeni kartın başlığında.
  const currentUuid = current?.uuid;
  useEffect(() => {
    if (!focusAfter.current || !currentUuid) return;
    focusAfter.current = false;
    detailRef.current?.focus({ preventScroll: true });
  }, [currentUuid]);

  const active = log.filter((d) => !d.reverted);
  // Başlıktaki sayı sunucunun toplamı: kararla birlikte önbellekte azalır,
  // menüdeki ve mükellef seçimindeki sayıyla aynı tanım.
  const total = query.data?.total ?? 0;
  // Sunucuya giden karar önbellekten düşene kadar (bir an) sayılmaz.
  const sending = items.reduce((n, s) => n + (inFlight.has(s.uuid) ? 1 : 0), 0);
  const left = Math.max(total - sending, 0);
  const pageFrom = total === 0 ? 0 : page * REVIEW_PAGE_MAX + 1;
  const pageTo = page * REVIEW_PAGE_MAX + items.length;
  const filtered =
    engagement !== "all" || kind !== "all" || !!period || !!invoiceFilter;

  const ctx = current ? suggestionContext(current) : undefined;
  const taxpayer = current?.engagement_uuid
    ? directory.entries.get(current.engagement_uuid)
    : undefined;
  const dirKey = directionKey(ctx?.direction);
  const showDetail = !isMobile || detailOpen;
  const showList = !isMobile || !detailOpen;
  const withDocument = !!current && hasDocument(current);
  const docSide = withDocument && showDoc;
  // Önerilen değer düğmesi: hesap kodunda kod seçici, fiş alanında değer
  // kutusu açar (#569).
  const valueButton = current ? (
    <Button
      variant="ghost"
      onClick={() =>
        canDecide &&
        (canCorrect ? setPicking(true) : canCorrectValue && setEditing(true))
      }
      className={cn(
        "group h-auto w-full flex-wrap items-baseline justify-start gap-x-3 gap-y-0 rounded-md border border-dashed p-3 text-start font-normal whitespace-normal transition-colors hover:bg-transparent",
        canFix && "hover:border-brand",
      )}
    >
      {/* Erişilebilir ad görünen metinden (kod + hesap adı) oluşur;
          ipucu yalnızca ekran okuyucuya (axe
          label-content-name-mismatch, #383). */}
      <span className="sr-only">{t("office.review.code_button_prefix")}</span>
      <Figure className="text-2xl font-semibold break-all">
        {valueLabel(current.proposed_value)}
      </Figure>
      {currentName ? (
        <span className="text-text-2 text-sm">{currentName}</span>
      ) : null}
      {canFix ? (
        <>
          <span className="sr-only">{t("office.review.code_button_hint")}</span>
          <Pencil
            className="text-muted-foreground ms-auto size-3.5"
            aria-hidden
          />
        </>
      ) : null}
    </Button>
  ) : null;

  const clearFilters = () => {
    setTier("all");
    if (!scope) setEngagement("all");
    setKind("all");
  };

  let detail: React.ReactNode;
  if (query.isLoading) {
    detail = (
      <div className="bg-card min-h-80 rounded-lg border p-4" aria-busy="true">
        <DetailSkeleton />
      </div>
    );
  } else if (query.isError) {
    detail = (
      <ErrorState
        className="h-full"
        title={t("office.review_api.load_error")}
        description={query.error.message}
        onRetry={() => void query.refetch()}
        retryLabel={t("common.retry")}
      />
    );
  } else if (!current || !ctx) {
    const tierEmpty = pending.length > 0 && queue.length === 0;
    detail = (
      <EmptyState
        className="bg-card h-full min-h-80 rounded-lg border"
        title={
          tierEmpty
            ? t("office.review.tier_empty_title")
            : active.length
              ? t("office.studio.done_title")
              : t("office.review_empty")
        }
        description={
          tierEmpty
            ? t("office.review.tier_empty_body")
            : active.length
              ? t("office.studio.done_body", { count: active.length })
              : filtered
                ? t("office.review.empty_filtered")
                : t("office.review_empty_description")
        }
        action={
          tierEmpty || undoTarget || nextTaxpayer || (filtered && !scope) ? (
            <div className="flex flex-wrap justify-center gap-2">
              {tierEmpty ? (
                <Button variant="outline" onClick={() => setTier("all")}>
                  {t("office.review.show_all")}
                </Button>
              ) : null}
              {undoTarget && canDecide ? (
                <Button variant="outline" onClick={undo} disabled={undoBusy}>
                  <Undo2 className="size-4" />
                  {t("office.studio.undo")}
                </Button>
              ) : null}
              {nextTaxpayer ? (
                <Button
                  onClick={() => {
                    setEngagement(nextTaxpayer.engagement_uuid);
                    setCursor(0);
                    setPinned(undefined);
                  }}
                >
                  {t("office.review.next_taxpayer", {
                    name:
                      directory.entries.get(nextTaxpayer.engagement_uuid)
                        ?.title ?? "—",
                    count: nextTaxpayer.total,
                  })}
                </Button>
              ) : !tierEmpty && filtered && !scope && !active.length ? (
                <Button variant="outline" onClick={clearFilters}>
                  {t("office.review.clear_filters")}
                </Button>
              ) : null}
            </div>
          ) : undefined
        }
      />
    );
  } else {
    const ruleLabel = t("office.review.rule_for_counterparty");
    const invoiceUuid = ctx.invoiceUuid;
    detail = (
      <div
        className={cn(
          "grid min-w-0 items-start gap-4",
          docSide && "2xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]",
        )}
      >
        <article
          key={current.uuid}
          ref={articleRef}
          aria-labelledby="review-detail-title"
          className="flex min-w-0 flex-col gap-4"
        >
          <div className="flex flex-wrap items-center gap-2 text-xs">
            {isMobile ? (
              <Button
                variant="ghost"
                size="sm"
                className="-ms-2 h-11"
                onClick={() => setDetailOpen(false)}
              >
                <ArrowLeft className="size-4" />
                {t("office.review.back_to_list")}
              </Button>
            ) : null}
            {ctx.invoiceType ? (
              <span className="bg-brand-tint text-brand-text rounded-md px-2.5 py-0.5 font-semibold">
                {invoiceTypeLabel(ctx.invoiceType, t)}
              </span>
            ) : null}
            <span className="text-muted-foreground">
              {[
                dirKey ? t(dirKey) : undefined,
                current.period
                  ? periodLabel(current.period, locale)
                  : undefined,
              ]
                .filter(Boolean)
                .join(" · ")}
            </span>
            <span
              className="text-muted-foreground ms-auto tabular-nums"
              data-testid="review-position"
            >
              {t("office.review.position", {
                n: index + 1 + page * REVIEW_PAGE_MAX,
                total: String(total),
              })}
            </span>
          </div>

          <div className="min-w-0">
            <h2
              id="review-detail-title"
              ref={detailRef}
              tabIndex={-1}
              className="font-display text-2xl leading-tight font-semibold tracking-tight outline-none"
            >
              {ctx.counterparty ?? ctx.itemName ?? suggestionTitle(current, t)}
            </h2>
            <p className="text-text-2 text-sm">
              {taxpayer && current.engagement_uuid && !scope ? (
                // Genel kuyrukta mükellef adı mükellefin İnceleme sekmesine (#469).
                <Link
                  href={routes.tenant.engagementReview(
                    slug,
                    current.engagement_uuid,
                  )}
                  className="hover:underline"
                >
                  {t("office.review.taxpayer", { name: taxpayer.title })}
                </Link>
              ) : taxpayer ? (
                t("office.review.taxpayer", { name: taxpayer.title })
              ) : null}
              {invoiceUuid ? (
                <>
                  {taxpayer ? " · " : null}
                  <Link
                    href={invoiceHref(invoiceUuid, current.engagement_uuid)}
                    className="text-brand-text font-medium hover:underline"
                  >
                    {t("office.review_api.invoice_link")}
                  </Link>
                </>
              ) : null}
            </p>
          </div>

          <section className="bg-card space-y-3 rounded-lg border p-4">
            <div className="flex flex-wrap items-center gap-2">
              <h3 className="text-sm font-semibold">
                {suggestionTitle(current, t)}
              </h3>
              <span className="bg-surface-2 text-text-2 rounded-md border px-2 py-0.5 text-xs">
                {t(REASON_KEY[reasonOf(current)])}
              </span>
              <GuvenOlcegi
                deger={confidenceOf(current)}
                kaynak={kaynakOf(current)}
                etiketli
                className="ms-auto"
              />
            </div>
            {canCorrectValue ? (
              <ValueEditor
                key={current.uuid}
                field={current.target_field}
                initial={valueLabel(current.proposed_value)}
                open={editing}
                onOpenChange={setEditing}
                onSave={(v) => {
                  setEditing(false);
                  if (v === valueLabel(current.proposed_value)) {
                    void decide("accepted");
                  } else {
                    void decide("corrected", { code: v, raw: true });
                  }
                }}
              >
                {valueButton}
              </ValueEditor>
            ) : (
              <CodePicker
                engagement={current.engagement_uuid ?? undefined}
                current={currentValue.code}
                open={picking}
                onOpenChange={setPicking}
                onPick={(code, name) => {
                  setPicking(false);
                  const withRule = ruleOnCorrect && canRule;
                  setRuleOnCorrect(false);
                  if (withRule) {
                    void decideWithRule(
                      code === currentValue.code ? undefined : { code, name },
                    );
                  } else if (code === currentValue.code) {
                    void decide("accepted");
                  } else {
                    void decide("corrected", { code, name });
                  }
                }}
                footer={
                  canRule ? (
                    <Label className="flex min-h-11 items-center gap-2 text-sm font-normal">
                      <Checkbox
                        checked={ruleOnCorrect}
                        onCheckedChange={(v) => setRuleOnCorrect(v === true)}
                      />
                      {ruleLabel}
                    </Label>
                  ) : undefined
                }
              >
                {valueButton}
              </CodePicker>
            )}
            <WarningList warnings={currentWarnings} />

            {canDecide ? null : (
              <p
                role="note"
                className="bg-surface-2 text-text-2 rounded-md border px-4 py-3 text-sm"
                data-testid="review-no-decide"
              >
                {t("office.review.no_decide_permission")}
              </p>
            )}
            <div
              className={cn(
                "flex flex-wrap items-center gap-2",
                !canDecide && "hidden",
              )}
            >
              <Button
                onClick={() => void decide("accepted")}
                className="bg-brand text-on-brand hover:bg-brand/90 h-10 px-5"
                disabled={bulkBusy}
              >
                <Check className="size-4" />
                {t("office.approve")}
                <Kbd className="border-on-brand/30 bg-on-brand/15 text-inherit">
                  ↵
                </Kbd>
              </Button>
              <Hint
                label={
                  canFix
                    ? undefined
                    : current.kind === "bank_match"
                      ? t("office.review.correct_unavailable_bank_match")
                      : t("office.review.correct_unavailable")
                }
                wrap={!canFix || bulkBusy}
              >
                <Button
                  variant="outline"
                  onClick={() =>
                    canCorrect ? setPicking(true) : setEditing(true)
                  }
                  className="h-10"
                  disabled={!canFix || bulkBusy}
                >
                  <Pencil className="size-4" />
                  {canCorrectValue
                    ? t("office.review.correct_value")
                    : t("office.review.correct")}{" "}
                  <Kbd>E</Kbd>
                </Button>
              </Hint>
              {canRule ? (
                <Hint label={ruleLabel} wrap={bulkBusy || ruleBusy}>
                  <Button
                    variant="outline"
                    onClick={() => void decideWithRule()}
                    className="h-10"
                    disabled={bulkBusy || ruleBusy}
                  >
                    <Wand2 className="size-4" />
                    {t("office.review.make_rule")} <Kbd>⇧↵</Kbd>
                  </Button>
                </Hint>
              ) : null}
              <Button
                variant="ghost"
                onClick={() => void decide("rejected")}
                className="h-10"
                disabled={bulkBusy}
              >
                <X className="size-4" />
                {t("office.reject")} <Kbd>R</Kbd>
              </Button>
              <Button
                variant="ghost"
                onClick={() => move(1)}
                className="h-10"
                disabled={index >= queue.length - 1}
              >
                <ChevronsDown className="size-4" />
                {t("office.review.skip")} <Kbd>S</Kbd>
              </Button>
            </div>
            <p className="text-muted-foreground hidden flex-wrap items-center gap-x-3 gap-y-1 text-xs md:flex">
              <span className="inline-flex items-center gap-1">
                <Kbd>J</Kbd>
                <Kbd>K</Kbd> {t("office.review.hint_move")}
              </span>
              {canDecide ? (
                <span className="inline-flex items-center gap-1">
                  <Kbd>Z</Kbd> {t("office.review.undo_hint")}
                </span>
              ) : null}
              {withDocument ? (
                <span className="inline-flex items-center gap-1">
                  <Kbd>D</Kbd> {t("office.review.hint_document")}
                </span>
              ) : null}
              <span className="inline-flex items-center gap-1">
                <Kbd>?</Kbd> {t("office.studio.shortcuts")}
              </span>
            </p>
          </section>

          {invoiceUuid && current.engagement_uuid && isLineAccount ? (
            <ReviewPosting
              suggestion={current}
              engagement={current.engagement_uuid}
              invoice={invoiceUuid}
              check={currentCheck}
            />
          ) : null}

          <div className="grid gap-3 xl:grid-cols-2">
            <section className="bg-card rounded-lg border p-4">
              <h3 className="mb-2 text-sm font-semibold">
                {t("office.studio.ev_line")}
              </h3>
              <div className="text-base font-medium break-words">
                {suggestionTitle(current, t)}
              </div>
              {matchSummary(current, t) ? (
                <p className="text-text-2 mt-1 text-sm">
                  {matchSummary(current, t)}
                </p>
              ) : null}
              {ctx.taxRate || lineTypeLabel(ctx.lineType, t) || ctx.lineNo ? (
                <Figure className="text-muted-foreground mt-1 block text-xs">
                  {[
                    lineTypeLabel(ctx.lineType, t)
                      ? t("office.review_api.line_type", {
                          type: lineTypeLabel(ctx.lineType, t) ?? "",
                        })
                      : undefined,
                    ctx.taxRate ? `KDV %${ctx.taxRate}` : undefined,
                    ctx.lineNo
                      ? t("office.review_api.invoice_line", {
                          line: ctx.lineNo,
                        })
                      : undefined,
                  ]
                    .filter(Boolean)
                    .join(" · ")}
                </Figure>
              ) : null}
              {ctx.invoiceNumber || ctx.lineAmount || ctx.invoiceTotal ? (
                // Belge bilgisi (#569): kayıt hangi faturadan, ne kadar.
                <Figure className="text-text-2 mt-1 block text-xs">
                  {[
                    ctx.invoiceNumber
                      ? t("office.review.document", {
                          number: ctx.invoiceNumber,
                        })
                      : undefined,
                    ctx.issueDate ? formatDate(ctx.issueDate) : undefined,
                    ctx.counterpartyTaxId
                      ? `VKN ${ctx.counterpartyTaxId}`
                      : undefined,
                    ctx.lineAmount
                      ? t("office.review.line_amount", {
                          amount: formatMoney(ctx.lineAmount, "TRY"),
                        })
                      : undefined,
                    ctx.invoiceTotal
                      ? t("office.review.document_total", {
                          amount: formatMoney(ctx.invoiceTotal, "TRY"),
                        })
                      : undefined,
                  ]
                    .filter(Boolean)
                    .join(" · ")}
                </Figure>
              ) : null}
            </section>

            <section className="bg-card rounded-lg border p-4">
              <h3 className="mb-3 text-sm font-semibold">
                {t("office.studio.why")}
              </h3>
              <EvidenceChain s={current} threshold={threshold} />
            </section>
          </div>

          {isLineAccount ? (
            <section className="bg-card rounded-lg border p-4">
              <h3 className="mb-2 text-sm font-semibold">
                {t("office.studio.ev_history")}
              </h3>
              {history.length ? (
                <ul className="flex flex-wrap gap-2">
                  {history.map(([code, n]) => (
                    <li
                      key={code}
                      className="bg-surface-2 rounded-md border px-2.5 py-1 text-xs"
                    >
                      <Figure className="font-semibold">{code}</Figure>
                      <span className="text-text-2"> · {n}×</span>
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="text-text-2 text-sm">
                  {t("office.review.history_none")}
                </p>
              )}
            </section>
          ) : null}
        </article>

        {docSide ? (
          <aside
            aria-label={t("office.review.document_panel")}
            className="bg-card min-w-0 rounded-lg border p-3 2xl:sticky 2xl:top-4"
            data-testid="review-document"
          >
            <div className="mb-2 flex items-center justify-end">
              <Button size="sm" variant="ghost" onClick={toggleDoc}>
                {t("office.review.hide_document")} <Kbd>D</Kbd>
              </Button>
            </div>
            <ReviewDocument suggestion={current} />
          </aside>
        ) : null}
        {withDocument && !showDoc ? (
          <Button
            size="sm"
            variant="outline"
            className="justify-self-start"
            onClick={toggleDoc}
          >
            <FileText className="size-4" />
            {t("office.review.show_document")} <Kbd>D</Kbd>
          </Button>
        ) : null}
      </div>
    );
  }

  const bulkSource: BulkPlan | null = selectedItems.length
    ? { items: selectedItems, source: "selection" }
    : thresholdPicked.length
      ? { items: thresholdPicked, source: "threshold" }
      : null;

  return (
    <div className="flex min-h-0 flex-col gap-3">
      <ReviewCounts scope={scopeFilter} pending={left} filtered={filtered} />
      {scope ? null : (
        <ReviewTaxpayers
          kind={scopeFilter.kind}
          period={scopeFilter.period}
          selected={engagement}
          onSelect={(v) => {
            setEngagement(v);
            setCursor(0);
            setPinned(undefined);
          }}
        />
      )}
      <header className="flex flex-wrap items-center gap-3">
        <ReviewHeading scoped={!!scope} />
        {query.isLoading ? (
          <Skeleton className="h-6 w-32" />
        ) : (
          <span
            className="bg-surface-2 rounded-md border px-2.5 py-0.5 font-mono text-xs font-semibold tabular-nums"
            aria-live="polite"
          >
            {t("office.review_pending", { count: left })}
          </span>
        )}
        <ReviewViewSwitch view="queue" />
        {total > REVIEW_PAGE_MAX ? (
          <div
            className="flex items-center gap-1 text-xs tabular-nums"
            data-testid="review-pager"
          >
            <span className="text-muted-foreground">
              {t("office.review.page_range", {
                from: String(pageFrom),
                to: String(pageTo),
                total: String(total),
              })}
            </span>
            <Button
              size="sm"
              variant="ghost"
              className="pointer-coarse:h-11"
              disabled={page === 0 || query.isPlaceholderData}
              onClick={() => {
                setPage(page - 1);
                setCursor(0);
                setPinned(undefined);
              }}
            >
              {t("office.review.page_prev")}
            </Button>
            <Button
              size="sm"
              variant="ghost"
              className="pointer-coarse:h-11"
              disabled={pageTo >= total || query.isPlaceholderData}
              onClick={() => {
                setPage(page + 1);
                setCursor(0);
                setPinned(undefined);
              }}
            >
              {t("office.review.page_next")}
            </Button>
          </div>
        ) : null}
        <div
          role="group"
          aria-label={t("office.review.tier_label")}
          className="flex flex-wrap gap-1"
        >
          {(
            [
              ["all", t("office.filter_all")],
              ["low", t("office.review.tier_low", { count: tierCounts.low })],
              ["mid", t("office.review.tier_mid", { count: tierCounts.mid })],
              [
                "warn",
                t("office.review.tier_warn", { count: tierCounts.warn }),
              ],
            ] as const
          ).map(([value, label]) => (
            <Button
              key={value}
              size="sm"
              variant={tier === value ? "secondary" : "ghost"}
              aria-pressed={tier === value}
              className="pointer-coarse:h-11"
              onClick={() => {
                setTier(value);
                setCursor(0);
                setPinned(undefined);
              }}
            >
              {value === "warn" ? (
                <AlertTriangle className="text-warn size-3.5" aria-hidden />
              ) : null}
              {label}
            </Button>
          ))}
        </div>
        <div
          className={cn(
            "ms-auto flex flex-wrap items-center gap-3",
            !showList && "hidden",
          )}
        >
          {scope ? null : (
            <FilterSelect
              label={t("office.col_taxpayer")}
              value={engagement}
              onChange={(v) => {
                setEngagement(v);
                setCursor(0);
                setPinned(undefined);
              }}
              options={[
                { value: "all", label: t("office.filter_all") },
                ...directory.list.map((x) => ({
                  value: x.engagementUuid,
                  label: x.title,
                })),
              ]}
            />
          )}
          <FilterSelect
            label={t("office.review_api.kind")}
            value={kind}
            onChange={(v) => {
              setKind(v);
              setCursor(0);
              setPinned(undefined);
            }}
            options={[
              { value: "all", label: t("office.filter_all") },
              ...Array.from(
                new Set([...KNOWN_KINDS, ...items.map((s) => s.kind), kind]),
              )
                .filter((k) => k !== "all")
                .map((k) => ({
                  value: k,
                  label:
                    k === ACCOUNT_KIND
                      ? t("office.review_api.kind_account")
                      : kindTitle(k, t),
                })),
            ]}
          />
          {invoiceFilter ? (
            <Button asChild size="sm" variant="ghost">
              <Link href="?">{t("office.clear_invoice_filter")}</Link>
            </Button>
          ) : null}
          <Hint
            label={t("office.review_api.undo_hint")}
            wrap={!undoTarget || undoBusy || !canDecide}
          >
            <Button
              variant="outline"
              size="sm"
              onClick={undo}
              disabled={!undoTarget || undoBusy || !canDecide}
              className="pointer-coarse:h-11"
            >
              <Undo2 className="size-4" />
              {t("office.studio.undo")} <Kbd>Z</Kbd>
            </Button>
          </Hint>
          <Button
            variant="ghost"
            size="icon"
            onClick={() => setHelp((h) => !h)}
            aria-label={t("office.studio.shortcuts")}
            aria-expanded={help}
            className="pointer-coarse:size-11"
          >
            <Keyboard className="size-4" />
          </Button>
        </div>
      </header>

      {help ? (
        <div
          className="bg-card text-text-2 grid gap-x-6 gap-y-1 rounded-md border px-4 py-2 text-xs sm:grid-cols-2 lg:grid-cols-4"
          data-testid="review-shortcuts"
        >
          {[
            ["J / ↓", t("office.studio.key_next")],
            ["K / ↑", t("office.studio.key_prev")],
            ["↵ / A", t("office.approve")],
            ["⇧↵ / ⇧A", t("office.review.make_rule")],
            ["E", t("office.review.correct")],
            ["R", t("office.reject")],
            ["S", t("office.review.skip")],
            ["Z", t("office.studio.undo")],
            ["X", t("office.review.key_select")],
            ["D", t("office.review.hint_document")],
            ["?", t("office.studio.shortcuts")],
          ].map(([k, label]) => (
            <span key={k} className="inline-flex items-center gap-1.5">
              <Kbd spoken>{k}</Kbd>
              {label}
            </span>
          ))}
        </div>
      ) : null}

      {showList && canDecide && (query.isLoading || queue.length) ? (
        query.isLoading ? (
          <Skeleton className="h-[58px] w-full rounded-lg" />
        ) : (
          <div className="bg-card flex flex-wrap items-center gap-3 rounded-lg border px-4 py-3">
            <GuvenOlcegi deger={bulkAt / 100} />
            <p className="min-w-0 flex-1 text-sm">
              {selectedItems.length
                ? t("office.review.selected_text", {
                    count: selectedItems.length,
                  })
                : /* Sıfırken "0 öneriyi toplu onayla" yerine ne yapılacağı (#710). */
                  thresholdPicked.length
                  ? t("office.review.bulk_text", {
                      count: thresholdPicked.length,
                      threshold: bulkAt,
                    })
                  : t("office.review.bulk_none", {
                      threshold: bulkAt,
                      count: queue.length,
                    })}
            </p>
            {selectedItems.length ? (
              <Button
                size="sm"
                variant="ghost"
                className="pointer-coarse:h-11"
                onClick={() => setSelected(new Set())}
              >
                {t("office.review.clear_selection")}
              </Button>
            ) : (
              <div className="flex items-center gap-2">
                <Slider
                  className="w-32"
                  min={60}
                  max={99}
                  step={1}
                  value={[bulkAt]}
                  onValueChange={(v) => setBulkAt(v[0] ?? 95)}
                  aria-label={t("office.studio.bulk_label")}
                />
                <Figure className="w-9 text-xs">%{bulkAt}</Figure>
              </div>
            )}
            <Button
              size="sm"
              className="bg-brand text-on-brand hover:bg-brand/90 pointer-coarse:h-11"
              disabled={!bulkSource || bulkBusy}
              onClick={() => bulkSource && setBulkPlan(bulkSource)}
            >
              {bulkBusy
                ? t("office.review_api.bulk_running")
                : selectedItems.length
                  ? t("office.review.selected_action", {
                      count: selectedItems.length,
                    })
                  : thresholdPicked.length
                    ? t("office.review.bulk_action", {
                        count: thresholdPicked.length,
                      })
                    : t("office.review.bulk_action_none")}
            </Button>
          </div>
        )
      ) : null}

      <div className="grid min-h-0 grid-cols-[minmax(0,1fr)] gap-4 md:grid-cols-[300px_minmax(0,1fr)] xl:grid-cols-[340px_minmax(0,1fr)]">
        {showList ? (
          <section
            aria-labelledby="review-queue-title"
            className="bg-card flex min-h-0 flex-col rounded-lg border md:sticky md:top-4 md:max-h-[calc(100svh-6rem)] md:self-start"
          >
            <div className="text-muted-foreground flex items-center gap-1.5 border-b px-3 py-2 text-xs">
              {canDecide && queue.length ? (
                <Checkbox
                  checked={
                    selectedItems.length === queue.length
                      ? true
                      : selectedItems.length
                        ? "indeterminate"
                        : false
                  }
                  onCheckedChange={(v) =>
                    setSelected(
                      v === true
                        ? new Set(queue.map((s) => s.uuid))
                        : new Set(),
                    )
                  }
                  aria-label={t("office.review.select_all")}
                  className="me-1.5"
                />
              ) : null}
              <h2 id="review-queue-title" className="flex-1 font-medium">
                {t("office.review.sorted_low_first")}
              </h2>
              <Kbd>J</Kbd>
              <Kbd>K</Kbd>
            </div>
            {query.isLoading ? (
              <QueueSkeleton />
            ) : query.isError && !isMobile ? (
              // #332: geniş ekranda hatanın ayrıntısı sağ panelde; liste
              // "Bekleyen öneri yok" diyerek yanıltmaz.
              <p className="text-danger p-4 text-sm">
                {t("office.review_api.load_error")}
              </p>
            ) : query.isError ? (
              // Telefonda ayrıntı paneli yok: hata listede gösterilir.
              <ErrorState
                className="m-3 border-0 py-8"
                title={t("office.review_api.load_error")}
                description={query.error.message}
                onRetry={() => void query.refetch()}
                retryLabel={t("common.retry")}
              />
            ) : queue.length === 0 ? (
              <p className="text-text-2 p-4 text-sm">
                {pending.length
                  ? t("office.review.tier_empty_title")
                  : t("office.review_empty")}
              </p>
            ) : (
              <div ref={listRef} className="min-h-0 overflow-y-auto p-1">
                <ul aria-label={t("office.studio.queue")}>
                  {queue.map((s, i) => (
                    <QueueRow
                      key={s.uuid}
                      s={s}
                      index={i}
                      on={i === index}
                      checked={selected.has(s.uuid)}
                      selectable={canDecide}
                      taxpayer={
                        s.engagement_uuid
                          ? directory.entries.get(s.engagement_uuid)?.title
                          : undefined
                      }
                      warned={warnedOf(s)}
                      onSelect={select}
                      onCheck={check}
                    />
                  ))}
                </ul>
              </div>
            )}
          </section>
        ) : null}

        {showDetail ? <div className="min-h-0 min-w-0">{detail}</div> : null}
      </div>

      {log.length ? (
        <section aria-labelledby="review-recent-title" className="text-xs">
          <h2
            id="review-recent-title"
            className="text-muted-foreground mb-1 font-medium"
          >
            {t("office.studio.recent")}
          </h2>
          <ul className="flex flex-wrap gap-x-4 gap-y-1">
            {log.slice(0, 8).map((d) => (
              <li
                key={d.suggestion.uuid}
                className={cn(
                  "flex items-center gap-1.5",
                  (d.reverted || !d.settled) && "text-muted-foreground",
                )}
              >
                {d.reverted ? (
                  <Undo2 className="size-3.5" aria-hidden />
                ) : d.kind === "rejected" ? (
                  <X className="text-danger size-3.5" aria-hidden />
                ) : (
                  <Check className="text-ok size-3.5" aria-hidden />
                )}
                <Figure className={cn(d.reverted && "line-through")}>
                  {d.code}
                </Figure>
                <span>
                  {d.reverted
                    ? t("office.review_api.status_reverted")
                    : d.kind === "corrected"
                      ? t("office.review_api.status_corrected")
                      : d.kind === "rejected"
                        ? t("office.reject")
                        : t("office.approve")}
                </span>
              </li>
            ))}
          </ul>
        </section>
      ) : null}

      <BulkConfirm
        plan={bulkPlan}
        threshold={bulkAt}
        taxpayerTitle={(e) => directory.entries.get(e)?.title ?? "—"}
        onCancel={() => setBulkPlan(null)}
        onConfirm={() => {
          const plan = bulkPlan;
          setBulkPlan(null);
          if (plan) void runBulk(plan.items);
        }}
      />
    </div>
  );
}

/**
 * Toplu onay onayı: kaç öneri, hangi kapsam (seçilenler ya da güven eşiği),
 * kaç mükellef, hangi türler ve ilk birkaç öneri; uyarılı olanlar ayrıca
 * sayılır. Onaylanan her öneri tek tek geri alınabilir.
 */
function BulkConfirm({
  plan,
  threshold,
  taxpayerTitle,
  onCancel,
  onConfirm,
}: {
  plan: BulkPlan | null;
  threshold: number;
  taxpayerTitle: (engagement: string) => string;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  const { t } = useLocale();
  const items = plan?.items ?? [];
  const taxpayers = new Map<string, number>();
  const kinds = new Map<string, number>();
  for (const s of items) {
    if (s.engagement_uuid)
      taxpayers.set(
        s.engagement_uuid,
        (taxpayers.get(s.engagement_uuid) ?? 0) + 1,
      );
    kinds.set(s.kind, (kinds.get(s.kind) ?? 0) + 1);
  }
  const sample = items.slice(0, 6);
  return (
    <AlertDialog open={!!plan} onOpenChange={(v) => !v && onCancel()}>
      <AlertDialogContent className="sm:max-w-lg">
        <AlertDialogHeader>
          <AlertDialogTitle>
            {t("office.review.bulk_confirm_title", { count: items.length })}
          </AlertDialogTitle>
          <AlertDialogDescription>
            {plan?.source === "selection"
              ? t("office.review.bulk_confirm_selection", {
                  count: items.length,
                  taxpayers: taxpayers.size,
                })
              : t("office.review.bulk_confirm_threshold", {
                  count: items.length,
                  threshold,
                  taxpayers: taxpayers.size,
                })}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <div className="space-y-2 text-sm">
          <p className="text-text-2 text-xs">
            {[...kinds.entries()]
              .map(
                ([k, n]) =>
                  `${k === ACCOUNT_KIND ? t("office.review_api.kind_account") : kindTitle(k, t)} ${n}`,
              )
              .join(" · ")}
          </p>
          <ul
            className="divide-y rounded-md border text-xs"
            data-testid="review-bulk-sample"
          >
            {sample.map((s) => (
              <li key={s.uuid} className="flex items-center gap-2 px-3 py-1.5">
                <span className="min-w-0 flex-1 truncate">
                  {suggestionTitle(s, t)}
                  {s.engagement_uuid ? (
                    <span className="text-muted-foreground">
                      {" · "}
                      {taxpayerTitle(s.engagement_uuid)}
                    </span>
                  ) : null}
                </span>
                <Figure className="shrink-0 font-semibold">
                  {effectiveCode(s) || valueLabel(s.proposed_value)}
                </Figure>
                <Figure className="text-muted-foreground w-10 shrink-0 text-end">
                  %{Math.round(confidenceOf(s) * 100)}
                </Figure>
              </li>
            ))}
          </ul>
          {items.length > sample.length ? (
            <p className="text-muted-foreground text-xs">
              {t("office.review.bulk_confirm_more", {
                count: items.length - sample.length,
              })}
            </p>
          ) : null}
          <p className="text-muted-foreground text-xs">
            {t("office.review.bulk_confirm_undo")}
          </p>
        </div>
        <AlertDialogFooter>
          <AlertDialogCancel>
            {t("office.review.value_cancel")}
          </AlertDialogCancel>
          <AlertDialogAction
            onClick={onConfirm}
            className="bg-brand text-on-brand hover:bg-brand/90"
          >
            {t("office.review.bulk_confirm_action", { count: items.length })}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

/**
 * İnceleme kuyruğu ve stüdyosu tek ekran (#326, OfisKuyruk): solda en düşük
 * güven önce kuyruk, ortada önerilen kod, önerilen kayıt (borç / alacak),
 * uyarılar ve "Neden bu kod?", sağda belge (fatura ya da fiş). Enter onaylar,
 * E düzeltir, R reddeder, J/K gezer, Z son kararı geri alır.
 */
export function ReviewWorkspace() {
  return (
    <Suspense>
      <ReviewWorkspaceRouter />
    </Suspense>
  );
}

/**
 * `?view=grid`: öneri düzeltme ızgarası (#394); `?view=inbox`: Gelen kutusu
 * (#780 b, önerisi olmayan bekleyen işler); aksi halde kuyruk. Üstteki
 * şerit "Öneriler | Gelen kutusu" arasında geçirir.
 */
function ReviewWorkspaceRouter() {
  const params = useSearchParams();
  const view = params.get("view");
  return (
    <div className="flex min-h-0 flex-col gap-4">
      <ReviewModeTabs inbox={view === "inbox"} />
      {view === "inbox" ? (
        <InboxWorkspace />
      ) : view === "grid" ? (
        <ReviewGrid viewSwitch={<ReviewViewSwitch view="grid" />} />
      ) : (
        <ReviewWorkspaceInner />
      )}
    </div>
  );
}

/** Öneriler (AI kuyruğu) ve Gelen kutusu arasında geçiş (#780 b). */
function ReviewModeTabs({ inbox }: { inbox: boolean }) {
  const { t } = useLocale();
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const go = (toInbox: boolean) => {
    const next = new URLSearchParams();
    // Mükellef ve dönem süzgeci iki görünümde ortak.
    for (const k of [ENGAGEMENT_PARAM, "period"]) {
      const v = params.get(k);
      if (v) next.set(k, v);
    }
    if (toInbox) next.set("view", "inbox");
    const qs = next.toString();
    router.push(qs ? `${pathname}?${qs}` : pathname, { scroll: false });
  };
  return (
    <TabStrip aria-label={t("office.inbox.mode_label")}>
      <TabStripItem
        selected={!inbox}
        onClick={() => go(false)}
        data-testid="review-mode-suggestions"
      >
        {t("office.inbox.mode_suggestions")}
      </TabStripItem>
      <TabStripItem
        selected={inbox}
        onClick={() => go(true)}
        data-testid="review-mode-inbox"
      >
        {t("office.inbox.mode_inbox")}
      </TabStripItem>
    </TabStrip>
  );
}

function ReviewViewSwitch({ view }: { view: "queue" | "grid" }) {
  const { t } = useLocale();
  return (
    <div
      role="group"
      aria-label={t("office.review_grid.view_label")}
      className="flex gap-1"
    >
      {(
        [
          ["queue", "?", t("office.review_grid.view_queue")],
          ["grid", "?view=grid", t("office.review_grid.view_grid")],
        ] as const
      ).map(([value, href, label]) => (
        <Button
          key={value}
          asChild
          size="sm"
          variant={view === value ? "secondary" : "ghost"}
          className="pointer-coarse:h-11"
        >
          <Link href={href} aria-current={view === value ? "page" : undefined}>
            {label}
          </Link>
        </Button>
      ))}
    </div>
  );
}
