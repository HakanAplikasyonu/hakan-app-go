/**
 * Hesap kodu değişiklik önerisi (#1154): the panel's form, the request it
 * sends and the summary of a proposal's lines. Pure helpers; the panel is
 * account-change-panel.tsx.
 */
import type { components } from "@/generated/api";

import { ACCOUNT_CODE, PREVIEW_KINDS, type PreviewKind } from "./luca-preview";

export type AccountChange = components["schemas"]["JournalAccountChange"];
export type AccountChangeLine =
  components["schemas"]["JournalAccountChangeLine"];
export type AccountChangeInput =
  components["schemas"]["JournalAccountChangeInput"];

/** The address parameter that opens the panel on the Luca önizleme. */
export const PANEL_PARAM = "panel";
export const ACCOUNT_CHANGE_PANEL = "account-change";

/** Most lines one change holds (the server's limit). */
export const MAX_CHANGE_LINES = 2000;

/** Most rows the diff table draws at once. */
export const MAX_SHOWN_LINES = 300;

/** The panel's form. */
export interface AccountChangeForm {
  kind: PreviewKind | "";
  prefix: string;
  text: string;
  target: string;
}

export const EMPTY_FORM: AccountChangeForm = {
  kind: "",
  prefix: "",
  text: "",
  target: "",
};

/** Start of an account code ("770", "770.0"). */
const PREFIX = /^[0-9][0-9A-Za-z.]*$/;

export type FormProblem =
  "prefix_required" | "prefix_invalid" | "target_required" | "target_invalid";

/**
 * What is wrong with the form (null: it can be sent). The current code's
 * prefix is required, as on the server: without it a text that matches a
 * voucher would also take its cash, bank and VAT lines.
 */
export function formProblem(form: AccountChangeForm): FormProblem | null {
  const prefix = form.prefix.trim();
  if (!prefix) return "prefix_required";
  if (!PREFIX.test(prefix)) return "prefix_invalid";
  const target = form.target.trim();
  if (!target) return "target_required";
  if (!ACCOUNT_CODE.test(target)) return "target_invalid";
  return null;
}

/**
 * The proposal request of the form; empty optional filters are left out.
 * The text matches the line's description, or the voucher's description of
 * a line under the prefix.
 */
export function accountChangeInput(
  period: string,
  form: AccountChangeForm,
): AccountChangeInput {
  const input: AccountChangeInput = {
    period,
    account_prefix: form.prefix.trim(),
    target_account: form.target.trim(),
  };
  if (form.kind && PREVIEW_KINDS.includes(form.kind)) input.kind = form.kind;
  const text = form.text.trim();
  if (text) input.text = text;
  return input;
}

/** How many lines leave each code (most first), for the summary line. */
export function changeSummary(
  lines: AccountChangeLine[],
): { code: string; name: string; count: number }[] {
  const by = new Map<string, { code: string; name: string; count: number }>();
  for (const l of lines) {
    const row = by.get(l.before) ?? {
      code: l.before,
      name: l.before_name ?? "",
      count: 0,
    };
    row.count++;
    by.set(l.before, row);
  }
  return [...by.values()].sort(
    (a, b) => b.count - a.count || a.code.localeCompare(b.code),
  );
}

/** The change that "Geri al" undoes: the latest applied one. */
export function undoable(items: AccountChange[] | undefined) {
  return items?.find((c) => c.undoable) ?? null;
}

/** The address parameter that opens a stored proposal in the panel. */
export const CHANGE_PARAM = "change";

/** The panel's form filled from a proposal's filter (to see or change it). */
export function formFromChange(change: AccountChange): AccountChangeForm {
  const kind = change.filter.kind ?? "";
  return {
    kind: (PREVIEW_KINDS as readonly string[]).includes(kind)
      ? (kind as PreviewKind)
      : "",
    prefix: change.filter.account_prefix ?? "",
    text: change.filter.text ?? "",
    target: change.target_account,
  };
}

/** What a Co-pilot plan note says about an account change (#1154). */
export type CopilotChangeNote = {
  code: string;
  engagement_uuid?: string;
  period?: string;
  change_uuid?: string;
  question?: string;
  options?: string[];
  text?: string;
};

/**
 * The account change outcome of a plan: the recorded proposal, else the
 * question the user has to answer first (null when there is neither).
 */
export function accountChangeOutcome<N extends CopilotChangeNote>(
  notes: N[] | undefined,
): N | null {
  return (
    notes?.find((n) => n.code === "ACCOUNT_CHANGE_PROPOSED") ??
    notes?.find((n) => n.code === "ACCOUNT_CHANGE_QUESTION") ??
    null
  );
}

/** The assistant's own sentence of a plan ("" when none). */
export function assistantMessage(notes: CopilotChangeNote[] | undefined) {
  return notes?.find((n) => n.code === "ASSISTANT_MESSAGE")?.text?.trim() ?? "";
}

/**
 * The Luca önizleme address that opens a recorded proposal in the panel:
 * the taxpayer, its period, the panel and the proposal. null when the note
 * is not a proposal.
 */
export function accountChangeHref(
  previewPath: string,
  note: CopilotChangeNote,
  engagementParam: string,
): string | null {
  if (
    note.code !== "ACCOUNT_CHANGE_PROPOSED" ||
    !note.engagement_uuid ||
    !note.change_uuid
  )
    return null;
  const qs = new URLSearchParams();
  qs.set(engagementParam, note.engagement_uuid);
  if (note.period) qs.set("period", note.period);
  qs.set(PANEL_PARAM, ACCOUNT_CHANGE_PANEL);
  qs.set(CHANGE_PARAM, note.change_uuid);
  return `${previewPath}?${qs.toString()}`;
}

/**
 * The sentence with the user's pick from a question's options, so the
 * assistant reads the choice: "… (760.01 KIRTASİYE GİDERLERİ)".
 */
export function withChoice(sentence: string, option: string) {
  const s = sentence.trim();
  const o = option.trim();
  if (!o) return s;
  return s ? `${s} (${o})` : o;
}
