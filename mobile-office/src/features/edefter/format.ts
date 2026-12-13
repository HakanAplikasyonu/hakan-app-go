/** e-Defter uyarısı (#1167, mobil): saf yardımcılar, node --test ile sınanır. */
import { periodLabel } from '../warnings/format.ts';

/** Panodaki satırın alt metni; uyarı yoksa null. */
export function warningSummary(d: { incomplete: number; overdue: number } | undefined): string | null {
  if (!d || (!d.incomplete && !d.overdue)) return null;
  const parts: string[] = [];
  if (d.overdue) parts.push(`${d.overdue} mükellefin süresi geçti`);
  if (d.incomplete > d.overdue || !d.overdue) parts.push(`${d.incomplete} mükellef eksik`);
  return parts.join(' · ');
}

/** "14.04.2026". */
export function dayLabel(date: string | null): string | null {
  if (!date) return null;
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(date);
  return m ? `${m[3]}.${m[2]}.${m[1]}` : date;
}

type Row = { incomplete: number; overdue: number; next_due: string | null; next_due_period: string | null };

/** Satır alt metni: "2 dönem süresi geçti · 1 dönem eksik · Son gün 14.04.2026 (Mart 2026)". */
export function rowSubtitle(r: Row): string {
  const parts: string[] = [];
  if (r.overdue) parts.push(`${r.overdue} dönemin süresi geçti`);
  const missing = r.incomplete - r.overdue;
  if (missing > 0) parts.push(`${missing} dönem eksik`);
  const due = dayLabel(r.next_due);
  if (due) parts.push(`Son gün ${due}${r.next_due_period ? ` (${periodLabel(r.next_due_period)})` : ''}`);
  return parts.join(' · ');
}

export function rowTone(r: Pick<Row, 'overdue'>): 'danger' | 'warning' {
  return r.overdue ? 'danger' : 'warning';
}

export function rowChip(r: Pick<Row, 'overdue'>): string {
  return r.overdue ? 'Süresi geçti' : 'Eksik';
}
