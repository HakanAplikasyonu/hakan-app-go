"use client";

import { Download, Info, Loader2, Lock, TriangleAlert } from "lucide-react";
import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
} from "react";
import { toast } from "sonner";

import { EmptyState } from "@/components/common/empty-state";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { isApiError } from "@/lib/api";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import {
  SheetEditSkipped,
  useJournalSheet,
  useSheetEdit,
} from "../hooks/use-journals";
import { journalErrorText } from "../lib/journal-error";
import { issueLong, issueTone, visibleRange } from "../lib/luca-preview";
import {
  alignRight,
  cellIssues,
  cellRaw,
  cellRef,
  cellText,
  columnLetter,
  columnWidth,
  editField,
  editValue,
  lockReason,
  moveCell,
  validateEdit,
  type MoveKey,
  type Pos,
  type SheetRow,
} from "../lib/luca-sheet";
import { journalService } from "../services/journals.service";

/** Row height (px); fixed, so only the visible rows render. */
const ROW_H = 26;
/** The row number column. */
const GUTTER = 52;
/** Columns kept in view while scrolling sideways (Fiş No, Fiş Tarihi). */
const FROZEN = 2;

type Editing = {
  draft: string;
  line: number;
  c: number;
  value: string;
  error?: string;
};

const cellKey = (draft: string, line: number, c: number) =>
  `${draft}:${line}:${c}`;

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

/**
 * Excel görünümü: the Luca fiş Excel of the period as a spreadsheet (column
 * letters, row numbers, the file's header row), cell by cell what the
 * driver writes. Problem cells are marked with the reason; the account
 * code and the line description of a draft can be edited in place. "Excel
 * indir" downloads the driver's file of the same sheet. Nothing is sent to
 * Luca from here.
 */
export function LucaSheetView({
  engagement,
  period,
  kind,
  canEdit,
}: {
  engagement: string;
  period: string;
  kind: string;
  canEdit: boolean;
}) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const query = useJournalSheet(slug, engagement, period, kind);
  const edit = useSheetEdit(slug, engagement, period, kind);
  const sheet = query.data;

  const [tab, setTab] = useState(-1);
  const files = sheet?.files ?? [];
  const fileTab = files.length > 1 && tab < files.length ? tab : -1;
  const rows = useMemo(() => {
    const all = sheet?.rows ?? [];
    return fileTab < 0 ? all : all.filter((r) => r.file === fileTab);
  }, [sheet, fileTab]);
  const columns = useMemo(() => sheet?.columns ?? [], [sheet]);
  const widths = useMemo(
    () => columns.map((c) => columnWidth(c.key)),
    [columns],
  );
  const lefts = useMemo(() => {
    const out: number[] = [];
    let x = GUTTER;
    for (const w of widths) {
      out.push(x);
      x += w;
    }
    return out;
  }, [widths]);
  const totalWidth = GUTTER + widths.reduce((a, b) => a + b, 0);
  const frozen = Math.min(FROZEN, columns.length);
  const frozenWidth = frozen ? lefts[frozen - 1] + widths[frozen - 1] : GUTTER;

  const ref = useRef<HTMLDivElement>(null);
  const [scrollTop, setScrollTop] = useState(0);
  const [viewport, setViewport] = useState(560);
  const [pos, setPos] = useState<Pos>({ r: 0, c: 0 });
  const [editing, setEditing] = useState<Editing | null>(null);
  const [pending, setPending] = useState<Set<string>>(() => new Set());
  const [hint, setHint] = useState("");
  const [downloading, setDownloading] = useState(false);
  const closing = useRef(false);

  const count = rows.length;
  const active: Pos = {
    r: Math.min(pos.r, Math.max(0, count - 1)),
    c: Math.min(pos.c, Math.max(0, columns.length - 1)),
  };
  const activeRow = rows[active.r];

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const measure = () => setViewport(el.clientHeight - 2 * ROW_H);
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, [sheet]);

  const lockText = useCallback(
    (row: SheetRow, c: number) => {
      const reason = lockReason(sheet!, row, c, canEdit);
      return reason ? t(`office.luca_sheet.lock.${reason}`) : "";
    },
    [sheet, canEdit, t],
  );

  /** Brings a cell into view (rows below the headers, columns right of the frozen ones). */
  const reveal = useCallback(
    (p: Pos) => {
      const el = ref.current;
      if (!el) return;
      const top = p.r * ROW_H;
      if (top < el.scrollTop) el.scrollTop = top;
      else if (top + ROW_H > el.scrollTop + viewport)
        el.scrollTop = top + ROW_H - viewport;
      if (p.c >= frozen) {
        const left = lefts[p.c] - frozenWidth;
        const right = lefts[p.c] + widths[p.c];
        if (left < el.scrollLeft) el.scrollLeft = left;
        else if (right > el.scrollLeft + el.clientWidth)
          el.scrollLeft = right - el.clientWidth;
      }
    },
    [viewport, frozen, lefts, widths, frozenWidth],
  );

  const go = useCallback(
    (p: Pos) => {
      setPos(p);
      setHint("");
      reveal(p);
    },
    [reveal],
  );

  const focusGrid = () => ref.current?.focus({ preventScroll: true });

  const startEdit = (p: Pos, initial?: string) => {
    const row = rows[p.r];
    if (!row || !sheet) return;
    const lock = lockText(row, p.c);
    if (lock) {
      setHint(lock);
      return;
    }
    const field = editField(columns[p.c]?.key);
    if (!field) return;
    setHint("");
    setEditing({
      draft: row.draft,
      line: row.line_no,
      c: p.c,
      value: initial ?? editValue(row, field),
    });
  };

  const commit = (move: MoveKey | null) => {
    if (!editing || closing.current) return;
    const row = rows.find(
      (r) => r.draft === editing.draft && r.line_no === editing.line,
    );
    const field = editField(columns[editing.c]?.key);
    if (!row || !field) {
      setEditing(null);
      return;
    }
    const typed = editing.value;
    if (typed.trim() === editValue(row, field).trim()) {
      closeEditor(move);
      return;
    }
    const invalid = validateEdit(field, typed);
    if (invalid) {
      setEditing({
        ...editing,
        error: t(`office.luca_sheet.invalid.${invalid}`),
      });
      return;
    }
    const key = cellKey(editing.draft, editing.line, editing.c);
    const target = { ...editing };
    setPending((s) => new Set(s).add(key));
    edit.mutate(
      {
        draft: target.draft,
        line: target.line,
        col: target.c,
        field,
        value: typed,
      },
      {
        onError: (err) => {
          const msg =
            err instanceof SheetEditSkipped ||
            (isApiError(err) && err.code === "INVALID_DRAFT")
              ? t("office.luca_sheet.save_refused")
              : journalErrorText(t, err, t("office.luca_sheet.save_error"));
          toast.error(msg);
          // The typed value stays: the editor opens again with it.
          setEditing({ ...target, value: typed, error: msg });
          const back = rows.findIndex(
            (r) => r.draft === target.draft && r.line_no === target.line,
          );
          if (back >= 0) go({ r: back, c: target.c });
        },
        onSettled: () =>
          setPending((s) => {
            const next = new Set(s);
            next.delete(key);
            return next;
          }),
      },
    );
    closeEditor(move);
  };

  const closeEditor = (move: MoveKey | null) => {
    closing.current = true;
    setEditing(null);
    if (move) go(moveCell(active, move, count, columns.length, pageRows()));
    focusGrid();
    // The editor's blur comes after this; it must not save again.
    setTimeout(() => {
      closing.current = false;
    }, 0);
  };

  const pageRows = () => Math.max(1, Math.floor(viewport / ROW_H) - 1);

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (editing || !count) return;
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
      go(moveCell(active, key, count, columns.length, pageRows()));
      return;
    }
    if (e.key === "Tab") {
      const next = moveCell(
        active,
        e.shiftKey ? "ShiftTab" : "Tab",
        count,
        columns.length,
        1,
      );
      // At the first / last cell Tab leaves the grid (no keyboard trap).
      if (next.r === active.r && next.c === active.c) return;
      e.preventDefault();
      go(next);
      return;
    }
    if (e.key === "Enter" || e.key === "F2") {
      e.preventDefault();
      startEdit(active);
      return;
    }
    if (
      e.key.length === 1 &&
      !e.ctrlKey &&
      !e.metaKey &&
      !e.altKey &&
      e.key !== " "
    ) {
      const row = rows[active.r];
      if (row && !lockText(row, active.c)) {
        e.preventDefault();
        startEdit(active, e.key);
      } else if (row) {
        setHint(lockText(row, active.c));
      }
    }
  };

  const download = async () => {
    if (!sheet) return;
    const names =
      fileTab >= 0 ? [files[fileTab].name] : files.map((f) => f.name);
    setDownloading(true);
    try {
      for (const name of names)
        await journalService.downloadSheet(
          slug,
          engagement,
          period,
          kind,
          name,
        );
    } catch {
      toast.error(t("office.luca_sheet.download_error"));
    } finally {
      setDownloading(false);
    }
  };

  if (query.isLoading) return <Skeleton className="h-96 w-full" />;
  if (query.isError || !sheet)
    return <EmptyState title={t("office.api.load_error")} />;

  const { start, end } = visibleRange(scrollTop, viewport, ROW_H, count);
  const activeCell = activeRow?.cells[active.c] ?? null;
  const activeIssues = activeRow
    ? cellIssues(activeRow, columns, active.c)
    : [];
  const activeLock = activeRow ? lockText(activeRow, active.c) : "";
  const editingRowIndex = editing
    ? rows.findIndex(
        (r) => r.draft === editing.draft && r.line_no === editing.line,
      )
    : -1;

  const sticky = (c: number): CSSProperties | undefined =>
    c < frozen ? { position: "sticky", left: lefts[c], zIndex: 2 } : undefined;

  return (
    <div className="space-y-3" data-testid="luca-sheet">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2 text-xs">
        <span className="text-muted-foreground">
          {t("office.luca_sheet.stats", {
            rows: sheet.total,
            entries: sheet.entries,
            files: files.length,
            sheet: sheet.sheet,
          })}
        </span>
        {!sheet.template_verified ? (
          <span className="text-status-warning">
            {t("office.luca_sheet.unverified", {
              version: sheet.template_version,
            })}
          </span>
        ) : null}
        {sheet.left_out > 0 ? (
          <span className="text-status-warning">
            {t("office.luca_sheet.left_out", { count: sheet.left_out })}
          </span>
        ) : null}
        {sheet.truncated ? (
          <span className="text-status-warning">
            {t("office.luca_preview.truncated")}
          </span>
        ) : null}
        <Button
          size="sm"
          className="ml-auto"
          onClick={() => void download()}
          disabled={downloading || files.length === 0}
          data-testid="luca-sheet-download"
        >
          {downloading ? (
            <Loader2 className="size-4 animate-spin" aria-hidden />
          ) : (
            <Download className="size-4" aria-hidden />
          )}
          {fileTab < 0 && files.length > 1
            ? t("office.luca_sheet.download_all", { count: files.length })
            : t("office.luca_sheet.download")}
        </Button>
      </div>
      <p className="text-muted-foreground flex gap-1.5 text-xs">
        <Info className="mt-0.5 size-3.5 shrink-0" aria-hidden />
        {t("office.luca_sheet.note")}
      </p>

      {count === 0 ? (
        <EmptyState
          title={t("office.luca_sheet.empty")}
          description={t("office.luca_sheet.empty_hint")}
        />
      ) : (
        <div className="border-line overflow-hidden rounded-lg border">
          {/* Formula bar: the active cell's address, raw value and state. */}
          <div
            className="border-line bg-surface flex min-h-8 items-center gap-2 border-b px-2 text-xs"
            data-testid="luca-sheet-formula"
          >
            <span
              className="border-line w-16 shrink-0 border-r pr-2 font-mono font-medium"
              aria-label={t("office.luca_sheet.cell_ref")}
            >
              {activeRow ? cellRef(active.c, activeRow.row) : ""}
            </span>
            <span className="text-muted-foreground shrink-0 font-mono italic">
              fx
            </span>
            <span
              className="min-w-0 flex-1 truncate font-mono"
              data-testid="luca-sheet-value"
            >
              {cellRaw(activeCell)}
            </span>
            {editing?.error ? (
              <span className="text-status-blocking shrink-0" role="alert">
                {editing.error}
              </span>
            ) : hint ? (
              <span
                className="text-muted-foreground inline-flex shrink-0 items-center gap-1"
                role="status"
              >
                <Lock className="size-3" aria-hidden />
                {hint}
              </span>
            ) : activeLock && activeRow ? (
              <span className="text-muted-foreground inline-flex shrink-0 items-center gap-1">
                <Lock className="size-3" aria-hidden />
                {activeLock}
              </span>
            ) : (
              <span className="text-muted-foreground shrink-0">
                {t("office.luca_sheet.editable_hint")}
              </span>
            )}
          </div>
          {activeIssues.length ? (
            <ul className="border-line bg-surface-2 space-y-0.5 border-b px-2 py-1 text-xs">
              {activeIssues.map((is, i) => (
                <li
                  key={`${is.code}-${i}`}
                  className={cn(
                    "flex gap-1.5",
                    issueTone(is) === "danger"
                      ? "text-status-blocking"
                      : issueTone(is) === "warn"
                        ? "text-status-warning"
                        : "text-muted-foreground",
                  )}
                >
                  <TriangleAlert
                    className="mt-0.5 size-3 shrink-0"
                    aria-hidden
                  />
                  {issueLong(t, is, locale)}
                </li>
              ))}
            </ul>
          ) : null}

          <div
            ref={ref}
            role="grid"
            tabIndex={0}
            aria-label={t("office.luca_sheet.grid_label")}
            aria-rowcount={count + 1}
            aria-colcount={columns.length + 1}
            aria-activedescendant={
              activeRow ? `ls-${active.r}-${active.c}` : undefined
            }
            aria-readonly={!canEdit}
            onKeyDown={onKeyDown}
            onScroll={(e) => setScrollTop(e.currentTarget.scrollTop)}
            className="focus-visible:ring-ring relative h-[min(68vh,44rem)] overflow-auto text-xs focus-visible:ring-2 focus-visible:outline-none"
            data-testid="luca-sheet-grid"
          >
            <div style={{ width: totalWidth }}>
              {/* Column letters. */}
              <div
                className="bg-surface-2 text-muted-foreground sticky top-0 z-30 flex"
                style={{ height: ROW_H }}
                aria-hidden
              >
                <span
                  className="border-line bg-surface-2 sticky left-0 z-10 shrink-0 border-r border-b"
                  style={{ width: GUTTER }}
                />
                {columns.map((c, i) => (
                  <span
                    key={c.key}
                    className={cn(
                      "border-line bg-surface-2 flex shrink-0 items-center justify-center border-r border-b",
                      i === active.c && "text-foreground font-semibold",
                    )}
                    style={{ width: widths[i], ...sticky(i) }}
                  >
                    {columnLetter(i)}
                  </span>
                ))}
              </div>
              {/* The file's header row (row 1 in Luca's Excel). */}
              <div
                role="row"
                aria-rowindex={1}
                className="bg-surface sticky z-20 flex font-semibold"
                style={{ top: ROW_H, height: ROW_H }}
                data-testid="luca-sheet-header"
              >
                <span
                  className="border-line bg-surface-2 text-muted-foreground sticky left-0 z-10 flex shrink-0 items-center justify-end border-r border-b px-1.5 font-normal"
                  style={{ width: GUTTER }}
                >
                  {sheet.header_row}
                </span>
                {columns.map((c, i) => (
                  <span
                    key={c.key}
                    role="columnheader"
                    className="border-line bg-surface flex shrink-0 items-center truncate border-r border-b px-1.5"
                    style={{ width: widths[i], ...sticky(i) }}
                    title={c.header}
                  >
                    <span className="truncate">{c.header}</span>
                    {sheet.editable_columns.includes(c.key) ? null : (
                      <Lock
                        className="text-muted-foreground ml-auto size-3 shrink-0 opacity-50"
                        aria-label={t("office.luca_sheet.locked_column")}
                      />
                    )}
                  </span>
                ))}
              </div>
              <div style={{ height: start * ROW_H }} />
              {rows.slice(start, end).map((row, i) => {
                const r = start + i;
                const newFile = r > 0 && rows[r - 1].file !== row.file;
                return (
                  <div
                    key={`${row.draft}:${row.line_no}:${row.entry_no}`}
                    role="row"
                    aria-rowindex={r + 2}
                    className={cn(
                      "flex",
                      newFile && "border-foreground/40 border-t-2",
                    )}
                    style={{ height: ROW_H }}
                    data-testid="luca-sheet-row"
                    data-draft={row.draft}
                    data-line={row.line_no}
                  >
                    <span
                      role="rowheader"
                      className={cn(
                        "border-line bg-surface-2 text-muted-foreground sticky left-0 z-[3] flex shrink-0 items-center justify-end border-r border-b px-1.5 tabular-nums",
                        r === active.r && "text-foreground font-semibold",
                      )}
                      style={{ width: GUTTER }}
                      title={files[row.file]?.name}
                    >
                      {row.row}
                    </span>
                    {columns.map((col, c) => {
                      const cell = row.cells[c];
                      const issues = cellIssues(row, columns, c);
                      const tone = issues.length
                        ? issues.some((is) => issueTone(is) === "danger")
                          ? "danger"
                          : "warn"
                        : null;
                      const isActive = r === active.r && c === active.c;
                      const isEditing =
                        editingRowIndex === r && editing?.c === c;
                      const busy = pending.has(
                        cellKey(row.draft, row.line_no, c),
                      );
                      const title = [
                        ...issues.map((is) => issueLong(t, is, locale)),
                      ].join("\n");
                      return (
                        <span
                          key={col.key}
                          id={`ls-${r}-${c}`}
                          role="gridcell"
                          aria-selected={isActive}
                          aria-invalid={issues.length ? true : undefined}
                          aria-busy={busy || undefined}
                          data-col={col.key}
                          data-issue={
                            issues.map((is) => is.code).join(" ") || undefined
                          }
                          className={cn(
                            "border-line bg-surface relative flex shrink-0 items-center border-r border-b px-1.5",
                            alignRight(cell) &&
                              "justify-end font-mono tabular-nums",
                            (col.key === "account" || col.key === "tax_id") &&
                              "font-mono",
                            tone === "danger" && "bg-status-blocking/10",
                            tone === "warn" && "bg-status-warning/10",
                            busy && "text-muted-foreground",
                            isActive &&
                              "outline-primary z-[4] outline-2 -outline-offset-2",
                          )}
                          style={{ width: widths[c], ...sticky(c) }}
                          title={title || undefined}
                          onMouseDown={(e) => {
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
                              aria-label={t("office.luca_sheet.edit_label", {
                                ref: cellRef(c, row.row),
                                column: col.header,
                              })}
                              aria-invalid={!!editing.error}
                              className={cn(
                                "bg-background absolute inset-0 z-10 h-full rounded-none border-0 px-1.5 text-xs shadow-none outline-2 -outline-offset-2 focus-visible:ring-0 max-md:h-full",
                                editing.error
                                  ? "outline-status-blocking"
                                  : "outline-primary",
                                col.key === "account" && "font-mono",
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
                            />
                          ) : (
                            <span className="truncate">{cellText(cell)}</span>
                          )}
                          {busy ? (
                            <Loader2
                              className="text-muted-foreground absolute right-0.5 size-3 animate-spin"
                              aria-hidden
                            />
                          ) : null}
                          {tone ? (
                            <span
                              aria-hidden
                              className={cn(
                                "absolute top-0 right-0 size-0 border-t-[7px] border-l-[7px] border-l-transparent",
                                tone === "danger"
                                  ? "border-t-status-blocking"
                                  : "border-t-status-warning",
                              )}
                            />
                          ) : null}
                        </span>
                      );
                    })}
                  </div>
                );
              })}
              <div style={{ height: (count - end) * ROW_H }} />
            </div>
          </div>

          {/* Files, as the sheet tabs of a workbook. */}
          <div className="border-line bg-surface-2 flex flex-wrap items-center gap-1 border-t px-2 py-1 text-xs">
            {files.length > 1 ? (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                className={cn(
                  "h-6 rounded px-2 text-xs",
                  fileTab < 0
                    ? "bg-surface font-medium shadow-sm"
                    : "text-muted-foreground",
                )}
                aria-pressed={fileTab < 0}
                onClick={() => {
                  setTab(-1);
                  setPos({ r: 0, c: 0 });
                }}
              >
                {t("office.luca_sheet.all_files")}
              </Button>
            ) : null}
            {files.map((f, i) => (
              <Button
                key={f.name}
                type="button"
                variant="ghost"
                size="sm"
                className={cn(
                  "h-6 rounded px-2 font-mono text-xs",
                  fileTab === i || files.length === 1
                    ? "bg-surface font-medium shadow-sm"
                    : "text-muted-foreground",
                )}
                aria-pressed={fileTab === i || files.length === 1}
                onClick={() => {
                  if (files.length > 1) setTab(i);
                  setPos({ r: 0, c: 0 });
                }}
              >
                {f.name}
                <span className="text-muted-foreground font-sans font-normal">
                  {t("office.luca_sheet.file_title", {
                    rows: f.rows,
                    entries: f.entries,
                  })}
                </span>
              </Button>
            ))}
            <span className="text-muted-foreground ml-auto">
              {t("office.luca_sheet.keys_hint")}
            </span>
          </div>
        </div>
      )}
    </div>
  );
}
