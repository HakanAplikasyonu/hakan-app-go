"use client";

import { Loader2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { FieldLegend, FieldSet } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { SelectField } from "@/components/ui/select-field";
import { Skeleton } from "@/components/ui/skeleton";
import { permissions } from "@/config/permissions";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import { useCariOpening, usePutCariOpening } from "../hooks/use-luca-plan";
import {
  cariExample,
  cariOpeningError,
  type CariOpeningDraft,
} from "../lib/cari-opening";
import type { CariOpening } from "../services/luca-plan.service";
import { Panel } from "./office-ui";

const METHODS: CariOpeningDraft["method"][] = [
  "sequential",
  "tax_id",
  "first_letter",
  "fixed",
];

function toDraft(o?: CariOpening): CariOpeningDraft {
  return {
    method: o?.method ?? "sequential",
    prefix: o?.prefix ?? "",
    fixedCode: o?.fixed_code ?? "",
  };
}

function toInput(d: CariOpeningDraft): CariOpening {
  return {
    method: d.method,
    prefix: d.prefix.trim(),
    fixed_code: d.method === "fixed" ? d.fixedCode.trim() : "",
  };
}

function Side({
  main,
  title,
  draft,
  onChange,
  disabled,
}: {
  main: "120" | "320";
  title: string;
  draft: CariOpeningDraft;
  onChange: (d: CariOpeningDraft) => void;
  disabled: boolean;
}) {
  const { t } = useLocale();
  const error = cariOpeningError(main, draft);
  const example = cariExample(main, draft);
  const id = `cari-opening-${main}`;
  return (
    <FieldSet className="gap-3 rounded-lg border p-3">
      <FieldLegend className="px-1 text-sm font-medium">{title}</FieldLegend>
      <div className="flex flex-wrap items-end gap-3">
        <div className="space-y-1">
          <Label htmlFor={`${id}-method`} className="text-xs">
            {t("office.cari_opening.method")}
          </Label>
          <SelectField
            id={`${id}-method`}
            value={draft.method}
            disabled={disabled}
            onValueChange={(v) =>
              onChange({ ...draft, method: v as CariOpeningDraft["method"] })
            }
            options={METHODS.map((m) => ({
              value: m,
              label: t(`office.cari_opening.method_${m}`),
            }))}
          />
        </div>
        {draft.method !== "fixed" ? (
          <div className="space-y-1">
            <Label htmlFor={`${id}-prefix`} className="text-xs">
              {t("office.cari_opening.prefix")}
            </Label>
            <Input
              id={`${id}-prefix`}
              className="w-32 font-mono"
              placeholder={`${main}.10`}
              value={draft.prefix}
              disabled={disabled}
              aria-invalid={error === "prefix"}
              onChange={(e) => onChange({ ...draft, prefix: e.target.value })}
            />
          </div>
        ) : (
          <div className="space-y-1">
            <Label htmlFor={`${id}-fixed`} className="text-xs">
              {t("office.cari_opening.fixed_code")}
            </Label>
            <Input
              id={`${id}-fixed`}
              className="w-36 font-mono"
              placeholder={`${main}.01.999`}
              value={draft.fixedCode}
              disabled={disabled}
              aria-invalid={error === "fixed"}
              onChange={(e) =>
                onChange({ ...draft, fixedCode: e.target.value })
              }
            />
          </div>
        )}
        <p className="text-muted-foreground pb-2 text-sm" aria-live="polite">
          {t("office.cari_opening.example")}{" "}
          <code className="text-foreground font-mono">{example || "—"}</code>
        </p>
      </div>
      <p className="text-muted-foreground text-xs">
        {t(`office.cari_opening.hint_${draft.method}`)}
      </p>
      {error ? (
        <p className="text-status-blocking text-xs">
          {t(`office.cari_opening.error_${error}`, { main })}
        </p>
      ) : null}
    </FieldSet>
  );
}

/**
 * Cari bulunamazsa açılış yöntemi (#1167): yeni carinin alt hesap kodu
 * alıcılar (120, satış faturaları) ve satıcılar (320, alış faturaları) için
 * ayrı ayrı seçilir; yanında örnek kod görünür. Varsayılan "sıradaki kod"
 * bugünkü davranıştır.
 */
export function CariOpeningPanel({ engagement }: { engagement: string }) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const canWrite = can(permissions.tenant.accountPlan.write);
  const query = useCariOpening(slug, engagement);
  const save = usePutCariOpening(slug, engagement);
  const [draft, setDraft] = useState<{
    key: string;
    customer: CariOpeningDraft;
    supplier: CariOpeningDraft;
  } | null>(null);
  const data = query.data;
  // Mükellef değişince taslak sıfırlanır.
  const current =
    draft && draft.key === engagement
      ? draft
      : {
          key: engagement,
          customer: toDraft(data?.customer),
          supplier: toDraft(data?.supplier),
        };
  const dirty = draft !== null && draft.key === engagement;
  const invalid =
    cariOpeningError("120", current.customer) !== null ||
    cariOpeningError("320", current.supplier) !== null;
  const busy = !canWrite || save.isPending || !data;

  return (
    <Panel
      id="cari-opening"
      title={t("office.cari_opening.title")}
      description={t("office.cari_opening.description")}
    >
      <div className="space-y-3 p-4">
        {query.isLoading ? (
          <Skeleton className="h-24 w-full" />
        ) : (
          <>
            <Side
              main="120"
              title={t("office.cari_opening.customer")}
              draft={current.customer}
              disabled={busy}
              onChange={(customer) => setDraft({ ...current, customer })}
            />
            <Side
              main="320"
              title={t("office.cari_opening.supplier")}
              draft={current.supplier}
              disabled={busy}
              onChange={(supplier) => setDraft({ ...current, supplier })}
            />
            {canWrite ? (
              <div className="flex justify-end">
                <Button
                  size="sm"
                  disabled={busy || !dirty || invalid}
                  onClick={() =>
                    save.mutate(
                      {
                        customer: toInput(current.customer),
                        supplier: toInput(current.supplier),
                      },
                      {
                        onSuccess: () => {
                          setDraft(null);
                          toast.success(t("office.cari_opening.saved"));
                        },
                      },
                    )
                  }
                >
                  {save.isPending ? (
                    <Loader2 className="size-4 animate-spin" />
                  ) : null}
                  {t("office.cari_opening.save")}
                </Button>
              </div>
            ) : null}
          </>
        )}
      </div>
    </Panel>
  );
}
