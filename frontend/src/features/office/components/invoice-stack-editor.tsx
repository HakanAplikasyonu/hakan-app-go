"use client";

import { useQueries, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  BookOpenCheck,
  Check,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  ExternalLink,
  Loader2,
  RotateCcw,
  Search,
  Sparkles,
  X,
} from "lucide-react";
import Link from "next/link";
import {
  memo,
  useCallback,
  useDeferredValue,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";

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
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import {
  Table,
  TableBody,
  TableCell,
  TableFooter,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Skeleton } from "@/components/ui/skeleton";
import { permissions } from "@/config/permissions";
import { routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { formatAmount, formatMoney, fromMinor } from "@/lib/decimal";
import { cn } from "@/lib/utils";
import { quantity } from "@/lib/utils/format";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import { useEngagementScope } from "../engagement-scope";
import {
  stackSuggestionFilter,
  useInvoiceStackSave,
  useStackPosting,
  useUnsavedGuard,
} from "../hooks/use-invoice-stack";
import { useAutoSuggest } from "../hooks/use-auto-suggest";
import { ACCOUNT_CODE_RE, useAccountPlanAccounts } from "../hooks/use-review";
import { isSuggesting, shouldAutoSuggest } from "../lib/auto-suggest";
import { humanRationale } from "../lib/suggestion-label";
import { usePlanChecks } from "../hooks/use-review-queue";
import { directionOf } from "../lib/from-api";
import {
  cardBadge,
  findAll,
  searchCards,
  STACK_PAGE_SIZE,
  stackKey,
  stepCard,
  stepMatch,
  type CardBadge,
  type SaveQueue,
  type SearchField,
  type SearchMatch,
} from "../lib/invoice-stack";
import { buildPosting, type PostingLine } from "../lib/review-queue";
import { invoiceProfileLabel, invoiceTypeLabel } from "../lib/ubl-codes";
import {
  officeInvoiceKeys,
  officeInvoiceService,
  type OfficeInvoiceDetail,
} from "../services/office-invoices.service";
import {
  reviewKeys,
  reviewService,
  type ReviewSuggestion,
} from "../services/review.service";
import { InvoiceQuickView } from "./invoice-quick-view";
import { Figure } from "./office-ui";
import {
  ApproveAllButtons,
  StackIssueList,
  StackPager,
  useApproveAll,
  useStackPaging,
  type ApproveOutcome,
  type IssueItem,
} from "./stack-paging";

type Translate = (
  key: string,
  vars?: Record<string, string | number>,
) => string;

const DECIDE_PERMISSION = "tenant.review.decide";
/** Kapanmış öneri sayılmaz (yerine yenisi gelen, geri alınan, reddedilen). */
const CLOSED = new Set(["superseded", "reverted", "rejected"]);

export type Party = { title: string; taxId: string };

export type CardData = {
  uuid: string;
  detail?: OfficeInvoiceDetail;
  detailError: boolean;
  suggestions?: ReviewSuggestion[];
  suggestionsLoaded: boolean;
};

/** Önerinin kartta gösterilen hâli: bu pencerede verilen karar işlenmiş. */
function withLocal(
  queue: SaveQueue,
  card: string,
  list: readonly ReviewSuggestion[],
): ReviewSuggestion[] {
  return list.map((s) => {
    const op = queue.opOf(card, s.uuid);
    if (!op) return s;
    if (op.kind === "accept") return { ...s, status: "accepted" };
    const base =
      s.proposed_value && typeof s.proposed_value === "object"
        ? (s.proposed_value as Record<string, unknown>)
        : {};
    return {
      ...s,
      status: "corrected",
      applied_value: { ...base, account_code: op.code },
    };
  });
}

/** En güncel öneri önce: aynı alanın birden çok önerisinde güncel olan alınır. */
function latestFirst(list: readonly ReviewSuggestion[]) {
  return [...list]
    .filter((s) => !CLOSED.has(s.status))
    .sort((a, b) => b.updated_at.localeCompare(a.updated_at));
}

function postingOf(
  detail: OfficeInvoiceDetail,
  suggestions: readonly ReviewSuggestion[],
) {
  return buildPosting(
    {
      direction: detail.direction,
      type: detail.type,
      currency: detail.currency,
      payable_amount: detail.payable_amount,
      withholding_amount: detail.withholding_amount,
      items: detail.items,
    },
    suggestions,
  );
}

/** Onaylanmamış (bekleyen) ve kodu olan alanlar: "Onayla ve kaydet" bunları onaylar. */
function pendingLines(lines: readonly PostingLine[]) {
  return lines.filter(
    (l) => l.suggestion && l.suggestion.status === "pending" && l.code,
  );
}

/** Listedeki faturanın aramada kullanılan bilgisi (kart yüklenmeden). */
export type StackListRow = Pick<
  OfficeInvoiceDetail,
  "invoice_number" | "direction" | "counterparty_name" | "counterparty_tax_id"
>;

function parties(
  detail: StackListRow,
  self: Party,
): { sender: Party; receiver: Party } {
  const other = {
    title: detail.counterparty_name ?? "",
    taxId: detail.counterparty_tax_id ?? "",
  };
  return directionOf(detail.direction) === "sales"
    ? { sender: self, receiver: other }
    : { sender: other, receiver: self };
}

/** Kartta aranan alanlar, ekrandaki sırayla. */
export function searchFieldsOf(
  detail: OfficeInvoiceDetail,
  self: Party,
): SearchField[] {
  const { sender, receiver } = parties(detail, self);
  const out: SearchField[] = [
    { id: "no", text: detail.invoice_number },
    { id: "sender", text: sender.title },
    { id: "sender_tax", text: sender.taxId },
    { id: "receiver", text: receiver.title },
    { id: "receiver_tax", text: receiver.taxId },
  ];
  for (const it of detail.items)
    out.push({ id: `line-${it.line_no}`, text: it.name });
  if (detail.notes) out.push({ id: "note", text: detail.notes });
  return out;
}

/**
 * Henüz yüklenmemiş kartın aranan alanları: listedeki bilgiden (fatura no,
 * gönderen, alıcı). Arama böylece bütün seçimde çalışır.
 */
export function listSearchFields(
  row: StackListRow,
  self: Party,
): SearchField[] {
  const { sender, receiver } = parties(row, self);
  return [
    { id: "no", text: row.invoice_number },
    { id: "sender", text: sender.title },
    { id: "sender_tax", text: sender.taxId },
    { id: "receiver", text: receiver.title },
    { id: "receiver_tax", text: receiver.taxId },
  ];
}

export type SearchState = { query: string; current: SearchMatch | null };

/** Aranan metni işaretler; geçerli eşleşme ayrıca vurgulanır. */
export function Hl({
  text,
  card,
  field,
  search,
}: {
  text: string;
  card: string;
  field: string;
  search: SearchState;
}) {
  const q = search.query.trim();
  if (!q || !text) return <>{text}</>;
  const at = findAll(text, q);
  if (!at.length) return <>{text}</>;
  const parts: ReactNode[] = [];
  let pos = 0;
  at.forEach((start, i) => {
    const cur =
      search.current?.card === card &&
      search.current.field === field &&
      search.current.occurrence === i;
    if (start > pos) parts.push(text.slice(pos, start));
    parts.push(
      <mark
        key={i}
        data-match-current={cur || undefined}
        className={cn(
          "rounded-sm px-0.5 text-inherit",
          cur ? "bg-warn text-white" : "bg-warn-tint",
        )}
      >
        {text.slice(start, start + q.length)}
      </mark>,
    );
    pos = start + q.length;
  });
  if (pos < text.length) parts.push(text.slice(pos));
  return <>{parts}</>;
}

// --- Editör -------------------------------------------------------------

/**
 * Çoklu fatura editörü (#1167): seçilen faturalar tek pencerede alt alta.
 * Her kartta gönderen / alıcı, fatura bilgisi, kalem tablosu ve sağda hesap
 * paneli. Hesap değişikliği anında kaydedilir (kart başında "Kaydedildi"),
 * kaydırmak ya da başka kartı kaydetmek hiçbir değişikliği silmez. Üstte
 * bütün kartlarda arama (Enter sonraki, Shift+Enter önceki), J / K kartlar
 * arasında gezinir, Ctrl/Cmd+S kartı onaylayıp kaydeder. Altta "Fiş
 * oluştur" kaydedilen faturaların fişlerini kurar.
 */
/**
 * Çoklu fatura editörünün kartları (#1167): faturalar, önerileri, kayıt
 * kuyruğu, kart işaretleri ve "onayla ve kaydet". Fatura editörü ve ay
 * ekranının çoklu kayıt editörü aynı kartları kullanır.
 */
export function useInvoiceStackCards(
  engagement: string,
  invoices: readonly string[],
  /**
   * Verisi yüklenecek faturalar (açık sayfa, arkasından gelen sayfa ve
   * gezilmiş sayfalar). Verilmezse hepsi. Öbür kartlar boş durur; sayaç
   * ve kuyruk yine bütün seçimin üstündedir.
   */
  loadIds?: readonly string[],
) {
  const { slug } = useTenant();
  const { t } = useLocale();
  const qc = useQueryClient();
  const { can } = usePermission();
  const canDecide = can(DECIDE_PERMISSION);
  const { queue, register, rememberName } = useInvoiceStackSave(engagement);

  const taxpayer = useQuery({
    queryKey: officeInvoiceKeys.taxpayer(slug, engagement),
    queryFn: () => officeInvoiceService.taxpayer(slug, engagement),
    staleTime: 5 * 60_000,
  });
  const self: Party = useMemo(
    () => ({
      title: taxpayer.data?.title ?? "",
      taxId: taxpayer.data?.tax_id ?? "",
    }),
    [taxpayer.data],
  );

  // Yalnız yüklenecek faturaların verisi ve önerileri istenir (yüzlerce
  // faturada sayfa hızlı kalır); kartlar göründükçe çizilir.
  const loading = loadIds ?? invoices;
  const details = useQueries({
    queries: loading.map((id) => ({
      queryKey: officeInvoiceKeys.invoice(slug, engagement, id),
      queryFn: () => officeInvoiceService.invoice(slug, engagement, id),
      staleTime: 60_000,
    })),
    combine: combineDetails,
  });
  const suggestionLists = useQueries({
    queries: loading.map((id) => {
      const filter = stackSuggestionFilter(engagement, id);
      return {
        queryKey: reviewKeys.list(slug, filter),
        queryFn: () => reviewService.list(slug, filter),
      };
    }),
    combine: combineSuggestions,
  });

  const cards: CardData[] = useMemo(() => {
    const at = new Map(loading.map((id, i) => [id, i]));
    return invoices.map((uuid) => {
      const i = at.get(uuid);
      return {
        uuid,
        detail: i === undefined ? undefined : details[i]?.data,
        detailError: i === undefined ? false : !!details[i]?.isError,
        suggestions: i === undefined ? undefined : suggestionLists[i],
        suggestionsLoaded: i === undefined ? false : !!suggestionLists[i],
      };
    });
  }, [invoices, loading, details, suggestionLists]);

  // Kayıt kuyruğu öneriyi uuid'iyle bulur.
  useEffect(() => {
    for (const list of suggestionLists) if (list) register(list);
  }, [register, suggestionLists]);

  // Hesap önerisi kendiliğinden (#1167): önerisi olmayan, kodsuz satırı olan
  // her kart için bir kez; kuyruk aynı anda en çok üç istek gönderir.
  const auto = useAutoSuggest();
  const { request: requestSuggest, tried: suggestTried } = auto;
  useEffect(() => {
    for (const c of cards) {
      if (!c.detail || !c.suggestions) continue;
      const missingCodes = postingOf(
        c.detail,
        latestFirst(c.suggestions),
      ).lines.some((l) => !l.code && l.role !== "withholding");
      if (
        shouldAutoSuggest({
          canDecide,
          loaded: true,
          suggestionCount: c.suggestions.length,
          missingCodes,
          tried: suggestTried(engagement, c.uuid),
        })
      )
        requestSuggest(engagement, c.uuid);
    }
  }, [cards, canDecide, engagement, requestSuggest, suggestTried]);

  // Kart işaretleri (sayaç, kapatma uyarısı, fiş listesi).
  const badges = new Map<string, CardBadge>();
  for (const c of cards) {
    const shown = c.detail
      ? postingOf(
          c.detail,
          withLocal(queue, c.uuid, latestFirst(c.suggestions ?? [])),
        )
      : null;
    badges.set(
      c.uuid,
      cardBadge({
        loaded: !!shown && c.suggestionsLoaded,
        queue: queue.card(c.uuid),
        suggestionCount: latestFirst(c.suggestions ?? []).length,
        pendingLeft: shown ? pendingLines(shown.lines).length : 0,
        suggesting: isSuggesting(auto.statusOf(engagement, c.uuid)),
      }),
    );
  }
  const savedCount = [...badges.values()].filter((b) => b === "saved").length;
  const unsaved = queue.unsavedCards();
  const notApproved = [...badges.values()].filter(
    (b) => b === "needs_approval",
  ).length;

  // --- Kart kaydı ---
  const cardsRef = useRef(cards);
  useEffect(() => {
    cardsRef.current = cards;
  }, [cards]);
  const approveCard = useCallback(
    (uuid: string) => {
      const c = cardsRef.current.find((x) => x.uuid === uuid);
      if (!c?.detail || !canDecide) return;
      const shown = postingOf(
        c.detail,
        withLocal(queue, uuid, latestFirst(c.suggestions ?? [])),
      );
      for (const l of pendingLines(shown.lines))
        queue.edit(uuid, l.suggestion!.uuid, { kind: "accept" });
      queue.retry(uuid);
    },
    [canDecide, queue],
  );

  /** Kuyrukta kartın kaydı bitene kadar bekler. */
  const settled = useCallback(
    (card: string) =>
      new Promise<void>((resolve) => {
        if (!queue.card(card).inFlight) return resolve();
        const off = queue.subscribe(() => {
          if (queue.card(card).inFlight) return;
          off();
          resolve();
        });
      }),
    [queue],
  );

  /**
   * "Tümünü onayla" için kartın onayı: kart henüz yüklenmediyse fatura ve
   * önerileri istenir; bekleyen öneriler kabul edilir ve kayıt beklenir.
   * Hesabı olmayan satır, önerisi olmayan ya da kaydedilemeyen kart
   * sebebiyle onaylanamaz.
   */
  const approveCardAsync = useCallback(
    async (uuid: string): Promise<ApproveOutcome> => {
      if (!canDecide)
        return {
          ok: false,
          reason: t("office.stack_pages.reason_no_permission"),
        };
      if (queue.card(uuid).invalid)
        return { ok: false, reason: t("office.invoice_stack.badge_invalid") };
      const detail = await qc.fetchQuery({
        queryKey: officeInvoiceKeys.invoice(slug, engagement, uuid),
        queryFn: () => officeInvoiceService.invoice(slug, engagement, uuid),
        staleTime: 60_000,
      });
      const filter = stackSuggestionFilter(engagement, uuid);
      const page = await qc.fetchQuery({
        queryKey: reviewKeys.list(slug, filter),
        queryFn: () => reviewService.list(slug, filter),
        staleTime: 30_000,
      });
      register(page.items);
      const latest = latestFirst(page.items);
      if (!latest.length)
        return {
          ok: false,
          reason: t("office.invoice_stack.badge_no_suggestions"),
        };
      const shown = postingOf(detail, withLocal(queue, uuid, latest));
      if (shown.lines.some((l) => !l.code && l.role !== "withholding"))
        return {
          ok: false,
          reason: t("office.stack_pages.reason_missing_code"),
        };
      for (const l of pendingLines(shown.lines))
        queue.edit(uuid, l.suggestion!.uuid, { kind: "accept" });
      queue.retry(uuid);
      await settled(uuid);
      const q = queue.card(uuid);
      if (q.failed || q.invalid)
        return { ok: false, reason: t("office.stack_pages.reason_not_saved") };
      return { ok: true };
    },
    [canDecide, engagement, qc, queue, register, settled, slug, t],
  );

  return {
    self,
    cards,
    badges,
    queue,
    register,
    rememberName,
    approveCard,
    approveCardAsync,
    settled,
    canDecide,
    savedCount,
    unsaved,
    notApproved,
    failed: [...badges.values()].filter((b) => b === "error").length,
  };
}

export function InvoiceStackEditor({
  engagement,
  invoices,
  rows,
  period,
  onClose,
}: {
  engagement: string;
  invoices: readonly string[];
  /** Listedeki bilgiler: yüklenmemiş kartlarda arama bunlarla yapılır. */
  rows?: ReadonlyMap<string, StackListRow>;
  /** Liste ekranının dönemi: Luca önizlemesi bu dönemle açılır. */
  period: string;
  onClose: () => void;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const scope = useEngagementScope();
  const canPost = can(permissions.tenant.journals.write);

  // --- Sayfalar ---
  const domIdAt = useCallback(
    (i: number) => (invoices[i] ? cardDomId(invoices[i]) : undefined),
    [invoices],
  );
  const paging = useStackPaging(invoices, domIdAt);
  const {
    self,
    cards,
    badges,
    queue,
    rememberName,
    approveCard,
    approveCardAsync,
    canDecide,
    savedCount,
    unsaved,
    notApproved,
    failed,
  } = useInvoiceStackCards(engagement, invoices, paging.loadItems);
  useUnsavedGuard(unsaved.length > 0);
  const indexOf = useMemo(
    () => new Map(invoices.map((id, i) => [id, i])),
    [invoices],
  );
  const labelOf = useCallback(
    (uuid: string) =>
      cards[indexOf.get(uuid) ?? -1]?.detail?.invoice_number ??
      rows?.get(uuid)?.invoice_number ??
      uuid.slice(0, 8),
    [cards, indexOf, rows],
  );

  // --- Arama (bütün seçimde: yüklenmemiş kartta listedeki bilgiyle) ---
  const [query, setQuery] = useState("");
  const deferred = useDeferredValue(query);
  const fieldsByCard = useMemo(
    () =>
      cards.flatMap((c) => {
        if (c.detail)
          return [{ card: c.uuid, fields: searchFieldsOf(c.detail, self) }];
        const row = rows?.get(c.uuid);
        return row
          ? [{ card: c.uuid, fields: listSearchFields(row, self) }]
          : [];
      }),
    [self, cards, rows],
  );
  const matches = useMemo(
    () => searchCards(fieldsByCard, deferred),
    [fieldsByCard, deferred],
  );
  // Arama değişince geçerli eşleşme sıfırlanır.
  const [nav, setNav] = useState({ query: "", index: -1 });
  const matchIndex = nav.query === deferred ? nav.index : -1;
  const setMatchIndex = (index: number) => setNav({ query: deferred, index });
  const current = matchIndex >= 0 ? (matches[matchIndex] ?? null) : null;
  const search: SearchState = useMemo(
    () => ({ query: deferred, current }),
    [deferred, current],
  );

  // --- Kart odağı ---
  const [active, setActive] = useState(0);
  const [forced, setForced] = useState<ReadonlySet<string>>(new Set());
  const scroller = useRef<HTMLDivElement>(null);
  const force = useCallback((uuid: string) => {
    setForced((s) => (s.has(uuid) ? s : new Set(s).add(uuid)));
  }, []);
  /** Karta gider: başka sayfadaysa o sayfa açılır. */
  const goTo = (index: number, focus = true) => {
    const i = Math.max(0, Math.min(invoices.length - 1, index));
    const samePage = paging.pageOf(i) === paging.page;
    if (!samePage) paging.showPage(paging.pageOf(i));
    setActive(i);
    paging.reveal(i, focus, samePage);
  };
  const showPage = (p: number) => {
    const next = paging.showPage(p);
    const first = next * STACK_PAGE_SIZE;
    setActive(first);
    paging.reveal(first, false);
  };
  const jumpTo = (uuid: string) => {
    const i = indexOf.get(uuid);
    if (i === undefined) return;
    force(uuid);
    goTo(i);
  };

  const step = (back: boolean) => {
    const next = stepMatch(matchIndex, matches.length, back);
    setMatchIndex(next);
    const m = matches[next];
    if (!m) return;
    force(m.card);
    const i = indexOf.get(m.card) ?? 0;
    if (paging.pageOf(i) !== paging.page) paging.showPage(paging.pageOf(i));
    setActive(i);
  };
  // Geçerli eşleşme görünür olsun (kart yeni çizildiyse birkaç kare sonra).
  useEffect(() => {
    if (!current) return;
    let tries = 0;
    const tick = () => {
      const el = scroller.current?.querySelector("[data-match-current]");
      if (el) el.scrollIntoView({ block: "center" });
      else if (tries++ < 40) requestAnimationFrame(tick);
    };
    tick();
  }, [current]);

  const onKeyDown = (e: React.KeyboardEvent) => {
    const target = e.target as HTMLElement;
    const inField =
      target.tagName === "INPUT" ||
      target.tagName === "TEXTAREA" ||
      target.tagName === "SELECT" ||
      target.getAttribute("role") === "combobox" ||
      target.isContentEditable;
    // Açılır listedeyken (sayfa seçimi) tuşlar listenin.
    if (target.closest("[cmdk-root], [role=listbox]")) return;
    const action = stackKey({
      key: e.key,
      ctrlKey: e.ctrlKey,
      metaKey: e.metaKey,
      altKey: e.altKey,
      shiftKey: e.shiftKey,
      inField,
    });
    if (!action) return;
    e.preventDefault();
    if (action === "save") {
      // Yazılan kod önce işlenir (kutudan çıkınca kaydedilir).
      if (inField) target.blur();
      const uuid = invoices[active];
      if (uuid) approveCard(uuid);
      return;
    }
    goTo(stepCard(active, invoices.length, action === "prev"));
  };

  // --- Tümünü onayla ---
  const approveAll = useApproveAll(approveCardAsync);
  const pageIds = invoices.slice(paging.start, paging.end);
  const failedItems: IssueItem[] = invoices
    .filter((id) => badges.get(id) === "error")
    .map((id) => ({
      id,
      label: labelOf(id),
      reason: t("office.stack_pages.reason_not_saved"),
    }));
  const blockedItems: IssueItem[] = approveAll.blocked.map((b) => ({
    id: b.id,
    label: labelOf(b.id),
    reason: b.reason || t("office.journals.action_error"),
  }));

  // --- Kapatma ---
  const [confirmClose, setConfirmClose] = useState(false);
  const close = () => {
    approveAll.stop();
    onClose();
  };
  const requestClose = () => {
    const el = document.activeElement as HTMLElement | null;
    el?.blur?.();
    // Kutudan çıkış kaydı sıraya koyar; durum bir sonraki karede okunur.
    requestAnimationFrame(() => {
      if (queue.unsavedCards().length || notApproved) setConfirmClose(true);
      else close();
    });
  };

  // --- Fiş ---
  const posting = useStackPosting(engagement);
  const qc = useQueryClient();
  const ready = cards.filter((c) => badges.get(c.uuid) === "saved");
  const postReady = async () => {
    await posting.run(
      ready.map((c) => ({
        uuid: c.uuid,
        number: c.detail?.invoice_number ?? c.uuid,
      })),
    );
    for (const c of ready)
      void qc.invalidateQueries({
        queryKey: draftKey(slug, engagement, c.uuid),
      });
  };
  const previewPeriod =
    posting.rows?.find((r) => r.draft?.period)?.draft?.period ?? period;
  const previewHref = scope
    ? routes.tenant.engagementJournalsPreview(slug, engagement, previewPeriod)
    : `${routes.tenant.journalsPreview(slug, previewPeriod)}${previewPeriod ? "&" : "?"}taxpayer=${encodeURIComponent(engagement)}`;

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) requestClose();
      }}
    >
      <DialogContent
        data-testid="invoice-stack"
        className="top-0 left-0 flex h-dvh w-screen max-w-none translate-x-0 translate-y-0 flex-col gap-0 p-0 sm:rounded-none [&>button:last-child]:hidden"
        onKeyDown={onKeyDown}
        onEscapeKeyDown={(e) => {
          // Esc kutudaysa yalnızca kutudaki yazıyı geri alır.
          if ((e.target as HTMLElement).tagName === "INPUT") e.preventDefault();
        }}
      >
        <header className="bg-surface-1 flex flex-wrap items-center gap-3 border-b px-4 py-2.5">
          <div className="min-w-0">
            <DialogTitle className="text-base">
              {t("office.invoice_stack.title", { count: invoices.length })}
            </DialogTitle>
            <DialogDescription className="text-xs">
              {t("office.invoice_stack.keys_hint")}
            </DialogDescription>
          </div>
          <StackPager
            page={paging.page}
            pages={paging.pages}
            onPage={showPage}
            testId="invoice-stack-pager"
          />
          <div className="relative ms-auto flex items-center gap-1.5">
            <Search
              className="text-muted-foreground pointer-events-none absolute start-2 size-4"
              aria-hidden
            />
            <Input
              type="search"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault();
                  step(e.shiftKey);
                }
              }}
              aria-label={t("office.invoice_stack.search_label")}
              placeholder={t("office.invoice_stack.search_placeholder")}
              className="h-8 w-72 ps-8"
              data-testid="invoice-stack-search"
            />
            <span
              className="text-muted-foreground w-20 text-xs tabular-nums"
              aria-live="polite"
              data-testid="invoice-stack-search-count"
            >
              {deferred.trim()
                ? matches.length
                  ? t("office.invoice_stack.search_count", {
                      current: matchIndex + 1 > 0 ? matchIndex + 1 : 0,
                      total: matches.length,
                    })
                  : t("office.invoice_stack.search_none")
                : ""}
            </span>
            <Button
              type="button"
              size="icon"
              variant="ghost"
              className="size-8"
              aria-label={t("office.invoice_stack.search_prev")}
              disabled={!matches.length}
              onClick={() => step(true)}
            >
              <ChevronUp className="size-4" aria-hidden />
            </Button>
            <Button
              type="button"
              size="icon"
              variant="ghost"
              className="size-8"
              aria-label={t("office.invoice_stack.search_next")}
              disabled={!matches.length}
              onClick={() => step(false)}
            >
              <ChevronDown className="size-4" aria-hidden />
            </Button>
          </div>
          {canDecide ? (
            <ApproveAllButtons
              run={approveAll}
              pageIds={pageIds}
              allIds={invoices}
              testId="invoice-stack-approve-all"
            />
          ) : null}
          <SaveCounter
            saved={savedCount}
            total={invoices.length}
            unsaved={unsaved.length}
            failed={failed}
            onRetry={() => queue.retry()}
          />
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={requestClose}
            data-testid="invoice-stack-close"
          >
            <X className="size-4" aria-hidden />
            {t("office.invoice_stack.close")}
          </Button>
        </header>

        <StackIssueList
          title={t("office.stack_pages.failed_title", {
            count: failedItems.length,
          })}
          items={failedItems}
          onJump={jumpTo}
          testId="invoice-stack-failed"
        />
        <StackIssueList
          title={t("office.stack_pages.blocked_title", {
            count: blockedItems.length,
          })}
          summary={
            approveAll.finished
              ? approveAll.stopped
                ? t("office.stack_pages.stopped", {
                    done: approveAll.done,
                    total: approveAll.total,
                  })
                : t("office.stack_pages.finished", {
                    ok: approveAll.ok,
                    blocked: approveAll.blocked.length,
                  })
              : undefined
          }
          items={blockedItems}
          onJump={jumpTo}
          onDismiss={approveAll.finished ? approveAll.reset : undefined}
          testId="invoice-stack-blocked"
        />

        <div
          ref={scroller}
          className="bg-surface-2 flex-1 overflow-y-auto px-3 py-4 md:px-6"
          data-testid="invoice-stack-scroller"
        >
          <ol className="mx-auto flex max-w-[1500px] flex-col gap-5">
            {cards.slice(paging.start, paging.end).map((c, k) => {
              const i = paging.start + k;
              return (
                <li key={c.uuid}>
                  <LazyCard
                    root={scroller}
                    force={forced.has(c.uuid) || i === active}
                  >
                    <StackCard
                      index={i}
                      total={invoices.length}
                      engagement={engagement}
                      data={c}
                      self={self}
                      badge={badges.get(c.uuid) ?? "loading"}
                      queue={queue}
                      queueVersion={queue.version()}
                      active={i === active}
                      canDecide={canDecide}
                      search={search}
                      onActivate={setActive}
                      onApprove={approveCard}
                      rememberName={rememberName}
                    />
                  </LazyCard>
                </li>
              );
            })}
          </ol>
          <div className="mx-auto mt-4 flex max-w-[1500px] justify-center">
            <StackPager
              page={paging.page}
              pages={paging.pages}
              onPage={showPage}
              testId="invoice-stack-pager-bottom"
            />
          </div>
        </div>

        {canPost ? (
          <footer className="bg-surface-1 space-y-2 border-t px-4 py-2.5">
            <div className="flex flex-wrap items-center gap-3">
              <p className="text-text-2 text-sm">
                {t("office.invoice_stack.post_hint", {
                  ready: ready.length,
                  total: invoices.length,
                })}
              </p>
              <Button
                type="button"
                className="ms-auto"
                disabled={
                  posting.running || ready.length === 0 || unsaved.length > 0
                }
                onClick={() => void postReady()}
                data-testid="invoice-stack-post"
              >
                <BookOpenCheck className="size-4" aria-hidden />
                {posting.running
                  ? t("office.invoice_stack.posting")
                  : t("office.invoice_stack.post", { count: ready.length })}
              </Button>
            </div>
            {posting.rows ? (
              <StackPostingResult
                rows={posting.rows}
                failed={posting.failed}
                running={posting.running}
                previewHref={previewHref}
                onDismiss={posting.reset}
              />
            ) : null}
          </footer>
        ) : null}
      </DialogContent>

      <AlertDialog open={confirmClose} onOpenChange={setConfirmClose}>
        <AlertDialogContent data-testid="invoice-stack-confirm-close">
          <AlertDialogHeader>
            <AlertDialogTitle>
              {unsaved.length
                ? t("office.invoice_stack.close_unsaved_title", {
                    count: unsaved.length,
                  })
                : t("office.invoice_stack.close_unapproved_title", {
                    count: notApproved,
                  })}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {unsaved.length
                ? t("office.invoice_stack.close_unsaved_body")
                : t("office.invoice_stack.close_unapproved_body")}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>
              {t("office.invoice_stack.close_stay")}
            </AlertDialogCancel>
            <AlertDialogAction
              onClick={() => {
                setConfirmClose(false);
                close();
              }}
            >
              {t("office.invoice_stack.close_anyway")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </Dialog>
  );
}

type DetailQuery = { data?: OfficeInvoiceDetail; isError: boolean };

function combineDetails(
  rs: readonly { data?: OfficeInvoiceDetail; isError: boolean }[],
): DetailQuery[] {
  return rs.map((r) => ({ data: r.data, isError: r.isError }));
}

function combineSuggestions(
  rs: readonly { data?: { items: ReviewSuggestion[] } }[],
): (ReviewSuggestion[] | undefined)[] {
  return rs.map((r) => r.data?.items);
}

export const cardDomId = (uuid: string) => `fatura-karti-${uuid}`;
const draftKey = (slug: string, engagement: string, invoice: string) =>
  [
    ...officeInvoiceKeys.invoice(slug, engagement, invoice),
    "journal-draft",
  ] as const;

export function SaveCounter({
  saved,
  total,
  unsaved,
  failed,
  onRetry,
  ns = "office.invoice_stack",
}: {
  saved: number;
  total: number;
  unsaved: number;
  failed: number;
  onRetry: () => void;
  /** Metinlerin ad alanı (ay ekranının çoklu kayıt editörü kendi metinleri). */
  ns?: string;
}) {
  const { t } = useLocale();
  return (
    <div
      className="flex items-center gap-2"
      data-testid="invoice-stack-counter"
    >
      <span
        role="status"
        className={cn(
          "rounded-md px-2 py-1 text-xs font-medium tabular-nums",
          saved === total ? "bg-ok-tint text-ok" : "bg-surface-3 text-text-2",
        )}
      >
        {t(`${ns}.counter`, { saved, total })}
        {unsaved && !failed
          ? ` · ${t(`${ns}.counter_saving`, { count: unsaved })}`
          : ""}
      </span>
      {failed ? (
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="text-danger h-7"
          onClick={onRetry}
        >
          <RotateCcw className="size-3.5" aria-hidden />
          {t(`${ns}.retry_all`, { count: failed })}
        </Button>
      ) : null}
    </div>
  );
}

/**
 * Kart görünüme yaklaşınca çizilir ve çizili kalır (50 faturada pencere
 * akıcı kalır; çizilmiş kartın yazısı kaydırınca kaybolmaz).
 */
export function LazyCard({
  root,
  force,
  children,
}: {
  root: React.RefObject<HTMLDivElement | null>;
  force: boolean;
  children: ReactNode;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const [seen, setSeen] = useState(false);
  useEffect(() => {
    if (seen) return;
    const el = ref.current;
    if (!el || typeof IntersectionObserver === "undefined") {
      setSeen(true);
      return;
    }
    const io = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) setSeen(true);
      },
      { root: root.current, rootMargin: "1200px 0px" },
    );
    io.observe(el);
    return () => io.disconnect();
  }, [root, seen]);
  return (
    <div ref={ref} className={seen || force ? undefined : "min-h-[480px]"}>
      {seen || force ? (
        children
      ) : (
        <Skeleton className="h-[480px] w-full rounded-lg" />
      )}
    </div>
  );
}

// --- Kart ---------------------------------------------------------------

export const BADGE_CLASS: Record<CardBadge, string> = {
  loading: "bg-surface-3 text-text-2",
  saving: "bg-brand-tint text-brand-text",
  error: "bg-danger-tint text-danger",
  invalid: "bg-warn-tint text-warn",
  suggesting: "bg-brand-tint text-brand-text",
  no_suggestions: "bg-surface-3 text-text-2",
  needs_approval: "bg-warn-tint text-warn",
  saved: "bg-ok-tint text-ok",
};

export function BadgeIcon({ badge }: { badge: CardBadge }) {
  if (badge === "saving" || badge === "loading" || badge === "suggesting")
    return <Loader2 className="size-3.5 animate-spin" aria-hidden />;
  if (badge === "saved") return <Check className="size-3.5" aria-hidden />;
  if (badge === "error" || badge === "invalid")
    return <AlertTriangle className="size-3.5" aria-hidden />;
  return null;
}

type StackCardProps = {
  index: number;
  total: number;
  engagement: string;
  data: CardData;
  self: Party;
  badge: CardBadge;
  queue: SaveQueue;
  /** Kuyruk değişince kart yeniden çizilir (memo). */
  queueVersion: number;
  active: boolean;
  canDecide: boolean;
  search: SearchState;
  onActivate: (index: number) => void;
  onApprove: (uuid: string) => void;
  rememberName: (code: string, name: string) => void;
};

export const StackCard = memo(function StackCard({
  index,
  total,
  engagement,
  data,
  self,
  badge,
  queue,
  active,
  canDecide,
  search,
  onActivate,
  onApprove,
  rememberName,
}: StackCardProps) {
  const { t } = useLocale();
  const [view, setView] = useState<"draft" | "original">("draft");
  const { detail } = data;
  const uuid = data.uuid;

  if (!detail) {
    return (
      <article
        id={cardDomId(uuid)}
        tabIndex={-1}
        className="bg-card rounded-lg border p-4"
        data-testid="invoice-stack-card"
      >
        {data.detailError ? (
          <p className="text-danger text-sm">
            {t("office.invoice_stack.card_load_error")}
          </p>
        ) : (
          <Skeleton className="h-64 w-full" />
        )}
      </article>
    );
  }

  const { sender, receiver } = parties(detail, self);
  const hl = (field: string, text: string) => (
    <Hl text={text} card={uuid} field={field} search={search} />
  );
  return (
    <article
      id={cardDomId(uuid)}
      tabIndex={-1}
      aria-label={t("office.invoice_stack.card_label", {
        number: detail.invoice_number,
        index: index + 1,
        total,
      })}
      data-testid="invoice-stack-card"
      data-invoice={uuid}
      data-badge={badge}
      onFocusCapture={() => onActivate(index)}
      onMouseDown={() => onActivate(index)}
      className={cn(
        "bg-card scroll-mt-2 rounded-lg border shadow-xs outline-none",
        active && "ring-brand ring-2",
      )}
    >
      <div className="flex flex-wrap items-center gap-2 border-b px-4 py-2">
        <span className="text-muted-foreground text-xs tabular-nums">
          {index + 1}/{total}
        </span>
        <h3 className="text-sm font-semibold">
          <Figure>{hl("no", detail.invoice_number)}</Figure>
        </h3>
        <span
          className={cn(
            "inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-xs font-medium",
            BADGE_CLASS[badge],
          )}
          data-testid="invoice-stack-badge"
          role="status"
        >
          <BadgeIcon badge={badge} />
          {t(`office.invoice_stack.badge_${badge}`)}
        </span>
        {badge === "error" ? (
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="h-7"
            onClick={() => queue.retry(uuid)}
          >
            <RotateCcw className="size-3.5" aria-hidden />
            {t("office.invoice_stack.retry")}
          </Button>
        ) : null}
        <DraftBadge engagement={engagement} invoice={uuid} />
        <div
          className="ms-auto inline-flex rounded-md border p-0.5"
          role="group"
          aria-label={t("office.invoice_stack.view_label")}
        >
          {(["draft", "original"] as const).map((v) => (
            <Button
              key={v}
              type="button"
              size="sm"
              variant={view === v ? "default" : "ghost"}
              aria-pressed={view === v}
              onClick={() => setView(v)}
              className="h-6 px-2.5 text-xs"
            >
              {t(`office.invoice_stack.view_${v}`)}
            </Button>
          ))}
        </div>
      </div>

      <div className="grid gap-0 lg:grid-cols-[minmax(0,1fr)_420px]">
        <div className="min-w-0 space-y-3 p-4">
          {view === "original" ? (
            <InvoiceQuickView engagement={engagement} invoice={uuid} />
          ) : (
            <InvoiceDraftView
              detail={detail}
              sender={sender}
              receiver={receiver}
              hl={hl}
            />
          )}
        </div>
        <AccountingPanel
          engagement={engagement}
          data={data}
          detail={detail}
          queue={queue}
          canDecide={canDecide}
          badge={badge}
          onApprove={() => onApprove(uuid)}
          rememberName={rememberName}
        />
      </div>
    </article>
  );
});

/** Faturanın fişi varsa numarası: hesap değişikliği o fişe kendiliğinden yansımaz. */
function DraftBadge({
  engagement,
  invoice,
}: {
  engagement: string;
  invoice: string;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const q = useQuery({
    queryKey: draftKey(slug, engagement, invoice),
    queryFn: () => officeInvoiceService.invoiceDraft(slug, engagement, invoice),
    staleTime: 60_000,
  });
  const d = q.data?.draft;
  if (!d) return null;
  return (
    <span
      className="bg-surface-3 text-text-2 rounded-md px-2 py-0.5 text-xs"
      title={t("office.invoice_stack.has_draft_hint")}
      data-testid="invoice-stack-has-draft"
    >
      {t("office.invoice_stack.has_draft", { entry: d.entry_no })}
    </span>
  );
}

function InvoiceDraftView({
  detail,
  sender,
  receiver,
  hl,
}: {
  detail: OfficeInvoiceDetail;
  sender: Party;
  receiver: Party;
  hl: (field: string, text: string) => ReactNode;
}) {
  const { t } = useLocale();
  const cur = detail.currency || "TRY";
  const discount = detail.items.some((it) => it.discount_amount);
  const withholding = detail.items.some((it) => it.withholding_amount);
  return (
    <>
      <div className="grid gap-3 sm:grid-cols-2">
        <PartyBox
          label={t("office.invoice_stack.sender")}
          title={hl("sender", sender.title)}
          taxId={hl("sender_tax", sender.taxId)}
        />
        <PartyBox
          label={t("office.invoice_stack.receiver")}
          title={hl("receiver", receiver.title)}
          taxId={hl("receiver_tax", receiver.taxId)}
        />
      </div>
      <dl className="grid grid-cols-2 gap-x-4 gap-y-1 text-xs sm:grid-cols-3 xl:grid-cols-6">
        <Meta label={t("office.invoice_stack.meta_number")}>
          <Figure>{detail.invoice_number}</Figure>
        </Meta>
        <Meta label={t("office.invoice_stack.meta_date")}>
          <Figure>{dateTr(detail.issue_date)}</Figure>
        </Meta>
        <Meta label={t("office.invoice_stack.meta_profile")}>
          {invoiceProfileLabel(detail.profile, t as Translate) || "—"}
        </Meta>
        <Meta label={t("office.invoice_stack.meta_type")}>
          {invoiceTypeLabel(detail.type, t as Translate) || detail.type}
        </Meta>
        <Meta label={t("office.invoice_stack.meta_lines")}>
          <Figure>{detail.items.length}</Figure>
        </Meta>
        <Meta label={t("office.invoice_stack.meta_currency")}>
          <Figure>
            {cur}
            {cur !== "TRY" && detail.exchange_rate
              ? ` · ${t("office.invoice_stack.rate", { rate: detail.exchange_rate })}`
              : ""}
          </Figure>
        </Meta>
      </dl>
      <div className="overflow-x-auto rounded-md border">
        <Table className="w-full text-xs" data-testid="invoice-stack-lines">
          <TableHeader className="bg-surface-2 text-muted-foreground">
            <TableRow>
              <TableHead
                scope="col"
                className="h-auto px-2 py-1.5 text-start font-medium"
              >
                {t("office.invoice_stack.col_item")}
              </TableHead>
              <TableHead
                scope="col"
                className="h-auto px-2 py-1.5 text-end font-medium"
              >
                {t("office.invoice_stack.col_qty")}
              </TableHead>
              <TableHead
                scope="col"
                className="h-auto px-2 py-1.5 text-start font-medium"
              >
                {t("office.invoice_stack.col_unit")}
              </TableHead>
              <TableHead
                scope="col"
                className="h-auto px-2 py-1.5 text-end font-medium"
              >
                {t("office.invoice_stack.col_price")}
              </TableHead>
              <TableHead
                scope="col"
                className="h-auto px-2 py-1.5 text-end font-medium"
              >
                {t("office.invoice_stack.col_vat_rate")}
              </TableHead>
              <TableHead
                scope="col"
                className="h-auto px-2 py-1.5 text-end font-medium"
              >
                {t("office.invoice_stack.col_vat")}
              </TableHead>
              {discount ? (
                <TableHead
                  scope="col"
                  className="h-auto px-2 py-1.5 text-end font-medium"
                >
                  {t("office.invoice_stack.col_discount")}
                </TableHead>
              ) : null}
              {withholding ? (
                <TableHead
                  scope="col"
                  className="h-auto px-2 py-1.5 text-end font-medium"
                >
                  {t("office.invoice_stack.col_withholding")}
                </TableHead>
              ) : null}
              <TableHead
                scope="col"
                className="h-auto px-2 py-1.5 text-end font-medium"
              >
                {t("office.invoice_stack.col_total")}
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {detail.items.map((it) => (
              <TableRow key={it.line_no} className="border-t">
                <TableCell className="max-w-80 px-2 py-1.5">
                  <span className="text-muted-foreground me-1 tabular-nums">
                    {it.line_no}.
                  </span>
                  {hl(`line-${it.line_no}`, it.name)}
                </TableCell>
                <TableCell className="px-2 py-1.5 text-end">
                  <Figure>{quantity(it.quantity)}</Figure>
                </TableCell>
                <TableCell className="px-2 py-1.5">
                  {it.unit_name ?? it.unit_code ?? ""}
                </TableCell>
                <TableCell className="px-2 py-1.5 text-end">
                  <Figure>{formatAmount(it.unit_price)}</Figure>
                </TableCell>
                <TableCell className="px-2 py-1.5 text-end">
                  <Figure>%{it.tax_rate}</Figure>
                </TableCell>
                <TableCell className="px-2 py-1.5 text-end">
                  <Figure>{formatAmount(it.tax_amount)}</Figure>
                </TableCell>
                {discount ? (
                  <TableCell className="px-2 py-1.5 text-end">
                    <Figure>
                      {it.discount_amount
                        ? formatAmount(it.discount_amount)
                        : ""}
                    </Figure>
                  </TableCell>
                ) : null}
                {withholding ? (
                  <TableCell className="px-2 py-1.5 text-end">
                    <Figure>
                      {it.withholding_amount
                        ? `${formatAmount(it.withholding_amount)}${it.withholding_rate ? ` (%${it.withholding_rate})` : ""}`
                        : ""}
                    </Figure>
                  </TableCell>
                ) : null}
                <TableCell className="px-2 py-1.5 text-end font-medium">
                  <Figure>{formatAmount(it.tax_exclusive_amount)}</Figure>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      <dl className="ms-auto grid w-full max-w-xs grid-cols-[1fr_auto] gap-x-4 gap-y-0.5 text-sm">
        <dt className="text-text-2">{t("office.invoice_stack.total_base")}</dt>
        <dd className="text-end">
          <Figure>{formatMoney(detail.tax_exclusive_amount, cur)}</Figure>
        </dd>
        <dt className="text-text-2">{t("office.invoice_stack.total_vat")}</dt>
        <dd className="text-end">
          <Figure>{formatMoney(detail.tax_amount, cur)}</Figure>
        </dd>
        {Number(detail.withholding_amount) ? (
          <>
            <dt className="text-text-2">
              {t("office.invoice_stack.total_withholding")}
            </dt>
            <dd className="text-end">
              <Figure>{formatMoney(detail.withholding_amount, cur)}</Figure>
            </dd>
          </>
        ) : null}
        <dt className="font-semibold">
          {t("office.invoice_stack.total_payable")}
        </dt>
        <dd className="text-end font-semibold">
          <Figure>{formatMoney(detail.payable_amount, cur)}</Figure>
        </dd>
      </dl>
      {detail.notes ? (
        <p className="bg-surface-2 rounded-md px-3 py-2 text-xs whitespace-pre-line">
          <span className="text-muted-foreground me-1">
            {t("office.invoice_stack.note")}
          </span>
          {hl("note", detail.notes)}
        </p>
      ) : null}
    </>
  );
}

function PartyBox({
  label,
  title,
  taxId,
}: {
  label: string;
  title: ReactNode;
  taxId: ReactNode;
}) {
  return (
    <div className="bg-surface-2 rounded-md border px-3 py-2">
      <div className="text-muted-foreground text-xs">{label}</div>
      <div className="truncate text-sm font-medium">{title || "—"}</div>
      <Figure className="text-text-2 text-xs">{taxId}</Figure>
    </div>
  );
}

function Meta({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="min-w-0">
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="truncate">{children}</dd>
    </div>
  );
}

function dateTr(iso: string) {
  const [y, m, d] = iso.slice(0, 10).split("-");
  return y && m && d ? `${d}.${m}.${y}` : iso;
}

// --- Hesap paneli -------------------------------------------------------

function AccountingPanel({
  engagement,
  data,
  detail,
  queue,
  canDecide,
  badge,
  onApprove,
  rememberName,
}: {
  engagement: string;
  data: CardData;
  detail: OfficeInvoiceDetail;
  queue: SaveQueue;
  canDecide: boolean;
  badge: CardBadge;
  onApprove: () => void;
  rememberName: (code: string, name: string) => void;
}) {
  const { t } = useLocale();
  const uuid = data.uuid;
  const live = useMemo(
    () => latestFirst(data.suggestions ?? []),
    [data.suggestions],
  );
  const shown = withLocal(queue, uuid, live);
  const posting = postingOf(detail, shown);
  const localCodes = posting.lines.map((l) => l.code).filter(Boolean);
  const check = usePlanChecks(live, { engagement, codes: localCodes }).get(
    engagement,
  );
  const nameOf = (l: PostingLine) =>
    (l.code ? check?.names[l.code] : undefined) ??
    (l.suggestion ? valueName(l.suggestion) : "");
  const auto = useAutoSuggest();
  const autoStatus = auto.statusOf(engagement, uuid);
  const balanced = posting.diffMinor <= BigInt(1);
  const missing = posting.lines.some(
    (l) => !l.code && l.role !== "withholding",
  );
  const cur = posting.currency;

  return (
    <aside
      className="bg-surface-1 border-t p-4 lg:border-s lg:border-t-0"
      aria-label={t("office.invoice_stack.accounts_title")}
      data-testid="invoice-stack-accounts"
    >
      <div className="mb-2 flex items-center justify-between gap-2">
        <h4 className="text-sm font-semibold">
          {t("office.invoice_stack.accounts_title")}
        </h4>
        <span
          className={cn(
            "inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-xs font-medium",
            balanced ? "bg-ok-tint text-ok" : "bg-danger-tint text-danger",
          )}
          data-testid="invoice-stack-balance"
        >
          {balanced ? (
            <CheckCircle2 className="size-3.5" aria-hidden />
          ) : (
            <AlertTriangle className="size-3.5" aria-hidden />
          )}
          {balanced
            ? t("office.invoice_stack.balanced")
            : t("office.invoice_stack.unbalanced", {
                amount: formatMoney(fromMinor(posting.diffMinor), cur),
              })}
        </span>
      </div>
      {!data.suggestionsLoaded ? (
        <Skeleton className="h-40 w-full" />
      ) : (
        <Table className="w-full text-xs">
          <TableHeader className="text-muted-foreground">
            <TableRow>
              <TableHead
                scope="col"
                className="h-auto py-1 text-start font-medium"
              >
                {t("office.invoice_stack.col_account")}
              </TableHead>
              <TableHead
                scope="col"
                className="h-auto py-1 text-end font-medium"
              >
                {t("office.invoice_stack.col_debit")}
              </TableHead>
              <TableHead
                scope="col"
                className="h-auto py-1 text-end font-medium"
              >
                {t("office.invoice_stack.col_credit")}
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {posting.lines.map((l) => (
              <TableRow key={l.key} className="border-t align-top">
                <TableCell className="py-1.5 pe-2">
                  <div className="text-muted-foreground mb-0.5 flex items-center gap-1.5">
                    <span className="truncate">{roleText(l, t)}</span>
                    {l.suggestion?.status === "pending" && l.code ? (
                      <span
                        className="bg-brand-tint text-brand-text inline-flex shrink-0 items-center gap-0.5 rounded px-1 py-px text-[10px] font-medium"
                        title={
                          humanRationale(l.suggestion.rationale, t) || undefined
                        }
                        data-testid="invoice-stack-suggested"
                      >
                        <Sparkles className="size-3" aria-hidden />
                        {t("office.invoice_stack.suggested")}
                      </span>
                    ) : null}
                  </div>
                  {l.suggestion && canDecide ? (
                    <CodeField
                      engagement={engagement}
                      card={uuid}
                      field={l.suggestion.uuid}
                      code={l.code}
                      label={roleText(l, t)}
                      queue={queue}
                      onPicked={rememberName}
                    />
                  ) : (
                    <Figure className="font-semibold">
                      {l.code ||
                        (l.role === "withholding"
                          ? "—"
                          : t("office.invoice_stack.no_code"))}
                    </Figure>
                  )}
                  <div className="text-text-2 truncate" title={nameOf(l)}>
                    {nameOf(l)}
                  </div>
                </TableCell>
                <TableCell className="py-1.5 text-end">
                  {l.side === "debit" ? (
                    <Figure className="whitespace-nowrap">
                      {formatAmount(l.amount)}
                    </Figure>
                  ) : null}
                </TableCell>
                <TableCell className="py-1.5 text-end">
                  {l.side === "credit" ? (
                    <Figure className="whitespace-nowrap">
                      {formatAmount(l.amount)}
                    </Figure>
                  ) : null}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
          <TableFooter className="border-t font-semibold">
            <TableRow>
              <TableCell className="py-1.5">
                {t("office.invoice_stack.total")}
              </TableCell>
              <TableCell className="py-1.5 text-end">
                <Figure className="whitespace-nowrap">
                  {formatAmount(posting.debit)}
                </Figure>
              </TableCell>
              <TableCell className="py-1.5 text-end">
                <Figure className="whitespace-nowrap">
                  {formatAmount(posting.credit)}
                </Figure>
              </TableCell>
            </TableRow>
          </TableFooter>
        </Table>
      )}
      <div className="mt-3 space-y-2">
        {missing && data.suggestionsLoaded ? (
          <p className="text-warn flex items-start gap-1.5 text-xs">
            <AlertTriangle className="mt-0.5 size-3.5 shrink-0" aria-hidden />
            {t("office.invoice_stack.missing_code")}
          </p>
        ) : null}
        {canDecide && badge === "needs_approval" ? (
          <Button
            type="button"
            size="sm"
            className="w-full"
            onClick={onApprove}
            data-testid="invoice-stack-approve"
          >
            <Check className="size-4" aria-hidden />
            {t("office.invoice_stack.approve")}
          </Button>
        ) : null}
        {isSuggesting(autoStatus) ? (
          <p
            role="status"
            className="text-muted-foreground flex items-center gap-1.5 text-xs"
            data-testid="invoice-stack-suggesting"
          >
            <Loader2 className="size-3.5 animate-spin" aria-hidden />
            {t("office.invoice_stack.suggesting")}
          </p>
        ) : null}
        {autoStatus === "error" ? (
          <p role="alert" className="text-danger text-xs">
            {t("office.invoice_stack.suggest_error")}
          </p>
        ) : null}
        {canDecide &&
        (badge === "no_suggestions" || autoStatus === "error") &&
        !isSuggesting(autoStatus) ? (
          <div className="flex items-center justify-between gap-2 text-xs">
            <span className="text-text-2">
              {t("office.invoice_stack.no_suggestions_hint")}
            </span>
            <Button
              type="button"
              size="sm"
              variant="link"
              className="h-auto px-0 text-xs"
              onClick={() => auto.request(engagement, uuid, true)}
              data-testid="invoice-stack-resuggest"
            >
              {t("office.invoice_stack.resuggest")}
            </Button>
          </div>
        ) : null}
      </div>
    </aside>
  );
}

function valueName(s: { applied_value?: unknown; proposed_value: unknown }) {
  const v = (s.applied_value ?? s.proposed_value) as Record<
    string,
    unknown
  > | null;
  return v && typeof v.account_name === "string" ? v.account_name : "";
}

function roleText(l: PostingLine, t: Translate) {
  switch (l.role) {
    case "counterparty":
      return t("office.invoice_stack.role_counterparty");
    case "withholding":
      return t("office.invoice_stack.role_withholding");
    case "vat":
      return t("office.invoice_stack.role_vat", { rate: l.rate ?? "" });
    default:
      return l.itemName ?? "";
  }
}

/**
 * Hesap kodu kutusu: kutudan çıkınca ya da Enter'da kaydedilir; Esc yazıyı
 * geri alır. Geçersiz kod kaydedilmez, kart "Kodu kontrol edin" der. Plan
 * hesapları yazdıkça önerilir.
 */
function CodeField({
  engagement,
  card,
  field,
  code,
  label,
  queue,
  onPicked,
}: {
  engagement: string;
  card: string;
  field: string;
  code: string;
  label: string;
  queue: SaveQueue;
  onPicked: (code: string, name: string) => void;
}) {
  const { t } = useLocale();
  const listId = useId();
  // Yazılırken kutudaki metin; yazılmıyorken kayıtlı değer gösterilir
  // (sunucudan gelen yeni değer de böylece kutuya yansır).
  const [draft, setDraft] = useState<string | null>(null);
  const [focused, setFocused] = useState(false);
  const text = draft ?? code;
  const deferred = useDeferredValue(text.trim());
  const plan = useAccountPlanAccounts(engagement, deferred, focused);
  const options = (plan.data?.items ?? []).filter((a) => a.is_leaf);
  const status = queue.fieldStatus(card, field);
  const invalid = queue.isInvalid(card, field);

  /** Geçerli kodu kaydeder; geçersizse yazı kutuda kalır, kart uyarır. */
  const commit = (): boolean => {
    const c = text.trim();
    if (c === code) {
      queue.setInvalid(card, field, false);
      return true;
    }
    if (!ACCOUNT_CODE_RE.test(c)) {
      queue.setInvalid(card, field, true);
      return false;
    }
    const name = options.find((a) => a.code === c)?.name;
    if (name) onPicked(c, name);
    queue.edit(card, field, { kind: "correct", code: c });
    return true;
  };

  return (
    <div className="flex items-center gap-1">
      <Input
        aria-label={t("office.invoice_stack.code_label", { field: label })}
        aria-invalid={invalid || undefined}
        className={cn(
          "h-7 w-32 px-1.5 font-mono text-xs",
          invalid && "border-danger",
        )}
        list={listId}
        value={text}
        data-testid="invoice-stack-code"
        onFocus={() => setFocused(true)}
        onChange={(e) => {
          setDraft(e.target.value);
          if (invalid && ACCOUNT_CODE_RE.test(e.target.value.trim()))
            queue.setInvalid(card, field, false);
        }}
        onBlur={() => {
          setFocused(false);
          if (commit()) setDraft(null);
        }}
        onKeyDown={(e) => {
          if (e.key === "Enter") {
            e.preventDefault();
            commit();
          } else if (e.key === "Escape") {
            e.preventDefault();
            setDraft(null);
            queue.setInvalid(card, field, false);
          }
        }}
      />
      <datalist id={listId}>
        {options.map((a) => (
          <option key={a.code} value={a.code}>
            {a.name}
          </option>
        ))}
      </datalist>
      <FieldStatusIcon status={invalid ? "invalid" : status} />
    </div>
  );
}

function FieldStatusIcon({
  status,
}: {
  status: "queued" | "saving" | "saved" | "error" | "invalid" | undefined;
}) {
  const { t } = useLocale();
  if (!status) return null;
  if (status === "queued" || status === "saving")
    return (
      <Loader2
        className="text-brand size-3.5 animate-spin"
        aria-label={t("office.invoice_stack.badge_saving")}
      />
    );
  if (status === "saved")
    return (
      <Check
        className="text-ok size-3.5"
        aria-label={t("office.invoice_stack.badge_saved")}
      />
    );
  return (
    <AlertTriangle
      className={cn(
        "size-3.5",
        status === "error" ? "text-danger" : "text-warn",
      )}
      aria-label={
        status === "error"
          ? t("office.invoice_stack.badge_error")
          : t("office.invoice_stack.badge_invalid")
      }
    />
  );
}

// --- Fiş sonucu ---------------------------------------------------------

function StackPostingResult({
  rows,
  failed,
  running,
  previewHref,
  onDismiss,
}: {
  rows: NonNullable<ReturnType<typeof useStackPosting>["rows"]>;
  failed: string[];
  running: boolean;
  previewHref: string;
  onDismiss: () => void;
}) {
  const { t } = useLocale();
  const created = rows.filter((r) => r.outcome === "created");
  const existing = rows.filter((r) => r.outcome === "existing");
  const rebuilt = existing.filter((r) => r.rebuild?.outcome === "rebuilt");
  const kept = existing.filter((r) => r.rebuild?.outcome === "skipped");
  const refused = rows.filter((r) => r.outcome === "refused");
  const current = existing.length - rebuilt.length - kept.length;
  return (
    <section
      className="bg-surface-2 max-h-48 space-y-1.5 overflow-y-auto rounded-md border p-3 text-sm"
      data-testid="invoice-stack-post-result"
      aria-live="polite"
    >
      <div className="flex flex-wrap items-center gap-3">
        <p role="status" className="font-medium">
          {t("office.invoice_stack.post_summary", {
            created: created.length,
            rebuilt: rebuilt.length,
            current,
            kept: kept.length,
            refused: refused.length + failed.length,
          })}
        </p>
        {!running && (created.length || existing.length) ? (
          <Button asChild size="sm" variant="outline" className="h-7">
            <Link href={previewHref} data-testid="invoice-stack-preview-link">
              <ExternalLink className="size-3.5" aria-hidden />
              {t("office.invoice_stack.open_preview")}
            </Link>
          </Button>
        ) : null}
        <Button
          type="button"
          size="sm"
          variant="ghost"
          className="ms-auto h-7"
          onClick={onDismiss}
          disabled={running}
        >
          {t("office.invoice_stack.post_dismiss")}
        </Button>
      </div>
      {kept.length ? (
        <p className="text-text-2 text-xs">
          {t("office.invoice_stack.post_kept_hint")}
        </p>
      ) : null}
      <ul className="space-y-0.5 text-xs">
        {kept.map((r) => (
          <li key={r.invoice_uuid} data-testid="invoice-stack-post-kept">
            <span className="font-medium">{r.invoice_number}</span>
            {": "}
            {t(`office.invoice_stack.kept_${r.rebuild?.reason ?? "changed"}`, {
              entry: r.draft?.entry_no ?? "",
            })}
          </li>
        ))}
        {refused.map((r) => (
          <li key={r.invoice_uuid} data-testid="invoice-stack-post-refused">
            <span className="font-medium">{r.invoice_number}</span>
            {": "}
            {t(
              `office.invoice_posting.reason_${r.reason ?? "UNSUPPORTED_TYPE"}`,
              { line: r.line_no ?? 0 },
            )}
          </li>
        ))}
        {failed.map((n) => (
          <li key={n} className="text-danger">
            {t("office.invoice_stack.post_failed", { number: n })}
          </li>
        ))}
      </ul>
    </section>
  );
}
