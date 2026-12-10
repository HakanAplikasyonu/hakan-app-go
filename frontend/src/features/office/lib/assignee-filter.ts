/**
 * "Sorumlu" süzgeci (denetim 49): mükellefe atanmış ofis üyesine göre.
 * Değer adreste durur (`?assignee=`): boş = hepsi, `me` = bana atanmış,
 * `none` = kimseye atanmamış, ya da üyenin uuid'si. Dönem tablosu ve beyan
 * takvimi aynı işlevleri kullanır.
 */

export const ASSIGNEE_PARAM = "assignee";

export type AssigneeFilter = "all" | "me" | "none" | (string & {});

export type AssigneeRef = { user_uuid: string; name: string };

const UUID_RE =
  /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** Adresteki değer; tanınmayan değer "hepsi" sayılır. */
export function parseAssigneeFilter(
  value: string | null | undefined,
): AssigneeFilter {
  const v = (value ?? "").trim();
  if (v === "me" || v === "none") return v;
  if (UUID_RE.test(v)) return v.toLowerCase();
  return "all";
}

/** Satırın sorumluları süzgece uyuyor mu; `self` oturumdaki kullanıcı. */
export function matchesAssignee(
  assignees: readonly AssigneeRef[] | null | undefined,
  filter: AssigneeFilter,
  self: string | null | undefined,
): boolean {
  const list = assignees ?? [];
  switch (filter) {
    case "all":
      return true;
    case "none":
      return list.length === 0;
    case "me":
      return !!self && list.some((a) => a.user_uuid === self);
    default:
      return list.some((a) => a.user_uuid.toLowerCase() === filter);
  }
}

/** Satırlarda geçen üyeler, ada göre (Türkçe sıra), her biri bir kez. */
export function assigneeOptions(
  rows: readonly { assignees?: readonly AssigneeRef[] | null }[],
): AssigneeRef[] {
  const by = new Map<string, AssigneeRef>();
  for (const r of rows)
    for (const a of r.assignees ?? [])
      if (!by.has(a.user_uuid)) by.set(a.user_uuid, a);
  return [...by.values()].sort((a, b) => a.name.localeCompare(b.name, "tr"));
}

/** Bir satırın sorumlularının adları (Excel ve ekran için). */
export function assigneeNames(
  assignees: readonly AssigneeRef[] | null | undefined,
): string {
  return (assignees ?? []).map((a) => a.name).join(", ");
}
