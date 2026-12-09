"use client";

import {
  directoryFromRows,
  type EngagementDirectory,
} from "../lib/period-matrix";
import type { PeriodMatrix } from "../services/periods.service";

import { useOfficeMatrix } from "./use-office-data";

export type { EngagementEntry } from "../lib/period-matrix";

const EMPTY: EngagementDirectory = { entries: new Map(), list: [] };

// Modül düzeyinde: select kimliği sabit kalır, sonuç önbellekten paylaşılır.
const selectDirectory = (m: PeriodMatrix) => directoryFromRows(m.items);

/**
 * Engagement → mükellef lookup for office screens. Office-wide lists
 * (suggestions, warnings) name only the engagement; the period matrix is the
 * office-wide list that carries the taxpayer title. The directory is a
 * selection of the one shared office matrix (`useOfficeMatrix`), so it costs
 * no request of its own.
 */
export function useEngagementDirectory(enabled = true) {
  const query = useOfficeMatrix(selectDirectory, enabled);
  const data = query.data ?? EMPTY;
  return { ...query, entries: data.entries, list: data.list };
}
