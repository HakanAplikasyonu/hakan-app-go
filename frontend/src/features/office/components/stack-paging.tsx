"use client";

import {
  CheckCheck,
  ChevronLeft,
  ChevronRight,
  CircleAlert,
  Loader2,
  Square,
  X,
} from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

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
import { SelectField } from "@/components/ui/select-field";
import { useLocale } from "@/providers/locale-provider";

import {
  pageCount,
  pageOf,
  pageRange,
  runInBatches,
  type BatchControl,
} from "../lib/invoice-stack";

/**
 * Çoklu editörün sayfası (#1167): açık sayfa, gezilen sayfalar ve verisi
 * yüklenecek kayıtlar (açık sayfa, sonraki sayfa ve gezilenler). Sayfa
 * değişmeden önce odak bırakılır: kutuda yazılan kod kutudan çıkınca
 * kaydedilir, böylece hiçbir değişiklik kaybolmaz.
 */
export function useStackPaging<T>(
  items: readonly T[],
  domIdAt: (index: number) => string | undefined,
) {
  const total = items.length;
  const pages = pageCount(total);
  const [page, setPage] = useState(0);
  const [visited, setVisited] = useState<ReadonlySet<number>>(
    () => new Set([0]),
  );
  const domId = useRef(domIdAt);
  useEffect(() => {
    domId.current = domIdAt;
  }, [domIdAt]);

  const showPage = useCallback(
    (p: number) => {
      const next = Math.max(0, Math.min(pages - 1, p));
      (document.activeElement as HTMLElement | null)?.blur?.();
      setPage(next);
      setVisited((s) => (s.has(next) ? s : new Set(s).add(next)));
      return next;
    },
    [pages],
  );

  /** Kart çizilince görünür olur (gerekirse odaklanır). */
  const reveal = useCallback(
    (index: number, focus: boolean, smooth = false) => {
      let tries = 0;
      const tick = () => {
        const id = domId.current(index);
        const el = id ? document.getElementById(id) : null;
        if (el) {
          el.scrollIntoView({
            block: "start",
            behavior: smooth ? "smooth" : "auto",
          });
          if (focus) el.focus({ preventScroll: true });
        } else if (tries++ < 30) requestAnimationFrame(tick);
      };
      requestAnimationFrame(tick);
    },
    [],
  );

  const [start, end] = pageRange(page, total);
  const loadItems = useMemo(() => {
    const want = new Set(visited);
    want.add(page);
    if (page + 1 < pages) want.add(page + 1);
    const out: T[] = [];
    for (const p of [...want].sort((a, b) => a - b)) {
      const [s, e] = pageRange(p, total);
      out.push(...items.slice(s, e));
    }
    return out;
  }, [items, page, pages, total, visited]);

  return {
    page,
    pages,
    start,
    end,
    pageOf,
    showPage,
    reveal,
    /** Verisi yüklenecek kayıtlar. */
    loadItems,
  };
}

/**
 * Çoklu editörlerin sayfa düğmeleri (#1167): "Sayfa 2 / 10", önceki /
 * sonraki sayfa ve sayfaya git. Sayaç ve arama bütün seçimin üstünde kalır.
 */
export function StackPager({
  page,
  pages,
  onPage,
  testId,
}: {
  /** 0'dan. */
  page: number;
  pages: number;
  onPage: (page: number) => void;
  testId: string;
}) {
  const { t } = useLocale();
  if (pages <= 1) return null;
  return (
    <nav
      className="flex items-center gap-1"
      aria-label={t("office.stack_pages.nav_label")}
      data-testid={testId}
      data-page={page + 1}
      data-pages={pages}
    >
      <Button
        type="button"
        size="icon"
        variant="ghost"
        className="size-8"
        aria-label={t("office.stack_pages.prev")}
        disabled={page <= 0}
        onClick={() => onPage(page - 1)}
        data-testid={`${testId}-prev`}
      >
        <ChevronLeft className="size-4" aria-hidden />
      </Button>
      <span
        className="text-text-2 text-xs font-medium whitespace-nowrap tabular-nums"
        aria-live="polite"
        data-testid={`${testId}-label`}
      >
        {t("office.stack_pages.page", { page: page + 1, pages })}
      </span>
      <Button
        type="button"
        size="icon"
        variant="ghost"
        className="size-8"
        aria-label={t("office.stack_pages.next")}
        disabled={page >= pages - 1}
        onClick={() => onPage(page + 1)}
        data-testid={`${testId}-next`}
      >
        <ChevronRight className="size-4" aria-hidden />
      </Button>
      <SelectField
        size="sm"
        className="min-w-16 text-xs tabular-nums"
        aria-label={t("office.stack_pages.jump")}
        value={String(page)}
        onValueChange={(v) => onPage(Number(v))}
        options={Array.from({ length: pages }, (_, i) => ({
          value: String(i),
          label: String(i + 1),
        }))}
        data-testid={`${testId}-jump`}
      />
    </nav>
  );
}

/** Bir kaydın onayının sonucu: onaylandı ya da sebebiyle onaylanamadı. */
export type ApproveOutcome = { ok: true } | { ok: false; reason: string };

export type BlockedItem = { id: string; reason: string };

type RunState = {
  running: boolean;
  total: number;
  done: number;
  ok: number;
  stopped: boolean;
  finished: boolean;
  blocked: BlockedItem[];
};

const IDLE: RunState = {
  running: false,
  total: 0,
  done: 0,
  ok: 0,
  stopped: false,
  finished: false,
  blocked: [],
};

/** Aynı anda onaylanan kayıt sayısı (sunucuyu yormadan). */
const APPROVE_BATCH = 4;

/**
 * "Tümünü onayla": kayıtlar küçük gruplar hâlinde onaylanır, ilerleme
 * sayılır, `stop` (ya da pencere kapanınca) yeni grup başlamaz.
 * Onaylanamayanlar sebebiyle listede kalır.
 */
export function useApproveAll(
  approveOne: (id: string) => Promise<ApproveOutcome>,
  onFinish?: () => void,
) {
  const [state, setState] = useState<RunState>(IDLE);
  const control = useRef<BatchControl | null>(null);
  const one = useRef(approveOne);
  const finish = useRef(onFinish);
  useEffect(() => {
    one.current = approveOne;
    finish.current = onFinish;
  }, [approveOne, onFinish]);
  useEffect(
    () => () => {
      // Pencere kapanınca yeni grup başlamaz.
      if (control.current) control.current.stopped = true;
    },
    [],
  );

  const start = useCallback(async (ids: readonly string[]) => {
    if (control.current && !control.current.stopped) return;
    const c: BatchControl = { stopped: false };
    control.current = c;
    setState({ ...IDLE, running: true, total: ids.length });
    const blocked: BlockedItem[] = [];
    let ok = 0;
    await runInBatches(
      ids,
      APPROVE_BATCH,
      async (id) => {
        let res: ApproveOutcome;
        try {
          res = await one.current(id);
        } catch (err) {
          res = {
            ok: false,
            reason:
              err && typeof err === "object" && "message" in err
                ? String((err as { message: unknown }).message ?? "")
                : "",
          };
        }
        if (res.ok) ok++;
        else blocked.push({ id, reason: res.reason });
      },
      c,
      (done) => setState((s) => ({ ...s, done, ok, blocked: [...blocked] })),
    );
    const order = new Map(ids.map((id, i) => [id, i]));
    blocked.sort((a, b) => (order.get(a.id) ?? 0) - (order.get(b.id) ?? 0));
    setState((s) => ({
      ...s,
      running: false,
      finished: true,
      stopped: c.stopped,
      ok,
      blocked,
    }));
    control.current = null;
    finish.current?.();
  }, []);

  const stop = useCallback(() => {
    if (control.current) control.current.stopped = true;
  }, []);
  const reset = useCallback(() => setState(IDLE), []);

  return { ...state, start, stop, reset };
}

export type ApproveAllRun = ReturnType<typeof useApproveAll>;

/**
 * "Bu sayfayı onayla" ve "Tümünü onayla" düğmeleri, sayıyı söyleyen onay
 * penceresi ve süren işin ilerlemesi.
 */
export function ApproveAllButtons({
  run,
  pageIds,
  allIds,
  disabled,
  testId,
}: {
  run: ApproveAllRun;
  pageIds: readonly string[];
  allIds: readonly string[];
  disabled?: boolean;
  testId: string;
}) {
  const { t } = useLocale();
  const [ask, setAsk] = useState<"page" | "all" | null>(null);
  const ids = ask === "all" ? allIds : pageIds;
  if (run.running)
    return (
      <div
        className="flex items-center gap-2"
        data-testid={`${testId}-progress`}
        data-done={run.done}
        data-total={run.total}
      >
        <span
          role="status"
          className="text-text-2 flex items-center gap-1.5 text-xs tabular-nums"
        >
          <Loader2 className="size-3.5 animate-spin" aria-hidden />
          {t("office.stack_pages.progress", {
            done: run.done,
            total: run.total,
          })}
        </span>
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="h-7"
          onClick={run.stop}
          data-testid={`${testId}-stop`}
        >
          <Square className="size-3.5" aria-hidden />
          {t("office.stack_pages.stop")}
        </Button>
      </div>
    );
  return (
    <>
      <div className="flex items-center gap-1.5">
        {allIds.length > pageIds.length ? (
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="h-8"
            disabled={disabled || !pageIds.length}
            onClick={() => setAsk("page")}
            data-testid={`${testId}-page`}
          >
            <CheckCheck className="size-4" aria-hidden />
            {t("office.stack_pages.approve_page", { count: pageIds.length })}
          </Button>
        ) : null}
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="h-8"
          disabled={disabled || !allIds.length}
          onClick={() => setAsk("all")}
          data-testid={`${testId}-all`}
        >
          <CheckCheck className="size-4" aria-hidden />
          {t("office.stack_pages.approve_all", { count: allIds.length })}
        </Button>
      </div>
      <AlertDialog
        open={ask !== null}
        onOpenChange={(open) => {
          if (!open) setAsk(null);
        }}
      >
        <AlertDialogContent data-testid={`${testId}-confirm`}>
          <AlertDialogHeader>
            <AlertDialogTitle>
              {ask === "all"
                ? t("office.stack_pages.confirm_all_title", {
                    count: ids.length,
                  })
                : t("office.stack_pages.confirm_page_title", {
                    count: ids.length,
                  })}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t("office.stack_pages.confirm_body")}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>
              {t("office.stack_pages.cancel")}
            </AlertDialogCancel>
            <AlertDialogAction
              onClick={() => {
                const list = [...ids];
                setAsk(null);
                void run.start(list);
              }}
            >
              {t("office.stack_pages.confirm_yes", { count: ids.length })}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
}

export type IssueItem = { id: string; label: string; reason: string };

/**
 * Bütün sayfalardaki sorunlu kayıtlar (kaydedilemeyen ya da onaylanamayan):
 * her biri sebebiyle; "Karta git" kartın sayfasını açar.
 */
export function StackIssueList({
  title,
  summary,
  items,
  onJump,
  onDismiss,
  testId,
}: {
  title: string;
  summary?: string;
  items: readonly IssueItem[];
  onJump: (id: string) => void;
  onDismiss?: () => void;
  testId: string;
}) {
  const { t } = useLocale();
  if (!items.length && !summary) return null;
  return (
    <section
      className="bg-surface-1 border-b px-4 py-2 text-sm"
      data-testid={testId}
      data-count={items.length}
    >
      <div className="flex flex-wrap items-center gap-2">
        {summary ? (
          <p role="status" className="text-text-2 text-xs">
            {summary}
          </p>
        ) : null}
        {items.length ? (
          <h3 className="text-danger flex items-center gap-1.5 text-xs font-semibold">
            <CircleAlert className="size-3.5" aria-hidden />
            {title}
          </h3>
        ) : null}
        {onDismiss ? (
          <Button
            type="button"
            size="icon"
            variant="ghost"
            className="ms-auto size-7"
            aria-label={t("office.stack_pages.dismiss")}
            onClick={onDismiss}
          >
            <X className="size-3.5" aria-hidden />
          </Button>
        ) : null}
      </div>
      {items.length ? (
        <ul className="mt-1 flex max-h-28 flex-col gap-0.5 overflow-y-auto">
          {items.map((it) => (
            <li
              key={it.id}
              className="flex items-center gap-2 text-xs"
              data-testid={`${testId}-item`}
              data-id={it.id}
            >
              <Button
                type="button"
                variant="link"
                size="sm"
                className="h-auto p-0 font-mono text-xs"
                onClick={() => onJump(it.id)}
                aria-label={t("office.stack_pages.go_card", {
                  label: it.label || "—",
                })}
              >
                {it.label || "—"}
              </Button>
              <span className="text-text-2 min-w-0 truncate">{it.reason}</span>
            </li>
          ))}
        </ul>
      ) : null}
    </section>
  );
}
