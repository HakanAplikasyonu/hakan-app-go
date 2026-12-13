"use client";

import { type ReactNode, useId } from "react";

import { InfoHint } from "@/components/ui/hint";
import { Label } from "@/components/ui/label";
import { SelectField } from "@/components/ui/select-field";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import { formatAmount, formatMoney } from "../lib/decimal";
import type { DataWarning, Invoice, Severity } from "../types";

/** Tutar, hesap kodu, VKN, ETTN: JetBrains Mono + hizalı rakam (arayüz v1). */
export function Figure({
  children,
  className,
}: {
  children: ReactNode;
  className?: string;
}) {
  return <span className={cn("figure", className)}>{children}</span>;
}

export function Money({
  value,
  currency = "TRY",
  className,
}: {
  value: string;
  currency?: string;
  className?: string;
}) {
  return (
    <Figure className={cn("whitespace-nowrap", className)}>
      {formatMoney(value, currency)}
    </Figure>
  );
}

// Tasarımdaki pill-* renkleri: tint zemin + aynı ailenin metin token'ı
// (dört temada 4.5:1; saydam karışım gri zeminde yetmiyordu).
const severityClass: Record<Severity, string> = {
  info: "bg-brand-tint text-brand-text",
  warning: "bg-warn-tint text-warn",
  blocker: "bg-danger-tint text-danger",
};

export function SeverityBadge({ severity }: { severity: Severity }) {
  const { t } = useLocale();
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1.5 rounded-md px-2 py-0.5 text-xs font-medium whitespace-nowrap",
        severityClass[severity],
      )}
    >
      <span className="size-1.5 rounded-full bg-current" aria-hidden />
      {t(`office.severity_${severity}`)}
    </span>
  );
}

const statusClass: Record<Invoice["status"], string> = {
  new: "bg-secondary text-secondary-foreground",
  in_review: "bg-status-review/20 text-amber-800 dark:text-status-review",
  approved: "bg-status-approved/12 text-status-approved",
};

export function InvoiceStatusBadge({ status }: { status: Invoice["status"] }) {
  const { t } = useLocale();
  return (
    <span
      className={cn(
        "inline-flex items-center rounded-md px-2 py-0.5 text-xs font-medium whitespace-nowrap",
        statusClass[status],
      )}
    >
      {t(`office.invoice_status_${status}`)}
    </span>
  );
}

export function WarningStatusLabel({
  status,
}: {
  status: DataWarning["status"];
}) {
  const { t } = useLocale();
  return (
    <span className="text-muted-foreground text-xs">
      {t(`office.warning_status_${status}`)}
    </span>
  );
}

/**
 * Uyarı metni: `params.variant` varsa önce `office.warning.<KOD>.<variant>`
 * (ör. olağandışı tutarda "party_incoming": "Bu cariden ... gelen"), yoksa
 * `office.warning.<KOD>`. Doldurulmamış yer tutucu kullanıcıya gösterilmez
 * (#576): kural kısa adıyla, o da yoksa yer tutucusuz yazılır. Bilinmeyen kod
 * null döner (çağıran ham kodu gösterir).
 */
export function resolveWarningMessage(
  t: (key: string, params?: Record<string, string | number>) => string,
  code: string,
  params: Record<string, string>,
): string | null {
  const key = `office.warning.${code}`;
  let msg = key;
  if (params.variant) {
    const variantKey = `${key}.${params.variant}`;
    const v = t(variantKey, params);
    if (v !== variantKey) msg = v;
  }
  if (msg === key) msg = t(key, params);
  if (msg === key) return null;
  if (/\{\{\w+\}\}/.test(msg)) {
    const groupKey = `office.warning_group.${code}`;
    const group = t(groupKey);
    return group !== groupKey
      ? group
      : msg.replace(/\s*\{\{\w+\}\}/g, "").trim();
  }
  return msg;
}

/** Uyarı metni koddan üretilir (paket 05). Bilinmeyen kod ham gösterilir. */
export function useWarningText() {
  const { t } = useLocale();
  return (w: Pick<DataWarning, "code" | "params">) => {
    const params = Object.fromEntries(
      Object.entries(w.params).map(([k, v]) => [
        k,
        /^-?\d+\.\d{1,4}$/.test(v) ? formatAmount(v) : v,
      ]),
    );
    return resolveWarningMessage(t, w.code, params) ?? w.code;
  };
}

export function Panel({
  id,
  title,
  description,
  details,
  actions,
  children,
  className,
}: {
  /** Bağlantıyla doğrudan bölüme gelinir (#566). */
  id?: string;
  title?: ReactNode;
  description?: ReactNode;
  /** Açıklamanın ayrıntısı: "?" ipucunda (açıklama tek satır kalır). */
  details?: ReactNode;
  actions?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  return (
    <section
      id={id}
      tabIndex={id ? -1 : undefined}
      className={cn(
        "bg-card text-card-foreground scroll-mt-20 rounded-xl border outline-none",
        className,
      )}
    >
      {title || actions ? (
        <header className="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-3">
          <div>
            {title ? <h2 className="text-sm font-semibold">{title}</h2> : null}
            {description ? (
              <p className="text-muted-foreground flex items-center gap-1 text-xs">
                <span>{description}</span>
                {details ? <InfoHint>{details}</InfoHint> : null}
              </p>
            ) : null}
          </div>
          {actions}
        </header>
      ) : null}
      {children}
    </section>
  );
}

/**
 * Özet kartı: küçük başlık, büyük değer ve isteğe bağlı alt satır. Sayfa
 * başındaki özet satırı yerine yan yana kartlar (efor gibi).
 */
export function StatTile({
  label,
  value,
  hint,
  tone,
  testId,
}: {
  label: ReactNode;
  value: ReactNode;
  hint?: ReactNode;
  tone?: "ok" | "danger";
  testId?: string;
}) {
  return (
    <div
      className="bg-card text-card-foreground flex min-w-0 flex-col gap-1 rounded-xl border px-4 py-3"
      data-testid={testId}
    >
      <span className="text-muted-foreground truncate text-xs font-medium">
        {label}
      </span>
      <span
        className={cn(
          "figure truncate text-xl font-semibold tracking-tight",
          tone === "ok" && "text-ok",
          tone === "danger" && "text-danger",
        )}
      >
        {value}
      </span>
      {hint ? (
        <span className="text-muted-foreground truncate text-xs">{hint}</span>
      ) : null}
    </div>
  );
}

export function FilterSelect<T extends string>({
  label,
  value,
  onChange,
  options,
}: {
  label: string;
  value: T;
  onChange: (v: T) => void;
  options: { value: T; label: string }[];
}) {
  const id = useId();
  return (
    <div className="flex max-w-full min-w-0 items-center gap-2 text-xs">
      <Label
        htmlFor={id}
        className="text-muted-foreground shrink-0 text-xs font-normal"
      >
        {label}
      </Label>
      <SelectField
        id={id}
        size="sm"
        value={value}
        onValueChange={(v) => onChange(v as T)}
        options={options}
      />
    </div>
  );
}
