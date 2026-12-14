import { routes } from "@/config/routes";

/** Files the chat takes (camera photos included). */
export const ACCEPTED_EXTENSIONS = [
  ".jpg",
  ".jpeg",
  ".png",
  ".heic",
  ".heif",
  ".webp",
  ".pdf",
  ".xml",
  ".zip",
  ".xlsx",
  ".xls",
  ".csv",
  ".txt",
  ".sta",
  ".940",
  ".mt940",
] as const;

export const ACCEPT_ATTRIBUTE = ACCEPTED_EXTENSIONS.join(",");

/** The server takes up to 20 MB per file. */
export const MAX_FILE_BYTES = 20 * 1024 * 1024;

/** Uploads that run side by side. */
export const UPLOAD_CONCURRENCY = 3;

export type FileCheck = "ok" | "type" | "size" | "empty";

/** Whether a dropped file can go to the server (by name and size). */
export function checkFile(name: string, size: number): FileCheck {
  if (size <= 0) return "empty";
  if (size > MAX_FILE_BYTES) return "size";
  const lower = name.toLowerCase();
  return ACCEPTED_EXTENSIONS.some((ext) => lower.endsWith(ext)) ? "ok" : "type";
}

/**
 * Runs `worker` over the items with at most `limit` at a time, in order of
 * start; resolves when all are done (a failing item does not stop the
 * others: the worker reports its own errors).
 */
export async function runQueue<T>(
  items: readonly T[],
  limit: number,
  worker: (item: T, index: number) => Promise<void>,
): Promise<void> {
  let next = 0;
  const lanes = Array.from(
    { length: Math.max(1, Math.min(limit, items.length)) },
    async () => {
      while (next < items.length) {
        const i = next++;
        await worker(items[i] as T, i).catch(() => undefined);
      }
    },
  );
  await Promise.all(lanes);
}

export type SSEEvent = { event: string; data: string };

/**
 * Splits a server-sent event buffer into complete events; `rest` is the
 * unfinished tail to keep for the next chunk.
 */
export function parseSSE(buffer: string): { events: SSEEvent[]; rest: string } {
  const text = buffer.replace(/\r\n/g, "\n");
  const blocks = text.split("\n\n");
  const rest = blocks.pop() ?? "";
  const events: SSEEvent[] = [];
  for (const block of blocks) {
    let event = "message";
    const data: string[] = [];
    for (const line of block.split("\n")) {
      if (line.startsWith("event:")) event = line.slice(6).trim();
      else if (line.startsWith("data:")) data.push(line.slice(5).trimStart());
    }
    if (data.length) events.push({ event, data: data.join("\n") });
  }
  return { events, rest };
}

export type AsistanScreen =
  | "month"
  | "expenses"
  | "z_reports"
  | "bank"
  | "invoices"
  | "payroll"
  | "trial_balance"
  | "account_plan"
  | "documents"
  | "report"
  | "foreign_invoices"
  | "agent_documents";

export type LinkLike = {
  screen: AsistanScreen | string;
  engagement_uuid?: string | null;
  period?: string | null;
};

/** The office page a card link opens. */
export function linkHref(slug: string, link: LinkLike): string {
  const eng = link.engagement_uuid ?? "";
  const period = link.period || undefined;
  if (!eng) {
    if (link.screen === "account_plan") return routes.tenant.accountPlan(slug);
    return routes.tenant.agents(slug);
  }
  const t = routes.tenant;
  const withPeriod = (href: string) =>
    period ? `${href}?period=${encodeURIComponent(period)}` : href;
  switch (link.screen) {
    case "month":
      return t.engagementMonth(slug, eng, { period });
    case "expenses":
      return withPeriod(t.engagementExpenses(slug, eng));
    case "z_reports":
      return withPeriod(t.engagementZReports(slug, eng));
    case "bank":
      return withPeriod(t.engagementBank(slug, eng));
    case "invoices":
      return withPeriod(t.engagementInvoices(slug, eng));
    case "payroll":
      return withPeriod(t.engagementPayroll(slug, eng));
    case "trial_balance":
      return withPeriod(t.engagementTrialBalance(slug, eng));
    case "documents":
      return t.engagementDocuments(slug, eng);
    case "report":
      return withPeriod(t.engagementReport(slug, eng));
    case "foreign_invoices":
      return withPeriod(t.engagementForeignInvoices(slug, eng));
    case "account_plan":
      return t.accountPlan(slug);
    case "agent_documents":
      return t.agents(slug);
  }
  return t.engagementMonth(slug, eng, { period });
}

const ENGAGEMENT_PATH = /\/engagements\/([0-9a-f-]{36})(?:\/|$)/i;

/** The engagement whose page is open (the chat's default taxpayer). */
export function engagementFromPath(pathname: string): string | undefined {
  return ENGAGEMENT_PATH.exec(pathname)?.[1];
}

/** A client id for one drop (groups its cards and the summary line). */
export function newBatchId(now: number = Date.now()): string {
  return `b${now.toString(36)}${Math.random().toString(36).slice(2, 8)}`;
}

const MONTHS = [
  "Ocak",
  "Şubat",
  "Mart",
  "Nisan",
  "Mayıs",
  "Haziran",
  "Temmuz",
  "Ağustos",
  "Eylül",
  "Ekim",
  "Kasım",
  "Aralık",
];

/** "2026-10" → "Ekim 2026". */
export function monthLabel(period: string | undefined | null): string {
  if (!period || !/^\d{4}-\d{2}$/.test(period)) return period ?? "";
  const m = Number(period.slice(5));
  return `${MONTHS[m - 1] ?? ""} ${period.slice(0, 4)}`.trim();
}

/** Short form of a title for the context chip ("Atlas Gıda Ticaret A.Ş." → "Atlas Gıda"). */
export function shortTitle(title: string): string {
  const drop = new Set([
    "ticaret",
    "tic",
    "sanayi",
    "san",
    "ve",
    "a.ş",
    "aş",
    "ltd",
    "şti",
    "limited",
    "şirketi",
    "anonim",
  ]);
  const words = title
    .split(/\s+/)
    .filter(
      (w) => w && !drop.has(w.toLocaleLowerCase("tr").replace(/[.,]+$/, "")),
    );
  return (words.length ? words : [title]).slice(0, 3).join(" ");
}
