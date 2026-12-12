"use client";

import { ArrowDown, ArrowUp, ImageUp, Plus, Trash2 } from "lucide-react";
import { useRef } from "react";

import { DatePicker } from "@/components/ui/date-picker";
import { Button } from "@/components/ui/button";
import { Hint } from "@/components/ui/hint";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { useLocale } from "@/providers/locale-provider";

import { useSiteImageSrcs, useUploadSiteImage } from "../hooks/use-office-site";
import {
  defaultConsent,
  hasDate,
  hasImage,
  hasItems,
  move,
  SECTION_ANCHOR,
} from "../lib/blocks";
import type {
  OfficeSiteBlock,
  OfficeSiteContact,
  OfficeSiteItem,
} from "../services/office-site.service";

/** Seçili bloğun formu; alanlar blok türüne göre değişir. */
export function BlockEditor({
  block,
  disabled,
  onChange,
}: {
  block: OfficeSiteBlock;
  disabled: boolean;
  onChange: (b: OfficeSiteBlock) => void;
}) {
  const { t } = useLocale();
  const set = (patch: Partial<OfficeSiteBlock>) =>
    onChange({ ...block, ...patch });
  const id = (f: string) => `site-${block.id}-${f}`;
  return (
    <div className="flex flex-col gap-4" data-testid="site-block-editor">
      <Field id={id("title")} label={t("site.field.title")}>
        <Input
          id={id("title")}
          value={block.title}
          maxLength={120}
          disabled={disabled}
          onChange={(e) => set({ title: e.target.value })}
        />
      </Field>
      {block.kind === "banner" ? (
        <>
          <Field id={id("subtitle")} label={t("site.field.subtitle")}>
            <Input
              id={id("subtitle")}
              value={block.subtitle ?? ""}
              maxLength={240}
              disabled={disabled}
              onChange={(e) => set({ subtitle: e.target.value })}
            />
          </Field>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field id={id("button")} label={t("site.field.button_label")}>
              <Input
                id={id("button")}
                value={block.button_label ?? ""}
                maxLength={40}
                disabled={disabled}
                onChange={(e) => set({ button_label: e.target.value })}
              />
            </Field>
            <Field
              id={id("url")}
              label={t("site.field.button_url")}
              hint={t("site.field.button_url_hint", {
                anchor: `#${SECTION_ANCHOR.contact}`,
              })}
            >
              <Input
                id={id("url")}
                value={block.button_url ?? ""}
                maxLength={500}
                disabled={disabled}
                onChange={(e) => set({ button_url: e.target.value })}
              />
            </Field>
          </div>
        </>
      ) : null}
      {block.kind === "legislation" || block.kind === "signup" ? (
        <Field id={id("subtitle")} label={t("site.field.subtitle")}>
          <Input
            id={id("subtitle")}
            value={block.subtitle ?? ""}
            maxLength={240}
            disabled={disabled}
            onChange={(e) => set({ subtitle: e.target.value })}
          />
        </Field>
      ) : null}
      {block.kind === "legislation" ? (
        <p className="text-text-3 text-sm">
          {t("site.field.legislation_hint")}
        </p>
      ) : null}
      {block.kind === "signup" ? (
        <>
          <Field
            id={id("consent")}
            label={t("site.field.consent")}
            hint={t("site.field.consent_hint")}
          >
            <Textarea
              id={id("consent")}
              value={block.text ?? ""}
              maxLength={4000}
              rows={4}
              disabled={disabled}
              onChange={(e) => set({ text: e.target.value })}
            />
          </Field>
          {!block.text?.trim() ? (
            <Button
              variant="outline"
              size="sm"
              className="self-start"
              disabled={disabled}
              onClick={() => set({ text: defaultConsent })}
            >
              {t("site.field.consent_default")}
            </Button>
          ) : null}
          <p className="text-text-3 text-sm">{t("site.field.signup_hint")}</p>
        </>
      ) : null}
      {hasImage(block.kind) ? (
        <ImageField
          id={id("image")}
          image={block.image}
          disabled={disabled}
          onChange={(image) => set({ image })}
        />
      ) : null}
      {block.kind === "about" ? (
        <Field
          id={id("text")}
          label={t("site.field.text")}
          hint={t("site.field.text_hint")}
        >
          <Textarea
            id={id("text")}
            value={block.text ?? ""}
            maxLength={4000}
            rows={8}
            disabled={disabled}
            onChange={(e) => set({ text: e.target.value })}
          />
        </Field>
      ) : null}
      {hasItems(block.kind) ? (
        <ItemsEditor
          block={block}
          disabled={disabled}
          onChange={(items) => set({ items })}
        />
      ) : null}
      {block.kind === "contact" ? (
        <ContactEditor
          id={id("c")}
          contact={block.contact ?? {}}
          disabled={disabled}
          onChange={(contact) => set({ contact })}
        />
      ) : null}
    </div>
  );
}

/** Blok görseli: yükle, değiştir, kaldır (üst bant ve "Hakkımızda"). */
function ImageField({
  id,
  image,
  disabled,
  onChange,
}: {
  id: string;
  image?: string;
  disabled: boolean;
  onChange: (image: string | undefined) => void;
}) {
  const { t } = useLocale();
  const upload = useUploadSiteImage();
  const file = useRef<HTMLInputElement>(null);
  const srcs = useSiteImageSrcs(image ? [image] : []);
  const src = image ? srcs[image] : undefined;
  return (
    <div className="flex flex-col gap-1.5" data-testid="site-image-field">
      <Label htmlFor={id}>{t("site.field.image")}</Label>
      {src ? (
        // Önizleme: nesne adresi (ofis başlığıyla indirilmiş görsel).
        // eslint-disable-next-line @next/next/no-img-element
        <img
          src={src}
          alt={t("site.field.image")}
          className="aspect-[16/9] w-full max-w-sm rounded-md border object-cover"
          data-testid="site-image-preview"
        />
      ) : null}
      <div className="flex flex-wrap gap-2">
        <input
          ref={file}
          id={id}
          type="file"
          accept="image/png,image/jpeg,image/webp"
          className="sr-only"
          onChange={(e) => {
            const f = e.target.files?.[0];
            e.target.value = "";
            if (f) upload.mutate(f, { onSuccess: (img) => onChange(img.uuid) });
          }}
          data-testid="site-image-input"
        />
        <Button
          variant="outline"
          size="sm"
          disabled={disabled || upload.isPending}
          onClick={() => file.current?.click()}
        >
          <ImageUp className="size-4" aria-hidden />
          {upload.isPending
            ? t("site.field.image_uploading")
            : image
              ? t("site.field.image_change")
              : t("site.field.image_upload")}
        </Button>
        {image ? (
          <Button
            variant="ghost"
            size="sm"
            disabled={disabled}
            onClick={() => onChange(undefined)}
          >
            {t("site.field.image_remove")}
          </Button>
        ) : null}
      </div>
      <p className="text-text-3 text-xs">{t("site.field.image_hint")}</p>
    </div>
  );
}

function Field({
  id,
  label,
  hint,
  children,
}: {
  id: string;
  label: string;
  hint?: string;
  children: React.ReactNode;
}) {
  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor={id}>{label}</Label>
      {children}
      {hint ? <p className="text-text-3 text-xs">{hint}</p> : null}
    </div>
  );
}

function ItemsEditor({
  block,
  disabled,
  onChange,
}: {
  block: OfficeSiteBlock;
  disabled: boolean;
  onChange: (items: OfficeSiteItem[]) => void;
}) {
  const { t } = useLocale();
  const items = block.items ?? [];
  const k = block.kind as "services" | "team" | "announcements" | "articles";
  const update = (i: number, patch: Partial<OfficeSiteItem>) =>
    onChange(items.map((it, j) => (j === i ? { ...it, ...patch } : it)));
  return (
    <div className="flex flex-col gap-3">
      {items.map((it, i) => {
        const id = `site-${block.id}-item-${i}`;
        return (
          <div
            key={i}
            className="flex flex-col gap-3 rounded-md border p-3"
            data-testid="site-item"
          >
            <div className="flex items-end gap-2">
              <div className="flex-1">
                <Field id={`${id}-title`} label={t(`site.item.${k}_title`)}>
                  <Input
                    id={`${id}-title`}
                    value={it.title}
                    maxLength={120}
                    disabled={disabled}
                    onChange={(e) => update(i, { title: e.target.value })}
                  />
                </Field>
              </div>
              <ItemButtons
                disabled={disabled}
                first={i === 0}
                last={i === items.length - 1}
                onMove={(d) => onChange(move(items, i, d))}
                onRemove={() => onChange(items.filter((_, j) => j !== i))}
              />
            </div>
            {hasDate(block.kind) ? (
              <Field id={`${id}-date`} label={t("site.item.date")}>
                <DatePicker
                  id={`${id}-date`}
                  value={it.date ?? ""}
                  disabled={disabled}
                  onChange={(v) => update(i, { date: v || undefined })}
                />
              </Field>
            ) : null}
            <Field id={`${id}-text`} label={t(`site.item.${k}_text`)}>
              {k === "team" ? (
                <Input
                  id={`${id}-text`}
                  value={it.text ?? ""}
                  maxLength={1000}
                  disabled={disabled}
                  onChange={(e) => update(i, { text: e.target.value })}
                />
              ) : (
                <Textarea
                  id={`${id}-text`}
                  value={it.text ?? ""}
                  maxLength={1000}
                  rows={3}
                  disabled={disabled}
                  onChange={(e) => update(i, { text: e.target.value })}
                />
              )}
            </Field>
          </div>
        );
      })}
      <Button
        variant="outline"
        size="sm"
        className="self-start"
        disabled={disabled || items.length >= 20}
        onClick={() => onChange([...items, { title: "" }])}
        data-testid="site-add-item"
      >
        <Plus className="size-4" aria-hidden />
        {t(`site.item.${k}_add`)}
      </Button>
    </div>
  );
}

export function ItemButtons({
  disabled,
  first,
  last,
  onMove,
  onRemove,
}: {
  disabled: boolean;
  first: boolean;
  last: boolean;
  onMove: (dir: -1 | 1) => void;
  onRemove: () => void;
}) {
  const { t } = useLocale();
  return (
    <div className="flex shrink-0 gap-1">
      <Hint label={t("site.move_up")}>
        <Button
          size="icon"
          variant="ghost"
          aria-label={t("site.move_up")}
          disabled={disabled || first}
          onClick={() => onMove(-1)}
        >
          <ArrowUp className="size-4" aria-hidden />
        </Button>
      </Hint>
      <Hint label={t("site.move_down")}>
        <Button
          size="icon"
          variant="ghost"
          aria-label={t("site.move_down")}
          disabled={disabled || last}
          onClick={() => onMove(1)}
        >
          <ArrowDown className="size-4" aria-hidden />
        </Button>
      </Hint>
      <Hint label={t("site.remove")}>
        <Button
          size="icon"
          variant="ghost"
          aria-label={t("site.remove")}
          disabled={disabled}
          onClick={onRemove}
        >
          <Trash2 className="size-4" aria-hidden />
        </Button>
      </Hint>
    </div>
  );
}

function ContactEditor({
  id,
  contact,
  disabled,
  onChange,
}: {
  id: string;
  contact: OfficeSiteContact;
  disabled: boolean;
  onChange: (c: OfficeSiteContact) => void;
}) {
  const { t } = useLocale();
  const field = (
    key: keyof OfficeSiteContact,
    opts: { type?: string; hint?: string; max: number },
  ) => (
    <Field
      id={`${id}-${key}`}
      label={t(`site.contact.${key}`)}
      hint={opts.hint}
    >
      <Input
        id={`${id}-${key}`}
        type={opts.type ?? "text"}
        value={contact[key] ?? ""}
        maxLength={opts.max}
        disabled={disabled}
        onChange={(e) =>
          onChange({ ...contact, [key]: e.target.value || undefined })
        }
      />
    </Field>
  );
  return (
    <div className="flex flex-col gap-4">
      <Field id={`${id}-address`} label={t("site.contact.address")}>
        <Textarea
          id={`${id}-address`}
          value={contact.address ?? ""}
          maxLength={300}
          rows={3}
          disabled={disabled}
          onChange={(e) =>
            onChange({ ...contact, address: e.target.value || undefined })
          }
        />
      </Field>
      <div className="grid gap-4 sm:grid-cols-2">
        {field("phone", { type: "tel", max: 20 })}
        {field("email", { type: "email", max: 254 })}
      </div>
      {field("map_url", { hint: t("site.contact.map_url_hint"), max: 500 })}
      {field("whatsapp", {
        type: "tel",
        hint: t("site.contact.whatsapp_hint"),
        max: 20,
      })}
    </div>
  );
}
