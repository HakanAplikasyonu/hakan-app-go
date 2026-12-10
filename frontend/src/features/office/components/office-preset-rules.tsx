"use client";

import { Loader2, Pencil, Plus, Trash2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { ConfirmDialog } from "@/components/dialogs/confirm-dialog";
import { EntitySectionCard } from "@/components/entity";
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
import { Skeleton } from "@/components/ui/skeleton";
import { Textarea } from "@/components/ui/textarea";
import { isApiError } from "@/lib/api";
import { useLocale } from "@/providers/locale-provider";

import {
  useOfficeRuleActions,
  useOfficeRules,
} from "../hooks/use-office-rules";
import { ACCOUNT_CODE_RE } from "../hooks/use-review";
import {
  KEYWORD_FIELDS,
  type KeywordField,
  keywordFieldOf,
  MAX_KEYWORDS,
  MAX_TAX_IDS,
  OFFICE_RULE_CATEGORIES,
  parseKeywords,
  parseTaxIds,
} from "../lib/office-rules";
import type {
  AccountRule,
  AccountRuleInput,
} from "../services/account-memory.service";

type Direction = "incoming" | "outgoing";

type Draft = {
  ruleKey?: string;
  name: string;
  code: string;
  direction: Direction;
  taxIds: string;
  keywords: string;
  keywordField: KeywordField;
};

const EMPTY: Draft = {
  name: "",
  code: "",
  direction: "incoming",
  taxIds: "",
  keywords: "",
  keywordField: "item_name",
};

function fromRule(r: AccountRule): Draft {
  const ids = r.conditions.counterparty_tax_ids ?? [];
  const single = r.conditions.counterparty_tax_id;
  return {
    ruleKey: r.rule_key,
    name: r.name,
    code: r.account_code,
    direction: r.conditions.direction === "outgoing" ? "outgoing" : "incoming",
    taxIds: (single ? [single, ...ids] : ids).join("\n"),
    keywords: (r.conditions.item_name_contains ?? []).join(", "),
    keywordField: keywordFieldOf(r.conditions.keyword_field),
  };
}

/**
 * Kural ekleme / düzenleme penceresi. Düzenlemede kuralın ad, hesap, yön,
 * VKN listesi ve anahtar kelimeleri (#1167: kalem adı, açıklama, fatura
 * notu ya da karşı taraf unvanında) değişir; varsa diğer koşulları korunur.
 * VKN listesi ya da anahtar kelimeden biri yeterli.
 */
function RuleDialog({
  open,
  initial,
  rule,
  onClose,
}: {
  open: boolean;
  initial: Draft;
  rule?: AccountRule;
  onClose: () => void;
}) {
  const { t } = useLocale();
  const { save } = useOfficeRuleActions();
  const [draft, setDraft] = useState<Draft>(initial);
  const parsed = parseTaxIds(draft.taxIds);
  const codeOk = ACCOUNT_CODE_RE.test(draft.code.trim());
  const tooMany = parsed.ids.length > MAX_TAX_IDS;
  const nameOk = draft.name.trim() !== "";
  const keywords = parseKeywords(draft.keywords);
  const tooManyKeywords = keywords.length > MAX_KEYWORDS;
  const valid =
    codeOk &&
    nameOk &&
    !tooMany &&
    !tooManyKeywords &&
    parsed.invalid.length === 0 &&
    (parsed.ids.length > 0 || keywords.length > 0);

  const submit = () => {
    if (!valid) return;
    const rest = { ...(rule?.conditions ?? {}) };
    delete rest.counterparty_tax_id;
    delete rest.counterparty_tax_ids;
    delete rest.item_name_contains;
    delete rest.keyword_field;
    const conditions: NonNullable<AccountRuleInput["conditions"]> = {
      ...rest,
      direction: draft.direction,
    };
    if (parsed.ids.length) conditions.counterparty_tax_ids = parsed.ids;
    if (keywords.length) {
      conditions.item_name_contains = keywords;
      if (draft.keywordField !== "item_name")
        conditions.keyword_field = draft.keywordField;
    }
    const input: AccountRuleInput = {
      role: "line",
      priority: rule?.priority ?? 100,
      name: draft.name.trim(),
      account_code: draft.code.trim(),
      conditions,
    };
    save.mutate(
      { ruleKey: draft.ruleKey, input },
      {
        onSuccess: () => {
          toast.success(t("office.office_rules.saved"));
          onClose();
        },
      },
    );
  };

  const error =
    save.error && isApiError(save.error)
      ? save.error.message
      : save.error
        ? t("office.api.load_error")
        : null;

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>
            {draft.ruleKey
              ? t("office.office_rules.edit_title")
              : t("office.office_rules.add_title")}
          </DialogTitle>
          <DialogDescription>
            {t("office.office_rules.dialog_description")}
          </DialogDescription>
        </DialogHeader>
        <form
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault();
            submit();
          }}
        >
          <div className="space-y-1">
            <Label htmlFor="office-rule-name">
              {t("office.office_rules.category")}
            </Label>
            <Input
              id="office-rule-name"
              list="office-rule-categories"
              value={draft.name}
              maxLength={200}
              placeholder={t("office.office_rules.category_placeholder")}
              onChange={(e) => setDraft({ ...draft, name: e.target.value })}
            />
            <datalist id="office-rule-categories">
              {OFFICE_RULE_CATEGORIES.map((c) => (
                <option key={c} value={c} />
              ))}
            </datalist>
            <div className="flex flex-wrap gap-1 pt-1">
              {OFFICE_RULE_CATEGORIES.map((c) => (
                <Button
                  key={c}
                  type="button"
                  size="sm"
                  variant={draft.name === c ? "secondary" : "outline"}
                  className="h-7 px-2 text-xs"
                  onClick={() => setDraft({ ...draft, name: c })}
                >
                  {c}
                </Button>
              ))}
            </div>
          </div>
          <div className="flex flex-wrap gap-4">
            <div className="space-y-1">
              <Label htmlFor="office-rule-code">
                {t("office.office_rules.account")}
              </Label>
              <Input
                id="office-rule-code"
                className="w-40 font-mono"
                placeholder="770.01"
                value={draft.code}
                aria-invalid={draft.code !== "" && !codeOk}
                onChange={(e) => setDraft({ ...draft, code: e.target.value })}
              />
            </div>
            <div className="space-y-1">
              <Label htmlFor="office-rule-direction">
                {t("office.office_rules.direction")}
              </Label>
              <SelectField
                id="office-rule-direction"
                value={draft.direction}
                onValueChange={(v) =>
                  setDraft({ ...draft, direction: v as Direction })
                }
                options={[
                  {
                    value: "incoming",
                    label: t("office.office_rules.direction_incoming"),
                  },
                  {
                    value: "outgoing",
                    label: t("office.office_rules.direction_outgoing"),
                  },
                ]}
              />
            </div>
          </div>
          <div className="space-y-1">
            <Label htmlFor="office-rule-taxids">
              {t("office.office_rules.tax_ids")}
            </Label>
            <Textarea
              id="office-rule-taxids"
              rows={6}
              className="font-mono text-sm"
              placeholder={t("office.office_rules.tax_ids_placeholder")}
              value={draft.taxIds}
              aria-invalid={parsed.invalid.length > 0 || tooMany}
              onChange={(e) => setDraft({ ...draft, taxIds: e.target.value })}
            />
            <p className="text-muted-foreground text-xs">
              {t("office.office_rules.tax_ids_count", {
                count: parsed.ids.length,
              })}
              {parsed.duplicates > 0
                ? ` · ${t("office.office_rules.tax_ids_duplicates", { count: parsed.duplicates })}`
                : ""}
            </p>
            {parsed.invalid.length > 0 ? (
              <p className="text-status-blocking text-xs">
                {t("office.office_rules.tax_ids_invalid", {
                  items: parsed.invalid.slice(0, 5).join(", "),
                })}
              </p>
            ) : null}
            {tooMany ? (
              <p className="text-status-blocking text-xs">
                {t("office.office_rules.tax_ids_too_many", {
                  max: MAX_TAX_IDS,
                })}
              </p>
            ) : null}
          </div>
          <div className="flex flex-wrap gap-4">
            <div className="min-w-0 flex-1 space-y-1">
              <Label htmlFor="office-rule-keywords">
                {t("office.office_rules.keywords")}
              </Label>
              <Input
                id="office-rule-keywords"
                value={draft.keywords}
                aria-invalid={tooManyKeywords}
                onChange={(e) =>
                  setDraft({ ...draft, keywords: e.target.value })
                }
              />
            </div>
            <div className="space-y-1">
              <Label htmlFor="office-rule-keyword-field">
                {t("office.rules.keyword_field")}
              </Label>
              <SelectField
                id="office-rule-keyword-field"
                value={draft.keywordField}
                onValueChange={(v) =>
                  setDraft({ ...draft, keywordField: v as KeywordField })
                }
                options={KEYWORD_FIELDS.map((f) => ({
                  value: f,
                  label: t(`office.rules.keyword_field_${f}`),
                }))}
              />
            </div>
          </div>
          <p className="text-muted-foreground text-xs">
            {t("office.office_rules.keywords_hint")}
          </p>
          <p className="text-muted-foreground text-xs">
            {t("office.office_rules.plan_note")}
          </p>
          {error ? (
            <p className="text-status-blocking text-xs">{error}</p>
          ) : null}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              {t("common.cancel")}
            </Button>
            <Button type="submit" disabled={!valid || save.isPending}>
              {save.isPending ? (
                <Loader2 className="size-4 animate-spin" />
              ) : null}
              {t("office.office_rules.save")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

/**
 * Ayarlar → Ofis geneli hazır kurallar (#1167): kategori (Elektrik, Su,
 * Kargo …) + gider hesabı + kurum VKN listesi. Kurallar her mükellefin
 * faturasına uygulanır; mükellefin kendi kuralı varsa o kazanır. Hesap
 * mükellefin planında yoksa planın uygun alt hesabı önerilir ve uyarılır.
 */
export function OfficePresetRules({ canWrite }: { canWrite: boolean }) {
  const { t } = useLocale();
  const rules = useOfficeRules();
  const { retire } = useOfficeRuleActions();
  const [editing, setEditing] = useState<{
    draft: Draft;
    rule?: AccountRule;
    n: number;
  } | null>(null);
  const [removing, setRemoving] = useState<AccountRule | null>(null);
  const items = (rules.data?.items ?? []).filter((r) => r.role === "line");

  return (
    <EntitySectionCard title={t("office.office_rules.title")}>
      <div className="space-y-3">
        <p className="text-muted-foreground text-sm">
          {t("office.office_rules.description")}
        </p>
        {rules.isLoading ? <Skeleton className="h-16 w-full" /> : null}
        {rules.isError ? (
          <p className="text-status-blocking text-sm">
            {t("office.api.load_error")}
          </p>
        ) : null}
        {rules.data && items.length === 0 ? (
          <p className="text-muted-foreground text-sm">
            {t("office.office_rules.empty")}
          </p>
        ) : null}
        {items.length > 0 ? (
          <ul className="divide-y rounded-lg border">
            {items.map((r) => {
              const ids = r.conditions.counterparty_tax_ids ?? [];
              const count =
                ids.length + (r.conditions.counterparty_tax_id ? 1 : 0);
              const kw = r.conditions.item_name_contains ?? [];
              return (
                <li
                  key={r.rule_key}
                  className="flex flex-wrap items-center justify-between gap-2 px-3 py-2"
                >
                  <div className="min-w-0">
                    <p className="text-sm font-medium">
                      {r.name || t("office.office_rules.unnamed")}
                      {" → "}
                      <code className="font-mono">{r.account_code}</code>
                    </p>
                    <p className="text-muted-foreground text-xs">
                      {r.conditions.direction === "outgoing"
                        ? t("office.office_rules.direction_outgoing")
                        : r.conditions.direction === "incoming"
                          ? t("office.office_rules.direction_incoming")
                          : t("office.office_rules.direction_any")}
                      {" · "}
                      {count > 0
                        ? t("office.office_rules.tax_ids_count", { count })
                        : kw.length === 0
                          ? t("office.office_rules.no_tax_ids")
                          : null}
                      {kw.length > 0
                        ? `${count > 0 ? " · " : ""}${t(
                            `office.rules.keyword_field_${keywordFieldOf(r.conditions.keyword_field)}`,
                          )}: ${kw.join(", ")}`
                        : null}
                    </p>
                  </div>
                  {canWrite ? (
                    <div className="flex gap-1">
                      <Button
                        size="sm"
                        variant="ghost"
                        aria-label={t("office.office_rules.edit")}
                        onClick={() =>
                          setEditing({
                            draft: fromRule(r),
                            rule: r,
                            n: Date.now(),
                          })
                        }
                      >
                        <Pencil className="size-4" />
                      </Button>
                      <Button
                        size="sm"
                        variant="ghost"
                        aria-label={t("office.office_rules.delete")}
                        onClick={() => setRemoving(r)}
                      >
                        <Trash2 className="size-4" />
                      </Button>
                    </div>
                  ) : null}
                </li>
              );
            })}
          </ul>
        ) : null}
        {canWrite ? (
          <Button
            size="sm"
            variant="outline"
            onClick={() => setEditing({ draft: EMPTY, n: Date.now() })}
          >
            <Plus className="size-4" />
            {t("office.office_rules.add")}
          </Button>
        ) : null}
      </div>
      {editing ? (
        <RuleDialog
          key={`${editing.draft.ruleKey ?? "new"}-${editing.n}`}
          open
          initial={editing.draft}
          rule={editing.rule}
          onClose={() => setEditing(null)}
        />
      ) : null}
      <ConfirmDialog
        open={removing !== null}
        title={t("office.office_rules.delete_title")}
        description={t("office.office_rules.delete_description", {
          name: removing?.name ?? "",
        })}
        confirmLabel={t("office.office_rules.delete")}
        variant="destructive"
        isPending={retire.isPending}
        onCancel={() => setRemoving(null)}
        onConfirm={() =>
          removing &&
          retire.mutate(removing.rule_key, {
            onSuccess: () => setRemoving(null),
          })
        }
      />
    </EntitySectionCard>
  );
}
