"use client";

import { Check, Download, ImageUp, Loader2 } from "lucide-react";
import { useMemo, useRef, useState } from "react";
import { toast } from "sonner";

import { ErrorState } from "@/components/common/error-state";
import { Loading } from "@/components/common/loading";
import { EntityPage, EntitySectionCard } from "@/components/entity";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { TabStrip, TabStripItem } from "@/components/ui/tab-strip";
import { Textarea } from "@/components/ui/textarea";
import { permissions } from "@/config/permissions";
import { TenantForbidden } from "@/features/tenant/components/tenant-forbidden";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { resolveLogoSrc } from "@/lib/branding/logo-url";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import {
  useBrandKit,
  useDeleteBrandLogo,
  useSaveBrandKit,
  useUploadBrandLogo,
} from "../hooks/use-brand-kit";
import {
  BRAND_FONTS,
  PALETTES,
  fontStack,
  isHexColor,
  turkishDate,
  websiteLabel,
} from "../lib/brand";
import { shareText } from "../lib/share-text";
import {
  saveBlob,
  squareCardBlob,
  loadImage,
  type CardFormat,
} from "../lib/square-card";
import {
  brandKitService,
  type BrandKitInput,
  type BrandKitView,
  type LogoVariant,
} from "../services/brand-kit.service";
import { SignatureSection } from "./signature-section";
import {
  DarkMarkPreview,
  LetterheadPreview,
  MessagePreview,
  SquareCardPreview,
  type PreviewBrand,
} from "./brand-preview";

/**
 * `/t/{slug}/kurumsal-kimlik` (#1167): ofisin logosu, renkleri, yazı tipi,
 * sloganı ve iletişim bilgileri. Sağda canlı önizleme: antetli kağıt, kare
 * gönderi ve WhatsApp mesajı aynı setten çizilir.
 */
export function BrandKitPage() {
  const { t } = useLocale();
  const { can } = usePermission();
  const query = useBrandKit();

  return (
    <EntityPage
      title={t("brandkit.title")}
      description={t("brandkit.description")}
      permission={permissions.tenant.settings.read}
      forbiddenFallback={<TenantForbidden />}
    >
      {query.isPending ? (
        <Loading />
      ) : query.isError ? (
        <ErrorState
          title={t("brandkit.load_failed")}
          onRetry={() => void query.refetch()}
        />
      ) : (
        <Editor
          key={query.data.saved ? "saved" : "new"}
          view={query.data}
          canWrite={can(permissions.tenant.settings.write)}
        />
      )}
    </EntityPage>
  );
}

function toInput(v: BrandKitView): BrandKitInput {
  return {
    primary_color: v.primary_color,
    secondary_color: v.secondary_color,
    accent_color: v.accent_color ?? null,
    font: v.font,
    slogan: v.slogan,
    phone: v.phone,
    email: v.email,
    website: websiteLabel(v.website),
    address: v.address,
    public_index: v.public_index,
  };
}

/** Backend ContactLine ile aynı: telefon · e-posta · web · adres. */
export function contactLine(k: BrandKitInput): string {
  return [k.phone, k.email, websiteLabel(k.website ?? ""), k.address]
    .map((v) => (v ?? "").replace(/\n/g, ", ").trim())
    .filter(Boolean)
    .join(" · ");
}

type PreviewTab = "letterhead" | "card" | "story" | "message";

function Editor({ view, canWrite }: { view: BrandKitView; canWrite: boolean }) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const [draft, setDraft] = useState<BrandKitInput>(() => toInput(view));
  const [tab, setTab] = useState<PreviewTab>("letterhead");
  const [downloading, setDownloading] = useState<
    "pdf" | "square" | "story" | null
  >(null);
  const save = useSaveBrandKit();
  const upload = useUploadBrandLogo();
  const removeLogo = useDeleteBrandLogo();

  const dirty = JSON.stringify(draft) !== JSON.stringify(toInput(view));
  const colorsOk =
    isHexColor(draft.primary_color) && isHexColor(draft.secondary_color);
  const busy = save.isPending || upload.isPending || removeLogo.isPending;
  const disabled = !canWrite || busy;

  const logoLight = resolveLogoSrc(view.logo_light_url);
  const logoDark = resolveLogoSrc(view.logo_dark_url);
  const primary = colorsOk ? draft.primary_color : view.primary_color;
  const secondary = colorsOk ? draft.secondary_color : view.secondary_color;
  const brand: PreviewBrand = {
    name: view.name,
    primary,
    secondary,
    font: draft.font ?? "modern",
    slogan: (draft.slogan ?? "").trim(),
    contact: contactLine(draft),
    logoLight,
    logoDark,
  };
  const sample = {
    kind: t("brandkit.sample_kind"),
    title: t("brandkit.sample_title"),
    note: t("brandkit.sample_note"),
    date: turkishDate(new Date().toISOString().slice(0, 10)),
  };
  const cardInput = useMemo(
    () => ({
      primary,
      secondary,
      font: brand.font,
      office: view.name,
      contact: brand.contact,
      kind: sample.kind,
      title: sample.title,
      date: sample.date,
    }),
    [
      primary,
      secondary,
      brand.font,
      view.name,
      brand.contact,
      sample.kind,
      sample.title,
      sample.date,
    ],
  );

  const set = (patch: Partial<BrandKitInput>) =>
    setDraft((d) => ({ ...d, ...patch }));

  const submit = () =>
    save.mutate(
      { ...draft, website: (draft.website ?? "").trim() },
      { onSuccess: () => toast.success(t("brandkit.saved")) },
    );

  const downloadLetterhead = async () => {
    setDownloading("pdf");
    try {
      saveBlob(await brandKitService.letterhead(slug), "antetli-kagit.pdf");
    } catch {
      toast.error(t("brandkit.download_failed"));
    } finally {
      setDownloading(null);
    }
  };
  const downloadCard = async (format: CardFormat) => {
    setDownloading(format);
    try {
      const logo = await loadImage(logoDark ?? logoLight);
      saveBlob(
        await squareCardBlob({ ...cardInput, logo }, format),
        format === "story" ? "hikaye.png" : "kare-gonderi.png",
      );
    } catch {
      toast.error(t("brandkit.download_failed"));
    } finally {
      setDownloading(null);
    }
  };

  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-6 lg:grid-cols-[minmax(0,1fr)_400px]">
      <div className="flex flex-col gap-6">
        <EntitySectionCard title={t("brandkit.logos")}>
          <div className="grid gap-4 sm:grid-cols-2">
            <LogoField
              variant="light"
              src={logoLight}
              disabled={disabled}
              onUpload={(file) => upload.mutate({ variant: "light", file })}
              onRemove={() => removeLogo.mutate("light")}
            />
            <LogoField
              variant="dark"
              src={logoDark}
              disabled={disabled}
              onUpload={(file) => upload.mutate({ variant: "dark", file })}
              onRemove={() => removeLogo.mutate("dark")}
            />
          </div>
          <p className="text-text-3 mt-3 text-xs">{t("brandkit.logo_hint")}</p>
        </EntitySectionCard>

        <EntitySectionCard title={t("brandkit.colors")}>
          <div className="flex flex-col gap-4">
            <div className="flex flex-col gap-2">
              <span className="text-text-2 text-xs font-medium">
                {t("brandkit.palettes")}
              </span>
              <div
                className="grid grid-cols-2 gap-2 sm:grid-cols-4"
                role="group"
                aria-label={t("brandkit.palettes")}
              >
                {PALETTES.map((p) => {
                  const on =
                    draft.primary_color.toLowerCase() === p.primary &&
                    draft.secondary_color.toLowerCase() === p.secondary;
                  return (
                    <Button
                      key={p.id}
                      variant="ghost"
                      disabled={disabled}
                      aria-pressed={on}
                      onClick={() =>
                        set({
                          primary_color: p.primary,
                          secondary_color: p.secondary,
                        })
                      }
                      className={cn(
                        "h-auto flex-col items-stretch gap-1.5 rounded-lg border p-1.5 text-left font-normal whitespace-normal",
                        on
                          ? "border-brand ring-brand/30 ring-2"
                          : "hover:bg-muted/50",
                      )}
                      data-testid={`brand-palette-${p.id}`}
                    >
                      <span className="flex h-8 w-full overflow-hidden rounded-md">
                        <span
                          className="h-full flex-[3]"
                          style={{ background: p.primary }}
                        />
                        <span
                          className="h-full flex-1"
                          style={{ background: p.secondary }}
                        />
                      </span>
                      <span className="flex items-center gap-1 px-0.5 text-xs">
                        {on ? (
                          <Check
                            className="text-brand-text size-3.5 shrink-0"
                            aria-hidden
                          />
                        ) : null}
                        <span className="truncate">
                          {t(`brandkit.palette_${p.id}`)}
                        </span>
                      </span>
                    </Button>
                  );
                })}
              </div>
            </div>
            <div className="grid gap-4 sm:grid-cols-2">
              <ColorField
                id="brand-primary"
                label={t("brandkit.primary")}
                value={draft.primary_color}
                disabled={disabled}
                onChange={(v) => set({ primary_color: v })}
              />
              <ColorField
                id="brand-secondary"
                label={t("brandkit.secondary")}
                value={draft.secondary_color}
                disabled={disabled}
                onChange={(v) => set({ secondary_color: v })}
              />
            </div>
            {!colorsOk ? (
              <p className="text-destructive text-xs">
                {t("brandkit.color_invalid")}
              </p>
            ) : null}
          </div>
        </EntitySectionCard>

        <EntitySectionCard title={t("brandkit.font")}>
          <div
            className="grid grid-cols-2 gap-2 sm:grid-cols-4"
            role="group"
            aria-label={t("brandkit.font")}
          >
            {BRAND_FONTS.map((f) => (
              <Button
                key={f}
                variant="outline"
                aria-pressed={draft.font === f}
                disabled={disabled}
                onClick={() => set({ font: f })}
                className={cn(
                  "flex h-auto flex-col items-start gap-1 rounded-lg p-3 text-left font-normal transition",
                  draft.font === f
                    ? "border-brand ring-brand/30 ring-2"
                    : "hover:bg-muted/50",
                )}
                data-testid={`brand-font-${f}`}
              >
                <span
                  className="text-2xl leading-none"
                  style={{ fontFamily: fontStack(f) }}
                >
                  Aa Çğ
                </span>
                <span className="text-text-2 text-xs">
                  {t(`brandkit.font_${f}`)}
                </span>
              </Button>
            ))}
          </div>
        </EntitySectionCard>

        <EntitySectionCard title={t("brandkit.texts")}>
          <div className="grid gap-4 sm:grid-cols-2">
            <TextField
              id="brand-slogan"
              label={t("brandkit.slogan")}
              placeholder={t("brandkit.slogan_placeholder")}
              value={draft.slogan ?? ""}
              max={120}
              disabled={disabled}
              onChange={(v) => set({ slogan: v })}
              wide
            />
            <TextField
              id="brand-phone"
              label={t("brandkit.phone")}
              placeholder="0212 000 00 00"
              value={draft.phone ?? ""}
              max={30}
              type="tel"
              disabled={disabled}
              onChange={(v) => set({ phone: v })}
            />
            <TextField
              id="brand-email"
              label={t("brandkit.email")}
              placeholder="info@ornek.com"
              value={draft.email ?? ""}
              max={254}
              type="email"
              disabled={disabled}
              onChange={(v) => set({ email: v })}
            />
            <TextField
              id="brand-website"
              label={t("brandkit.website")}
              placeholder="www.ornek.com"
              value={draft.website ?? ""}
              max={200}
              disabled={disabled}
              onChange={(v) => set({ website: v })}
            />
            <div className="flex flex-col gap-1.5 sm:col-span-2">
              <Label htmlFor="brand-address">{t("brandkit.address")}</Label>
              <Textarea
                id="brand-address"
                rows={2}
                maxLength={300}
                value={draft.address ?? ""}
                disabled={disabled}
                onChange={(e) => set({ address: e.target.value })}
              />
            </div>
          </div>
          <Label className="mt-4 flex items-start gap-3 text-sm leading-normal font-normal">
            <Switch
              checked={draft.public_index ?? false}
              disabled={disabled}
              onCheckedChange={(v) => set({ public_index: v })}
            />
            <span>
              {t("brandkit.public_index")}
              <span className="text-text-3 block text-xs">
                {t("brandkit.public_index_hint")}
              </span>
            </span>
          </Label>
        </EntitySectionCard>

        <SignatureSection
          brand={brand}
          kit={draft}
          logoUrl={logoLight ?? logoDark}
        />

        {canWrite ? (
          <div
            className={cn(
              "flex items-center justify-end gap-3",
              // Değişiklik varken kart gibi yüzer (gölgeli, kenarlı); yoksa
              // formun sonunda durur ve içeriğin üstüne binmez.
              dirty &&
                "bg-card sticky bottom-4 z-10 rounded-xl border px-4 py-3 shadow-lg",
            )}
            data-testid="brand-save-bar"
          >
            {dirty ? (
              <span className="text-text-2 mr-auto text-sm font-medium">
                {t("brandkit.unsaved")}
              </span>
            ) : null}
            <Button
              variant="ghost"
              disabled={!dirty || busy}
              onClick={() => setDraft(toInput(view))}
            >
              {t("brandkit.reset")}
            </Button>
            <Button
              disabled={!dirty || !colorsOk || busy}
              onClick={submit}
              data-testid="brand-save"
            >
              {save.isPending ? (
                <Loader2 className="size-4 animate-spin" aria-hidden />
              ) : (
                <Check className="size-4" aria-hidden />
              )}
              {t("brandkit.save")}
            </Button>
          </div>
        ) : null}
      </div>

      <aside className="flex min-w-0 flex-col gap-4 lg:sticky lg:top-4 lg:self-start">
        <div className="rounded-xl border p-4">
          <div className="mb-4 flex items-center justify-between gap-2">
            <h2 className="text-sm font-semibold">{t("brandkit.preview")}</h2>
            {dirty ? (
              <span className="text-text-3 text-xs">
                {t("brandkit.preview_unsaved")}
              </span>
            ) : null}
          </div>
          <TabStrip className="mb-4">
            {(["letterhead", "card", "story", "message"] as const).map((k) => (
              <TabStripItem
                key={k}
                selected={tab === k}
                onClick={() => setTab(k)}
                data-testid={`brand-preview-tab-${k}`}
              >
                {t(`brandkit.preview_${k}`)}
              </TabStripItem>
            ))}
          </TabStrip>
          {tab === "letterhead" ? (
            <LetterheadPreview brand={brand} />
          ) : tab === "card" || tab === "story" ? (
            <SquareCardPreview
              input={cardInput}
              logoSrc={logoDark ?? logoLight}
              format={tab === "story" ? "story" : "square"}
            />
          ) : (
            <MessagePreview
              text={shareText(
                {
                  title: sample.title,
                  note: sample.note,
                  url: `${typeof window === "undefined" ? "" : window.location.origin}/mevzuat/${slug}/…`,
                },
                view.name,
              )}
            />
          )}
          <div className="mt-4">
            <DarkMarkPreview brand={brand} />
          </div>
        </div>
        <div className="rounded-xl border p-4">
          <h2 className="mb-1 text-sm font-semibold">
            {t("brandkit.downloads")}
          </h2>
          <p className="text-text-3 mb-3 text-xs">
            {dirty
              ? t("brandkit.downloads_unsaved")
              : t("brandkit.downloads_hint")}
          </p>
          <div className="flex flex-wrap gap-2">
            <Button
              variant="outline"
              size="sm"
              disabled={downloading !== null}
              onClick={() => void downloadLetterhead()}
              data-testid="brand-download-letterhead"
            >
              {downloading === "pdf" ? (
                <Loader2 className="size-4 animate-spin" aria-hidden />
              ) : (
                <Download className="size-4" aria-hidden />
              )}
              {t("brandkit.download_letterhead")}
            </Button>
            <Button
              variant="outline"
              size="sm"
              disabled={downloading !== null}
              onClick={() => void downloadCard("square")}
              data-testid="brand-download-card"
            >
              {downloading === "square" ? (
                <Loader2 className="size-4 animate-spin" aria-hidden />
              ) : (
                <Download className="size-4" aria-hidden />
              )}
              {t("brandkit.download_card")}
            </Button>
            <Button
              variant="outline"
              size="sm"
              disabled={downloading !== null}
              onClick={() => void downloadCard("story")}
              data-testid="brand-download-story"
            >
              {downloading === "story" ? (
                <Loader2 className="size-4 animate-spin" aria-hidden />
              ) : (
                <Download className="size-4" aria-hidden />
              )}
              {t("brandkit.download_story")}
            </Button>
          </div>
        </div>
      </aside>
    </div>
  );
}

function ColorField({
  id,
  label,
  value,
  disabled,
  onChange,
}: {
  id: string;
  label: string;
  value: string;
  disabled: boolean;
  onChange: (v: string) => void;
}) {
  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor={id}>{label}</Label>
      <div className="flex items-center gap-2">
        <Input
          type="color"
          aria-label={label}
          value={isHexColor(value) ? value : "#000000"}
          disabled={disabled}
          onChange={(e) => onChange(e.target.value)}
          className="h-9 w-12 shrink-0 cursor-pointer p-0.5"
        />
        <Input
          id={id}
          value={value}
          maxLength={7}
          disabled={disabled}
          onChange={(e) => onChange(e.target.value)}
          className="font-mono uppercase"
          data-testid={id}
        />
      </div>
    </div>
  );
}

function TextField({
  id,
  label,
  value,
  max,
  disabled,
  onChange,
  placeholder,
  type,
  wide,
}: {
  id: string;
  label: string;
  value: string;
  max: number;
  disabled: boolean;
  onChange: (v: string) => void;
  placeholder?: string;
  type?: string;
  wide?: boolean;
}) {
  return (
    <div className={cn("flex flex-col gap-1.5", wide && "sm:col-span-2")}>
      <Label htmlFor={id}>{label}</Label>
      <Input
        id={id}
        type={type}
        value={value}
        maxLength={max}
        placeholder={placeholder}
        disabled={disabled}
        onChange={(e) => onChange(e.target.value)}
        data-testid={id}
      />
    </div>
  );
}

function LogoField({
  variant,
  src,
  disabled,
  onUpload,
  onRemove,
}: {
  variant: LogoVariant;
  src?: string;
  disabled: boolean;
  onUpload: (file: File) => void;
  onRemove: () => void;
}) {
  const { t } = useLocale();
  const file = useRef<HTMLInputElement>(null);
  const dark = variant === "dark";
  return (
    <div className="flex flex-col gap-2">
      <Label>{t(`brandkit.logo_${variant}`)}</Label>
      <div
        className={cn(
          "flex h-24 items-center justify-center rounded-lg border border-dashed p-3",
          dark ? "bg-gray-900" : "bg-white",
        )}
      >
        {src ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img
            src={src}
            alt={t(`brandkit.logo_${variant}`)}
            className="max-h-full max-w-full object-contain"
          />
        ) : (
          <span
            className={cn("text-xs", dark ? "text-gray-400" : "text-gray-500")}
          >
            {t("brandkit.logo_none")}
          </span>
        )}
      </div>
      <input
        ref={file}
        type="file"
        accept="image/png,image/jpeg,image/webp"
        className="sr-only"
        onChange={(e) => {
          const f = e.target.files?.[0];
          e.target.value = "";
          if (f) onUpload(f);
        }}
        data-testid={`brand-logo-${variant}-input`}
      />
      <div className="flex gap-2">
        <Button
          variant="outline"
          size="sm"
          disabled={disabled}
          onClick={() => file.current?.click()}
        >
          <ImageUp className="size-4" aria-hidden />
          {src ? t("brandkit.logo_change") : t("brandkit.logo_upload")}
        </Button>
        {src ? (
          <Button
            variant="ghost"
            size="sm"
            disabled={disabled}
            onClick={onRemove}
          >
            {t("brandkit.logo_remove")}
          </Button>
        ) : null}
      </div>
    </div>
  );
}
