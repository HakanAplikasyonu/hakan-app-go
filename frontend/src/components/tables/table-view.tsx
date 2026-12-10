"use client";

import {
  closestCenter,
  DndContext,
  KeyboardSensor,
  PointerSensor,
  useSensor,
  useSensors,
  type DragEndEvent,
} from "@dnd-kit/core";
import { restrictToVerticalAxis } from "@dnd-kit/modifiers";
import {
  SortableContext,
  sortableKeyboardCoordinates,
  useSortable,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { useLayoutEffect, useRef, useState } from "react";
import {
  flexRender,
  type Cell,
  type Row,
  type Table,
} from "@tanstack/react-table";

import { ColumnFilter } from "@/components/tables/column-filter";
import { ColumnHeader } from "@/components/tables/column-header";
import {
  EditableCell,
  type CellEditPayload,
} from "@/components/tables/editable-cell";
import { RowDragProvider } from "@/components/tables/reorder-column";
import {
  isRowClickIgnored,
  isRowKeyActivation,
} from "@/components/tables/row-click";
import type {
  ColumnAlign,
  DataTableColumnMeta,
  TableDensity,
} from "@/components/tables/types";
import {
  Table as UiTable,
  TableBody,
  TableCaption,
  TableCell as UiTableCell,
  TableFooter,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { useRowWindow } from "@/hooks/use-row-window";
import { cn } from "@/lib/utils";

const densityCell: Record<TableDensity, string> = {
  compact: "px-2 py-1.5",
  comfortable: "px-3 py-2.5",
  spacious: "px-4 py-3.5",
};

/**
 * `ui/table` onay kutulu hücrede sağ boşluğu sıfırlar; ızgaranın yoğunluk
 * boşluğu korunur (seçim kolonu daralmasın).
 */
const densityCheckboxPad: Record<TableDensity, string> = {
  compact: "[&:has([role=checkbox])]:pr-2",
  comfortable: "[&:has([role=checkbox])]:pr-3",
  spacious: "[&:has([role=checkbox])]:pr-4",
};

const alignClass: Record<ColumnAlign, string> = {
  start: "text-start",
  center: "text-center",
  end: "text-end",
};

const headerAlignClass: Record<ColumnAlign, string> = {
  start: "",
  center: "justify-center",
  end: "justify-end",
};

type EditingCell = { rowId: string; columnId: string } | null;

type TableEmptyMessage = {
  title: string;
  description?: string;
};

type TableViewProps<TData> = {
  table: Table<TData>;
  density: TableDensity;
  showColumnFilters?: boolean;
  emptyMessage?: TableEmptyMessage | null;
  columnCount?: number;
  reorderMode?: boolean;
  onReorder?: (activeId: string, overId: string) => void;
  inlineEdit?: boolean;
  editingCell?: EditingCell;
  onEditingCellChange?: (cell: EditingCell) => void;
  onCellEdit?: (payload: CellEditPayload<TData>) => void;
  onRowClick?: (row: TData) => void;
  isRowActive?: (row: TData) => boolean;
  getRowClassName?: (row: TData) => string | undefined;
  stickyHeader?: boolean;
  bordered?: boolean;
  maxHeight?: number | string;
  virtualRows?: { rowHeight: number; threshold?: number };
  caption?: string;
};

/** Default row count above which `virtualRows` starts windowing. */
const VIRTUAL_THRESHOLD = 80;

export function TableView<TData>({
  table,
  density,
  showColumnFilters,
  emptyMessage,
  columnCount,
  reorderMode,
  onReorder,
  inlineEdit,
  editingCell,
  onEditingCellChange,
  onCellEdit,
  onRowClick,
  isRowActive,
  getRowClassName,
  stickyHeader,
  bordered = true,
  maxHeight,
  virtualRows,
  caption,
}: TableViewProps<TData>) {
  const cellPad = cn(densityCell[density], densityCheckboxPad[density]);
  const leafColumns = table.getVisibleLeafColumns();
  const leafHeaders =
    table.getHeaderGroups()[table.getHeaderGroups().length - 1]?.headers ?? [];
  const rows = table.getRowModel().rows;
  const colSpan = columnCount ?? leafColumns.length;
  const footerGroup = table.getFooterGroups()[0];
  const hasFooter = leafColumns.some((c) => c.columnDef.footer != null);

  // Row windowing: only for a height-bounded scroller, outside reorder mode
  // and above the threshold (short lists keep every row in the DOM).
  const virtual =
    virtualRows != null &&
    maxHeight != null &&
    !reorderMode &&
    rows.length > (virtualRows.threshold ?? VIRTUAL_THRESHOLD);
  const [measuredHeight, setMeasuredHeight] = useState<number | null>(null);
  const rowHeight = measuredHeight ?? virtualRows?.rowHeight ?? 40;
  const headerRef = useRef<HTMLTableSectionElement>(null);
  const bodyRef = useRef<HTMLTableSectionElement>(null);
  const [headerHeight, setHeaderHeight] = useState(0);
  const {
    setRef: setScrollerRef,
    onScroll: onScrollerScroll,
    start,
    end,
    padTop,
    padBottom,
  } = useRowWindow<HTMLDivElement>({
    count: rows.length,
    rowHeight,
    headerHeight,
    enabled: virtual,
  });
  const shownRows = virtual ? rows.slice(start, end) : rows;

  // Spacer heights use the average height of the first rendered rows
  // (measured once: re-measuring every window could flip between two
  // estimates and never settle).
  useLayoutEffect(() => {
    if (!virtual) return;
    const rendered =
      measuredHeight === null
        ? bodyRef.current?.querySelectorAll("tr[data-vrow]")
        : undefined;
    if (rendered && rendered.length > 0) {
      let total = 0;
      rendered.forEach((tr) => {
        total += (tr as HTMLElement).getBoundingClientRect().height;
      });
      const avg = total / rendered.length;
      if (avg > 0) setMeasuredHeight(avg);
    }
    const head = headerRef.current?.getBoundingClientRect().height ?? 0;
    if (Math.abs(head - headerHeight) > 0.5) setHeaderHeight(head);
  }, [virtual, measuredHeight, headerHeight]);

  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 6 } }),
    useSensor(KeyboardSensor, {
      coordinateGetter: sortableKeyboardCoordinates,
    }),
  );

  const handleDragEnd = (event: DragEndEvent) => {
    const { active, over } = event;
    if (!over || active.id === over.id) return;
    onReorder?.(String(active.id), String(over.id));
  };

  const tableNode = (
    // relative: içteki sr-only (absolute) öğeler kaydırma kutusundan taşıp
    // sayfayı yatay kaydırmasın (#367).
    <div
      ref={setScrollerRef}
      onScroll={virtual ? onScrollerScroll : undefined}
      className={cn(
        "relative w-full overflow-x-auto",
        bordered && "border-border rounded-lg border",
        maxHeight != null && "overflow-y-auto",
      )}
      style={maxHeight != null ? { maxHeight } : undefined}
    >
      {/*
        table-auto so the actions column can grow with icon buttons.
        Explicit widths still apply for select/reorder and user-resized cols.
      */}
      <UiTable containerClassName="overflow-visible">
        {caption ? (
          <TableCaption className="sr-only">{caption}</TableCaption>
        ) : null}
        <colgroup>
          {leafColumns.map((column) => {
            const sizing = table.getState().columnSizing;
            const hasCustomSize = column.id in sizing;
            const isActions = column.id === "actions";
            const fixed =
              column.id === "__select" || column.id === "__reorder"
                ? 44
                : undefined;
            return (
              <col
                key={column.id}
                style={{
                  // 1% + nowrap (on cell) = shrink-to-fit content under table-auto
                  width: isActions
                    ? "1%"
                    : hasCustomSize
                      ? column.getSize()
                      : fixed,
                }}
              />
            );
          })}
        </colgroup>

        <TableHeader
          ref={headerRef}
          className={cn(
            stickyHeader
              ? "bg-muted sticky top-0 z-30 shadow-[0_1px_0_var(--border)]"
              : "bg-muted/40",
          )}
        >
          <TableRow className="border-border hover:bg-transparent">
            {leafHeaders.map((header) => {
              const meta = header.column.columnDef.meta as
                DataTableColumnMeta | undefined;
              const pinned = header.column.getIsPinned();
              return (
                <TableHead
                  key={header.id}
                  scope="col"
                  aria-sort={
                    header.column.getIsSorted() === "asc"
                      ? "ascending"
                      : header.column.getIsSorted() === "desc"
                        ? "descending"
                        : undefined
                  }
                  className={cn(
                    "text-muted-foreground relative h-auto text-start align-middle font-medium whitespace-normal",
                    cellPad,
                    meta?.align && alignClass[meta.align],
                    meta?.headerClassName,
                    header.column.id === "actions" && "whitespace-nowrap",
                    pinned === "left" && "bg-muted/95 sticky start-0 z-20",
                    pinned === "right" && "bg-muted/95 sticky end-0 z-20",
                  )}
                  style={{
                    left:
                      pinned === "left"
                        ? `${header.column.getStart("left")}px`
                        : undefined,
                    right:
                      pinned === "right"
                        ? `${header.column.getAfter("right")}px`
                        : undefined,
                  }}
                >
                  {header.isPlaceholder ? null : header.column.id ===
                      "__select" || header.column.id === "__reorder" ? (
                    flexRender(
                      header.column.columnDef.header,
                      header.getContext(),
                    )
                  ) : meta?.customHeader ? (
                    flexRender(
                      header.column.columnDef.header,
                      header.getContext(),
                    )
                  ) : meta?.srOnlyHeader ? (
                    <span className="sr-only">
                      <ColumnHeader
                        column={header.column}
                        table={table}
                        disableSort
                      />
                    </span>
                  ) : (
                    <ColumnHeader
                      column={header.column}
                      table={table}
                      disableSort={reorderMode}
                      className={
                        meta?.align ? headerAlignClass[meta.align] : undefined
                      }
                    />
                  )}
                  {header.column.getCanResize() && !reorderMode ? (
                    <div
                      onMouseDown={header.getResizeHandler()}
                      onTouchStart={header.getResizeHandler()}
                      className={cn(
                        "bg-border absolute end-0 top-0 h-full w-1 cursor-col-resize touch-none opacity-0 select-none hover:opacity-100",
                        header.column.getIsResizing() &&
                          "bg-primary opacity-100",
                      )}
                    />
                  ) : null}
                </TableHead>
              );
            })}
          </TableRow>

          {showColumnFilters && !reorderMode ? (
            <TableRow className="border-border hover:bg-transparent">
              {leafHeaders.map((header) => {
                const pinned = header.column.getIsPinned();
                return (
                  <TableHead
                    key={`filter-${header.id}`}
                    className={cn(
                      "bg-background text-foreground h-auto align-top font-normal whitespace-normal",
                      cellPad,
                      pinned === "left" && "bg-background sticky start-0 z-20",
                      pinned === "right" && "bg-background sticky end-0 z-20",
                    )}
                    style={{
                      left:
                        pinned === "left"
                          ? `${header.column.getStart("left")}px`
                          : undefined,
                      right:
                        pinned === "right"
                          ? `${header.column.getAfter("right")}px`
                          : undefined,
                    }}
                  >
                    <div className="min-w-0">
                      <ColumnFilter column={header.column} />
                    </div>
                  </TableHead>
                );
              })}
            </TableRow>
          ) : null}
        </TableHeader>

        <TableBody ref={bodyRef}>
          {virtual && padTop > 0 ? (
            <SpacerRow height={padTop} colSpan={colSpan} />
          ) : null}
          {rows.length === 0 && emptyMessage ? (
            <TableRow className="border-0 hover:bg-transparent">
              <UiTableCell
                colSpan={Math.max(colSpan, 1)}
                className={cn("text-center", cellPad, "py-12")}
              >
                <div className="mx-auto flex max-w-sm flex-col items-center gap-1">
                  <p className="text-foreground text-sm font-medium">
                    {emptyMessage.title}
                  </p>
                  {emptyMessage.description ? (
                    <p className="text-muted-foreground text-sm">
                      {emptyMessage.description}
                    </p>
                  ) : null}
                </div>
              </UiTableCell>
            </TableRow>
          ) : (
            shownRows.map((row) =>
              reorderMode ? (
                <SortableTableRow
                  key={row.id}
                  row={row}
                  table={table}
                  cellPad={cellPad}
                  inlineEdit={false}
                  editingCell={null}
                />
              ) : (
                <StaticTableRow
                  key={row.id}
                  row={row}
                  table={table}
                  cellPad={cellPad}
                  inlineEdit={inlineEdit}
                  editingCell={editingCell}
                  onEditingCellChange={onEditingCellChange}
                  onCellEdit={onCellEdit}
                  onRowClick={onRowClick}
                  active={isRowActive?.(row.original)}
                  rowClassName={getRowClassName?.(row.original)}
                />
              ),
            )
          )}
          {virtual && padBottom > 0 ? (
            <SpacerRow height={padBottom} colSpan={colSpan} />
          ) : null}
        </TableBody>

        {hasFooter && footerGroup && rows.length > 0 ? (
          <TableFooter className="bg-muted/30 border-border border-t font-medium">
            <TableRow className="border-0 hover:bg-transparent">
              {footerGroup.headers.map((header) => {
                const meta = header.column.columnDef.meta as
                  DataTableColumnMeta | undefined;
                return (
                  <UiTableCell
                    key={header.id}
                    className={cn(
                      "align-middle",
                      cellPad,
                      meta?.align && alignClass[meta.align],
                      meta?.cellClassName,
                    )}
                  >
                    {header.isPlaceholder
                      ? null
                      : flexRender(
                          header.column.columnDef.footer,
                          header.getContext(),
                        )}
                  </UiTableCell>
                );
              })}
            </TableRow>
          </TableFooter>
        ) : null}
      </UiTable>
    </div>
  );

  if (!reorderMode) {
    return tableNode;
  }

  return (
    <DndContext
      sensors={sensors}
      collisionDetection={closestCenter}
      modifiers={[restrictToVerticalAxis]}
      onDragEnd={handleDragEnd}
    >
      <SortableContext
        items={rows.map((row) => row.id)}
        strategy={verticalListSortingStrategy}
      >
        {tableNode}
      </SortableContext>
    </DndContext>
  );
}

/** Stands in for the rows scrolled out of view (row windowing). */
function SpacerRow({ height, colSpan }: { height: number; colSpan: number }) {
  return (
    <tr aria-hidden="true" className="border-0" style={{ height }}>
      <td colSpan={Math.max(colSpan, 1)} className="border-0 p-0" />
    </tr>
  );
}

type RowProps<TData> = {
  row: Row<TData>;
  table: Table<TData>;
  cellPad: string;
  inlineEdit?: boolean;
  editingCell?: EditingCell;
  onEditingCellChange?: (cell: EditingCell) => void;
  onCellEdit?: (payload: CellEditPayload<TData>) => void;
  onRowClick?: (row: TData) => void;
  active?: boolean;
  rowClassName?: string;
};

function StaticTableRow<TData>({
  row,
  table,
  cellPad,
  inlineEdit,
  editingCell,
  onEditingCellChange,
  onCellEdit,
  onRowClick,
  active,
  rowClassName,
}: RowProps<TData>) {
  return (
    <TableRow
      className={cn(
        "border-border hover:bg-muted/30 data-[state=selected]:bg-muted/50 border-b transition-none last:border-0",
        onRowClick &&
          "focus-visible:ring-ring cursor-pointer focus-visible:ring-2 focus-visible:outline-none focus-visible:ring-inset",
        active && "bg-brand-tint hover:bg-brand-tint",
        rowClassName,
      )}
      data-state={row.getIsSelected() ? "selected" : undefined}
      data-vrow=""
      aria-selected={active ? true : undefined}
      // Satır tıklanabiliyorsa klavyeyle de açılır (Enter / Boşluk); içteki
      // düğme ve bağlantılar kendi odak sırasını korur.
      tabIndex={onRowClick ? 0 : undefined}
      onKeyDown={
        onRowClick
          ? (event) => {
              if (!isRowKeyActivation(event)) return;
              event.preventDefault();
              onRowClick(row.original);
            }
          : undefined
      }
      onClick={
        onRowClick
          ? (event) => {
              if (isRowClickIgnored(event)) return;
              onRowClick(row.original);
            }
          : undefined
      }
    >
      {row.getVisibleCells().map((cell) => (
        <TableCell
          key={cell.id}
          cell={cell}
          table={table}
          cellPad={cellPad}
          inlineEdit={inlineEdit}
          editingCell={editingCell}
          onEditingCellChange={onEditingCellChange}
          onCellEdit={onCellEdit}
          row={row}
        />
      ))}
    </TableRow>
  );
}

function SortableTableRow<TData>({ row, table, cellPad }: RowProps<TData>) {
  const {
    attributes,
    listeners,
    setNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id: row.id });

  // Lock visual movement to Y axis (belt + modifiers)
  const style = {
    transform: CSS.Transform.toString(
      transform ? { ...transform, x: 0 } : null,
    ),
    transition,
  };

  return (
    <TableRow
      ref={setNodeRef}
      style={style}
      className={cn(
        "border-border bg-background border-b transition-none last:border-0",
        isDragging
          ? "bg-muted/40 relative z-20 shadow-sm"
          : "hover:bg-muted/30",
      )}
      data-state={row.getIsSelected() ? "selected" : undefined}
    >
      <RowDragProvider value={{ attributes, listeners, isDragging }}>
        {row.getVisibleCells().map((cell) => (
          <TableCell
            key={cell.id}
            cell={cell}
            table={table}
            cellPad={cellPad}
            inlineEdit={false}
            row={row}
          />
        ))}
      </RowDragProvider>
    </TableRow>
  );
}

function TableCell<TData>({
  cell,
  table,
  cellPad,
  inlineEdit,
  editingCell,
  onEditingCellChange,
  onCellEdit,
  row,
}: {
  cell: Cell<TData, unknown>;
  table: Table<TData>;
  cellPad: string;
  inlineEdit?: boolean;
  editingCell?: EditingCell;
  onEditingCellChange?: (cell: EditingCell) => void;
  onCellEdit?: (payload: CellEditPayload<TData>) => void;
  row: Row<TData>;
}) {
  const meta = cell.column.columnDef.meta as DataTableColumnMeta | undefined;
  const pinned = cell.column.getIsPinned();
  const isEditing =
    editingCell?.rowId === row.id && editingCell?.columnId === cell.column.id;

  return (
    <UiTableCell
      className={cn(
        "align-middle",
        cellPad,
        meta?.align && alignClass[meta.align],
        cell.column.id === "actions" && "whitespace-nowrap",
        pinned === "left" && "bg-background sticky start-0 z-10",
        pinned === "right" && "bg-background sticky end-0 z-10",
        // Kolon sınıfı en sonda: sabit kolon zeminini de ezebilir.
        meta?.cellClassName,
      )}
      style={{
        left:
          pinned === "left" ? `${cell.column.getStart("left")}px` : undefined,
        right:
          pinned === "right" ? `${cell.column.getAfter("right")}px` : undefined,
      }}
    >
      <div
        className={cn(
          cell.column.id === "actions"
            ? "overflow-visible"
            : "min-w-0 overflow-hidden",
        )}
      >
        <EditableCell
          cell={cell}
          table={table}
          enabled={Boolean(inlineEdit)}
          editing={Boolean(isEditing)}
          onStartEdit={() =>
            onEditingCellChange?.({
              rowId: row.id,
              columnId: cell.column.id,
            })
          }
          onCancelEdit={() => onEditingCellChange?.(null)}
          onCommit={(value) => {
            onCellEdit?.({
              rowId: row.id,
              columnId: cell.column.id,
              value,
              row: row.original,
            });
            onEditingCellChange?.(null);
          }}
        >
          {flexRender(cell.column.columnDef.cell, cell.getContext())}
        </EditableCell>
      </div>
    </UiTableCell>
  );
}
