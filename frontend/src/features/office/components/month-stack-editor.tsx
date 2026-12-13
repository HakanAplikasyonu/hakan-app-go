"use client";

import { useQuery } from "@tanstack/react-query";
import {
  Check,
  ChevronDown,
  ChevronUp,
  CircleAlert,
  CopyCheck,
  Flag,
  ListTree,
  Loader2,
  LockOpen,
  RotateCcw,
  Search,
  X,
} from "lucide-react";
import {
  memo,
  useCallback,
  useDeferredValue,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { toast } from "sonner";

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
import { StatusPill } from "@/components/tables";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { permissions } from "@/config/permissions";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { formatMoney } from "@/lib/decimal";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import { useUnsavedGuard } from "../hooks/use-invoice-stack";
import { useMonthRecordActions } from "../hooks/use-month-records";
import { ACCOUNT_CODE_RE } from "../hooks/use-review";
import { actionErrorText } from "../lib/action-errors";
import { formatAmount } from "../lib/decimal";
import {
  searchCards,
  STACK_PAGE_SIZE,
  stackKey,
  stepCard,
  stepMatch,
  type CardBadge,
  type SearchField,
} from "../lib/invoice-stack";
import { dateText, type PreviewEntry } from "../lib/luca-preview";
import {
  blocking,
  canApprove,
  canUnapproveForCode,
  codeEditable,
  codeLockReason,
  type MonthRecord,
} from "../lib/month-records";
import { receiptKeys, receiptsService } from "../services/receipts.service";
import { ExpenseQuickView } from "./expense-quick-view";
import {
  BADGE_CLASS,
  BadgeIcon,
  cardDomId,
  Hl,
  LazyCard,
  SaveCounter,
  searchFieldsOf,
  StackCard,
  useInvoiceStackCards,
  type SearchState,
} from "./invoice-stack-editor";
import {
  DocumentViewer,
  MissingDocument,
  recordDocument,
} from "./month-record-document";
import {
  Amount,
  CodeBadge,
  reasonLabel,
  severityClass,
  STATUS_TONE,
  warningLabel,
} from "./month-record-parts";
import { CodePicker } from "./review-code-picker";
import {
  ApproveAllButtons,
  StackIssueList,
  StackPager,
  useApproveAll,
  useStackPaging,
  type ApproveOutcome,
  type IssueItem,
} from "./stack-paging";
import { ZReportQuickView } from "./zreport-quick-view";

type CodeLock = ReturnType<typeof codeLockReason>;
type AppliedCode = { code: string; count: number; undo: () => void };

/** Kartın kendi kimliği: fatura kartı faturanın uuid'i, öbürleri kaydın anahtarı. */
const cardIdOf = (r: Pick<MonthRecord, "source" | "uuid" | "key">) =>
  r.source === "invoice" ? r.uuid : r.key;
const recordDomId = (r: MonthRecord) =>
  r.source === "invoice" ? cardDomId(r.uuid) : `kayit-karti-${r.uuid}`;

type CardState = { status: "saving" } | { status: "error"; reason: string };

/** Kartın işareti (fatura dışı): kaydediliyor / hata / onaylı / onay bekliyor. */
function recordBadge(
  r: MonthRecord,
  state: CardState | undefined,
  approvedHere: boolean,
): CardBadge {
  if (state?.status === "saving") return "saving";
  if (state?.status === "error") return "error";
  if (approvedHere || r.status === "approved" || r.status === "transferred")
    return "saved";
  return "needs_approval";
}

/**
 * Ay ekranının çoklu kayıt editörü (#1167): seçilen kayıtlar tek pencerede
 * alt alta, her tür kendi kartıyla. Faturalar faturaların çoklu editörünün
 * kartlarıyla (kalemler, hesap paneli); masraf fişi belgesi, KDV'si ve
 * hesap kodu; Z raporu fotoğrafı, toplamları ve KDV dağılımı (kodu fiş
 * ayarlarından); banka hareketi tarih, açıklama, tutar ve karşı hesap.
 * Kod kutudan çıkınca kaydedilir; J / K kartlar arasında gezinir,
 * Ctrl/Cmd+S kartı onaylar. Üstte bütün kartlarda arama ve sayaç.
 */
export function MonthStackEditor({
  engagement,
  period,
  keys,
  records,
  entries,
  onClose,
}: {
  engagement: string;
  period: string;
  /** Açılan kayıtların anahtarları (seçimdeki sırayla). */
  keys: readonly string[];
  /** Ayın güncel kayıtları: kart durumları buradan tazelenir. */
  records: readonly MonthRecord[];
  entries: readonly PreviewEntry[];
  onClose: () => void;
}) {
  const { t } = useLocale();
  const { permissions: perms } = useTenant();
  const canApproveAny = perms.includes(permissions.tenant.journals.approve);
  const actions = useMonthRecordActions(engagement, period);

  // Kayıtlar pencere açılırken sabitlenir; durumları güncel listeden okunur.
  const [opened] = useState(() => {
    const by = new Map(records.map((r) => [r.key, r]));
    return keys.flatMap((k) => {
      const r = by.get(k);
      return r ? [r] : [];
    });
  });
  const list = useMemo(() => {
    const by = new Map(records.map((r) => [r.key, r]));
    return opened.map((r) => by.get(r.key) ?? r);
  }, [opened, records]);
  const listRef = useRef(list);
  useEffect(() => {
    listRef.current = list;
  }, [list]);
  const indexOf = useMemo(
    () => new Map(opened.map((r, i) => [r.key, i])),
    [opened],
  );
  const [invoiceIds] = useState(() =>
    opened.filter((r) => r.source === "invoice").map((r) => r.uuid),
  );
  const entryOf = useMemo(() => {
    const m = new Map(entries.map((e) => [e.uuid, e]));
    return (r: MonthRecord) => (r.draft ? (m.get(r.draft.uuid) ?? null) : null);
  }, [entries]);

  // --- Sayfalar: kartların verisi yalnız açık / sonraki / gezilen sayfada ---
  const domIdAt = useCallback(
    (i: number) => (opened[i] ? recordDomId(opened[i]) : undefined),
    [opened],
  );
  const paging = useStackPaging(opened, domIdAt);
  const loadInvoiceIds = useMemo(
    () =>
      paging.loadItems.filter((r) => r.source === "invoice").map((r) => r.uuid),
    [paging.loadItems],
  );
  const loadedInvoices = useMemo(
    () => new Set(loadInvoiceIds),
    [loadInvoiceIds],
  );

  const inv = useInvoiceStackCards(engagement, invoiceIds, loadInvoiceIds);
  const invCard = useMemo(
    () => new Map(inv.cards.map((c) => [c.uuid, c])),
    [inv.cards],
  );

  // --- Fatura dışı kartların kaydı ---
  const [states, setStates] = useState<Record<string, CardState>>({});
  const [approvedHere, setApprovedHere] = useState<ReadonlySet<string>>(
    new Set(),
  );
  /** Bu pencerede kaydedilen kod: sunucu verisi tazelenene kadar gösterilir. */
  const [codes, setCodes] = useState<Record<string, string>>({});
  const codesRef = useRef<Record<string, string>>({});
  const retries = useRef(new Map<string, () => void>());
  const inflight = useRef(new Map<string, Promise<unknown>>());

  const track = useCallback(
    (key: string, fn: () => Promise<void>, again: () => void) => {
      setStates((s) => ({ ...s, [key]: { status: "saving" } }));
      const p = (inflight.current.get(key) ?? Promise.resolve())
        .catch(() => {})
        .then(fn)
        .then(
          () => {
            retries.current.delete(key);
            setStates((s) => {
              const next = { ...s };
              delete next[key];
              return next;
            });
            return true;
          },
          (err: unknown) => {
            retries.current.set(key, again);
            setStates((s) => ({
              ...s,
              [key]: { status: "error", reason: actionErrorText(t, err) },
            }));
            return false;
          },
        );
      inflight.current.set(key, p);
      return p;
    },
    [t],
  );

  const saveCode = useCallback(
    (r: MonthRecord, code: string, name?: string) => {
      codesRef.current = { ...codesRef.current, [r.key]: code };
      setCodes(codesRef.current);
      const go = () =>
        void track(
          r.key,
          async () => {
            const res = await actions.setCode([r], code, name);
            if (res.failed)
              throw res.error ?? new Error(res.reason || "failed");
          },
          go,
        );
      go();
    },
    [actions, track],
  );

  /**
   * "Bu kodu seçilenlerin hepsine uygula" (#1167 UX): kodu değiştirilebilen
   * öbür kayıtlara (fatura dışı) aynı kod yazılır; bildirimdeki "Geri al"
   * her kaydı önceki koduna döndürür (önceden kodu olmayan kayıt kodsuz
   * kalamaz: yeni kodu kalır, bildirim söyler). "Geri al" kartın kod
   * kutusunun altındadır: pencere kalıcı olduğundan bildirimdeki düğmeye
   * tıklanamaz.
   */
  const [applied, setApplied] = useState<{
    key: string;
    code: string;
    count: number;
    undo: () => void;
  } | null>(null);
  const applyAll = useCallback(
    (from: MonthRecord, code: string, name?: string) => {
      const targets = listRef.current.filter(
        (x) =>
          x.key !== from.key &&
          x.source !== "invoice" &&
          codeEditable(x, perms) &&
          (codesRef.current[x.key] ?? x.code) !== code,
      );
      if (!targets.length) return;
      const prev = targets.map(
        (x) => [x, codesRef.current[x.key] ?? x.code] as const,
      );
      for (const x of targets) saveCode(x, code, name);
      setApplied({
        key: from.key,
        code,
        count: targets.length,
        undo: () => {
          setApplied(null);
          let kept = 0;
          for (const [x, p] of prev) {
            if (p) saveCode(x, p);
            else kept++;
          }
          if (kept)
            toast.info(
              t("office.month_stack.apply_all_undo_kept", { count: kept }),
            );
        },
      });
    },
    [perms, saveCode, t],
  );
  // Kodu değiştirilebilen kayıtlar ve kodlarına göre sayıları: kartın
  // "hepsine uygula (N)" sayısı (bu kodu taşımayan öbür kayıtlar).
  const applyCounts = useMemo(() => {
    const by = new Map<string, number>();
    let total = 0;
    for (const x of list) {
      if (x.source === "invoice" || !codeEditable(x, perms)) continue;
      total++;
      const c = codes[x.key] ?? x.code;
      by.set(c, (by.get(c) ?? 0) + 1);
    }
    return { total, by };
  }, [list, codes, perms]);

  /** Bu pencerede kodu verilmiş kayıt öneri gibi onaylanır. */
  const effective = (cur: MonthRecord): MonthRecord => {
    const local = codesRef.current[cur.key];
    return local && cur.status === "needs_code"
      ? { ...cur, code: local, status: "suggested" }
      : cur;
  };

  const approveRecord = useCallback(
    async (key: string) => {
      await inflight.current.get(key)?.catch(() => {});
      const cur = listRef.current.find((x) => x.key === key);
      if (!cur || cur.source === "invoice") return;
      const eff = effective(cur);
      if (!canApprove(eff)) {
        if (eff.status !== "approved" && eff.status !== "transferred")
          toast.info(
            blocking(eff)
              ? t("office.month_stack.approve_blocked")
              : t("office.month_stack.approve_needs_code"),
          );
        return;
      }
      const go = () =>
        void track(
          key,
          async () => {
            const res = await actions.approve([eff]);
            if (res.failed)
              throw res.error ?? new Error(res.reason || "failed");
            setApprovedHere((s) => new Set(s).add(key));
          },
          go,
        );
      go();
    },
    [actions, t, track],
  );

  /**
   * Fatura kartının onayı listedeki onayla aynı: öneriler kabul edilir
   * (kartın kuyruğu), fiş kurulur ve onaylanır. Engelleyen sorunlu fiş
   * taslakta kalır; sorun kartta yazar.
   */
  const approveInvoiceRef = useRef(inv.approveCard);
  useEffect(() => {
    approveInvoiceRef.current = inv.approveCard;
  }, [inv.approveCard]);
  const { settled } = inv;
  const approveInvoice = useCallback(
    (uuid: string) => {
      const r = listRef.current.find(
        (x) => x.source === "invoice" && x.uuid === uuid,
      );
      if (!r || r.status === "approved" || r.status === "transferred") return;
      if (!canApproveAny) {
        approveInvoiceRef.current(uuid);
        return;
      }
      const go = () =>
        void track(
          r.key,
          async () => {
            await settled(uuid);
            approveInvoiceRef.current(uuid);
            await settled(uuid);
            const q = inv.queue.card(uuid);
            if (q.failed || q.invalid)
              throw new Error(t("office.month_stack.invoice_not_saved"));
            await actions.approveInvoice(uuid);
            setApprovedHere((s) => new Set(s).add(r.key));
          },
          go,
        );
      go();
    },
    [actions, canApproveAny, inv.queue, settled, t, track],
  );

  /** Onaylı kaydın fişinin onayı geri alınır: kod yeniden yazılabilir. */
  const unlock = useCallback(
    (r: MonthRecord) =>
      actions.unapproveForCode(r, t("office.month_stack.code_unlock_reason")),
    [actions, t],
  );

  // --- Tümünü onayla (gruplar hâlinde; liste sonunda bir kez yenilenir) ---
  const bankApproved = useRef(false);
  const approveOutcome = useCallback(
    async (key: string): Promise<ApproveOutcome> => {
      const cur = listRef.current.find((x) => x.key === key);
      if (!cur) return { ok: false, reason: "" };
      if (
        approvedHere.has(key) ||
        cur.status === "approved" ||
        cur.status === "transferred"
      )
        return { ok: true };
      await inflight.current.get(key)?.catch(() => {});
      if (cur.source === "invoice") {
        const res = await inv.approveCardAsync(cur.uuid);
        if (!res.ok || !canApproveAny) return res;
        try {
          await actions.postInvoice(cur.uuid);
        } catch (err) {
          return { ok: false, reason: actionErrorText(t, err) };
        }
        setApprovedHere((s) => new Set(s).add(key));
        return { ok: true };
      }
      if (!canApproveAny)
        return {
          ok: false,
          reason: t("office.stack_pages.reason_no_permission"),
        };
      const eff = effective(cur);
      if (!canApprove(eff))
        return {
          ok: false,
          reason: blocking(eff)
            ? t("office.month_stack.approve_blocked")
            : t("office.month_stack.approve_needs_code"),
        };
      try {
        await actions.approveQuiet(eff);
      } catch (err) {
        return { ok: false, reason: actionErrorText(t, err) };
      }
      if (eff.source === "bank_transaction") bankApproved.current = true;
      setApprovedHere((s) => new Set(s).add(key));
      return { ok: true };
    },
    // `effective` codesRef'i okur (sabit).
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [actions, approvedHere, canApproveAny, inv.approveCardAsync, t],
  );
  const finishApproveAll = useCallback(() => {
    const bank = bankApproved.current;
    bankApproved.current = false;
    void (async () => {
      if (bank) await actions.approveBankDrafts().catch(() => {});
      await actions.refresh();
    })();
  }, [actions]);
  const approveAll = useApproveAll(approveOutcome, finishApproveAll);

  // --- Kart işaretleri ve sayaç (bütün seçimde) ---
  const badgeOf = (r: MonthRecord): CardBadge => {
    if (r.source === "invoice") {
      const st = states[r.key];
      if (st?.status === "saving") return "saving";
      if (st?.status === "error") return "error";
      if (
        approvedHere.has(r.key) ||
        r.status === "approved" ||
        r.status === "transferred"
      )
        return "saved";
      // Öneriler kabul edildi ama fiş onaylanmadı: onay bekler.
      const b = inv.badges.get(r.uuid) ?? "loading";
      // Sayfası açılmamış fatura: listedeki durumuyla onay bekler.
      if (b === "loading" && !loadedInvoices.has(r.uuid))
        return "needs_approval";
      return b === "saved" ? "needs_approval" : b;
    }
    return recordBadge(r, states[r.key], approvedHere.has(r.key));
  };
  const badges = list.map(badgeOf);
  const savedCount = badges.filter((b) => b === "saved").length;
  const savingOthers = Object.values(states).filter(
    (s) => s.status === "saving",
  ).length;
  const failedOthers = Object.values(states).filter(
    (s) => s.status === "error",
  ).length;
  const unsavedCount = inv.unsaved.length + savingOthers;
  const notApproved = badges.filter((b) => b === "needs_approval").length;
  useUnsavedGuard(unsavedCount > 0);

  const retryAll = () => {
    inv.queue.retry();
    for (const fn of [...retries.current.values()]) fn();
  };

  const labelOf = (r: MonthRecord) =>
    `${t(`office.month.kind_short.${r.kind}`)} ${r.number || "—"}`;
  const failedItems: IssueItem[] = list.flatMap((r, i) => {
    const st = states[r.key];
    if (st?.status === "error")
      return [
        {
          id: r.key,
          label: labelOf(r),
          reason: st.reason || t("office.stack_pages.reason_not_saved"),
        },
      ];
    if (badges[i] === "error")
      return [
        {
          id: r.key,
          label: labelOf(r),
          reason: t("office.stack_pages.reason_not_saved"),
        },
      ];
    return [];
  });
  const byKey = useMemo(() => new Map(list.map((r) => [r.key, r])), [list]);
  const blockedItems: IssueItem[] = approveAll.blocked.map((b) => {
    const r = byKey.get(b.id);
    return {
      id: b.id,
      label: r ? labelOf(r) : b.id,
      reason: b.reason || t("office.journals.action_error"),
    };
  });

  // --- Arama (bütün seçimde: yüklenmemiş faturada listedeki bilgiyle) ---
  const [query, setQuery] = useState("");
  const deferred = useDeferredValue(query);
  const fieldsByCard = useMemo(
    () =>
      list.map((r) => {
        if (r.source === "invoice") {
          const d = invCard.get(r.uuid)?.detail;
          if (d) return { card: r.uuid, fields: searchFieldsOf(d, inv.self) };
          return {
            card: r.uuid,
            fields: [
              { id: "no", text: r.number },
              { id: "party", text: r.party },
            ],
          };
        }
        const fields: SearchField[] = [
          { id: "no", text: r.number },
          { id: "party", text: r.party },
          { id: "desc", text: r.description },
          { id: "code", text: codes[r.key] ?? r.code },
        ];
        return { card: r.key, fields };
      }),
    [list, invCard, inv.self, codes],
  );
  const cardIndex = useMemo(
    () => new Map(opened.map((r, i) => [cardIdOf(r), i])),
    [opened],
  );
  const matches = useMemo(
    () => searchCards(fieldsByCard, deferred),
    [fieldsByCard, deferred],
  );
  const [nav, setNav] = useState({ query: "", index: -1 });
  const matchIndex = nav.query === deferred ? nav.index : -1;
  const current = matchIndex >= 0 ? (matches[matchIndex] ?? null) : null;
  const search: SearchState = useMemo(
    () => ({ query: deferred, current }),
    [deferred, current],
  );

  // --- Kart odağı ---
  const [active, setActive] = useState(0);
  const [forced, setForced] = useState<ReadonlySet<string>>(new Set());
  const scroller = useRef<HTMLDivElement>(null);
  /** Karta gider: başka sayfadaysa o sayfa açılır. */
  const goTo = (index: number, focus = true) => {
    const i = Math.max(0, Math.min(opened.length - 1, index));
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
  const jumpTo = (key: string) => {
    const i = indexOf.get(key);
    if (i === undefined) return;
    const id = cardIdOf(opened[i]!);
    setForced((s) => (s.has(id) ? s : new Set(s).add(id)));
    goTo(i);
  };
  const step = (back: boolean) => {
    const next = stepMatch(matchIndex, matches.length, back);
    setNav({ query: deferred, index: next });
    const m = matches[next];
    if (!m) return;
    setForced((s) => (s.has(m.card) ? s : new Set(s).add(m.card)));
    const i = cardIndex.get(m.card) ?? 0;
    if (paging.pageOf(i) !== paging.page) paging.showPage(paging.pageOf(i));
    setActive(i);
  };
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

  const approveActive = () => {
    const r = opened[active];
    if (!r) return;
    if (r.source === "invoice") approveInvoice(r.uuid);
    else if (canApproveAny) void approveRecord(r.key);
  };

  const onKeyDown = (e: React.KeyboardEvent) => {
    const target = e.target as HTMLElement;
    const inField =
      target.tagName === "INPUT" ||
      target.tagName === "TEXTAREA" ||
      target.tagName === "SELECT" ||
      target.getAttribute("role") === "combobox" ||
      target.isContentEditable;
    // Açılır listedeyken (hesap arama) tuşlar listenin.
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
      // Yazılan kod önce kaydedilir (kutudan çıkınca), onay arkasından.
      if (inField) target.blur();
      requestAnimationFrame(approveActive);
      return;
    }
    goTo(stepCard(active, opened.length, action === "prev"));
  };

  // --- Kapatma ---
  const [confirmClose, setConfirmClose] = useState(false);
  const close = () => {
    approveAll.stop();
    void actions.refresh();
    onClose();
  };
  const requestClose = () => {
    (document.activeElement as HTMLElement | null)?.blur?.();
    requestAnimationFrame(() => {
      if (
        inv.queue.unsavedCards().length ||
        Object.keys(states).length ||
        notApproved
      )
        setConfirmClose(true);
      else close();
    });
  };

  const pageKeys = opened.slice(paging.start, paging.end).map((r) => r.key);
  const allKeys = useMemo(() => opened.map((r) => r.key), [opened]);

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) requestClose();
      }}
    >
      <DialogContent
        data-testid="month-stack"
        className="top-0 left-0 flex h-dvh w-screen max-w-none translate-x-0 translate-y-0 flex-col gap-0 p-0 sm:rounded-none [&>button:last-child]:hidden"
        onKeyDown={onKeyDown}
        onEscapeKeyDown={(e) => {
          if ((e.target as HTMLElement).tagName === "INPUT") e.preventDefault();
        }}
      >
        <header className="bg-surface-1 flex flex-wrap items-center gap-3 border-b px-4 py-2.5">
          <div className="min-w-0">
            <DialogTitle className="text-base">
              {t("office.month_stack.title", { count: opened.length })}
            </DialogTitle>
            <DialogDescription className="text-xs">
              {t("office.month_stack.keys_hint")}
            </DialogDescription>
          </div>
          <StackPager
            page={paging.page}
            pages={paging.pages}
            onPage={showPage}
            testId="month-stack-pager"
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
              aria-label={t("office.month_stack.search_label")}
              placeholder={t("office.month_stack.search_placeholder")}
              className="h-8 w-72 ps-8"
              data-testid="month-stack-search"
            />
            <span
              className="text-muted-foreground w-20 text-xs tabular-nums"
              aria-live="polite"
              data-testid="month-stack-search-count"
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
          {canApproveAny || inv.canDecide ? (
            <ApproveAllButtons
              run={approveAll}
              pageIds={pageKeys}
              allIds={allKeys}
              testId="month-stack-approve-all"
            />
          ) : null}
          <div data-testid="month-stack-counter" data-saved={savedCount}>
            <SaveCounter
              ns="office.month_stack"
              saved={savedCount}
              total={opened.length}
              unsaved={unsavedCount}
              failed={inv.failed + failedOthers}
              onRetry={retryAll}
            />
          </div>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={requestClose}
            data-testid="month-stack-close"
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
          testId="month-stack-failed"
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
          testId="month-stack-blocked"
        />

        <div
          ref={scroller}
          className="bg-surface-2 flex-1 overflow-y-auto px-3 py-4 md:px-6"
          data-testid="month-stack-scroller"
        >
          <ol className="mx-auto flex max-w-[1500px] flex-col gap-5">
            {list.slice(paging.start, paging.end).map((r, k) => {
              const i = paging.start + k;
              const id = cardIdOf(r);
              const force = forced.has(id) || i === active;
              if (r.source === "invoice") {
                const data = invCard.get(r.uuid);
                return (
                  <li
                    key={r.key}
                    data-testid="month-stack-item"
                    data-record={r.key}
                    data-kind={r.kind}
                    data-badge={badges[i]}
                  >
                    <RecordWarnings r={r} className="mb-1" />
                    <InvoiceApproveState
                      state={states[r.key]}
                      onRetry={() => retries.current.get(r.key)?.()}
                    />
                    <LazyCard root={scroller} force={force}>
                      {data ? (
                        <StackCard
                          index={i}
                          total={opened.length}
                          engagement={engagement}
                          data={data}
                          self={inv.self}
                          badge={
                            badges[i] === "error"
                              ? "needs_approval"
                              : badges[i]!
                          }
                          queue={inv.queue}
                          queueVersion={inv.queue.version()}
                          active={i === active}
                          canDecide={inv.canDecide}
                          search={search}
                          onActivate={setActive}
                          onApprove={approveInvoice}
                          rememberName={inv.rememberName}
                        />
                      ) : null}
                    </LazyCard>
                  </li>
                );
              }
              return (
                <li
                  key={r.key}
                  data-testid="month-stack-item"
                  data-record={r.key}
                  data-kind={r.kind}
                  data-badge={badges[i]}
                >
                  <LazyCard root={scroller} force={force}>
                    <RecordCard
                      index={i}
                      total={opened.length}
                      engagement={engagement}
                      r={r}
                      entry={entryOf(r)}
                      badge={badges[i]!}
                      state={states[r.key]}
                      localCode={codes[r.key]}
                      active={i === active}
                      codeEditable={codeEditable(r, perms)}
                      applyCount={
                        applyCounts.total -
                        (applyCounts.by.get(codes[r.key] ?? r.code) ?? 0)
                      }
                      onApplyAll={applyAll}
                      applied={applied?.key === r.key ? applied : null}
                      codeLock={codeLockReason(r, perms)}
                      canUnlock={canApproveAny && canUnapproveForCode(r)}
                      onUnlock={unlock}
                      canApproveAny={canApproveAny}
                      search={search}
                      onActivate={setActive}
                      onCode={saveCode}
                      onApprove={approveRecord}
                      onRetry={() => retries.current.get(r.key)?.()}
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
              testId="month-stack-pager-bottom"
            />
          </div>
        </div>
      </DialogContent>

      <AlertDialog open={confirmClose} onOpenChange={setConfirmClose}>
        <AlertDialogContent data-testid="month-stack-confirm-close">
          <AlertDialogHeader>
            <AlertDialogTitle>
              {unsavedCount || failedOthers || inv.failed
                ? t("office.month_stack.close_unsaved_title", {
                    count: unsavedCount + failedOthers + inv.failed,
                  })
                : t("office.month_stack.close_unapproved_title", {
                    count: notApproved,
                  })}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {unsavedCount || failedOthers || inv.failed
                ? t("office.invoice_stack.close_unsaved_body")
                : t("office.month_stack.close_unapproved_body")}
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

/** Fatura kartında onayın durumu: sürüyor ya da hata (sebebi ve tekrar dene). */
function InvoiceApproveState({
  state,
  onRetry,
}: {
  state: CardState | undefined;
  onRetry: () => void;
}) {
  const { t } = useLocale();
  if (!state) return null;
  if (state.status === "saving")
    return (
      <p
        role="status"
        className="text-muted-foreground mb-1 flex items-center gap-1.5 text-xs"
      >
        <Loader2 className="size-3.5 animate-spin" aria-hidden />
        {t("office.month_stack.approving")}
      </p>
    );
  return (
    <div
      role="alert"
      className="bg-danger-tint text-danger mb-1 flex flex-wrap items-center gap-2 rounded-md px-3 py-2 text-sm"
      data-testid="month-stack-approve-error"
    >
      <CircleAlert className="size-4 shrink-0" aria-hidden />
      <span className="min-w-0 flex-1">
        {t("office.month_stack.approve_failed", {
          reason: state.reason || t("office.journals.action_error"),
        })}
      </span>
      <Button
        type="button"
        size="sm"
        variant="outline"
        className="h-7"
        onClick={onRetry}
      >
        <RotateCcw className="size-3.5" aria-hidden />
        {t("office.invoice_stack.retry")}
      </Button>
    </div>
  );
}

/** Kaydın uyarıları (fişin sorunları, kontroller, işaret). */
function RecordWarnings({
  r,
  className,
}: {
  r: MonthRecord;
  className?: string;
}) {
  const { t, locale } = useLocale();
  if (!r.warnings.length && !r.flag) return null;
  return (
    <ul
      className={cn("bg-card space-y-1 rounded-md border px-3 py-2", className)}
      data-testid="month-stack-warnings"
    >
      {r.flag ? (
        <li className="text-status-warning flex gap-1.5 text-sm">
          <Flag className="mt-0.5 size-4 shrink-0" aria-hidden />
          {t("office.month_records.flagged")}
        </li>
      ) : null}
      {r.warnings.map((w) => (
        <li
          key={w.key}
          className={cn("flex gap-1.5 text-sm", severityClass(w))}
        >
          <CircleAlert className="mt-0.5 size-4 shrink-0" aria-hidden />
          <span>{warningLabel(t, w, locale, r.kind)}</span>
        </li>
      ))}
    </ul>
  );
}

type RecordCardProps = {
  index: number;
  total: number;
  engagement: string;
  r: MonthRecord;
  entry: PreviewEntry | null;
  badge: CardBadge;
  state: CardState | undefined;
  localCode: string | undefined;
  active: boolean;
  codeEditable: boolean;
  /** Bu kodu taşımayan, kodu değiştirilebilen öbür kayıtların sayısı. */
  applyCount: number;
  onApplyAll: (r: MonthRecord, code: string, name?: string) => void;
  /** Bu karttan az önce hepsine uygulanan kod (geri alınabilir). */
  applied: AppliedCode | null;
  codeLock: CodeLock;
  /** Kod kilitli ama fişin onayı geri alınabilir (tek tıkla açılır). */
  canUnlock: boolean;
  onUnlock: (r: MonthRecord) => Promise<void>;
  canApproveAny: boolean;
  search: SearchState;
  onActivate: (index: number) => void;
  onCode: (r: MonthRecord, code: string, name?: string) => void;
  onApprove: (key: string) => void;
  onRetry: () => void;
};

/** Fatura dışı kaydın kartı: masraf, Z raporu, banka hareketi, diğer fiş. */
const RecordCard = memo(function RecordCard({
  index,
  total,
  engagement,
  r,
  entry,
  badge,
  state,
  localCode,
  active,
  codeEditable,
  applyCount,
  onApplyAll,
  applied,
  codeLock,
  canUnlock,
  onUnlock,
  canApproveAny,
  search,
  onActivate,
  onCode,
  onApprove,
  onRetry,
}: RecordCardProps) {
  const { t, locale } = useLocale();
  const hl = (field: string, text: string) => (
    <Hl text={text} card={r.key} field={field} search={search} />
  );
  const docRef = recordDocument(r);
  // Masraf ve Z kartında belge sütunu hep var: belgesi yoksa nedeni yazar
  // (elle girildi, Excel'den geldi, program fiş göndermedi).
  const doc = docRef ? (
    <DocumentViewer engagement={engagement} doc={docRef} origin={r.origin} />
  ) : r.source === "expense" || r.source === "retail_sale" ? (
    <MissingDocument origin={r.origin} />
  ) : null;
  const approvable =
    canApproveAny && r.status !== "approved" && r.status !== "transferred";
  return (
    <article
      id={recordDomId(r)}
      tabIndex={-1}
      aria-label={t("office.month_stack.card_label", {
        kind: t(`office.month.kind_short.${r.kind}`),
        number: r.number || "—",
        index: index + 1,
        total,
      })}
      data-testid="month-stack-card"
      data-record={r.key}
      data-badge={badge}
      data-status={r.status}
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
        <span className="text-muted-foreground text-xs">
          {t(`office.month.kind_short.${r.kind}`)}
        </span>
        <h3
          className={cn(
            "text-sm font-semibold",
            r.source !== "bank_transaction" && "font-mono",
          )}
        >
          {hl("no", r.number || "—")}
        </h3>
        <span
          className={cn(
            "inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-xs font-medium",
            BADGE_CLASS[badge],
          )}
          data-testid="month-stack-badge"
          role="status"
        >
          <BadgeIcon badge={badge} />
          {badge === "saved"
            ? t("office.month_stack.badge_saved")
            : badge === "needs_approval"
              ? t("office.invoice_stack.badge_needs_approval")
              : t(`office.invoice_stack.badge_${badge}`)}
        </span>
        <StatusPill tone={STATUS_TONE[r.status]} className="py-0 text-[11px]">
          {t(`office.month_records.status.${r.status}`)}
        </StatusPill>
        {state?.status === "error" ? (
          <>
            <span className="text-danger text-xs">{state.reason}</span>
            <Button
              type="button"
              size="sm"
              variant="outline"
              className="h-7"
              onClick={onRetry}
            >
              <RotateCcw className="size-3.5" aria-hidden />
              {t("office.invoice_stack.retry")}
            </Button>
          </>
        ) : null}
        {approvable ? (
          <Button
            type="button"
            size="sm"
            className="ms-auto h-7"
            disabled={state?.status === "saving"}
            onClick={() => onApprove(r.key)}
            data-testid="month-stack-approve"
          >
            {state?.status === "saving" ? (
              <Loader2 className="size-3.5 animate-spin" aria-hidden />
            ) : (
              <Check className="size-3.5" aria-hidden />
            )}
            {t("office.month_stack.approve")}
          </Button>
        ) : null}
      </div>

      <div
        className={cn(
          "grid gap-0",
          doc
            ? "lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_380px]"
            : "lg:grid-cols-[minmax(0,1fr)_380px]",
        )}
      >
        {doc ? (
          <div className="min-w-0 border-b p-4 lg:border-e lg:border-b-0">
            {doc}
          </div>
        ) : null}
        <div className="min-w-0 space-y-3 p-4">
          <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
            <dt className="text-text-3">
              {t("office.month_records.col_date")}
            </dt>
            <dd>{dateText(r.date ?? undefined, locale) || "—"}</dd>
            <dt className="text-text-3">{t("office.month_stack.party")}</dt>
            <dd>{hl("party", r.party || "—")}</dd>
            {r.description ? (
              <>
                <dt className="text-text-3">
                  {t("office.month_stack.description")}
                </dt>
                <dd>{hl("desc", r.description)}</dd>
              </>
            ) : null}
            <dt className="text-text-3">
              {t("office.month_records.col_amount")}
            </dt>
            <dd className="font-medium">
              <Amount r={r} />
            </dd>
          </dl>
          {r.source === "expense" ? (
            <ExpenseQuickView
              engagement={engagement}
              expense={r.uuid}
              hideActions
            />
          ) : r.source === "retail_sale" ? (
            <>
              <ZVatLines engagement={engagement} sale={r.uuid} />
              <ZReportQuickView
                engagement={engagement}
                sale={r.uuid}
                hideActions
              />
            </>
          ) : null}
          {entry ? <EntryLines entry={entry} /> : null}
        </div>
        <aside className="bg-surface-1 space-y-3 border-t p-4 lg:border-s lg:border-t-0">
          <RecordWarnings r={r} />
          <CodeBox
            engagement={engagement}
            r={r}
            localCode={localCode}
            editable={codeEditable}
            applyCount={applyCount}
            onApplyAll={onApplyAll}
            applied={applied}
            lock={codeLock}
            canUnlock={canUnlock}
            onUnlock={onUnlock}
            saving={state?.status === "saving"}
            search={search}
            onCode={onCode}
          />
        </aside>
      </div>
    </article>
  );
});

/** Kaydın hesap kodu: kutuya yazılır (kutudan çıkınca kaydedilir) ya da planda aranır. */
function CodeBox({
  engagement,
  r,
  localCode,
  editable,
  applyCount,
  onApplyAll,
  applied,
  lock,
  canUnlock,
  onUnlock,
  saving,
  search,
  onCode,
}: {
  engagement: string;
  r: MonthRecord;
  localCode: string | undefined;
  editable: boolean;
  applyCount: number;
  onApplyAll: (r: MonthRecord, code: string, name?: string) => void;
  applied: AppliedCode | null;
  /** Kod salt okunursa sebebi (altında yazar). */
  lock: CodeLock;
  canUnlock: boolean;
  onUnlock: (r: MonthRecord) => Promise<void>;
  saving: boolean;
  search: SearchState;
  onCode: (r: MonthRecord, code: string, name?: string) => void;
}) {
  const { t } = useLocale();
  const shown = localCode ?? r.code;
  const [draft, setDraft] = useState(shown);
  const [base, setBase] = useState(shown);
  const [picking, setPicking] = useState(false);
  const [unlocking, setUnlocking] = useState(false);
  const [unlockError, setUnlockError] = useState("");
  const unlock = () => {
    setUnlocking(true);
    setUnlockError("");
    onUnlock(r)
      .catch((err: unknown) => setUnlockError(actionErrorText(t, err)))
      .finally(() => setUnlocking(false));
  };
  // Sunucudaki kod değişince kutu güncellenir (yazılmakta olan değer korunur).
  if (shown !== base) {
    setBase(shown);
    setDraft(shown);
  }
  const value = draft.trim();
  const invalid = !!value && !ACCOUNT_CODE_RE.test(value);
  const commit = () => {
    if (!value || invalid || value === shown) return;
    onCode(r, value);
  };
  const label = t("office.month_stack.code_label");
  return (
    <section className="space-y-1.5" data-testid="month-stack-code">
      <h4 className="text-sm font-semibold">{label}</h4>
      {editable ? (
        <div className="flex items-center gap-1.5">
          <Input
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            onBlur={commit}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                (e.target as HTMLInputElement).blur();
              } else if (e.key === "Escape") {
                setDraft(shown);
              }
            }}
            aria-label={label}
            aria-invalid={invalid || undefined}
            className={cn("h-8 font-mono", invalid && "border-danger")}
            data-testid="month-stack-code-input"
          />
          <CodePicker
            engagement={engagement}
            current={shown}
            kind={r.kind}
            open={picking}
            onOpenChange={setPicking}
            onPick={(code, name) => {
              setPicking(false);
              setDraft(code);
              setBase(code);
              onCode(r, code, name);
            }}
          >
            <Button
              type="button"
              size="sm"
              variant="outline"
              className="h-8"
              onClick={() => setPicking(true)}
              data-testid="month-stack-code-search"
            >
              <ListTree className="size-3.5" aria-hidden />
              {t("office.month_stack.code_pick")}
            </Button>
          </CodePicker>
          {saving ? (
            <Loader2
              className="text-muted-foreground size-4 animate-spin"
              aria-hidden
            />
          ) : null}
        </div>
      ) : (
        <>
          <p className="flex flex-wrap items-center gap-2 text-sm">
            {shown ? (
              <span className="font-mono" data-testid="month-stack-code-value">
                <Hl text={shown} card={r.key} field="code" search={search} />
              </span>
            ) : r.codeOrigin === "setting" ? null : (
              <span className="text-status-warning">
                {t("office.month_records.no_code")}
              </span>
            )}
          </p>
          {lock && lock !== "setting" ? (
            <p
              className="text-muted-foreground text-xs"
              data-testid="month-stack-code-locked"
              data-reason={lock}
            >
              {canUnlock
                ? t("office.month_stack.code_unlock_hint")
                : t(`office.month_stack.code_locked_${lock}`)}
            </p>
          ) : null}
          {canUnlock ? (
            <Button
              type="button"
              size="sm"
              variant="outline"
              className="h-7"
              disabled={unlocking}
              onClick={unlock}
              data-testid="month-stack-code-unlock"
            >
              {unlocking ? (
                <Loader2 className="size-3.5 animate-spin" aria-hidden />
              ) : (
                <LockOpen className="size-3.5" aria-hidden />
              )}
              {unlocking
                ? t("office.month_stack.code_unlocking")
                : t("office.month_stack.code_unlock")}
            </Button>
          ) : null}
          {unlockError ? (
            <p
              role="alert"
              className="text-danger text-xs"
              data-testid="month-stack-code-unlock-error"
            >
              {t("office.month_stack.code_unlock_failed", {
                reason: unlockError,
              })}
            </p>
          ) : null}
        </>
      )}
      <div className="flex flex-wrap items-center gap-2 text-xs">
        {r.codeName && shown === r.code ? <span>{r.codeName}</span> : null}
        <CodeBadge r={r} />
      </div>
      {applied ? (
        <p
          className="text-text-2 flex flex-wrap items-center gap-2 text-xs"
          role="status"
          data-testid="month-stack-code-applied"
        >
          <Check className="text-status-approved size-3.5" aria-hidden />
          {t("office.month_stack.apply_all_done", {
            code: applied.code,
            count: applied.count,
          })}
          <Button
            type="button"
            size="sm"
            variant="ghost"
            className="h-6 px-1.5 text-xs"
            onClick={applied.undo}
            data-testid="month-stack-code-apply-undo"
          >
            <RotateCcw className="size-3.5" aria-hidden />
            {t("office.month_stack.apply_all_undo")}
          </Button>
        </p>
      ) : editable && shown && !invalid && applyCount > 0 ? (
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="h-7 text-xs"
          onClick={() => onApplyAll(r, shown)}
          data-testid="month-stack-code-apply-all"
          data-count={applyCount}
        >
          <CopyCheck className="size-3.5" aria-hidden />
          {t("office.month_stack.apply_all", {
            code: shown,
            count: applyCount,
          })}
        </Button>
      ) : null}
      {invalid ? (
        <p className="text-danger text-xs">
          {t("office.month_stack.code_invalid")}
        </p>
      ) : null}
      {reasonLabel(t, r) ? (
        <p className="text-muted-foreground text-xs">
          {t("office.month_records.reason", { reason: reasonLabel(t, r) })}
        </p>
      ) : null}
      {r.source === "retail_sale" ? (
        <p
          className="text-muted-foreground text-xs"
          data-testid="month-stack-code-hint"
        >
          {t("office.month_stack.z_code_hint")}
        </p>
      ) : null}
    </section>
  );
}

/** Z raporunun KDV dağılımı (oran, matrah, KDV). */
function ZVatLines({ engagement, sale }: { engagement: string; sale: string }) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const q = useQuery({
    queryKey: receiptKeys.retailSale(slug, engagement, sale),
    queryFn: () => receiptsService.retailSale(slug, engagement, sale),
  });
  const x = q.data;
  if (!x) return null;
  return (
    <section className="space-y-1" data-testid="month-stack-z-vat">
      <h4 className="text-sm font-semibold">
        {t("office.month_stack.vat_breakdown")}
      </h4>
      {x.vat_lines.length ? (
        <ul className="divide-line border-line divide-y rounded-md border text-xs tabular-nums">
          {x.vat_lines.map((l) => (
            <li key={l.tax_rate} className="flex gap-3 px-2 py-1">
              <span className="text-text-2 w-12">%{l.tax_rate}</span>
              <span className="flex-1 text-end">
                {formatMoney(l.tax_base, x.currency || "TRY")}
              </span>
              <span className="text-text-3 w-28 text-end">
                + {formatMoney(l.tax_amount, x.currency || "TRY")}
              </span>
            </li>
          ))}
        </ul>
      ) : (
        <p className="text-text-3 text-xs">
          {t("office.zreports.no_breakdown")}
        </p>
      )}
    </section>
  );
}

/** Kaydın fiş satırları (varsa). */
function EntryLines({ entry }: { entry: PreviewEntry }): ReactNode {
  const { t } = useLocale();
  return (
    <section className="space-y-1">
      <h4 className="text-sm font-semibold">
        {t("office.month_records.lines", { no: entry.entry_no })}
      </h4>
      <ul className="divide-line border-line divide-y rounded-md border text-xs">
        {entry.lines.map((l) => (
          <li
            key={l.line_no}
            className={cn(
              "flex items-center gap-2 px-2 py-1",
              l.role === "vat" && "bg-surface-2",
            )}
          >
            <span className="w-24 shrink-0 font-mono">{l.account}</span>
            <span className="min-w-0 flex-1 truncate" title={l.account_name}>
              {l.account_name ?? l.description}
            </span>
            <span className="w-24 text-right tabular-nums">
              {l.debit && l.debit !== "0" ? formatAmount(l.debit) : ""}
            </span>
            <span className="w-24 text-right tabular-nums">
              {l.credit && l.credit !== "0" ? formatAmount(l.credit) : ""}
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}
