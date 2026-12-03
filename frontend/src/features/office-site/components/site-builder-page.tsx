"use client";

import {
  ExternalLink,
  Eye,
  EyeOff,
  Globe,
  ImageUp,
  Plus,
  Save,
} from "lucide-react";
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
import {
  NativeSelect,
  NativeSelectOption,
} from "@/components/ui/native-select";
import { Switch } from "@/components/ui/switch";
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
  useUnpublishOfficeSite,
  useUploadOfficeSiteLogo,
} from "../hooks/use-office-site";
import { BLOCK_KINDS, move, newBlock } from "../lib/blocks";
import type {
  BlockKind,
  OfficeSite,
  OfficeSiteBlock,
  OfficeSiteView,
} from "../services/office-site.service";
import { BlockEditor, ItemButtons } from "./block-editor";
import { SiteView } from "./site-view";

/**
 * `/t/{slug}/site` (O1): ofisin web sitesi. Solda site ayarları ve blok
 * listesi, sağda seçili bloğun formu. "Önizle" kaydedilmemiş taslağı
 * sitenin kendi görünümüyle açar; "Yayınla" önce kaydeder, sonra yayına
 * alır. Yayındaki site, yeniden yayınlanana kadar değişmez.
 */
export function SiteBuilderPage() {
  const { t } = useLocale();
  const tenant = useTenant();
  const { can } = usePermission();
  const canWrite = can(permissions.tenant.settings.write);
  const query = useOfficeSite();

  return (
    <EntityPage
      title={t("site.title")}
      description={t("site.description")}
      permission={permissions.tenant.settings.read}
      forbiddenFallback={<TenantForbidden />}
      breadcrumbs={[
        {
          label: tenant.organization.name,
          href: routes.tenant.home(tenant.slug),
        },
        { label: t("site.title") },
      ]}
    >
      {query.isLoading ? (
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
  const logoSrc = resolveLogoSrc(view.logo_url);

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

      <div className="grid gap-4 lg:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]">
        <div className="flex min-w-0 flex-col gap-4">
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
                  {t("site.subdomain_hint", { url: view.url })}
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
                <Label htmlFor="site-color">{t("site.color")}</Label>
                <div className="flex items-center gap-2">
                  <Input
                    id="site-color-swatch"
                    type="color"
                    aria-label={t("site.color")}
                    className="h-9 w-14 p-1"
                    value={draft.color}
                    disabled={busy}
                    onChange={(e) => edit({ ...draft, color: e.target.value })}
                  />
                  <Input
                    id="site-color"
                    className="w-32 font-mono"
                    value={draft.color}
                    maxLength={7}
                    disabled={busy}
                    onChange={(e) => edit({ ...draft, color: e.target.value })}
                  />
                </div>
              </div>
              <div className="flex flex-col gap-1.5">
                <Label>{t("site.logo")}</Label>
                <div className="flex flex-wrap items-center gap-2">
                  {logoSrc ? (
                    // Önizleme küçük; logo yayından bağımsız sunulur.
                    // eslint-disable-next-line @next/next/no-img-element
                    <img
                      src={logoSrc}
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
                      {logoSrc ? t("site.logo_change") : t("site.logo_upload")}
                    </Button>
                  </Hint>
                  {logoSrc ? (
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
                <p className="text-text-3 text-xs">{t("site.logo_hint")}</p>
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
              <NativeSelect
                aria-label={t("site.add_kind")}
                value={adding}
                disabled={busy}
                onChange={(e) => setAdding(e.target.value as BlockKind)}
              >
                {BLOCK_KINDS.map((k) => (
                  <NativeSelectOption key={k} value={k}>
                    {t(`site.kind.${k}`)}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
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
            />
          </div>
        </DialogContent>
      </Dialog>
    </div>
  );
}
