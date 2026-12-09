"use client";

import { useState } from "react";

import { EntitySectionCard } from "@/components/entity";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import {
  DEFAULT_DUE_DAYS,
  DOC_REQUEST_TEMPLATES_SETTING,
  type DocRequestTemplate,
  readOfficeTemplates,
  TEMPLATE_LIMITS,
} from "@/features/office/lib/doc-request-templates";
import {
  usePatchTenantSettings,
  useTenantSettings,
} from "@/features/tenant/hooks/use-tenant-admin";
import { useLocale } from "@/providers/locale-provider";

/**
 * Ayarlar → Belge istekleri → Ofisin şablonları: "Belge iste" formunda hazır
 * şablonların önünde görünen tek tıklık şablonlar. Başlıkta `{ay}` seçili
 * dönemin adıyla ("Kasım 2026") değişir. Backend sınırları doğrular.
 */
export function DocRequestTemplatesSetting({
  slug,
  canWrite,
}: {
  slug: string;
  canWrite: boolean;
}) {
  const { t } = useLocale();
  const query = useTenantSettings(slug);
  const patch = usePatchTenantSettings(slug);
  const list = readOfficeTemplates(
    query.data?.settings as Record<string, unknown> | undefined,
  );
  const [title, setTitle] = useState("");
  const [note, setNote] = useState("");
  const [days, setDays] = useState(String(DEFAULT_DUE_DAYS));

  const save = (next: DocRequestTemplate[], after?: () => void) =>
    patch.mutate(
      { settings: { [DOC_REQUEST_TEMPLATES_SETTING]: next } },
      { onSuccess: after },
    );
  const dueDays = Number(days);
  const validDays =
    Number.isInteger(dueDays) &&
    dueDays >= 1 &&
    dueDays <= TEMPLATE_LIMITS.dueDays;
  const busy = !canWrite || !query.data || patch.isPending;

  return (
    <EntitySectionCard title={t("tenant.doc_request_templates_title")}>
      <p className="text-text-2 mb-3 text-sm">
        {t("tenant.doc_request_templates_hint")}
      </p>
      {list.length === 0 ? (
        <p className="text-text-3 mb-3 text-sm">
          {t("tenant.doc_request_templates_empty")}
        </p>
      ) : (
        <ul
          className="divide-line mb-3 divide-y"
          data-testid="doc-request-templates-list"
        >
          {list.map((x, i) => (
            <li
              key={`${x.title}-${i}`}
              className="flex items-start justify-between gap-3 py-2 text-sm"
            >
              <span className="min-w-0">
                <span className="block font-medium">{x.title}</span>
                {x.note ? (
                  <span className="text-text-2 block text-xs">{x.note}</span>
                ) : null}
                <span className="text-text-3 block text-xs">
                  {t("tenant.doc_request_templates_due", {
                    count: x.due_days ?? DEFAULT_DUE_DAYS,
                  })}
                </span>
              </span>
              {canWrite ? (
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={busy}
                  onClick={() => save(list.filter((_, j) => j !== i))}
                >
                  {t("tenant.doc_request_templates_remove")}
                </Button>
              ) : null}
            </li>
          ))}
        </ul>
      )}
      {canWrite && list.length < TEMPLATE_LIMITS.count ? (
        <form
          className="space-y-3"
          data-testid="doc-request-template-form"
          onSubmit={(e) => {
            e.preventDefault();
            save(
              [
                ...list,
                { title: title.trim(), note: note.trim(), due_days: dueDays },
              ],
              () => {
                setTitle("");
                setNote("");
                setDays(String(DEFAULT_DUE_DAYS));
              },
            );
          }}
        >
          <div className="space-y-1.5">
            <Label htmlFor="doc-request-template-title">
              {t("tenant.doc_request_templates_title_label")}
            </Label>
            <Input
              id="doc-request-template-title"
              value={title}
              maxLength={TEMPLATE_LIMITS.title}
              placeholder={t("tenant.doc_request_templates_title_placeholder")}
              onChange={(e) => setTitle(e.target.value)}
            />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="doc-request-template-note">
              {t("tenant.doc_request_templates_note_label")}
            </Label>
            <Textarea
              id="doc-request-template-note"
              value={note}
              rows={2}
              maxLength={TEMPLATE_LIMITS.note}
              onChange={(e) => setNote(e.target.value)}
            />
          </div>
          <div className="max-w-40 space-y-1.5">
            <Label htmlFor="doc-request-template-days">
              {t("tenant.doc_request_templates_days_label")}
            </Label>
            <Input
              id="doc-request-template-days"
              type="number"
              inputMode="numeric"
              min={1}
              max={TEMPLATE_LIMITS.dueDays}
              value={days}
              onChange={(e) => setDays(e.target.value)}
            />
          </div>
          <div className="flex justify-end">
            <Button
              type="submit"
              size="sm"
              disabled={busy || title.trim() === "" || !validDays}
            >
              {t("tenant.doc_request_templates_add")}
            </Button>
          </div>
        </form>
      ) : null}
    </EntitySectionCard>
  );
}
