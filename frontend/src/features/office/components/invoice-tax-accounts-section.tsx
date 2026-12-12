"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus, Trash2 } from "lucide-react";
import { useId, useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { SelectField } from "@/components/ui/select-field";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";

import {
  SPECIAL_TAX_CODES,
  TO_ITEM,
  specialTaxLabel,
  toTaxAccountsForm,
  toTaxAccountsInput,
  type TaxAccountsForm,
  type TaxDirection,
} from "../lib/invoice-tax-accounts";
import {
  officeInvoiceKeys,
  officeInvoiceService,
  type InvoiceTaxAccounts,
} from "../services/office-invoices.service";
import { AccountField } from "./receipt-account-settings-dialog";

/**
 * Mükellefin fatura vergi hesapları (#1167): ÖTV / ÖİV gibi özel vergilerin
 * hesabı (fişte "hesap seçilmeli" çıkınca da buraya yazılır), alış
 * tevkifatı (360), yurt dışı satışlar (601) ve satıştan iadeler (610). Boş
 * alan hesap planından bulunur; önce kesilmiş fişler eski hesabında kalır.
 */
export function InvoiceTaxAccountsSection({
  engagement,
  canEdit,
}: {
  engagement: string;
  canEdit: boolean;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const query = useQuery({
    queryKey: officeInvoiceKeys.taxAccounts(slug, engagement),
    queryFn: () => officeInvoiceService.taxAccounts(slug, engagement),
  });
  if (query.data)
    return (
      <TaxAccountsEditor
        key={query.dataUpdatedAt}
        engagement={engagement}
        initial={query.data}
        canEdit={canEdit}
      />
    );
  return query.isError ? (
    <p role="alert" className="text-destructive text-sm">
      {t("office.taxpayer_settings.tax_accounts.load_failed")}
    </p>
  ) : (
    <p className="text-text-2 text-sm">
      {t("office.taxpayer_settings.loading")}
    </p>
  );
}

function TaxAccountsEditor({
  engagement,
  initial,
  canEdit,
}: {
  engagement: string;
  initial: InvoiceTaxAccounts;
  canEdit: boolean;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const qc = useQueryClient();
  const id = useId();
  const [form, setForm] = useState<TaxAccountsForm>(() =>
    toTaxAccountsForm(initial),
  );
  const save = useMutation({
    mutationFn: (f: TaxAccountsForm) =>
      officeInvoiceService.saveTaxAccounts(
        slug,
        engagement,
        toTaxAccountsInput(f),
      ),
    onSuccess: (data) => {
      qc.setQueryData(officeInvoiceKeys.taxAccounts(slug, engagement), data);
      toast.success(t("office.taxpayer_settings.tax_accounts.saved"));
    },
    onError: (err) =>
      toast.error(
        err.message || t("office.taxpayer_settings.tax_accounts.save_failed"),
      ),
  });
  const disabled = !canEdit || save.isPending;
  const setRow = (i: number, patch: Partial<TaxAccountsForm["special"][0]>) =>
    setForm((f) => ({
      ...f,
      special: f.special.map((r, j) => (j === i ? { ...r, ...patch } : r)),
    }));

  return (
    <form
      className="space-y-4"
      data-testid="invoice-tax-accounts-section"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate(form);
      }}
    >
      <div className="space-y-2">
        <h4 className="text-sm font-medium">
          {t("office.taxpayer_settings.tax_accounts.special_title")}
        </h4>
        <p className="text-text-2 text-xs">
          {t("office.taxpayer_settings.tax_accounts.special_hint")}
        </p>
        {form.special.length === 0 ? (
          <p className="text-text-2 text-sm">
            {t("office.taxpayer_settings.tax_accounts.special_empty")}
          </p>
        ) : (
          <ul className="space-y-2">
            {form.special.map((r, i) => (
              <li
                key={i}
                className="grid items-end gap-2 sm:grid-cols-[10rem_8rem_1fr_auto]"
              >
                <div className="flex flex-col gap-1">
                  <Label
                    htmlFor={`${id}-dir-${i}`}
                    className="text-text-2 text-xs"
                  >
                    {t("office.taxpayer_settings.tax_accounts.direction")}
                  </Label>
                  <SelectField
                    id={`${id}-dir-${i}`}
                    value={r.direction}
                    disabled={disabled}
                    onValueChange={(v) =>
                      setRow(i, { direction: v as TaxDirection })
                    }
                    options={[
                      {
                        value: "incoming",
                        label: t(
                          "office.taxpayer_settings.tax_accounts.incoming",
                        ),
                      },
                      {
                        value: "outgoing",
                        label: t(
                          "office.taxpayer_settings.tax_accounts.outgoing",
                        ),
                      },
                    ]}
                  />
                </div>
                <div className="flex flex-col gap-1">
                  <Label
                    htmlFor={`${id}-code-${i}`}
                    className="text-text-2 text-xs"
                  >
                    {t("office.taxpayer_settings.tax_accounts.code")}
                  </Label>
                  <Input
                    id={`${id}-code-${i}`}
                    list={`${id}-codes`}
                    value={r.code}
                    disabled={disabled}
                    className="font-mono"
                    onChange={(e) => setRow(i, { code: e.target.value })}
                  />
                </div>
                {r.account === TO_ITEM ? (
                  <p className="text-text-2 pb-2 text-sm">
                    {t("office.taxpayer_settings.tax_accounts.to_item", {
                      tax: specialTaxLabel(r.code),
                    })}
                  </p>
                ) : (
                  <AccountField
                    engagement={engagement}
                    label={t("office.taxpayer_settings.tax_accounts.account", {
                      tax: specialTaxLabel(r.code),
                    })}
                    main={r.direction === "incoming" ? "689" : "360"}
                    value={r.account}
                    disabled={disabled}
                    onChange={(v) => setRow(i, { account: v })}
                  />
                )}
                {canEdit ? (
                  <Button
                    type="button"
                    size="sm"
                    variant="ghost"
                    aria-label={t(
                      "office.taxpayer_settings.tax_accounts.remove",
                      {
                        tax: specialTaxLabel(r.code),
                      },
                    )}
                    disabled={disabled}
                    onClick={() =>
                      setForm((f) => ({
                        ...f,
                        special: f.special.filter((_, j) => j !== i),
                      }))
                    }
                  >
                    <Trash2 className="size-4" aria-hidden />
                  </Button>
                ) : null}
              </li>
            ))}
          </ul>
        )}
        <datalist id={`${id}-codes`}>
          {SPECIAL_TAX_CODES.map((c) => (
            <option key={c} value={c}>
              {specialTaxLabel(c)}
            </option>
          ))}
        </datalist>
        {canEdit ? (
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={disabled}
            onClick={() =>
              setForm((f) => ({
                ...f,
                special: [
                  ...f.special,
                  { direction: "incoming", code: "", account: "" },
                ],
              }))
            }
          >
            <Plus className="size-4" aria-hidden />
            {t("office.taxpayer_settings.tax_accounts.add")}
          </Button>
        ) : null}
      </div>

      <div className="grid gap-3 sm:grid-cols-3">
        <AccountField
          engagement={engagement}
          label={t("office.taxpayer_settings.tax_accounts.withholding")}
          main="360"
          value={form.purchase_withholding}
          disabled={disabled}
          onChange={(v) => setForm((f) => ({ ...f, purchase_withholding: v }))}
        />
        <AccountField
          engagement={engagement}
          label={t("office.taxpayer_settings.tax_accounts.export_sales")}
          main="601"
          value={form.export_sales}
          disabled={disabled}
          onChange={(v) => setForm((f) => ({ ...f, export_sales: v }))}
        />
        <AccountField
          engagement={engagement}
          label={t("office.taxpayer_settings.tax_accounts.sales_return")}
          main="610"
          value={form.sales_return}
          disabled={disabled}
          onChange={(v) => setForm((f) => ({ ...f, sales_return: v }))}
        />
      </div>
      <div className="space-y-2" data-testid="producer-tax-accounts">
        <h3 className="text-sm font-semibold">
          {t("office.taxpayer_settings.tax_accounts.producer_title")}
        </h3>
        <div className="grid gap-3 sm:grid-cols-2">
          {(
            [
              ["producer_withholding", "360"],
              ["producer_social_security", "361"],
              ["producer_other_deductions", "360"],
              ["producer_payment", "320"],
            ] as const
          ).map(([field, main]) => (
            <AccountField
              key={field}
              engagement={engagement}
              label={t(`office.taxpayer_settings.tax_accounts.${field}`)}
              main={main}
              value={form[field]}
              disabled={disabled}
              testId={`tax-accounts-${field}`}
              onChange={(v) => setForm((f) => ({ ...f, [field]: v }))}
            />
          ))}
        </div>
      </div>
      <p className="text-text-2 text-xs">
        {t("office.taxpayer_settings.tax_accounts.hint")}
      </p>

      {canEdit ? (
        <div className="flex justify-end">
          <Button type="submit" disabled={save.isPending}>
            {t("office.taxpayer_settings.save")}
          </Button>
        </div>
      ) : null}
    </form>
  );
}
