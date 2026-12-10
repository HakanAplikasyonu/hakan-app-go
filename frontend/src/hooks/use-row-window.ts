"use client";

import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type RefObject,
  type UIEvent,
} from "react";

import { rowWindow, type RowWindow } from "@/lib/row-window";

type Options = {
  count: number;
  /** Row height in px (fixed, or measured by the caller). */
  rowHeight: number;
  /** Space inside the scroller taken by sticky headers (px). */
  headerHeight?: number;
  overscan?: number;
  /** False renders every row (small lists, reorder mode, …). */
  enabled?: boolean;
  /** Viewport height before the scroller is measured. */
  initialViewport?: number;
};

export type RowWindowState<T extends HTMLElement> = RowWindow & {
  /** Imperative access to the scroller (focus, scrollTop). */
  ref: RefObject<T | null>;
  /** Attach to the scroller: `ref={setRef}`. */
  setRef: (node: T | null) => void;
  onScroll: (event: UIEvent<T>) => void;
  scrollTop: number;
  /** Visible height for rows (scroller height minus headers). */
  viewport: number;
};

/**
 * Renders only the rows of a scroll box that are in view (no library):
 * tracks the scroller's scrollTop and height and returns the row window plus
 * spacer heights. The scroller may mount later than the hook (callback ref).
 */
export function useRowWindow<T extends HTMLElement = HTMLDivElement>({
  count,
  rowHeight,
  headerHeight = 0,
  overscan = 10,
  enabled = true,
  initialViewport = 560,
}: Options): RowWindowState<T> {
  const ref = useRef<T | null>(null);
  const [node, setNode] = useState<T | null>(null);
  const [scrollTop, setScrollTop] = useState(0);
  const [height, setHeight] = useState<number | null>(null);

  const setRef = useCallback((el: T | null) => {
    ref.current = el;
    setNode(el);
  }, []);

  useEffect(() => {
    if (!node) return;
    const measure = () => setHeight(node.clientHeight);
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(node);
    return () => ro.disconnect();
  }, [node]);

  const onScroll = useCallback(
    (event: UIEvent<T>) => setScrollTop(event.currentTarget.scrollTop),
    [],
  );

  const viewport =
    height === null ? initialViewport : Math.max(0, height - headerHeight);
  const win = rowWindow(scrollTop, viewport, rowHeight, count, {
    overscan,
    enabled,
  });
  return { ...win, ref, setRef, onScroll, scrollTop, viewport };
}
