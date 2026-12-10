"use client";

import {
  Check,
  CheckCheck,
  Loader2,
  Pencil,
  Sparkles,
  Wand2,
  X,
} from "lucide-react";
import { useId, useMemo, useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import {
  useAcceptAllSuggestions,
  useAutoSuggestAccounts,
} from "../hooks/use-auto-suggest";
import {
  ACCOUNT_CODE_RE,
  accountValue,
  confidenceOf,
  correctedAccountValue,
  suggestionContext,
  useAccountPlanAccounts,
  useDecisionErrorText,
  useReviewDecision,
  useReviewSuggestions,
} from "../hooks/use-review";
import { isSuggesting } from "../lib/auto-suggest";
import { humanRationale } from "../lib/suggestion-label";
import { type ReviewSuggestion } from "../services/review.service";
import { stackSuggestionFilter } from "../hooks/use-invoice-stack";
import { Panel } from "./office-ui";
import { type RuleLine, RuleFromLineDialog } from "./rule-from-line-dialog";

const DECIDE_PERMISSION = "tenant.review.decide";
const RULES_PERMISSION = "tenant.account_rules.write";

/** Eski öneriler (yerine yenisi gelen, geri alınan) gösterilmez. */
const HIDDEN = new Set(["superseded", "reverted"]);

/**
 * Fatura detayında hesap kodları (#669 F): satır, KDV ve cari hesap kodu
 * faturadan çıkmadan görülür, onaylanır ya da değiştirilir. Aynı alanın
 * birden fazla önerisi varsa en güncel olanı gösterilir.
 *
 * Öneri kendiliğinden istenir (#1167): faturada hiç öneri yoksa ve satırı
 * varsa sayfa açılınca "Hesap öner" kullanıcı beklemeden çalışır; bekleyen
 * öneriler "Önerildi" diye ayrışır ve "Tümünü onayla" ile tek seferde onaylanır.
 * `autoSuggest` false iken (defter türü yüklenirken) istenmez.
 */
export function InvoiceAccountCodes({
  engagement,
  invoice,
  lineCount,
  autoSuggest = true,
  lines,
}: {
  engagement: string;
  invoice: string;
  /** Faturanın satır sayısı: satırsız faturada öneri istenmez. */
  lineCount: number;
  autoSuggest?: boolean;
  /** Faturanın satırları: "Kural yap" satır açıklamasını buradan alır. */
  lines?: readonly { line_no: number; description?: string }[];
}) {
  const { t } = useLocale();
  const { can } = usePermission();
  const canDecide = can(DECIDE_PERMISSION);
  const canRules = can(RULES_PERMISSION);
  const [ruleFor, setRuleFor] = useState<RuleLine>();
  const query = useReviewSuggestions(
    stackSuggestionFilter(engagement, invoice),
  );
  const rows = useMemo(
    () => latestPerField(query.data?.items ?? []),
    [query.data],
  );
  const auto = useAutoSuggestAccounts({
    engagement,
    invoice,
    canDecide,
    loaded: autoSuggest && !!query.data && !query.isFetching,
    suggestionCount: query.data?.items.length ?? 0,
    missingCodes: lineCount > 0,
  });
  const suggesting = isSuggesting(auto.status);
  const pending = rows.filter(
    (s) => s.status === "pending" && !!accountValue(s.proposed_value).code,
  );
  const acceptAll = useAcceptAllSuggestions();
  const errorText = useDecisionErrorText();
  const [editing, setEditing] = useState<string>();
  const plan = useAccountPlanAccounts(engagement, "", !!editing);

  const onAcceptAll = () =>
    acceptAll.mutate(pending, {
      onSuccess: ({ accepted, failed }) => {
        if (failed)
          toast.error(t("office.invoice_codes.accept_all_partial", { failed }));
        else
          toast.success(
            t("office.invoice_codes.accept_all_done", { count: accepted }),
          );
      },
      onError: (err) => toast.error(errorText(err)),
    });

  const description = query.isLoading
    ? undefined
    : suggesting && !rows.length
      ? t("office.invoice_codes.suggesting")
      : auto.status === "error" && !rows.length
        ? t("office.invoice_codes.suggest_error")
        : rows.length
          ? t("office.invoice_codes.description")
          : t("office.invoice_codes.empty");

  return (
    <Panel
      id="hesap-kodlari"
      title={t("office.invoice_codes.title")}
      description={description}
      actions={
        canDecide ? (
          <div className="flex items-center gap-2">
            {suggesting ? (
              <span
                className="text-muted-foreground inline-flex items-center gap-1.5 text-xs"
                role="status"
                data-testid="invoice-codes-suggesting"
              >
                <Loader2 className="size-3.5 animate-spin" aria-hidden />
                {t("office.invoice_codes.suggesting_short")}
              </span>
            ) : (
              <Button
                size="sm"
                variant="link"
                className="h-auto px-0 text-xs"
                onClick={auto.rerun}
                data-testid="invoice-codes-resuggest"
              >
                {t("office.invoice_codes.resuggest")}
              </Button>
            )}
            {pending.length ? (
              <Button
                size="sm"
                disabled={acceptAll.isPending}
                onClick={onAcceptAll}
                data-testid="invoice-codes-accept-all"
              >
                <CheckCheck className="size-4" aria-hidden />
                {t("office.invoice_codes.accept_all", {
                  count: pending.length,
                })}
              </Button>
            ) : null}
          </div>
        ) : undefined
      }
    >
      {rows.length ? (
        <ul className="divide-y" data-testid="invoice-account-codes">
          {rows.map((s) => (
            <CodeRow
              key={s.uuid}
              suggestion={s}
              canDecide={canDecide}
              editing={editing === s.uuid}
              onEdit={(on) => setEditing(on ? s.uuid : undefined)}
              planCodes={(plan.data?.items ?? [])
                .filter((a) => a.is_leaf)
                .map((a) => ({ code: a.code, name: a.name }))}
              onMakeRule={
                canRules
                  ? (code) => {
                      const ctx = suggestionContext(s);
                      setRuleFor({
                        direction: ctx.direction,
                        counterpartyTaxId: ctx.counterpartyTaxId,
                        counterpartyName: ctx.counterparty,
                        itemName: ctx.itemName,
                        description: lines?.find(
                          (l) => String(l.line_no) === ctx.lineNo,
                        )?.description,
                        code,
                      });
                    }
                  : undefined
              }
            />
          ))}
        </ul>
      ) : null}
      {ruleFor ? (
        <RuleFromLineDialog
          engagement={engagement}
          line={ruleFor}
          canOffice={canRules}
          onClose={() => setRuleFor(undefined)}
          onSaved={auto.rerun}
        />
      ) : null}
    </Panel>
  );
}

function CodeRow({
  suggestion: s,
  canDecide,
  editing,
  onEdit,
  planCodes,
  onMakeRule,
}: {
  suggestion: ReviewSuggestion;
  canDecide: boolean;
  editing: boolean;
  onEdit: (on: boolean) => void;
  planCodes: { code: string; name: string }[];
  /** "Kural yap" (#1167): satırın hesap kodu satırlarında, kodla açılır. */
  onMakeRule?: (code: string) => void;
}) {
  const { t } = useLocale();
  const decision = useReviewDecision();
  const errorText = useDecisionErrorText();
  const listId = useId();
  const ctx = suggestionContext(s);
  const shown =
    s.status === "pending" || s.status === "rejected"
      ? accountValue(s.proposed_value)
      : accountValue(s.applied_value ?? s.proposed_value);
  const [code, setCode] = useState(shown.code ?? "");
  const valid = ACCOUNT_CODE_RE.test(code.trim());

  const label =
    s.target_type === "customer"
      ? t("office.invoice_codes.customer", { name: ctx.counterparty ?? "" })
      : t("office.invoice_codes.line", {
          no: ctx.lineNo ?? "",
          name: ctx.itemName ?? "",
        });
  const field =
    s.target_field === "vat_account_code"
      ? t("office.invoice_codes.field_vat")
      : s.target_type === "customer"
        ? t("office.invoice_codes.field_customer")
        : t("office.invoice_codes.field_line");

  const save = () => {
    const c = code.trim();
    const name = planCodes.find((a) => a.code === c)?.name;
    decision.mutate(
      {
        suggestion: s,
        action: "correct",
        value: correctedAccountValue(s.proposed_value, c, name),
        reason: t("office.invoice_codes.reason"),
      },
      {
        onSuccess: () => {
          toast.success(t("office.invoice_codes.saved", { code: c }));
          onEdit(false);
        },
        onError: (err) => toast.error(errorText(err)),
      },
    );
  };
  const accept = () =>
    decision.mutate(
      { suggestion: s, action: "accept" },
      { onError: (err) => toast.error(errorText(err)) },
    );

  const suggested = s.status === "pending";
  const why = suggested ? humanRationale(s.rationale, t) : "";
  const confidence = Math.round(confidenceOf(s) * 100);

  return (
    <li
      className={
        suggested
          ? "border-brand flex flex-wrap items-center gap-3 border-s-2 px-4 py-2.5"
          : "flex flex-wrap items-center gap-3 px-4 py-2.5"
      }
      data-testid="invoice-account-code"
      data-suggested={suggested || undefined}
    >
      <div className="min-w-0 flex-1">
        <div className="truncate text-sm">{label}</div>
        <div className="text-muted-foreground text-xs">{field}</div>
        {why ? (
          <div className="text-text-2 truncate text-xs" title={why}>
            {why}
          </div>
        ) : null}
      </div>
      {editing ? (
        <div className="flex items-center gap-2">
          <Input
            aria-label={t("office.invoice_codes.code_label", { field })}
            className="h-8 w-36 font-mono"
            list={listId}
            value={code}
            onChange={(e) => setCode(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter" && valid) save();
              if (e.key === "Escape") onEdit(false);
            }}
            autoFocus
          />
          <datalist id={listId}>
            {planCodes.map((a) => (
              <option key={a.code} value={a.code}>
                {a.name}
              </option>
            ))}
          </datalist>
          <Button
            size="sm"
            disabled={!valid || decision.isPending}
            onClick={save}
          >
            {t("office.invoice_codes.save")}
          </Button>
          <Button
            size="sm"
            variant="ghost"
            aria-label={t("common.cancel")}
            onClick={() => onEdit(false)}
          >
            <X className="size-4" />
          </Button>
        </div>
      ) : (
        <>
          <span className="font-mono text-sm">
            {shown.code ?? "—"}
            {shown.name ? (
              <span className="text-muted-foreground ms-1.5 font-sans text-xs">
                {shown.name}
              </span>
            ) : null}
          </span>
          {suggested ? (
            <span
              className="bg-brand-tint text-brand-text inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-xs font-medium"
              data-status={s.status}
              title={t("office.invoice_codes.status_pending")}
            >
              <Sparkles className="size-3.5" aria-hidden />
              {t("office.invoice_codes.suggested")}
              {confidence > 0 ? (
                <span className="tabular-nums">%{confidence}</span>
              ) : null}
            </span>
          ) : (
            <span
              className="bg-surface-2 rounded-md border px-2 py-0.5 text-xs"
              data-status={s.status}
            >
              {t(`office.invoice_codes.status_${s.status}`)}
            </span>
          )}
          {canDecide ? (
            <div className="flex items-center gap-1">
              {s.status === "pending" ? (
                <Button
                  size="sm"
                  variant="outline"
                  disabled={decision.isPending}
                  onClick={accept}
                >
                  <Check className="size-4" />
                  {t("office.invoice_codes.accept")}
                </Button>
              ) : null}
              {s.status !== "rejected" ? (
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() => {
                    setCode(shown.code ?? "");
                    onEdit(true);
                  }}
                >
                  <Pencil className="size-4" />
                  {t("office.invoice_codes.change")}
                </Button>
              ) : null}
            </div>
          ) : null}
          {onMakeRule &&
          s.target_type !== "customer" &&
          s.target_field === "account_code" &&
          shown.code ? (
            <Button
              size="sm"
              variant="ghost"
              onClick={() => onMakeRule(shown.code ?? "")}
              data-testid="invoice-code-make-rule"
            >
              <Wand2 className="size-4" />
              {t("office.invoice_codes.make_rule")}
            </Button>
          ) : null}
        </>
      )}
    </li>
  );
}

/** Her alan (hedef + alan) için en güncel öneri; satır sırasıyla, cari sonda. */
function latestPerField(items: ReviewSuggestion[]) {
  const best = new Map<string, ReviewSuggestion>();
  for (const s of items) {
    if (HIDDEN.has(s.status)) continue;
    const key = `${s.target_type}:${s.target_id ?? 0}:${s.target_field}`;
    const prev = best.get(key);
    if (!prev || s.updated_at > prev.updated_at) best.set(key, s);
  }
  const lineNo = (s: ReviewSuggestion) =>
    s.target_type === "customer"
      ? Number.MAX_SAFE_INTEGER
      : Number(suggestionContext(s).lineNo ?? 0);
  return [...best.values()].sort(
    (a, b) =>
      lineNo(a) - lineNo(b) || a.target_field.localeCompare(b.target_field),
  );
}
