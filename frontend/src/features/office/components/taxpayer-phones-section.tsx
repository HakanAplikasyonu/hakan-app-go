"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, Pencil, Phone, Plus, Star, Trash2 } from "lucide-react";
import { useState, type FormEvent } from "react";
import { toast } from "sonner";

import { ErrorState } from "@/components/common/error-state";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { SelectField } from "@/components/ui/select-field";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { permissions } from "@/config/permissions";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useDebounce } from "@/hooks/use-debounce";
import { isApiError } from "@/lib/api";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import {
  displayPhone,
  formatPhoneInput,
  normalizePhoneE164,
  PHONE_ROLES,
  telHref,
  type PhoneRole,
} from "../lib/taxpayer-phone";
import { contactKeys } from "../services/contact.service";
import {
  phoneKeys,
  taxpayerPhonesService,
  type TaxpayerPhone,
  type TaxpayerPhoneInput,
  type TaxpayerPhoneList,
} from "../services/taxpayer-phones.service";

type Editing = { mode: "add" } | { mode: "edit"; phone: TaxpayerPhone } | null;

/** Sunucu hata kodu → metin anahtarı. */
function errorKey(e: unknown): { field?: "number" | "label"; key: string } {
  if (isApiError(e)) {
    if (e.code === "PHONE_EXISTS")
      return { field: "number", key: "office.phones.exists" };
    if (e.code === "PHONE_LIMIT") return { key: "office.phones.limit" };
    for (const d of e.details) {
      if (d.code === "telefon_gecersiz")
        return { field: "number", key: "office.phones.invalid" };
      if (d.code === "etiket_gecersiz")
        return { field: "label", key: "office.phones.label_invalid" };
    }
  }
  return { key: "office.phones.failed" };
}

/**
 * Mükellef sayfasında "Telefon numaraları" (#1145): bir mükellefin birden çok
 * numarası (sahibi, muhasebecisi, çalışanı), etiketi, rolü, birincil işareti
 * ve WhatsApp eşlemesi. Birincil numara iletişim bilgilerindeki telefondur.
 * Aynı numara ofiste başka mükellefte de varsa uyarı çıkar (yalnız ofis
 * içinde, erişilebilen mükelleflerin adıyla).
 */
export function TaxpayerPhonesSection({ engagement }: { engagement: string }) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const canWrite = can(permissions.tenant.engagements.write);
  const qc = useQueryClient();
  const [editing, setEditing] = useState<Editing>(null);
  const [removing, setRemoving] = useState<TaxpayerPhone | null>(null);

  const q = useQuery({
    queryKey: phoneKeys.list(slug, engagement),
    queryFn: () => taxpayerPhonesService.list(slug, engagement),
  });

  const applied = (data: TaxpayerPhoneList) => {
    qc.setQueryData(phoneKeys.list(slug, engagement), data);
    // Birincil numara iletişim bilgilerinde telefon olarak görünür.
    void qc.invalidateQueries({
      queryKey: contactKeys.detail(slug, engagement),
    });
  };

  const quick = useMutation({
    mutationFn: (v: { phone: TaxpayerPhone; body: TaxpayerPhoneInput }) =>
      taxpayerPhonesService.update(slug, engagement, v.phone.uuid, v.body),
    onSuccess: (data) => {
      applied(data);
      toast.success(t("office.phones.saved"));
    },
    onError: (e) => toast.error(t(errorKey(e).key)),
  });

  const remove = useMutation({
    mutationFn: (p: TaxpayerPhone) =>
      taxpayerPhonesService.remove(slug, engagement, p.uuid),
    onSuccess: (data) => {
      applied(data);
      setRemoving(null);
      toast.success(t("office.phones.saved"));
    },
    onError: () => toast.error(t("office.phones.failed")),
  });

  const items = q.data?.items ?? [];

  return (
    <section
      aria-labelledby="taxpayer-phones-title"
      className="bg-surface border-line rounded-xl border p-4 md:p-5"
      data-testid="taxpayer-phones"
    >
      <div className="mb-1 flex flex-wrap items-center justify-between gap-2">
        <h2
          id="taxpayer-phones-title"
          className="font-display text-base font-bold"
        >
          {t("office.phones.title")}
        </h2>
        {canWrite && q.data && editing === null ? (
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => setEditing({ mode: "add" })}
          >
            <Plus className="size-4" aria-hidden />
            {t("office.phones.add")}
          </Button>
        ) : null}
      </div>
      <p className="text-text-2 mb-3 text-xs">
        {t("office.phones.description")}
      </p>

      {q.isLoading ? (
        <Skeleton className="h-16 w-full" />
      ) : q.isError || !q.data ? (
        <ErrorState
          title={t("office.phones.load_failed")}
          onRetry={() => void q.refetch()}
          retryLabel={t("common.retry")}
        />
      ) : (
        <>
          {items.length === 0 && editing === null ? (
            <p className="text-text-3 text-sm">{t("office.phones.empty")}</p>
          ) : (
            <ul
              className="divide-line divide-y"
              aria-label={t("office.phones.title")}
            >
              {items.map((p) =>
                editing?.mode === "edit" && editing.phone.uuid === p.uuid ? (
                  <li key={p.uuid} className="py-3">
                    <PhoneForm
                      engagement={engagement}
                      phone={p}
                      onDone={() => setEditing(null)}
                      onSaved={applied}
                    />
                  </li>
                ) : (
                  <PhoneRow
                    key={p.uuid}
                    engagement={engagement}
                    phone={p}
                    canWrite={canWrite && editing === null}
                    busy={quick.isPending}
                    onPrimary={() =>
                      quick.mutate({ phone: p, body: { is_primary: true } })
                    }
                    onWhatsApp={(on) =>
                      quick.mutate({ phone: p, body: { whatsapp_enabled: on } })
                    }
                    onEdit={() => setEditing({ mode: "edit", phone: p })}
                    onRemove={() => setRemoving(p)}
                  />
                ),
              )}
            </ul>
          )}
          {editing?.mode === "add" ? (
            <div className="border-line mt-3 border-t pt-3">
              <PhoneForm
                engagement={engagement}
                first={items.length === 0}
                onDone={() => setEditing(null)}
                onSaved={applied}
              />
            </div>
          ) : null}
        </>
      )}

      <AlertDialog
        open={removing !== null}
        onOpenChange={(open) => (open ? null : setRemoving(null))}
      >
        <AlertDialogContent data-testid="taxpayer-phone-remove-confirm">
          <AlertDialogHeader>
            <AlertDialogTitle>
              {t("office.phones.remove_title")}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t("office.phones.remove_description", {
                number: removing ? displayPhone(removing.number) : "",
              })}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={remove.isPending}>
              {t("common.cancel")}
            </AlertDialogCancel>
            <AlertDialogAction
              disabled={remove.isPending}
              onClick={(e) => {
                e.preventDefault();
                if (removing) remove.mutate(removing);
              }}
            >
              {t("office.phones.remove")}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </section>
  );
}

function PhoneRow({
  engagement,
  phone,
  canWrite,
  busy,
  onPrimary,
  onWhatsApp,
  onEdit,
  onRemove,
}: {
  engagement: string;
  phone: TaxpayerPhone;
  canWrite: boolean;
  busy: boolean;
  onPrimary: () => void;
  onWhatsApp: (on: boolean) => void;
  onEdit: () => void;
  onRemove: () => void;
}) {
  const { t } = useLocale();
  const shown = displayPhone(phone.number);
  return (
    <li
      className="flex flex-wrap items-start gap-3 py-3"
      data-testid="taxpayer-phone"
    >
      <Phone className="text-text-3 mt-1 size-4" aria-hidden />
      <div className="min-w-0 flex-1 space-y-1">
        <div className="flex flex-wrap items-center gap-2">
          <a
            className="text-brand font-semibold hover:underline"
            href={telHref(phone.number)}
          >
            {shown}
          </a>
          {phone.is_primary ? (
            <Badge variant="success">
              <Star className="mr-1 size-3" aria-hidden />
              {t("office.phones.primary")}
            </Badge>
          ) : null}
          <Badge variant="secondary">
            {t(`office.phones.role_${phone.role}`)}
          </Badge>
          {phone.whatsapp_enabled ? null : (
            <Badge variant="outline">{t("office.phones.whatsapp_off")}</Badge>
          )}
        </div>
        {phone.label ? (
          <p className="text-text-2 text-sm">{phone.label}</p>
        ) : null}
        {phone.shared_count > 0 ? (
          <SharedWarning engagement={engagement} number={phone.number} />
        ) : null}
      </div>
      {canWrite ? (
        <div className="flex flex-wrap items-center gap-2">
          <Label className="flex items-center gap-2 text-xs font-normal">
            <Switch
              checked={phone.whatsapp_enabled}
              disabled={busy}
              aria-label={`${t("office.phones.whatsapp_toggle")}: ${shown}`}
              onCheckedChange={onWhatsApp}
            />
            {t("office.phones.whatsapp")}
          </Label>
          {phone.is_primary ? null : (
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={busy}
              onClick={onPrimary}
            >
              {t("office.phones.make_primary")}
            </Button>
          )}
          <Button
            type="button"
            variant="ghost"
            size="sm"
            aria-label={t("office.phones.edit_aria", { number: shown })}
            onClick={onEdit}
          >
            <Pencil className="size-4" aria-hidden />
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            aria-label={t("office.phones.remove_aria", { number: shown })}
            onClick={onRemove}
          >
            <Trash2 className="size-4" aria-hidden />
          </Button>
        </div>
      ) : null}
    </li>
  );
}

/** "Bu numara başka mükellefte de kayıtlı" uyarısı (ofis içi, görünen adlar). */
function SharedWarning({
  engagement,
  number,
}: {
  engagement: string;
  number: string;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const q = useQuery({
    queryKey: phoneKeys.owners(slug, number, engagement),
    queryFn: () => taxpayerPhonesService.owners(slug, number, engagement),
    staleTime: 30_000,
  });
  const owners = q.data?.owners ?? [];
  if (owners.length === 0) return null;
  const names = owners.flatMap((o) => (o.title ? [o.title] : []));
  const hidden = owners.length - names.length;
  return (
    <div
      role="status"
      className="text-warn flex items-start gap-1.5 text-xs"
      data-testid="taxpayer-phone-shared"
    >
      <AlertTriangle className="mt-0.5 size-3.5 shrink-0" aria-hidden />
      <span>
        {names.length
          ? t("office.phones.shared_with", { names: names.join(", ") })
          : null}
        {names.length && hidden ? " " : null}
        {hidden
          ? t("office.phones.shared_hidden", { count: hidden })
          : null}{" "}
        {t("office.phones.shared_hint")}
      </span>
    </div>
  );
}

function PhoneForm({
  engagement,
  phone,
  first = false,
  onDone,
  onSaved,
}: {
  engagement: string;
  phone?: TaxpayerPhone;
  first?: boolean;
  onDone: () => void;
  onSaved: (data: TaxpayerPhoneList) => void;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const [number, setNumber] = useState(phone ? displayPhone(phone.number) : "");
  const [label, setLabel] = useState(phone?.label ?? "");
  const [role, setRole] = useState<PhoneRole>(
    (phone?.role as PhoneRole | undefined) ?? "diger",
  );
  const [whatsapp, setWhatsapp] = useState(phone?.whatsapp_enabled ?? true);
  const [primary, setPrimary] = useState(phone?.is_primary ?? first);
  const [errors, setErrors] = useState<{ number?: string; label?: string }>({});

  const normalized = normalizePhoneE164(number);
  const check = useDebounce(normalized, 400);
  const owners = useQuery({
    queryKey: phoneKeys.owners(slug, check ?? "", engagement),
    queryFn: () => taxpayerPhonesService.owners(slug, check ?? "", engagement),
    enabled: !!check,
    staleTime: 30_000,
  });
  const sharedNames = (owners.data?.owners ?? []).flatMap((o) =>
    o.title ? [o.title] : [],
  );
  const sharedHidden = (owners.data?.owners.length ?? 0) - sharedNames.length;

  const save = useMutation({
    mutationFn: () => {
      const body: TaxpayerPhoneInput = {
        number: normalized ?? number,
        label: label.trim(),
        role,
        whatsapp_enabled: whatsapp,
        ...(primary ? { is_primary: true } : {}),
      };
      return phone
        ? taxpayerPhonesService.update(slug, engagement, phone.uuid, body)
        : taxpayerPhonesService.create(slug, engagement, body);
    },
    onSuccess: (data) => {
      onSaved(data);
      toast.success(t("office.phones.saved"));
      onDone();
    },
    onError: (e) => {
      const { field, key } = errorKey(e);
      if (field) setErrors({ [field]: t(key) });
      else toast.error(t(key));
    },
  });

  const submit = (ev: FormEvent) => {
    ev.preventDefault();
    if (!normalized) {
      setErrors({ number: t("office.phones.invalid") });
      return;
    }
    setErrors({});
    save.mutate();
  };

  const idp = phone ? `phone-${phone.uuid}` : "phone-new";
  return (
    <form
      className="grid gap-3 sm:grid-cols-2"
      onSubmit={submit}
      noValidate
      data-testid="taxpayer-phone-form"
    >
      <div className="space-y-1.5">
        <Label htmlFor={`${idp}-number`}>{t("office.phones.number")}</Label>
        <Input
          id={`${idp}-number`}
          type="tel"
          inputMode="tel"
          autoComplete="off"
          maxLength={40}
          placeholder="+90 555 000 00 01"
          value={number}
          aria-invalid={!!errors.number}
          aria-describedby={errors.number ? `${idp}-number-error` : undefined}
          onChange={(e) => setNumber(formatPhoneInput(e.target.value))}
        />
        {errors.number ? (
          <p
            id={`${idp}-number-error`}
            role="alert"
            className="text-danger text-sm"
          >
            {errors.number}
          </p>
        ) : null}
        {sharedNames.length || sharedHidden > 0 ? (
          <p
            role="status"
            className="text-warn flex items-start gap-1.5 text-xs"
            data-testid="taxpayer-phone-duplicate"
          >
            <AlertTriangle className="mt-0.5 size-3.5 shrink-0" aria-hidden />
            <span>
              {sharedNames.length
                ? t("office.phones.shared_with", {
                    names: sharedNames.join(", "),
                  })
                : null}
              {sharedNames.length && sharedHidden > 0 ? " " : null}
              {sharedHidden > 0
                ? t("office.phones.shared_hidden", { count: sharedHidden })
                : null}{" "}
              {t("office.phones.shared_hint")}
            </span>
          </p>
        ) : null}
      </div>
      <div className="space-y-1.5">
        <Label htmlFor={`${idp}-role`}>{t("office.phones.role")}</Label>
        <SelectField
          id={`${idp}-role`}
          value={role}
          className="w-full"
          onValueChange={(v) => setRole(v as PhoneRole)}
          options={PHONE_ROLES.map((r) => ({
            value: r,
            label: t(`office.phones.role_${r}`),
          }))}
        />
      </div>
      <div className="space-y-1.5 sm:col-span-2">
        <Label htmlFor={`${idp}-label`}>{t("office.phones.label")}</Label>
        <Input
          id={`${idp}-label`}
          type="text"
          autoComplete="off"
          maxLength={60}
          placeholder={t("office.phones.label_placeholder")}
          value={label}
          aria-invalid={!!errors.label}
          onChange={(e) => setLabel(e.target.value)}
        />
        {errors.label ? (
          <p role="alert" className="text-danger text-sm">
            {errors.label}
          </p>
        ) : null}
      </div>
      <div className="flex items-center gap-2 sm:col-span-2">
        <Checkbox
          id={`${idp}-whatsapp`}
          checked={whatsapp}
          onCheckedChange={(v) => setWhatsapp(v === true)}
        />
        <Label htmlFor={`${idp}-whatsapp`}>
          {t("office.phones.whatsapp_toggle")}
        </Label>
      </div>
      {phone?.is_primary ? null : (
        <div className="flex items-center gap-2 sm:col-span-2">
          <Checkbox
            id={`${idp}-primary`}
            checked={primary}
            onCheckedChange={(v) => setPrimary(v === true)}
          />
          <Label htmlFor={`${idp}-primary`}>
            {t("office.phones.primary_toggle")}
          </Label>
        </div>
      )}
      <p className="text-text-2 text-xs sm:col-span-2">
        {t("office.phones.hint")}
      </p>
      <div className="flex justify-end gap-2 sm:col-span-2">
        <Button type="button" variant="outline" onClick={onDone}>
          {t("common.cancel")}
        </Button>
        <Button type="submit" disabled={save.isPending}>
          {t("common.save")}
        </Button>
      </div>
    </form>
  );
}
