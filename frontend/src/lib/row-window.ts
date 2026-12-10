/**
 * Row windowing (virtualization) maths, shared by the Luca sheet, the Luca
 * preview grid and DataTable's `virtualRows`. Rows have one (measured or
 * fixed) height; only the rows in view plus an overscan are rendered, the
 * rest is replaced by two spacers.
 */

/** Rows to render for a scroll position (fixed row height), with overscan. */
export function visibleRange(
  scrollTop: number,
  viewport: number,
  rowHeight: number,
  count: number,
  overscan = 10,
): { start: number; end: number } {
  if (count <= 0 || rowHeight <= 0) return { start: 0, end: 0 };
  const first = Math.floor(Math.max(0, scrollTop) / rowHeight);
  const shown = Math.ceil(Math.max(0, viewport) / rowHeight);
  return {
    start: Math.min(count, Math.max(0, first - overscan)),
    end: Math.min(count, first + shown + overscan),
  };
}

export type RowWindow = {
  start: number;
  end: number;
  /** Height of the spacer above the first rendered row (px). */
  padTop: number;
  /** Height of the spacer below the last rendered row (px). */
  padBottom: number;
};

/** visibleRange plus the spacer heights; `enabled: false` renders all rows. */
export function rowWindow(
  scrollTop: number,
  viewport: number,
  rowHeight: number,
  count: number,
  {
    overscan = 10,
    enabled = true,
  }: { overscan?: number; enabled?: boolean } = {},
): RowWindow {
  if (!enabled) return { start: 0, end: count, padTop: 0, padBottom: 0 };
  const { start, end } = visibleRange(
    scrollTop,
    viewport,
    rowHeight,
    count,
    overscan,
  );
  return {
    start,
    end,
    padTop: start * rowHeight,
    padBottom: Math.max(0, count - end) * rowHeight,
  };
}
