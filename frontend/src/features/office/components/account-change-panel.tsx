"use client";

import { useMutation } from "@tanstack/react-query";
import { ArrowRight, Info, Loader2, Sparkles, Undo2 } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { SelectField } from "@/components/ui/select-field";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { permissions } from "@/config/permissions";
import { copilotService } from "@/features/copilot/services/copilot.service";
import type { CopilotNote } from "@/features/copilot/services/copilot.service";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { ApiError } from "@/lib/api";
import { useLocale } from "@/providers/locale-provider";

import { useAccountChanges } from "../hooks/use-journals";
import {
  accountChangeInput,
  accountChangeOutcome,
  assistantMessage,
  changeSummary,
  EMPTY_FORM,
  formFromChange,
  formProblem,
  MAX_SHOWN_LINES,
  undoable,
  withChoice,
  type AccountChange,
  type AccountChangeForm,
} from "../lib/account-change";
import { formatAmount } from "../lib/decimal";
import { journalErrorText } from "../lib/journal-error";
import { dateText, PREVIEW_KINDS, type PreviewKind } from "../lib/luca-preview";

const P = "office.account_change";

/**
 * Toplu hesap değişikliği (#1154): the user fills a filter and the new code,
 * sees every line that would change (before → after), approves, and can
 * undo the latest applied change. Nothing changes before the approval;
 * only draft vouchers change and nothing goes to Luca.
 *
 * Dilim 2: the user may type a sentence instead; the Co-pilot fills the
 * filter and records a proposal (or asks back). initialChange opens a
 * proposal the Co-pilot command bar recorded. Approving and undoing stay
 * the same buttons.
 */
export function AccountChangePanel({
  slug,
  engagement,
  period,
  initialChange,
  onClose,
}: {
  slug: string;
  engagement: string;
  period: string;
  initialChange?: string | null;
  onClose: () => void;
}) {
  const { t, locale } = useLocale();
  const { permissions: perms } = useTenant();
  const { list, propose, apply, undo, load, refresh } = useAccountChanges(
    slug,
    engagement,
    period,
  );
  const [form, setForm] = useState<AccountChangeForm>(EMPTY_FORM);
  const [tried, setTried] = useState(false);
  const [change, setChange] = useState<AccountChange | null>(null);
  const [sentence, setSentence] = useState("");
  const [question, setQuestion] = useState<CopilotNote | null>(null);
  const [reply, setReply] = useState("");
  const ask = useMutation({
    mutationFn: (text: string) =>
      copilotService.createPlan(slug, text, period, engagement),
  });
  // The plan route needs engagement write; the panel itself journal write.
  const canAsk = perms.includes(permissions.tenant.engagements.write);
  const problem = formProblem(form);
  const last = undoable(list.data?.items);
  const busy =
    propose.isPending ||
    apply.isPending ||
    undo.isPending ||
    ask.isPending ||
    load.isPending;

  const show = (v: AccountChange) => {
    setChange(v);
    setForm(formFromChange(v));
  };

  // A proposal recorded from the command bar opens once, as it was stored.
  const opened = useRef<string | null>(null);
  useEffect(() => {
    if (!initialChange || opened.current === initialChange) return;
    opened.current = initialChange;
    load.mutate(initialChange, {
      onSuccess: show,
      onError: (err) =>
        toast.error(journalErrorText(t, err, t(`${P}.error_load`))),
    });
    // Only when the address names another proposal.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [initialChange]);

  const onAsk = (text: string) => {
    const value = text.trim();
    if (!value) return;
    setQuestion(null);
    setReply("");
    ask.mutate(value, {
      onSuccess: (plan) => {
        setReply(assistantMessage(plan.notes));
        const out = accountChangeOutcome(plan.notes);
        if (out?.code === "ACCOUNT_CHANGE_QUESTION") {
          setQuestion(out);
          return;
        }
        if (!out?.change_uuid) return;
        if (out.engagement_uuid && out.engagement_uuid !== engagement) {
          toast.error(t(`${P}.ask_other_taxpayer`));
          return;
        }
        refresh();
        load.mutate(out.change_uuid, {
          onSuccess: show,
          onError: (err) =>
            toast.error(journalErrorText(t, err, t(`${P}.error_load`))),
        });
      },
      onError: (err) =>
        toast.error(
          err instanceof ApiError && err.status === 503
            ? t(`${P}.ask_unavailable`)
            : err instanceof ApiError && err.code === "NOT_UNDERSTOOD"
              ? t(`${P}.ask_not_understood`)
              : t(`${P}.ask_error`),
        ),
    });
  };

  const set = (patch: Partial<AccountChangeForm>) => {
    setForm((f) => ({ ...f, ...patch }));
    setChange(null);
  };

  const onPreview = () => {
    setTried(true);
    if (problem) return;
    propose.mutate(accountChangeInput(period, form), {
      onSuccess: setChange,
      onError: (err) =>
        toast.error(journalErrorText(t, err, t(`${P}.error_propose`))),
    });
  };
  const onApply = () => {
    if (!change) return;
    apply.mutate(change.uuid, {
      onSuccess: (v) => {
        setChange(v);
        toast.success(t(`${P}.applied`, { count: v.applied_count }));
      },
      onError: (err) =>
        toast.error(journalErrorText(t, err, t(`${P}.error_apply`))),
    });
  };
  const onUndo = (id: string) => {
    undo.mutate(id, {
      onSuccess: (v) => {
        if (change?.uuid === v.uuid) setChange(v);
        toast.success(t(`${P}.undone`, { count: v.undone_count }));
      },
      onError: (err) =>
        toast.error(journalErrorText(t, err, t(`${P}.error_undo`))),
    });
  };

  const lines = change?.lines ?? [];
  const summary = changeSummary(lines);
  const problemText =
    tried && problem ? t(`${P}.problem_${problem}`) : undefined;

  return (
    <Dialog open onOpenChange={(open) => (open ? null : onClose())}>
      <DialogContent
        className="max-h-[90vh] overflow-y-auto sm:max-w-5xl"
        data-testid="account-change-panel"
      >
        <DialogHeader>
          <DialogTitle>{t(`${P}.title`)}</DialogTitle>
          <DialogDescription>
            {t(`${P}.description`, { period })}
          </DialogDescription>
        </DialogHeader>

        {canAsk ? (
          <form
            className="space-y-1.5"
            onSubmit={(e) => {
              e.preventDefault();
              onAsk(sentence);
            }}
          >
            <Label htmlFor="ac-sentence">{t(`${P}.ask_label`)}</Label>
            <div className="flex gap-2">
              <Input
                id="ac-sentence"
                value={sentence}
                maxLength={500}
                autoComplete="off"
                placeholder={t(`${P}.ask_placeholder`)}
                onChange={(e) => setSentence(e.target.value)}
                data-testid="account-change-sentence"
              />
              <Button
                type="submit"
                variant="outline"
                disabled={busy || !sentence.trim()}
                data-testid="account-change-ask"
              >
                {ask.isPending ? (
                  <Loader2 className="size-4 animate-spin" aria-hidden />
                ) : (
                  <Sparkles className="size-4" aria-hidden />
                )}
                {t(`${P}.ask_submit`)}
              </Button>
            </div>
            <p className="text-muted-foreground text-xs">
              {t(`${P}.ask_hint`)}
            </p>
            {question ? (
              <div
                className="bg-surface-2 space-y-1.5 rounded-md border p-3 text-sm"
                role="status"
                data-testid="account-change-question"
              >
                <p>{t(`office.copilot.question.${question.question}`)}</p>
                {reply ? (
                  <p className="text-muted-foreground text-xs">{reply}</p>
                ) : null}
                {question.options?.length ? (
                  <div className="flex flex-wrap gap-1.5">
                    {question.options.map((o) => (
                      <Button
                        key={o}
                        type="button"
                        size="sm"
                        variant="outline"
                        className="h-auto px-2 py-1 font-mono text-xs"
                        disabled={busy}
                        onClick={() => {
                          const next = withChoice(sentence, o);
                          setSentence(next);
                          onAsk(next);
                        }}
                      >
                        {o}
                      </Button>
                    ))}
                  </div>
                ) : null}
              </div>
            ) : null}
          </form>
        ) : null}

        <form
          noValidate
          className="grid gap-3 sm:grid-cols-4"
          onSubmit={(e) => {
            e.preventDefault();
            onPreview();
          }}
        >
          <div className="space-y-1.5">
            <Label htmlFor="ac-kind">{t(`${P}.kind`)}</Label>
            <SelectField
              id="ac-kind"
              className="w-full"
              value={form.kind}
              onValueChange={(v) => set({ kind: v as PreviewKind | "" })}
              options={[
                { value: "", label: t(`${P}.kind_all`) },
                ...PREVIEW_KINDS.map((k) => ({
                  value: k,
                  label: t(`office.luca_preview.kind.${k}`),
                })),
              ]}
              data-testid="account-change-kind"
            />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="ac-prefix">
              {t(`${P}.prefix`)}
              <span aria-hidden className="text-destructive">
                *
              </span>
            </Label>
            <Input
              id="ac-prefix"
              className="font-mono"
              placeholder="770"
              value={form.prefix}
              maxLength={64}
              required
              aria-describedby="ac-prefix-hint"
              aria-invalid={tried && problem?.startsWith("prefix_")}
              onChange={(e) => set({ prefix: e.target.value })}
              data-testid="account-change-prefix"
            />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="ac-text">{t(`${P}.text`)}</Label>
            <Input
              id="ac-text"
              value={form.text}
              maxLength={100}
              placeholder={t(`${P}.text_placeholder`)}
              onChange={(e) => set({ text: e.target.value })}
              data-testid="account-change-text"
            />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="ac-target">{t(`${P}.target`)}</Label>
            <Input
              id="ac-target"
              className="font-mono"
              placeholder="770.01"
              value={form.target}
              maxLength={64}
              aria-invalid={tried && problem?.startsWith("target_")}
              onChange={(e) => set({ target: e.target.value })}
              data-testid="account-change-target"
            />
          </div>
          <p
            id="ac-prefix-hint"
            className="text-muted-foreground flex gap-1.5 text-xs sm:col-span-4"
          >
            <Info className="mt-0.5 size-3.5 shrink-0" aria-hidden />
            {t(`${P}.prefix_hint`)}
          </p>
          <div className="flex flex-wrap items-center gap-3 sm:col-span-4">
            <Button
              type="submit"
              variant={change ? "outline" : "default"}
              disabled={busy}
              data-testid="account-change-preview"
            >
              {propose.isPending ? (
                <Loader2 className="size-4 animate-spin" aria-hidden />
              ) : null}
              {t(`${P}.preview`)}
            </Button>
            {problemText ? (
              <p className="text-destructive text-xs" role="alert">
                {problemText}
              </p>
            ) : null}
          </div>
        </form>

        {change ? (
          <div className="space-y-3" data-testid="account-change-result">
            <p
              className="text-sm font-medium"
              data-testid="account-change-summary"
            >
              {t(`${P}.summary_${change.status}`, {
                count:
                  change.status === "proposed"
                    ? change.line_count
                    : change.status === "applied"
                      ? change.applied_count
                      : change.undone_count,
                target: change.target_account,
                name: change.target_name ?? "",
              })}
            </p>
            {change.request?.sentence ? (
              <p
                className="text-muted-foreground flex gap-1.5 text-xs"
                data-testid="account-change-request"
              >
                <Sparkles className="mt-0.5 size-3.5 shrink-0" aria-hidden />
                {t(`${P}.request`, { sentence: change.request.sentence })}
              </p>
            ) : null}
            {summary.length > 0 ? (
              <p className="text-muted-foreground text-xs">
                {summary
                  .map((s) =>
                    t(`${P}.from_code`, {
                      code: s.code,
                      name: s.name,
                      count: s.count,
                    }),
                  )
                  .join(" · ")}
              </p>
            ) : null}
            {change.skipped_count > 0 ? (
              <p className="text-muted-foreground text-xs">
                {t(`${P}.skipped`, { count: change.skipped_count })}
              </p>
            ) : null}
            {change.warnings.includes("plan_missing") ? (
              <p className="text-status-warning flex gap-1.5 text-xs">
                <Info className="mt-0.5 size-3.5 shrink-0" aria-hidden />
                {t(`${P}.plan_missing`)}
              </p>
            ) : null}
            <div className="max-h-[45vh] overflow-auto rounded-md border">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t(`${P}.col_entry`)}</TableHead>
                    <TableHead>{t(`${P}.col_date`)}</TableHead>
                    <TableHead>{t(`${P}.col_kind`)}</TableHead>
                    <TableHead>{t(`${P}.col_description`)}</TableHead>
                    <TableHead className="text-right">
                      {t(`${P}.col_debit`)}
                    </TableHead>
                    <TableHead className="text-right">
                      {t(`${P}.col_credit`)}
                    </TableHead>
                    <TableHead>{t(`${P}.col_change`)}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {lines.slice(0, MAX_SHOWN_LINES).map((l) => (
                    <TableRow
                      key={`${l.draft_uuid}-${l.line_no}`}
                      data-testid="account-change-row"
                      className={
                        change.status !== "proposed" && !l.applied
                          ? "opacity-50"
                          : undefined
                      }
                    >
                      <TableCell className="tabular-nums">
                        {l.entry_no}/{l.line_no}
                      </TableCell>
                      <TableCell className="tabular-nums">
                        {dateText(l.entry_date, locale)}
                      </TableCell>
                      <TableCell>
                        {t(`office.luca_preview.kind.${l.kind}`)}
                      </TableCell>
                      <TableCell
                        className="max-w-64 truncate"
                        title={l.description}
                      >
                        {l.description}
                      </TableCell>
                      <TableCell className="text-right tabular-nums">
                        {formatAmount(l.debit)}
                      </TableCell>
                      <TableCell className="text-right tabular-nums">
                        {formatAmount(l.credit)}
                      </TableCell>
                      <TableCell className="font-mono whitespace-nowrap">
                        <span className="text-muted-foreground line-through">
                          {l.before}
                        </span>
                        <ArrowRight
                          className="mx-1 inline size-3.5"
                          aria-label={t(`${P}.to`)}
                        />
                        <span className="font-semibold">{l.after}</span>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
            {lines.length > MAX_SHOWN_LINES ? (
              <p className="text-muted-foreground text-xs">
                {t(`${P}.shown`, {
                  shown: MAX_SHOWN_LINES,
                  count: lines.length,
                })}
              </p>
            ) : null}
          </div>
        ) : null}

        {last && last.uuid !== change?.uuid ? (
          <div className="bg-surface-2 flex flex-wrap items-center justify-between gap-2 rounded-md border p-3 text-sm">
            <span>
              {t(`${P}.last_applied`, {
                count: last.applied_count,
                target: last.target_account,
              })}
            </span>
            <Button
              size="sm"
              variant="outline"
              disabled={busy}
              onClick={() => onUndo(last.uuid)}
              data-testid="account-change-undo-last"
            >
              <Undo2 className="size-4" aria-hidden />
              {t(`${P}.undo`)}
            </Button>
          </div>
        ) : null}

        <p className="text-muted-foreground flex gap-1.5 text-xs">
          <Info className="mt-0.5 size-3.5 shrink-0" aria-hidden />
          {t(`${P}.note`)}
        </p>

        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {t(`${P}.close`)}
          </Button>
          {change?.status === "proposed" ? (
            <Button
              disabled={busy}
              onClick={onApply}
              data-testid="account-change-apply"
            >
              {apply.isPending ? (
                <Loader2 className="size-4 animate-spin" aria-hidden />
              ) : null}
              {t(`${P}.apply`, { count: change.line_count })}
            </Button>
          ) : null}
          {change?.status === "applied" && change.undoable ? (
            <Button
              variant="outline"
              disabled={busy}
              onClick={() => onUndo(change.uuid)}
              data-testid="account-change-undo"
            >
              {undo.isPending ? (
                <Loader2 className="size-4 animate-spin" aria-hidden />
              ) : (
                <Undo2 className="size-4" aria-hidden />
              )}
              {t(`${P}.undo`)}
            </Button>
          ) : null}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
