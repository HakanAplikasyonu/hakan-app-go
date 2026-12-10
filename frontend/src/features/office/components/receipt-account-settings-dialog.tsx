"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useId, useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { NumberInput } from "@/components/ui/number-input";
import { permissions } from "@/config/permissions";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { isApiError } from "@/lib/api";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import { useAccountPlanAccounts } from "../hooks/use-review";
import {
  type RateKey,
  type ReceiptAccountForm,
  toAccountForm,
  toAccountInput,
} from "../lib/receipt-account-settings";
import {
  type ReceiptAccountSettings,
  receiptKeys,
  receiptsService,
} from "../services/receipts.service";

/**
 * Hesap planından seçilebilen hesap kodu alanı: yazılan kodla (en az iki
 * karakter), boşken ana hesapla (100, 191 ...) plandaki hesaplar önerilir.
 */
export function AccountField({
  engagement,
  label,
  value,
  main,
  disabled,
  onChange,
  testId,
}: {
  engagement: string;
  label: string;
  value: string;
  main: string;
  disabled?: boolean;
  onChange: (v: string) => void;
  testId?: string;
}) {
  const id = useId();
  const { can } = usePermission();
  const [focused, setFocused] = useState(false);
  const typed = value.trim();
  const q = typed.length >= 2 ? typed : main;
  const accounts = useAccountPlanAccounts(
    engagement,
    q,
    focused && can(permissions.tenant.accountPlan.read),
  );
  const options = (accounts.data?.items ?? []).filter((a) => a.is_leaf);
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <Label htmlFor={id} className="text-text-2 text-xs">
        {label}
      </Label>
      <Input
        id={id}
        list={`${id}-accounts`}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        onFocus={() => setFocused(true)}
        placeholder={`${main}.…`}
        autoComplete="off"
        disabled={disabled}
        className="font-mono"
        data-testid={testId}
      />
      <datalist id={`${id}-accounts`}>
        {options.slice(0, 30).map((a) => (
          <option key={a.code} value={a.code}>
            {a.name}
          </option>
        ))}
      </datalist>
    </div>
  );
}

const EXPENSE_RATES: RateKey[] = ["rate_1", "rate_10", "rate_20"];
const Z_RATES: RateKey[] = ["rate_0", "rate_1", "rate_10", "rate_20"];
const rateLabel = (r: RateKey) => `%${r.slice("rate_".length)}`;

/**
 * Mükellef fiş hesap ayarları (#1167): masraf fişi ve Z raporu fişlerinin
 * kasa, POS, kredi kartı, oran bazında matrah ve KDV hesapları, fiş
 * açıklaması ve Luca dosyasında gruplama. Boş alan bugünkü davranışı
 * korur: hesap plandan bulunur.
 */
export function ReceiptAccountSettingsDialog({
  open,
  onOpenChange,
  engagement,
  canEdit,
}: {
  open: boolean;
  onOpenChange: (v: boolean) => void;
  engagement: string;
  canEdit: boolean;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const settings = useQuery({
    queryKey: receiptKeys.accountSettings(slug, engagement),
    queryFn: () => receiptsService.accountSettings(slug, engagement),
    enabled: open,
  });
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        className="max-h-[90vh] overflow-y-auto sm:max-w-3xl"
        data-testid="receipt-account-settings"
      >
        <DialogHeader>
          <DialogTitle>{t("office.receipt_accounts.title")}</DialogTitle>
          <DialogDescription>
            {t("office.receipt_accounts.description")}
          </DialogDescription>
        </DialogHeader>
        {settings.data ? (
          <SettingsForm
            key={settings.dataUpdatedAt}
            engagement={engagement}
            initial={settings.data}
            canEdit={canEdit}
            onClose={() => onOpenChange(false)}
          />
        ) : settings.isError ? (
          <p role="alert" className="text-destructive text-sm">
            {t("office.receipt_accounts.load_failed")}
          </p>
        ) : (
          <p className="text-text-2 text-sm">
            {t("office.receipt_accounts.loading")}
          </p>
        )}
      </DialogContent>
    </Dialog>
  );
}

/**
 * The same settings as an embedded section (#1167, Mükellef ayarları): no
 * dialog, saving keeps the form open.
 */
export function ReceiptAccountSettingsSection({
  engagement,
  canEdit,
}: {
  engagement: string;
  canEdit: boolean;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const settings = useQuery({
    queryKey: receiptKeys.accountSettings(slug, engagement),
    queryFn: () => receiptsService.accountSettings(slug, engagement),
  });
  if (settings.data)
    return (
      <SettingsForm
        key={settings.dataUpdatedAt}
        engagement={engagement}
        initial={settings.data}
        canEdit={canEdit}
      />
    );
  return settings.isError ? (
    <p role="alert" className="text-destructive text-sm">
      {t("office.receipt_accounts.load_failed")}
    </p>
  ) : (
    <p className="text-text-2 text-sm">
      {t("office.receipt_accounts.loading")}
    </p>
  );
}

function SettingsForm({
  engagement,
  initial,
  canEdit,
  onClose,
}: {
  engagement: string;
  initial: ReceiptAccountSettings;
  canEdit: boolean;
  /** Dialog: closes after saving and shows a cancel button. */
  onClose?: () => void;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const qc = useQueryClient();
  const [form, setForm] = useState<ReceiptAccountForm>(() =>
    toAccountForm(initial),
  );
  const save = useMutation({
    mutationFn: (f: ReceiptAccountForm) =>
      receiptsService.saveAccountSettings(slug, engagement, toAccountInput(f)),
    onSuccess: (data) => {
      qc.setQueryData(receiptKeys.accountSettings(slug, engagement), data);
      toast.success(t("office.receipt_accounts.saved"));
      onClose?.();
    },
    onError: (e) =>
      toast.error(isApiError(e) ? e.message : t("office.receipts.save_failed")),
  });

  const set = (patch: Partial<ReceiptAccountForm>) =>
    setForm((f) => ({ ...f, ...patch }));
  const setRate = (
    group: "expense_base" | "expense_vat" | "z_sales" | "z_vat",
    rate: RateKey,
    v: string,
  ) => setForm((f) => ({ ...f, [group]: { ...f[group], [rate]: v } }));
  const disabled = !canEdit || save.isPending;
  const placeholders = initial.description_placeholders;

  return (
    <form
      className="space-y-5"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate(form);
      }}
    >
      <section className="space-y-2">
        <h3 className="text-sm font-semibold">
          {t("office.receipt_accounts.payment_title")}
        </h3>
        <div className="grid gap-3 sm:grid-cols-3">
          <AccountField
            engagement={engagement}
            label={t("office.receipt_accounts.cash")}
            main="100"
            value={form.cash_account}
            disabled={disabled}
            onChange={(v) => set({ cash_account: v })}
            testId="receipt-accounts-cash"
          />
          <AccountField
            engagement={engagement}
            label={t("office.receipt_accounts.pos")}
            main="108"
            value={form.pos_account}
            disabled={disabled}
            onChange={(v) => set({ pos_account: v })}
          />
          <AccountField
            engagement={engagement}
            label={t("office.receipt_accounts.card")}
            main="309"
            value={form.card_account}
            disabled={disabled}
            onChange={(v) => set({ card_account: v })}
          />
        </div>
      </section>

      <section className="space-y-2">
        <h3 className="text-sm font-semibold">
          {t("office.receipt_accounts.expense_title")}
        </h3>
        <p className="text-text-2 text-xs">
          {t("office.receipt_accounts.expense_hint")}
        </p>
        {EXPENSE_RATES.map((r) => (
          <div
            key={r}
            className="grid items-end gap-3 sm:grid-cols-[4rem_1fr_1fr]"
          >
            <span className="pb-2 text-sm font-medium">{rateLabel(r)}</span>
            <AccountField
              engagement={engagement}
              label={t("office.receipt_accounts.base")}
              main="770"
              value={form.expense_base[r]}
              disabled={disabled}
              onChange={(v) => setRate("expense_base", r, v)}
            />
            <AccountField
              engagement={engagement}
              label={t("office.receipt_accounts.vat_in")}
              main="191"
              value={form.expense_vat[r]}
              disabled={disabled}
              onChange={(v) => setRate("expense_vat", r, v)}
            />
          </div>
        ))}
      </section>

      <section className="space-y-2">
        <h3 className="text-sm font-semibold">
          {t("office.receipt_accounts.z_title")}
        </h3>
        {Z_RATES.map((r) => (
          <div
            key={r}
            className="grid items-end gap-3 sm:grid-cols-[4rem_1fr_1fr]"
          >
            <span className="pb-2 text-sm font-medium">{rateLabel(r)}</span>
            <AccountField
              engagement={engagement}
              label={t("office.receipt_accounts.sales")}
              main="600"
              value={form.z_sales[r]}
              disabled={disabled}
              onChange={(v) => setRate("z_sales", r, v)}
            />
            {r === "rate_0" ? (
              <p className="text-text-2 pb-2 text-xs">
                {t("office.receipt_accounts.no_vat")}
              </p>
            ) : (
              <AccountField
                engagement={engagement}
                label={t("office.receipt_accounts.vat_out")}
                main="391"
                value={form.z_vat[r]}
                disabled={disabled}
                onChange={(v) => setRate("z_vat", r, v)}
              />
            )}
          </div>
        ))}
      </section>

      <section className="space-y-2">
        <h3 className="text-sm font-semibold">
          {t("office.receipt_accounts.description_title")}
        </h3>
        <Label htmlFor="receipt-accounts-format" className="sr-only">
          {t("office.receipt_accounts.description_title")}
        </Label>
        <Input
          id="receipt-accounts-format"
          value={form.description_format}
          onChange={(e) => set({ description_format: e.target.value })}
          placeholder="{kategori} - {satici} - {belge_no}"
          maxLength={200}
          disabled={disabled}
        />
        <p className="text-text-2 text-xs">
          {t("office.receipt_accounts.description_hint", {
            fields: placeholders.join(" "),
          })}
        </p>
      </section>

      <section className="space-y-2">
        <h3 className="text-sm font-semibold">
          {t("office.receipt_accounts.group_title")}
        </h3>
        <p className="text-text-2 text-xs">
          {t("office.receipt_accounts.group_hint")}
        </p>
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="flex flex-col gap-1">
            <Label
              htmlFor="receipt-accounts-days"
              className="text-text-2 text-xs"
            >
              {t("office.receipt_accounts.group_days")}
            </Label>
            <NumberInput
              id="receipt-accounts-days"
              maxLength={2}
              value={form.group_days}
              onChange={(e) => set({ group_days: e.target.value })}
              disabled={disabled}
            />
          </div>
          <div className="flex flex-col gap-1">
            <Label
              htmlFor="receipt-accounts-lines"
              className="text-text-2 text-xs"
            >
              {t("office.receipt_accounts.max_lines")}
            </Label>
            <NumberInput
              id="receipt-accounts-lines"
              maxLength={3}
              value={form.max_lines}
              onChange={(e) => set({ max_lines: e.target.value })}
              disabled={disabled}
            />
          </div>
        </div>
      </section>

      <div className="flex justify-end gap-2">
        {onClose ? (
          <Button type="button" variant="outline" onClick={onClose}>
            {t("office.receipt_accounts.cancel")}
          </Button>
        ) : null}
        {canEdit ? (
          <Button
            type="submit"
            disabled={save.isPending}
            data-testid="receipt-accounts-save"
          >
            {t("office.receipt_accounts.save")}
          </Button>
        ) : null}
      </div>
    </form>
  );
}
