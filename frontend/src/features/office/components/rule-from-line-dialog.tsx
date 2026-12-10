"use client";

import { Loader2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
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
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { isApiError } from "@/lib/api";
import { useLocale } from "@/providers/locale-provider";

import { useAccountMemoryActions } from "../hooks/use-account-memory";
import { useOfficeRuleActions } from "../hooks/use-office-rules";
import { ACCOUNT_CODE_RE } from "../hooks/use-review";
import {
  KEYWORD_FIELDS,
  type KeywordField,
  parseKeywords,
} from "../lib/office-rules";
import type { AccountRuleInput } from "../services/account-memory.service";

/** Kuralın çıkarıldığı satır: öneri bağlamı ve faturadaki metinler. */
export type RuleLine = {
  direction?: string;
  counterpartyTaxId?: string;
  counterpartyName?: string;
  itemName?: string;
  description?: string;
  code: string;
};

type Scope = "taxpayer" | "office";

/** Alan seçilince anahtar kelime kutusuna gelen hazır metin. */
function prefill(line: RuleLine, field: KeywordField): string {
  switch (field) {
    case "item_name":
      return line.itemName ?? "";
    case "description":
      return line.description ?? "";
    case "counterparty_name":
      return line.counterpartyName ?? "";
    default:
      return "";
  }
}

/** Formdan kural girdisi; koşul ya da kod eksikse null. */
export function ruleFromLine(
  line: RuleLine,
  draft: {
    useTaxId: boolean;
    keyword: string;
    field: KeywordField;
    code: string;
  },
): AccountRuleInput | null {
  const code = draft.code.trim();
  const taxId = draft.useTaxId ? (line.counterpartyTaxId ?? "") : "";
  const keywords = parseKeywords(draft.keyword);
  if (!ACCOUNT_CODE_RE.test(code) || (!taxId && keywords.length === 0))
    return null;
  const conditions: NonNullable<AccountRuleInput["conditions"]> = {};
  if (line.direction === "incoming" || line.direction === "outgoing")
    conditions.direction = line.direction;
  if (taxId) conditions.counterparty_tax_id = taxId;
  if (keywords.length) {
    conditions.item_name_contains = keywords;
    if (draft.field !== "item_name") conditions.keyword_field = draft.field;
  }
  return { role: "line", priority: 100, account_code: code, conditions };
}

/**
 * Fatura satırından tek tıkla kural (#1167): karşı tarafın VKN'si ve / veya
 * satırdan alınan anahtar kelime, satırın hesap kodu; bu mükellef ya da tüm
 * ofis için. Kayıttan sonra `onSaved` bu faturanın önerisini yeniler.
 */
export function RuleFromLineDialog({
  engagement,
  line,
  canOffice,
  onClose,
  onSaved,
}: {
  engagement: string;
  line: RuleLine;
  /** Ofis kuralı yazma yetkisi; yoksa kapsam yalnız bu mükellef. */
  canOffice: boolean;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { createRule } = useAccountMemoryActions(slug, engagement);
  const { save } = useOfficeRuleActions();
  const hasTaxId = !!line.counterpartyTaxId;
  const [useTaxId, setUseTaxId] = useState(hasTaxId);
  const [field, setField] = useState<KeywordField>("item_name");
  const [keyword, setKeyword] = useState(
    hasTaxId ? "" : prefill(line, "item_name"),
  );
  const [code, setCode] = useState(line.code);
  const [scope, setScope] = useState<Scope>("taxpayer");
  const input = ruleFromLine(line, { useTaxId, keyword, field, code });
  const pending = createRule.isPending || save.isPending;
  const error = createRule.error ?? save.error;

  const submit = () => {
    if (!input) return;
    const done = {
      onSuccess: () => {
        toast.success(t("office.invoice_codes.rule_saved"));
        onSaved();
        onClose();
      },
    };
    const named = {
      ...input,
      name: [line.counterpartyName, keyword.trim()]
        .filter(Boolean)
        .join(" · ")
        .slice(0, 200),
    };
    if (scope === "office") save.mutate({ input: named }, done);
    else createRule.mutate(named, done);
  };

  return (
    <Dialog open onOpenChange={(next) => !next && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t("office.invoice_codes.rule_title")}</DialogTitle>
          <DialogDescription>
            {t("office.invoice_codes.rule_description")}
          </DialogDescription>
        </DialogHeader>
        <form
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault();
            submit();
          }}
        >
          {hasTaxId ? (
            <div className="flex items-center gap-2">
              <Checkbox
                id="line-rule-taxid"
                checked={useTaxId}
                onCheckedChange={(v) => setUseTaxId(v === true)}
              />
              <Label htmlFor="line-rule-taxid" className="font-normal">
                {t("office.invoice_codes.rule_use_tax_id", {
                  taxId: line.counterpartyTaxId ?? "",
                })}
              </Label>
            </div>
          ) : null}
          <div className="flex flex-wrap gap-4">
            <div className="space-y-1">
              <Label htmlFor="line-rule-field">
                {t("office.rules.keyword_field")}
              </Label>
              <SelectField
                id="line-rule-field"
                value={field}
                onValueChange={(v) => {
                  const f = v as KeywordField;
                  setField(f);
                  setKeyword(prefill(line, f));
                }}
                options={KEYWORD_FIELDS.map((f) => ({
                  value: f,
                  label: t(`office.rules.keyword_field_${f}`),
                }))}
              />
            </div>
            <div className="min-w-0 flex-1 space-y-1">
              <Label htmlFor="line-rule-keyword">
                {t("office.invoice_codes.rule_keyword")}
              </Label>
              <Input
                id="line-rule-keyword"
                value={keyword}
                maxLength={200}
                onChange={(e) => setKeyword(e.target.value)}
              />
            </div>
          </div>
          <p className="text-muted-foreground text-xs">
            {t("office.rules.cond_items_hint")}
          </p>
          <div className="flex flex-wrap gap-4">
            <div className="space-y-1">
              <Label htmlFor="line-rule-code">
                {t("office.invoice_codes.rule_code")}
              </Label>
              <Input
                id="line-rule-code"
                className="w-40 font-mono"
                value={code}
                aria-invalid={code !== "" && !ACCOUNT_CODE_RE.test(code.trim())}
                onChange={(e) => setCode(e.target.value)}
              />
            </div>
            <div className="space-y-1">
              <Label htmlFor="line-rule-scope">
                {t("office.invoice_codes.rule_scope")}
              </Label>
              <SelectField
                id="line-rule-scope"
                value={scope}
                onValueChange={(v) => setScope(v as Scope)}
                options={[
                  {
                    value: "taxpayer",
                    label: t("office.invoice_codes.rule_scope_taxpayer"),
                  },
                  ...(canOffice
                    ? [
                        {
                          value: "office",
                          label: t("office.invoice_codes.rule_scope_office"),
                        },
                      ]
                    : []),
                ]}
              />
            </div>
          </div>
          {!input && ACCOUNT_CODE_RE.test(code.trim()) ? (
            <p className="text-muted-foreground text-xs">
              {t("office.invoice_codes.rule_need_condition")}
            </p>
          ) : null}
          {error ? (
            <p className="text-status-blocking text-xs">
              {isApiError(error)
                ? error.message
                : t("office.rules.save_failed")}
            </p>
          ) : null}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              {t("common.cancel")}
            </Button>
            <Button
              type="submit"
              disabled={!input || pending}
              data-testid="line-rule-save"
            >
              {pending ? <Loader2 className="size-4 animate-spin" /> : null}
              {t("office.invoice_codes.rule_save")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
