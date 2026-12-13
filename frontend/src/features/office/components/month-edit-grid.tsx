"use client";

import { useQueryClient } from "@tanstack/react-query";
import { Loader2, Lock } from "lucide-react";
import {
  useCallback,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
} from "react";
import { toast } from "sonner";

import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useRowWindow } from "@/hooks/use-row-window";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import { monthRecordKeys } from "../hooks/use-month-records";
import { formatAmount } from "../lib/decimal";
import { journalErrorText } from "../lib/journal-error";
import { dateText, entryTotals } from "../lib/luca-preview";
import {
  moveCell,
  validateEdit,
  type MoveKey,
  type Pos,
} from "../lib/luca-sheet";
import type { MonthRecord } from "../lib/month-records";
import {
  cellEdit,
  EDIT_COLUMNS,
  voucherState,
  type EditColumn,
  type EditRow,
} from "../lib/month-unified";
import { journalKeys, journalService } from "../services/journals.service";
import { RecordStatusBadge } from "./month-record-parts";
import { CodePicker } from "./review-code-picker";

/** Satır yüksekliği (px); sabit, yalnız görünen satırlar çizilir. */
const ROW_H = 34;

/**
 * Sütun genişlikleri: kayıt ve hesap adı genişler, öbürleri sabit. En dar
 * hâli (~880 px) 1280 px ekranda kenar çubuğuyla birlikte sığar: tablo
 * yana kaymaz; uzun ad kısalır, tamamı ipucunda (#1167 UX).
 */
const TEMPLATE =
  "2.25rem 5rem minmax(10rem,1fr) 7rem minmax(7rem,0.6fr) 6.5rem 6.5rem 3rem 8rem";
const MIN_WIDTH = 880;

const navKeys: Record<string, MoveKey> = {
  ArrowUp: "ArrowUp",
  ArrowDown: "ArrowDown",
  ArrowLeft: "ArrowLeft",
  ArrowRight: "ArrowRight",
  PageUp: "PageUp",
  PageDown: "PageDown",
  Home: "Home",
  End: "End",
};

const amount = (v: string | null | undefined) =>
  v && Number(v) !== 0 ? formatAmount(v) : "";

type Editing = { row: string; col: EditColumn; value: string; error?: string };
type Picking = { row: string; col: EditColumn; query: string };

const cellId = (r: number, c: number) => `meg-${r}-${c}`;

/**
 * Düzenleme modu (#1167 UX): ayın kayıtları elektronik tablo gibi; her
 * kaydın altında fişinin satırları. Oklar / Tab / Home / End / Page ile
 * gezilir; Boşluk kaydı seçer; Enter, F2 ya da yazmaya başlamak hücreyi
 * düzenler: hesap kodu hesap aramasıyla, fiş satırının açıklaması yerinde.
 * Kayıt satırında kod değişimi Kayıtlar listesindekiyle aynı yoldan; fiş
 * satırında Excel görünümüyle aynı uçlardan (yalnız taslak fiş). Toplu kod
 * değişimi ve onay seçim çubuğunda. Luca'ya bir şey gitmez.
 */
export function MonthEditGrid({
  engagement,
  rows,
  selected,
  busy,
  onToggle,
  allSelected,
  onToggleAll,
  onOpen,
  onRecordCode,
}: {
  engagement: string;
  rows: readonly EditRow[];
  selected: ReadonlySet<string>;
  busy: boolean;
  onToggle: (r: MonthRecord, shift: boolean) => void;
  /** Başlıktaki "hepsini seç" kutusu. */
  allSelected: boolean | "indeterminate";
  onToggleAll: () => void;
  onOpen: (r: MonthRecord) => void;
  onRecordCode: (r: MonthRecord, code: string, name?: string) => void;
}) {
  const { t, locale } = useLocale();
  const { slug, permissions: perms } = useTenant();
  const qc = useQueryClient();
  const cols = EDIT_COLUMNS.length;
  const count = rows.length;

  const [pos, setPos] = useState<Pos>({ r: 0, c: 2 });
  const [editing, setEditing] = useState<Editing | null>(null);
  const [picking, setPicking] = useState<Picking | null>(null);
  const [pending, setPending] = useState<ReadonlyMap<string, string>>(
    () => new Map(),
  );
  const [hint, setHint] = useState("");
  const closing = useRef(false);

  const active: Pos = {
    r: Math.min(pos.r, Math.max(0, count - 1)),
    c: Math.min(pos.c, cols - 1),
  };
  const activeRow = rows[active.r];

  const { ref, setRef, onScroll, viewport, start, end, padTop, padBottom } =
    useRowWindow({ count, rowHeight: ROW_H, headerHeight: ROW_H });

  const focusGrid = useCallback(
    () => ref.current?.focus({ preventScroll: true }),
    [ref],
  );

  // Etkin hücre görünür kalır: dikeyde satır hesabıyla, yatayda hücreyle.
  const reveal = useCallback(
    (p: Pos) => {
      const el = ref.current;
      if (!el) return;
      const top = p.r * ROW_H;
      if (top < el.scrollTop) el.scrollTop = top;
      else if (top + ROW_H > el.scrollTop + viewport)
        el.scrollTop = top + ROW_H - viewport;
      requestAnimationFrame(() =>
        document
          .getElementById(cellId(p.r, p.c))
          ?.scrollIntoView({ block: "nearest", inline: "nearest" }),
      );
    },
    [ref, viewport],
  );

  const go = useCallback(
    (p: Pos) => {
      setPos(p);
      setHint("");
      reveal(p);
    },
    [reveal],
  );

  const lockText = (row: EditRow, col: EditColumn) => {
    const e = cellEdit(row, col, perms);
    return "lock" in e ? t(`office.month_unified.lock.${e.lock}`) : "";
  };

  const refresh = () =>
    Promise.all([
      qc.invalidateQueries({ queryKey: journalKeys.all(slug, engagement) }),
      qc.invalidateQueries({ queryKey: monthRecordKeys.all(slug, engagement) }),
    ]);

  const pendingKey = (row: string, col: EditColumn) => `${row}|${col}`;

  /** Fiş satırının hesap kodu ya da açıklaması kaydedilir. */
  const saveLine = async (row: EditRow, col: EditColumn, value: string) => {
    if (row.type !== "line") return;
    const key = pendingKey(row.key, col);
    setPending((m) => new Map(m).set(key, value));
    try {
      if (col === "account") {
        const res = await journalService.setLineAccounts(
          slug,
          engagement,
          [{ draft: row.entry.uuid, line_no: row.line.line_no }],
          value,
          true,
        );
        if (res.updated !== 1) throw new Error("skipped");
      } else {
        await journalService.setLineDescription(
          slug,
          engagement,
          row.entry.uuid,
          row.line.line_no,
          value,
        );
      }
      toast.success(t("office.month_unified.saved"));
      await refresh();
    } catch (err) {
      toast.error(
        err instanceof Error && err.message === "skipped"
          ? t("office.luca_sheet.save_refused")
          : journalErrorText(t, err, t("office.luca_sheet.save_error")),
      );
    } finally {
      setPending((m) => {
        const next = new Map(m);
        next.delete(key);
        return next;
      });
    }
  };

  const startEdit = (p: Pos, initial?: string) => {
    const row = rows[p.r];
    const col = EDIT_COLUMNS[p.c];
    if (!row) return;
    const e = cellEdit(row, col, perms);
    if ("lock" in e) {
      // Kaydın düzenlenmeyen hücresi kaydı yan panelde açar.
      if (row.type === "record" && initial === undefined && col !== "select")
        onOpen(row.record);
      else setHint(lockText(row, col));
      return;
    }
    setHint("");
    if (e.edit === "code") {
      setPicking({ row: row.key, col, query: initial ?? "" });
      return;
    }
    if (row.type === "line")
      setEditing({
        row: row.key,
        col,
        value: initial ?? row.line.description,
      });
  };

  const closeEditor = (move: MoveKey | null) => {
    closing.current = true;
    setEditing(null);
    if (move) go(moveCell(active, move, count, cols, pageRows()));
    focusGrid();
    setTimeout(() => {
      closing.current = false;
    }, 0);
  };

  const commit = (move: MoveKey | null) => {
    if (!editing || closing.current) return;
    const row = rows.find((r) => r.key === editing.row);
    if (!row || row.type !== "line") {
      setEditing(null);
      return;
    }
    const typed = editing.value;
    if (typed.trim() === row.line.description.trim()) {
      closeEditor(move);
      return;
    }
    const invalid = validateEdit("description", typed);
    if (invalid) {
      setEditing({
        ...editing,
        error: t(`office.luca_sheet.invalid.${invalid}`),
      });
      return;
    }
    void saveLine(row, editing.col, typed.trim());
    closeEditor(move);
  };

  const pageRows = () => Math.max(1, Math.floor(viewport / ROW_H) - 1);

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (editing || picking || !count) return;
    if (e.target !== e.currentTarget) return;
    const nav = navKeys[e.key];
    if (nav) {
      e.preventDefault();
      const key: MoveKey =
        e.ctrlKey || e.metaKey
          ? e.key === "Home"
            ? "CtrlHome"
            : e.key === "End"
              ? "CtrlEnd"
              : nav
          : nav;
      go(moveCell(active, key, count, cols, pageRows()));
      return;
    }
    if (e.key === "Tab") {
      const next = moveCell(
        active,
        e.shiftKey ? "ShiftTab" : "Tab",
        count,
        cols,
        1,
      );
      // İlk / son hücrede Tab tablodan çıkar (klavye tuzağı yok).
      if (next.r === active.r && next.c === active.c) return;
      e.preventDefault();
      go(next);
      return;
    }
    if (e.key === " ") {
      e.preventDefault();
      if (activeRow) onToggle(activeRow.record, e.shiftKey);
      return;
    }
    if (e.key === "Enter" || e.key === "F2") {
      e.preventDefault();
      startEdit(active);
      return;
    }
    if (e.key.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey) {
      const row = rows[active.r];
      if (!row) return;
      const col = EDIT_COLUMNS[active.c];
      if ("edit" in cellEdit(row, col, perms)) {
        e.preventDefault();
        startEdit(active, e.key);
      } else setHint(lockText(row, col));
    }
  };

  // Kayıt satırının kodu dışındaki hücrelerde Enter kaydı açar: kilit
  // yazılmaz, tuş ipucu yazar.
  const activeLock =
    activeRow &&
    !(activeRow.type === "record" && EDIT_COLUMNS[active.c] !== "account")
      ? lockText(activeRow, EDIT_COLUMNS[active.c])
      : "";
  const activeEditable =
    !!activeRow && "edit" in cellEdit(activeRow, EDIT_COLUMNS[active.c], perms);
  const sticky: CSSProperties = { gridTemplateColumns: TEMPLATE };

  const cellBody = (row: EditRow, col: EditColumn) => {
    const shown = pending.get(pendingKey(row.key, col));
    if (row.type === "record") {
      const rec = row.record;
      switch (col) {
        case "select":
          return (
            <Checkbox
              checked={selected.has(rec.key)}
              tabIndex={-1}
              onClick={(e) => {
                e.preventDefault();
                e.stopPropagation();
                onToggle(rec, e.shiftKey);
              }}
              aria-label={t("office.month_records.select_one", {
                record: rec.number || rec.party || rec.key,
              })}
              data-testid="month-edit-select"
            />
          );
        case "date":
          return (
            <span className="text-muted-foreground tabular-nums">
              {dateText(rec.date ?? undefined, locale)}
            </span>
          );
        case "record":
          return (
            <span
              className="flex min-w-0 items-baseline gap-1.5"
              title={[rec.party, rec.description, rec.number]
                .filter(Boolean)
                .join(" · ")}
            >
              <span className="text-muted-foreground shrink-0 text-[11px]">
                {t(`office.month.kind_short.${rec.kind}`)}
              </span>
              <span className="truncate font-medium">
                {rec.party ||
                  rec.description ||
                  (rec.status === "unreadable"
                    ? t("office.month_unified.unreadable_title")
                    : "—")}
              </span>
              {rec.number ? (
                <span className="text-muted-foreground shrink-0 truncate text-[11px]">
                  {rec.number}
                </span>
              ) : null}
            </span>
          );
        case "account":
          return rec.code ? (
            <span
              className="font-mono font-medium"
              data-testid="month-edit-code"
            >
              {rec.code}
            </span>
          ) : (
            <span className="text-status-warning">
              {t("office.month_records.no_code")}
            </span>
          );
        case "account_name":
          return (
            <span
              className="text-muted-foreground truncate"
              title={rec.codeName || undefined}
            >
              {rec.codeName}
            </span>
          );
        case "debit":
          return row.entry ? (
            <span className="tabular-nums">
              {amount(entryTotals(row.entry).debit)}
            </span>
          ) : (
            <span className="text-muted-foreground tabular-nums">
              {amount(rec.amount)}
            </span>
          );
        case "credit":
          return row.entry ? (
            <span className="tabular-nums">
              {amount(entryTotals(row.entry).credit)}
            </span>
          ) : null;
        case "vat":
          return null;
        case "status": {
          const vs = voucherState(rec, row.entry);
          return (
            <span className="flex min-w-0 items-center gap-1.5">
              <RecordStatusBadge status={rec.status} className="py-0" />
              {vs === "none" ? (
                <span
                  className="text-muted-foreground truncate text-[11px]"
                  data-testid="month-edit-no-voucher"
                >
                  {t("office.month_unified.no_voucher_short")}
                </span>
              ) : null}
            </span>
          );
        }
      }
    }
    const l = row.line;
    switch (col) {
      case "record":
        return (
          <span
            className="text-text-2 truncate pl-4"
            title={shown ?? l.description ?? undefined}
            data-testid="month-edit-line-description"
          >
            {shown ?? l.description}
          </span>
        );
      case "account":
        return (
          <span className="font-mono" data-testid="month-edit-line-account">
            {shown ?? l.account}
          </span>
        );
      case "account_name":
        return (
          <span
            className="text-muted-foreground truncate"
            title={shown ? undefined : (l.account_name ?? undefined)}
          >
            {shown ? "" : l.account_name}
          </span>
        );
      case "debit":
        return <span className="tabular-nums">{amount(l.debit)}</span>;
      case "credit":
        return <span className="tabular-nums">{amount(l.credit)}</span>;
      case "vat":
        return l.role === "vat" && l.vat_rate ? (
          <span className="text-muted-foreground tabular-nums">
            %{Number(l.vat_rate)}
          </span>
        ) : null;
      default:
        return null;
    }
  };

  return (
    <div
      className="border-line overflow-hidden rounded-lg border"
      data-testid="month-edit"
    >
      {/* Etkin hücrenin durumu: ne düzenlenir, neden kilitli. */}
      <div
        className="border-line bg-surface text-muted-foreground flex min-h-8 items-center gap-2 border-b px-3 text-xs"
        data-testid="month-edit-status"
        aria-live="polite"
      >
        {activeRow ? (
          <span className="text-foreground min-w-0 truncate font-medium">
            {activeRow.record.party || activeRow.record.number || "—"}
            {activeRow.type === "line"
              ? ` · ${t("office.month_unified.line_no", { no: activeRow.line.line_no })}`
              : ""}
          </span>
        ) : null}
        <span className="ml-auto inline-flex shrink-0 items-center gap-1">
          {hint || (activeLock && EDIT_COLUMNS[active.c] !== "select") ? (
            <>
              <Lock className="size-3" aria-hidden />
              {hint || activeLock}
            </>
          ) : activeEditable ? (
            t("office.month_unified.editable_hint")
          ) : (
            t("office.month_unified.keys_hint")
          )}
        </span>
      </div>
      <div
        ref={setRef}
        role="grid"
        tabIndex={0}
        aria-label={t("office.month_unified.grid_label")}
        aria-rowcount={count + 1}
        aria-colcount={cols}
        aria-multiselectable
        aria-activedescendant={
          activeRow ? cellId(active.r, active.c) : undefined
        }
        onKeyDown={onKeyDown}
        onScroll={onScroll}
        className="focus-visible:ring-ring relative max-h-[min(70vh,46rem)] overflow-auto text-xs focus-visible:ring-2 focus-visible:outline-none focus-visible:ring-inset"
        data-testid="month-edit-grid"
        data-rows={count}
      >
        <div style={{ minWidth: MIN_WIDTH }}>
          <div
            role="row"
            aria-rowindex={1}
            className="border-line bg-surface-2 text-muted-foreground sticky top-0 z-20 grid border-b font-medium"
            style={{ ...sticky, height: ROW_H }}
          >
            {EDIT_COLUMNS.map((c) => (
              <span
                key={c}
                role="columnheader"
                className={cn(
                  "flex items-center px-2",
                  (c === "debit" || c === "credit" || c === "vat") &&
                    "justify-end",
                )}
              >
                {c === "select" ? (
                  <Checkbox
                    checked={allSelected}
                    tabIndex={-1}
                    onCheckedChange={onToggleAll}
                    aria-label={t("office.month_unified.col_select")}
                    data-testid="month-records-select-all"
                  />
                ) : (
                  t(`office.month_unified.col_${c}`)
                )}
              </span>
            ))}
          </div>
          <div style={{ height: padTop }} />
          {rows.slice(start, end).map((row, i) => {
            const r = start + i;
            const isRecord = row.type === "record";
            const on = selected.has(row.record.key);
            return (
              <div
                key={row.key}
                role="row"
                aria-rowindex={r + 2}
                aria-selected={isRecord ? on : undefined}
                className={cn(
                  "border-line grid border-b",
                  isRecord
                    ? "bg-surface"
                    : row.line.role === "vat"
                      ? "bg-background text-muted-foreground"
                      : "bg-background",
                  on && "bg-brand-tint/40",
                )}
                style={{ ...sticky, height: ROW_H }}
                data-testid={isRecord ? "month-edit-record" : "month-edit-line"}
                data-record={row.record.key}
                data-line={isRecord ? undefined : row.line.line_no}
              >
                {EDIT_COLUMNS.map((col, c) => {
                  const isActive = r === active.r && c === active.c;
                  const isEditing =
                    editing?.row === row.key && editing.col === col;
                  const isPicking =
                    picking?.row === row.key && picking.col === col;
                  const saving = pending.has(pendingKey(row.key, col));
                  const recordBusy =
                    isRecord && col === "account" && busy && on;
                  return (
                    <span
                      key={col}
                      id={cellId(r, c)}
                      role="gridcell"
                      aria-selected={isActive}
                      aria-busy={saving || recordBusy || undefined}
                      data-col={col}
                      className={cn(
                        "relative flex min-w-0 items-center overflow-hidden px-2",
                        (col === "debit" ||
                          col === "credit" ||
                          col === "vat") &&
                          "justify-end",
                        isActive &&
                          "outline-primary z-[2] outline-2 -outline-offset-2",
                      )}
                      onMouseDown={(e) => {
                        // Kod seçicinin (portal) tıklaması hücreye düşmez.
                        if (!e.currentTarget.contains(e.target as Node)) return;
                        if (isEditing) return;
                        e.preventDefault();
                        if (editing) commit(null);
                        go({ r, c });
                        focusGrid();
                      }}
                      onDoubleClick={() => startEdit({ r, c })}
                    >
                      {isEditing && editing ? (
                        <Input
                          autoFocus
                          aria-label={t("office.month_unified.edit_label")}
                          aria-invalid={!!editing.error}
                          className={cn(
                            "bg-background absolute inset-0 z-10 h-full rounded-none border-0 px-2 text-xs shadow-none outline-2 -outline-offset-2 focus-visible:ring-0 max-md:h-full",
                            editing.error
                              ? "outline-status-blocking"
                              : "outline-primary",
                          )}
                          value={editing.value}
                          onChange={(e) =>
                            setEditing({
                              ...editing,
                              value: e.target.value,
                              error: undefined,
                            })
                          }
                          onBlur={() => commit(null)}
                          onKeyDown={(e) => {
                            e.stopPropagation();
                            if (e.key === "Enter") {
                              e.preventDefault();
                              commit("Enter");
                            } else if (e.key === "Tab") {
                              e.preventDefault();
                              commit(e.shiftKey ? "ShiftTab" : "Tab");
                            } else if (e.key === "Escape") {
                              e.preventDefault();
                              closeEditor(null);
                            }
                          }}
                          data-testid="month-edit-input"
                        />
                      ) : (
                        cellBody(row, col)
                      )}
                      {isPicking && picking ? (
                        <CodePicker
                          engagement={engagement}
                          current={
                            row.type === "record"
                              ? row.record.code
                              : row.line.account
                          }
                          kind={row.record.kind}
                          open
                          initialQuery={picking.query}
                          onOpenChange={(o) => {
                            if (o) return;
                            setPicking(null);
                            setTimeout(focusGrid, 0);
                          }}
                          onPick={(code, name) => {
                            setPicking(null);
                            setTimeout(focusGrid, 0);
                            if (row.type === "record")
                              onRecordCode(row.record, code, name);
                            else if (code !== row.line.account)
                              void saveLine(row, "account", code);
                          }}
                        >
                          <span className="absolute inset-0" aria-hidden />
                        </CodePicker>
                      ) : null}
                      {saving || recordBusy ? (
                        <Loader2
                          className="text-muted-foreground absolute right-1 size-3 animate-spin"
                          aria-hidden
                        />
                      ) : null}
                    </span>
                  );
                })}
              </div>
            );
          })}
          <div style={{ height: padBottom }} />
        </div>
      </div>
    </div>
  );
}
