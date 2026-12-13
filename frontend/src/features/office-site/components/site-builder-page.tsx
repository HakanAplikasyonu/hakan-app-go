"use client";

import {
  Check,
  ExternalLink,
  Eye,
  EyeOff,
  Globe,
  ImageUp,
  Plus,
  Save,
  SwatchBook,
} from "lucide-react";
import Link from "next/link";
import { useRef, useState } from "react";

import { ErrorState } from "@/components/common/error-state";
import { Loading } from "@/components/common/loading";
import { EntityPage, EntitySectionCard } from "@/components/entity";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Hint } from "@/components/ui/hint";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { SelectField } from "@/components/ui/select-field";
import { Switch } from "@/components/ui/switch";
import { TabStrip, TabStripItem } from "@/components/ui/tab-strip";
import { useBrandKit } from "@/features/brand-kit/hooks/use-brand-kit";
import { publicPostPath } from "@/features/brand-kit/lib/share-text";
import { useLegislationPosts } from "@/features/legislation/hooks/use-legislation";
import { permissions } from "@/config/permissions";
import { routes } from "@/config/routes";
import { TenantForbidden } from "@/features/tenant/components/tenant-forbidden";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { resolveLogoSrc } from "@/lib/branding/logo-url";
import { cn } from "@/lib/utils";
import { useDialogs } from "@/providers/dialog-provider";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import {
  useDeleteOfficeSiteLogo,
  useOfficeSite,
  usePublishOfficeSite,
  useSaveOfficeSite,
  useSiteApplications,
  useSiteImageSrcs,
  useUnpublishOfficeSite,
  useUploadOfficeSiteLogo,
} from "../hooks/use-office-site";
import {
  BLOCK_KINDS,
  move,
  newBlock,
  SITE_TEMPLATES,
  siteTheme,
} from "../lib/blocks";
import type {
  BlockKind,
  OfficeSite,
  OfficeSiteBlock,
  OfficeSiteView,
  PublicLegislationPostRef,
} from "../services/office-site.service";
import { ApplicationsSection } from "./applications-section";
import { BlockEditor, ItemButtons } from "./block-editor";
import { LivePreview } from "./live-preview";
import { siteAddress } from "../lib/site-address";
import { SiteView, type SiteViewData } from "./site-view";

/**
 * `/t/{slug}/site` (O1): ofisin web sitesi. Solda site ayarları ve blok
 * listesi, sağda seçili bloğun formu. "Önizle" kaydedilmemiş taslağı
 * sitenin kendi görünümüyle açar; "Yayınla" önce kaydeder, sonra yayına
 * alır. Yayındaki site, yeniden yayınlanana kadar değişmez.
 */
export function SiteBuilderPage() {
  const { t } = useLocale();
  const { can } = usePermission();
  const canWrite = can(permissions.tenant.settings.write);
  const query = useOfficeSite();
  const [tab, setTab] = useState<"site" | "applications">("site");
  const applications = useSiteApplications(0);
  const fresh = applications.data?.new ?? 0;

  return (
    <EntityPage
      title={t("site.title")}
      description={t("site.description")}
      permission={permissions.tenant.settings.read}
      forbiddenFallback={<TenantForbidden />}
    >
      <TabStrip aria-label={t("site.tabs_label")} className="mb-4">
        <TabStripItem
          selected={tab === "site"}
          onClick={() => setTab("site")}
          data-testid="site-tab-site"
        >
          {t("site.tab_site")}
        </TabStripItem>
        <TabStripItem
          selected={tab === "applications"}
          onClick={() => setTab("applications")}
          data-testid="site-tab-applications"
        >
          {t("site.tab_applications")}
          {fresh > 0 ? (
            <Badge className="ml-1.5" data-testid="site-applications-new">
              {fresh}
            </Badge>
          ) : null}
        </TabStripItem>
      </TabStrip>
      {tab === "applications" ? (
        <ApplicationsSection canWrite={canWrite} />
      ) : query.isLoading ? (
        <Loading />
      ) : query.isError || !query.data ? (
        <ErrorState
          title={t("site.load_failed")}
          onRetry={() => void query.refetch()}
        />
      ) : (
        <Builder view={query.data} canWrite={canWrite} />
      )}
    </EntityPage>
  );
}

function Builder({
  view,
  canWrite,
}: {
  view: OfficeSiteView;
  canWrite: boolean;
}) {
  const { t } = useLocale();
  const tenant = useTenant();
  const { confirm } = useDialogs();
  const save = useSaveOfficeSite();
  const publish = usePublishOfficeSite();
  const unpublish = useUnpublishOfficeSite();
  const upload = useUploadOfficeSiteLogo();
  const removeLogo = useDeleteOfficeSiteLogo();
  const kit = useBrandKit();
  const posts = useLegislationPosts(0);

  // Sunucudaki görünüm değişince (kayıt, yayın) taslak ondan yeniden
  // kurulur; kaydedilmemiş düzenleme varken dokunulmaz.
  const [base, setBase] = useState(view);
  const [draft, setDraft] = useState<OfficeSite>(view.draft);
  const [subdomain, setSubdomain] = useState(view.subdomain);
  const [dirty, setDirty] = useState(false);
  const [selected, setSelected] = useState(view.draft.blocks[0]?.id ?? "");
  const [preview, setPreview] = useState(false);
  const [adding, setAdding] = useState<BlockKind>("about");
  const file = useRef<HTMLInputElement>(null);
  if (view !== base && !dirty) {
    setBase(view);
    setDraft(view.draft);
    setSubdomain(view.subdomain);
  }

  const busy =
    !canWrite ||
    save.isPending ||
    publish.isPending ||
    unpublish.isPending ||
    upload.isPending ||
    removeLogo.isPending;
  const edit = (next: OfficeSite) => {
    setDraft(next);
    setDirty(true);
  };
  const setBlocks = (blocks: OfficeSiteBlock[]) => edit({ ...draft, blocks });
  const block = draft.blocks.find((b) => b.id === selected);
  const brand = kit.data?.saved ? kit.data : null;
  const siteLogo = resolveLogoSrc(view.logo_url);
  // Sitenin logosu yoksa kurumsal kimliğin logosu kullanılır.
  const logoSrc =
    siteLogo ?? resolveLogoSrc(brand?.logo_light_url ?? brand?.logo_dark_url);
  const images = useSiteImageSrcs(
    draft.blocks.map((b) => b.image ?? "").filter(Boolean),
  );
  const legislation: PublicLegislationPostRef[] = (posts.data?.items ?? [])
    .filter((p) => p.status === "published")
    .slice(0, 5)
    .map((p) => ({
      uuid: p.uuid,
      title: p.title,
      note: p.note,
      kind: p.item.kind,
      issue_date: p.item.issue_date,
      published_at: p.created_at,
      path: publicPostPath(tenant.slug, p.uuid),
    }));
  const previewData: SiteViewData = {
    brand,
    legislation,
    slug: tenant.slug,
    images,
  };
  const theme = siteTheme(draft, brand);
  const address = siteAddress(
    view.url,
    view.subdomain,
    subdomain,
    typeof window === "undefined" ? undefined : window.location.origin,
  );

  const doSave = async () => {
    const v = await save.mutateAsync({ subdomain, draft });
    setDirty(false);
    return v;
  };
  const doPublish = async () => {
    if (dirty || !view.saved) await doSave();
    await publish.mutateAsync();
  };
  const doUnpublish = async () => {
    const ok = await confirm({
      title: t("site.unpublish_confirm_title"),
      description: t("site.unpublish_confirm"),
      confirmLabel: t("site.unpublish"),
    });
    if (ok) await unpublish.mutateAsync();
  };

  const status = view.published
    ? view.changed || dirty
      ? t("site.status_changed")
      : t("site.status_live")
    : t("site.status_draft");

  return (
    <div className="flex flex-col gap-4">
      <div
        className="flex flex-wrap items-center gap-3"
        data-testid="site-status"
      >
        <Badge variant={view.published ? "default" : "secondary"}>
          {status}
        </Badge>
        {view.published ? (
          <a
            href={view.url}
            target="_blank"
            rel="noopener noreferrer"
            className="text-brand-text inline-flex items-center gap-1 text-sm underline"
            data-testid="site-live-link"
          >
            {view.url}
            <ExternalLink className="size-3.5" aria-hidden />
          </a>
        ) : null}
        <div className="ml-auto flex flex-wrap gap-2">
          <Button
            variant="outline"
            onClick={() => setPreview(true)}
            data-testid="site-preview"
          >
            <Eye className="size-4" aria-hidden />
            {t("site.preview")}
          </Button>
          <Button
            variant="outline"
            disabled={busy || (!dirty && view.saved)}
            onClick={() => void doSave()}
            data-testid="site-save"
          >
            <Save className="size-4" aria-hidden />
            {t("site.save")}
          </Button>
          {view.published ? (
            <Button
              variant="outline"
              disabled={busy}
              onClick={() => void doUnpublish()}
              data-testid="site-unpublish"
            >
              {t("site.unpublish")}
            </Button>
          ) : null}
          <Button
            disabled={busy || (view.published && !view.changed && !dirty)}
            onClick={() => void doPublish()}
            data-testid="site-publish"
          >
            <Globe className="size-4" aria-hidden />
            {t("site.publish")}
          </Button>
        </div>
      </div>

      <div
        className={cn(
          "grid items-start gap-4",
          // lg: solda ayarlar ve bloklar, sağda seçili blok. xl: solda
          // bloklar, seçili blok ve ayarlar; sağda canlı önizleme.
          "lg:grid-cols-[minmax(0,2fr)_minmax(0,3fr)] lg:[grid-template-areas:'settings_editor'_'blocks_editor']",
          "xl:grid-cols-[minmax(0,1fr)_minmax(0,1.15fr)] xl:[grid-template-areas:'blocks_preview'_'editor_preview'_'settings_preview']",
        )}
      >
        <div className="min-w-0 lg:[grid-area:settings]">
          <EntitySectionCard title={t("site.settings")}>
            <div className="flex flex-col gap-4">
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="site-subdomain">{t("site.subdomain")}</Label>
                <Input
                  id="site-subdomain"
                  value={subdomain}
                  maxLength={63}
                  disabled={busy}
                  onChange={(e) => {
                    setSubdomain(e.target.value.toLowerCase());
                    setDirty(true);
                  }}
                  data-testid="site-subdomain"
                />
                <p className="text-text-3 text-xs">
                  {t("site.subdomain_hint")}{" "}
                  <span
                    className="text-text-2 font-mono break-all"
                    data-testid="site-address"
                  >
                    {address}
                  </span>
                </p>
              </div>
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="site-title">{t("site.site_title")}</Label>
                <Input
                  id="site-title"
                  value={draft.title}
                  maxLength={120}
                  disabled={busy}
                  onChange={(e) => edit({ ...draft, title: e.target.value })}
                />
              </div>
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="site-description">
                  {t("site.site_description")}
                </Label>
                <Input
                  id="site-description"
                  value={draft.description}
                  maxLength={240}
                  disabled={busy}
                  onChange={(e) =>
                    edit({ ...draft, description: e.target.value })
                  }
                />
              </div>
              <div className="flex flex-col gap-1.5">
                <Label>{t("site.template")}</Label>
                <div
                  className="grid grid-cols-3 gap-2"
                  role="radiogroup"
                  aria-label={t("site.template")}
                >
                  {SITE_TEMPLATES.map((tpl) => {
                    const on = (draft.template ?? "klasik") === tpl;
                    return (
                      <Button
                        key={tpl}
                        variant="outline"
                        role="radio"
                        aria-checked={on}
                        disabled={busy}
                        className={cn(
                          "h-auto flex-col items-stretch gap-1.5 p-2 text-left",
                          on && "border-brand ring-brand ring-1",
                        )}
                        onClick={() => edit({ ...draft, template: tpl })}
                        data-testid={`site-template-${tpl}`}
                      >
                        <TemplateThumb
                          template={tpl}
                          primary={theme.primary}
                          secondary={theme.secondary}
                        />
                        <span className="flex items-center gap-1 text-xs font-medium">
                          {on ? (
                            <Check className="size-3.5" aria-hidden />
                          ) : null}
                          {t(`site.template_${tpl}`)}
                        </span>
                      </Button>
                    );
                  })}
                </div>
                <p className="text-text-3 text-xs">
                  {t(`site.template_${draft.template ?? "klasik"}_hint`)}
                </p>
              </div>
              {brand ? (
                <div
                  className="bg-brand-tint flex items-start gap-3 rounded-md p-3 text-sm"
                  data-testid="site-brand-notice"
                >
                  <span
                    className="mt-0.5 flex shrink-0 overflow-hidden rounded"
                    aria-hidden
                  >
                    <span
                      className="size-4"
                      style={{ background: brand.primary_color }}
                    />
                    <span
                      className="size-4"
                      style={{ background: brand.secondary_color }}
                    />
                  </span>
                  <span>
                    {t("site.brand_used")}{" "}
                    <Link
                      href={routes.tenant.brandKit(tenant.slug)}
                      className="text-brand-text underline"
                    >
                      {t("site.brand_edit")}
                    </Link>
                  </span>
                </div>
              ) : (
                <div className="flex flex-col gap-1.5">
                  <Label htmlFor="site-color">{t("site.color")}</Label>
                  <div className="flex items-center gap-2">
                    <Input
                      id="site-color-swatch"
                      type="color"
                      aria-label={t("site.color")}
                      className="h-9 w-14 p-1"
                      value={draft.color}
                      disabled={busy}
                      onChange={(e) =>
                        edit({ ...draft, color: e.target.value })
                      }
                    />
                    <Input
                      id="site-color"
                      className="w-32 font-mono"
                      value={draft.color}
                      maxLength={7}
                      disabled={busy}
                      onChange={(e) =>
                        edit({ ...draft, color: e.target.value })
                      }
                    />
                  </div>
                  <p className="text-text-3 flex items-center gap-1 text-xs">
                    <SwatchBook className="size-3.5" aria-hidden />
                    <span>
                      {t("site.brand_hint")}{" "}
                      <Link
                        href={routes.tenant.brandKit(tenant.slug)}
                        className="text-brand-text underline"
                      >
                        {t("site.brand_open")}
                      </Link>
                    </span>
                  </p>
                </div>
              )}
              <div className="flex flex-col gap-1.5">
                <Label>{t("site.logo")}</Label>
                <div className="flex flex-wrap items-center gap-2">
                  {siteLogo ? (
                    // Önizleme küçük; logo yayından bağımsız sunulur.
                    // eslint-disable-next-line @next/next/no-img-element
                    <img
                      src={siteLogo}
                      alt={t("site.logo")}
                      className="h-10 w-auto rounded border object-contain"
                    />
                  ) : null}
                  <input
                    ref={file}
                    type="file"
                    accept="image/png,image/jpeg,image/webp"
                    className="sr-only"
                    onChange={(e) => {
                      const f = e.target.files?.[0];
                      e.target.value = "";
                      if (f) upload.mutate(f);
                    }}
                    data-testid="site-logo-input"
                  />
                  <Hint
                    label={view.saved ? undefined : t("site.logo_save_first")}
                    wrap
                  >
                    <Button
                      variant="outline"
                      size="sm"
                      disabled={busy || !view.saved}
                      onClick={() => file.current?.click()}
                    >
                      <ImageUp className="size-4" aria-hidden />
                      {siteLogo ? t("site.logo_change") : t("site.logo_upload")}
                    </Button>
                  </Hint>
                  {siteLogo ? (
                    <Button
                      variant="ghost"
                      size="sm"
                      disabled={busy}
                      onClick={() => removeLogo.mutate()}
                    >
                      {t("site.logo_remove")}
                    </Button>
                  ) : null}
                </div>
                <p className="text-text-3 text-xs">
                  {brand && !siteLogo
                    ? t("site.logo_brand_hint")
                    : t("site.logo_hint")}
                </p>
              </div>
              <Label className="flex items-start gap-3 text-sm leading-normal font-normal">
                <Switch
                  checked={draft.index}
                  disabled={busy}
                  onCheckedChange={(v) => edit({ ...draft, index: v })}
                />
                <span>
                  {t("site.index")}
                  <span className="text-text-3 block text-xs">
                    {t("site.index_hint")}
                  </span>
                </span>
              </Label>
            </div>
          </EntitySectionCard>
        </div>

        <div className="min-w-0 lg:[grid-area:blocks]">
          <EntitySectionCard title={t("site.blocks")}>
            <ul className="flex flex-col gap-1" data-testid="site-blocks">
              {draft.blocks.map((b, i) => (
                <li
                  key={b.id}
                  className={cn(
                    "flex items-center gap-2 rounded-md border px-2 py-1",
                    b.id === selected && "border-brand bg-brand-tint",
                  )}
                >
                  <Button
                    variant="ghost"
                    className="h-auto min-w-0 flex-1 justify-start px-1 py-1 text-left"
                    onClick={() => setSelected(b.id)}
                    data-testid={`site-block-${b.id}`}
                  >
                    <span className="flex min-w-0 flex-col">
                      <span className="text-text-3 text-xs">
                        {t(`site.kind.${b.kind}`)}
                      </span>
                      <span
                        className={cn(
                          "truncate",
                          b.hidden && "text-text-3 line-through",
                        )}
                      >
                        {b.title || t("site.untitled")}
                      </span>
                    </span>
                  </Button>
                  <Hint label={b.hidden ? t("site.show") : t("site.hide")}>
                    <Button
                      size="icon"
                      variant="ghost"
                      aria-label={b.hidden ? t("site.show") : t("site.hide")}
                      disabled={busy}
                      onClick={() =>
                        setBlocks(
                          draft.blocks.map((x) =>
                            x.id === b.id ? { ...x, hidden: !x.hidden } : x,
                          ),
                        )
                      }
                    >
                      {b.hidden ? (
                        <EyeOff className="size-4" aria-hidden />
                      ) : (
                        <Eye className="size-4" aria-hidden />
                      )}
                    </Button>
                  </Hint>
                  <ItemButtons
                    disabled={busy}
                    first={i === 0}
                    last={i === draft.blocks.length - 1}
                    onMove={(d) => setBlocks(move(draft.blocks, i, d))}
                    onRemove={() => {
                      setBlocks(draft.blocks.filter((x) => x.id !== b.id));
                      if (selected === b.id) setSelected("");
                    }}
                  />
                </li>
              ))}
            </ul>
            <div className="mt-3 flex items-center gap-2">
              <SelectField
                aria-label={t("site.add_kind")}
                value={adding}
                disabled={busy}
                onValueChange={(v) => setAdding(v as BlockKind)}
                options={BLOCK_KINDS.map((k) => ({
                  value: k,
                  label: t(`site.kind.${k}`),
                }))}
              />
              <Button
                variant="outline"
                disabled={busy || draft.blocks.length >= 30}
                onClick={() => {
                  const b = newBlock(
                    adding,
                    t(`site.kind.${adding}`),
                    draft.blocks,
                  );
                  setBlocks([...draft.blocks, b]);
                  setSelected(b.id);
                }}
                data-testid="site-add-block"
              >
                <Plus className="size-4" aria-hidden />
                {t("site.add_block")}
              </Button>
            </div>
          </EntitySectionCard>
        </div>

        <div className="min-w-0 lg:[grid-area:editor]">
          <EntitySectionCard
            title={block ? t(`site.kind.${block.kind}`) : t("site.pick_block")}
          >
            {block ? (
              <BlockEditor
                key={block.id}
                block={block}
                disabled={busy}
                onChange={(nb) =>
                  setBlocks(draft.blocks.map((x) => (x.id === nb.id ? nb : x)))
                }
              />
            ) : (
              <p className="text-text-3 text-sm">{t("site.pick_block_hint")}</p>
            )}
          </EntitySectionCard>
        </div>

        <div className="sticky top-4 hidden h-[calc(100vh-6rem)] min-w-0 flex-col xl:flex xl:[grid-area:preview]">
          <LivePreview url={address} onPick={(id) => setSelected(id)}>
            <SiteView
              site={draft}
              name={tenant.organization.name}
              logoSrc={logoSrc}
              data={previewData}
            />
          </LivePreview>
        </div>
      </div>

      <Dialog open={preview} onOpenChange={setPreview}>
        <DialogContent className="h-[90vh] max-w-[min(1100px,95vw)] overflow-hidden p-0 sm:max-w-[min(1100px,95vw)]">
          <DialogHeader className="border-b px-4 py-3">
            <DialogTitle className="flex items-center gap-2 text-base">
              <Eye className="size-4" aria-hidden />
              {t("site.preview_title")}
            </DialogTitle>
          </DialogHeader>
          <div className="min-h-0 flex-1 overflow-y-auto">
            <SiteView
              site={draft}
              name={tenant.organization.name}
              logoSrc={logoSrc}
              data={previewData}
            />
          </div>
        </DialogContent>
      </Dialog>
    </div>
  );
}

/** Şablonun küçük çizimi: markanın renkleriyle üst bant ve bölümler. */
function TemplateThumb({
  template,
  primary,
  secondary,
}: {
  template: string;
  primary: string;
  secondary: string;
}) {
  const bar = (w: string, c = "#d1d5db") => (
    <span
      className="block h-1 rounded-full"
      style={{ width: w, background: c }}
    />
  );
  if (template === "sade") {
    return (
      <span
        className="flex h-14 flex-col gap-1 rounded border bg-white p-1.5"
        aria-hidden
      >
        {bar("70%", primary)}
        {bar("50%")}
        <span className="mt-auto flex flex-col gap-1">
          {bar("90%")}
          {bar("80%")}
        </span>
      </span>
    );
  }
  if (template === "modern") {
    return (
      <span
        className="flex h-14 flex-col overflow-hidden rounded border bg-white"
        aria-hidden
      >
        <span
          className="flex flex-1 items-center gap-1 p-1.5"
          style={{ background: primary }}
        >
          <span className="flex flex-1 flex-col gap-1">
            {bar("80%", "#ffffff")}
            {bar("50%", secondary)}
          </span>
          <span className="h-6 w-6 rounded" style={{ background: secondary }} />
        </span>
        <span className="flex gap-1 p-1">
          <span
            className="h-2 flex-1 rounded-sm border-t-2"
            style={{ borderColor: primary }}
          />
          <span
            className="h-2 flex-1 rounded-sm border-t-2"
            style={{ borderColor: primary }}
          />
        </span>
      </span>
    );
  }
  return (
    <span
      className="flex h-14 flex-col overflow-hidden rounded border bg-white"
      aria-hidden
    >
      <span className="h-2 border-b bg-white" />
      <span
        className="flex flex-1 flex-col justify-center gap-1 p-1.5"
        style={{ background: primary }}
      >
        {bar("70%", "#ffffff")}
        {bar("40%", "#ffffff")}
      </span>
      <span className="h-1" style={{ background: secondary }} />
    </span>
  );
}
