import type {
  ColumnDef,
  ColumnFiltersState,
  ColumnOrderState,
  ColumnPinningState,
  ColumnSizingState,
  OnChangeFn,
  PaginationState,
  RowSelectionState,
  SortingState,
  Table,
  VisibilityState,
} from "@tanstack/react-table";
import type { ReactNode } from "react";

import type { DataTableBulkAction } from "@/components/tables/bulk-actions";

/** Density affects row/cell padding */
export type TableDensity = "compact" | "comfortable" | "spacious";

/** Primary presentation mode */
export type TableViewMode = "table" | "grid";

/** Column horizontal alignment */
export type ColumnAlign = "start" | "center" | "end";

/** Column filter UI kinds */
export type ColumnFilterVariant =
  | "text"
  | "select"
  | "multi-select"
  | "faceted"
  | "number-range"
  | "boolean"
  | "date-range";

/** Inline cell editor kinds (double-click) */
export type ColumnEditVariant = "text" | "number" | "select" | "boolean";

export type DataTableColumnMeta = {
  /** i18n key for header label — preferred over raw header string */
  labelKey?: string;
  /** Fallback label if labelKey missing */
  label?: string;
  /** Show per-column filter UI */
  filterVariant?: ColumnFilterVariant;
  /** Options for select / multi-select filters */
  filterOptions?: { label: string; labelKey?: string; value: string }[];
  /** Enable double-click inline editing with this editor */
  editVariant?: ColumnEditVariant;
  /** Options for select edit editor */
  editOptions?: { label: string; value: string }[];
  /** Hide from column visibility menu */
  enableHiding?: boolean;
  /** Default hidden */
  defaultHidden?: boolean;
  /** Grid card emphasis */
  gridPrimary?: boolean;
  /** Grid card secondary line */
  gridSecondary?: boolean;
  /** Class overrides */
  headerClassName?: string;
  cellClassName?: string;
  /** Yatay hizalama (tutar/sayı kolonları için "end"). Başlık + hücre + alt toplam. */
  align?: ColumnAlign;
  /** Başlık görsel olarak gizli, yalnızca ekran okuyucuya okunur. */
  srOnlyHeader?: boolean;
  /** Mobil/ızgara kartında bu kolonu gösterme. */
  cardHidden?: boolean;
  /**
   * Başlıkta standart sıralama menüsü yerine kolonun kendi `header`
   * çizimi (ör. dönem seçen düğme). Kart görünümünde etiket yine `label`.
   */
  customHeader?: boolean;
};

declare module "@tanstack/react-table" {
  // eslint-disable-next-line @typescript-eslint/no-unused-vars
  interface ColumnMeta<TData, TValue> {
    labelKey?: string;
    label?: string;
    filterVariant?: ColumnFilterVariant;
    filterOptions?: { label: string; labelKey?: string; value: string }[];
    editVariant?: ColumnEditVariant;
    editOptions?: { label: string; value: string }[];
    enableHiding?: boolean;
    defaultHidden?: boolean;
    gridPrimary?: boolean;
    gridSecondary?: boolean;
    headerClassName?: string;
    cellClassName?: string;
    align?: ColumnAlign;
    srOnlyHeader?: boolean;
    cardHidden?: boolean;
    customHeader?: boolean;
  }
}

export type DataTableState = {
  sorting: SortingState;
  columnFilters: ColumnFiltersState;
  globalFilter: string;
  columnVisibility: VisibilityState;
  columnOrder: ColumnOrderState;
  columnPinning: ColumnPinningState;
  columnSizing: ColumnSizingState;
  rowSelection: RowSelectionState;
  pagination: PaginationState;
  density: TableDensity;
  viewMode: TableViewMode;
};

export type DataTableControlledState = Partial<{
  sorting: SortingState;
  onSortingChange: OnChangeFn<SortingState>;
  columnFilters: ColumnFiltersState;
  onColumnFiltersChange: OnChangeFn<ColumnFiltersState>;
  globalFilter: string;
  onGlobalFilterChange: OnChangeFn<string>;
  columnVisibility: VisibilityState;
  onColumnVisibilityChange: OnChangeFn<VisibilityState>;
  columnOrder: ColumnOrderState;
  onColumnOrderChange: OnChangeFn<ColumnOrderState>;
  columnPinning: ColumnPinningState;
  onColumnPinningChange: OnChangeFn<ColumnPinningState>;
  columnSizing: ColumnSizingState;
  onColumnSizingChange: OnChangeFn<ColumnSizingState>;
  rowSelection: RowSelectionState;
  onRowSelectionChange: OnChangeFn<RowSelectionState>;
  pagination: PaginationState;
  onPaginationChange: OnChangeFn<PaginationState>;
  density: TableDensity;
  onDensityChange: (density: TableDensity) => void;
  viewMode: TableViewMode;
  onViewModeChange: (mode: TableViewMode) => void;
}>;

export type DataTableFeatures = {
  sorting?: boolean;
  multiSort?: boolean;
  globalFilter?: boolean;
  columnFilters?: boolean;
  columnVisibility?: boolean;
  columnOrdering?: boolean;
  columnPinning?: boolean;
  columnResizing?: boolean;
  rowSelection?: boolean;
  pagination?: boolean;
  density?: boolean;
  viewMode?: boolean;
  /**
   * Below the md breakpoint, force card layout regardless of viewMode.
   * Default: true
   */
  mobileAutoCards?: boolean;
  /**
   * Opt-in row drag-and-drop reorder (table/list view only).
   * Shows a toolbar toggle; default off. Requires `onRowReorder`.
   * Default: false
   */
  rowReorder?: boolean;
  /**
   * Opt-in double-click inline cell editing for columns with `editVariant`.
   * Default: false
   */
  inlineEdit?: boolean;
  /**
   * Toolbar faceted filters for columns with `filterVariant: "faceted"`.
   * Default: true
   */
  facetedFilters?: boolean;
  /**
   * Araç çubuğu (arama, kolonlar, sıklık, sıfırla). Kapalıyken yalnızca
   * `toolbar` slotu ve seçim varsa toplu işlemler çizilir. Gömülü küçük
   * tablolar (fatura kalemleri) için kapatın. Default: true
   */
  toolbar?: boolean;
  /**
   * Başlık satırı dikey kaydırmada yapışık kalır. Tablo kabı `maxHeight`
   * ile sınırlanırsa kap içinde, aksi halde sayfa kaydırmasında çalışır.
   * Default: false
   */
  stickyHeader?: boolean;
  /** Persist table UI state to localStorage under this key */
  persistKey?: string;
};

export type DataTableManual = {
  sorting?: boolean;
  filtering?: boolean;
  pagination?: boolean;
};

export type DataTableProps<TData> = {
  columns: ColumnDef<TData, unknown>[];
  data: TData[];
  getRowId?: (originalRow: TData, index: number) => string;

  isLoading?: boolean;
  emptyTitle?: string;
  emptyDescription?: string;

  features?: DataTableFeatures;
  manual?: DataTableManual;
  state?: DataTableControlledState;
  initialState?: Partial<DataTableState>;

  pageCount?: number;
  pageSizeOptions?: number[];

  toolbar?: ReactNode | ((table: Table<TData>) => ReactNode);
  /**
   * Bulk actions for selected rows.
   * - 1 action → labeled "Bulk" button
   * - 2+ actions → icon dropdown
   * - function may return actions[] or a custom ReactNode
   */
  bulkActions?:
    | DataTableBulkAction<TData>[]
    | ((
        selected: TData[],
        table: Table<TData>,
      ) => DataTableBulkAction<TData>[] | ReactNode);
  rowActions?: (row: TData, table: Table<TData>) => ReactNode;
  /** Custom card renderer for grid view */
  renderGridItem?: (row: TData, table: Table<TData>) => ReactNode;

  /**
   * Called after a successful DnD reorder with the full reordered dataset.
   * Parent should update `data` (controlled).
   */
  onRowReorder?: (rows: TData[]) => void;

  /**
   * Called when an inline cell edit is committed.
   * Parent should update `data` (controlled).
   */
  onCellEdit?: (payload: {
    rowId: string;
    columnId: string;
    value: unknown;
    row: TData;
  }) => void;

  onExportReady?: (rows: TData[], table: Table<TData>) => void;
  /**
   * Called when a data row / card is clicked, excluding interactive controls
   * (checkboxes, action buttons, links, inline editors).
   */
  onRowClick?: (row: TData) => void;
  /**
   * Etkin satır (ör. çekmecede açık olan kayıt): vurgulanır ve
   * `aria-selected` taşır.
   */
  isRowActive?: (row: TData) => boolean;
  /** Satıra ek sınıf (ör. uyarılı satır). */
  getRowClassName?: (row: TData) => string | undefined;
  /**
   * Sunucu sayfalamasında toplam kayıt sayısı. Verilirse `pageCount`
   * bundan hesaplanır ve sayfalama "x–y / toplam" doğru gösterir.
   */
  rowCount?: number;
  /**
   * Toplamı bilinmeyen sunucu sayfalaması (API `total` dönmüyorsa):
   * sayfalama "x–y" ve sonraki sayfa var mı bilgisiyle çalışır.
   */
  hasNextPage?: boolean;
  /** Tablo kabının kenarlığı. Panel içine gömülü tablolarda false. Default: true */
  bordered?: boolean;
  /** Tablo kabının en yüksek boyu (stickyHeader ile kap içi kaydırma). */
  maxHeight?: number | string;
  /**
   * Uzun listede yalnız görünen satırlar çizilir (sanal satırlar). `maxHeight`
   * ile birlikte çalışır; satır sayısı `threshold`u (varsayılan 80) aşmazsa
   * bütün satırlar çizilir. `rowHeight` ilk tahmin, gerçek boy ölçülür.
   * Only the rows in view are rendered for long lists (needs `maxHeight`).
   */
  virtualRows?: { rowHeight: number; threshold?: number };
  /** Erişilebilir tablo başlığı (görünmez caption). */
  caption?: string;
  className?: string;
};

export type UseDataTableOptions<TData> = Pick<
  DataTableProps<TData>,
  | "columns"
  | "data"
  | "getRowId"
  | "features"
  | "manual"
  | "state"
  | "initialState"
  | "pageCount"
  | "rowCount"
>;
