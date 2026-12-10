/** Server page size cap of /copilot/workflow (handler: 1..200). */
export const WORKFLOW_PAGE_LIMIT = 200;
/** Upper bound of pages one list load asks for (bounded: 25 x 200 rows). */
export const WORKFLOW_MAX_PAGES = 25;

/**
 * Offsets of the pages after the first one, following the server's total
 * (bounded by maxPages pages in all).
 */
export function remainingOffsets(
  total: number,
  limit: number,
  maxPages = WORKFLOW_MAX_PAGES,
): number[] {
  if (limit <= 0) return [];
  const pages = Math.min(Math.ceil(Math.max(0, total) / limit), maxPages);
  const out: number[] = [];
  for (let p = 1; p < pages; p++) out.push(p * limit);
  return out;
}
