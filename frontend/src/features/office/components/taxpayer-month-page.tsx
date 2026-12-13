"use client";

import { useQuery } from "@tanstack/react-query";
import {
  CheckCheck,
  ChevronDown,
  CircleAlert,
  Clock,
  Download,
  FileUp,
  List,
  Loader2,
  MoreHorizontal,
  Pencil,
  RefreshCw,
  Replace,
  Settings2,
  Upload,
} from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import {
  Suspense,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type DragEvent,
  type ReactNode,
} from "react";
import { toast } from "sonner";

import { EmptyState } from "@/components/common/empty-state";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Hint } from "@/components/ui/hint";
import { Skeleton } from "@/components/ui/skeleton";
import { TabStrip, TabStripItem } from "@/components/ui/tab-strip";
import { permissions } from "@/config/permissions";
import { routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import { useMonthTransfers } from "../hooks/use-agent-tasks";
import { useEinvoiceConnections } from "../hooks/use-einvoice-connections";
import { useJournalPreview } from "../hooks/use-journals";
import { useMonthRecords } from "../hooks/use-month-records";
import { useReviewSuggestions } from "../hooks/use-review";
import { useWarnings } from "../hooks/use-warnings";
import {
  ACCOUNT_CHANGE_PANEL,
  CHANGE_PARAM,
  PANEL_PARAM,
} from "../lib/account-change";
import {
  isOpenState,
  LUCA_KIND_ORDER,
  monthKindStates,
  type KindMonthState,
  type LucaKind,
} from "../lib/luca-kinds";
import { PREVIEW_KINDS, type PreviewKind } from "../lib/luca-preview";
import { recordTabCounts } from "../lib/month-records";
import { EDIT_PARAM, editModeOf, legacyViewQuery } from "../lib/month-unified";
import {
  DROP_CHOICES,
  dropPageOf,
  LUCA_KIND_OF,
  lucaKindsOf,
  type DropChoice,
  type MonthTab,
} from "../lib/month-workspace";
import { useUrlOfficePeriod } from "../period";
import {
  agentTaskKeys,
  agentTaskService,
} from "../services/agent-tasks.service";
import { journalService } from "../services/journals.service";
import { LoadErrorState } from "./load-error-state";
import { AccountChangePanel } from "./account-change-panel";
import {
  BankStatementUpload,
  type BankDropHandle,
} from "./bank-statement-upload";
import { useLedgerType } from "./ledger-type";
import { LucaLineModeControl } from "./luca-line-mode-control";
import { LucaSendButton } from "./luca-send-button";
import { MonthRecordsView } from "./month-records-view";
import { Figure } from "./office-ui";
import { useSmartDropProcessor } from "./smart-drop-routes";
import { SmartDropZone, type SmartDropHandle } from "./smart-drop-zone";

const thisMonth = () => new Date().toISOString().slice(0, 7);

/** Adres parametreleri: tür sekmesi, "Dikkat isteyenler" süzgeci. */
export const MONTH_KIND_PARAM = "tur";
export const MONTH_PROBLEMS_PARAM = "sorunlu";
/** Kayıtların ek süzgeci: düşük güven ya da uyarılı. */
const RECORD_FILTER_PARAM = "suz";

type T = (key: string, params?: Record<string, string | number>) => string;

function useDate() {
  const { locale } = useLocale();
  return (at: string | null | undefined) =>
    at
      ? new Date(at).toLocaleString(
          locale.startsWith("en") ? "en-GB" : "tr-TR",
          {
            day: "2-digit",
            month: "2-digit",
            hour: "2-digit",
            minute: "2-digit",
          },
        )
      : "";
}

/** Türün bu ayki Luca aktarımı (sekmenin altında, kısa). */
function transferText(
  t: T,
  s: KindMonthState | undefined,
  date: (at: string | null) => string,
) {
  if (!s || s.state === "none") return "";
  if (s.state === "open") return t("office.month.transfer_open");
  if (s.state === "running") return t("office.month.transfer_running");
  return s.at
    ? t("office.month.transfer_sent_at", { date: date(s.at) })
    : t("office.month.transfer_sent");
}

/**
 * "Son çekme · Şimdi çek" (#1167): mükellefin e-Fatura entegratör
 * bağlantısı varsa ekrandan çıkmadan faturalar çekilir (mevcut eşitleme
 * ucu). Bağlantı yoksa `available` yanlıştır; düğme "⋯" menüsünde ve boş
 * fatura türünde görünür.
 */
function useEinvoiceSync(engagement: string) {
  const { t } = useLocale();
  const { permissions: perms } = useTenant();
  const date = useDate();
  const { connections, sync } = useEinvoiceConnections(engagement);
  const active = (connections.data?.items ?? []).filter(
    (c) => c.state !== "draft" && c.state !== "disabled",
  );
  const last = active
    .map((c) => c.last_success_at ?? "")
    .filter(Boolean)
    .sort()
    .at(-1);
  const run = async () => {
    try {
      for (const c of active) await sync.mutateAsync(c.uuid);
      toast.success(t("office.month.sync_started"));
    } catch {
      toast.error(t("office.month.sync_failed"));
    }
  };
  return {
    available: active.length > 0,
    canSync: perms.includes(permissions.tenant.engagements.write),
    pending: sync.isPending,
    lastText: last
      ? t("office.month.sync_last", { date: date(last) })
      : t("office.month.sync_never"),
    run,
  };
}

/**
 * Henüz fişe dönmemiş işler: onay bekleyen öneriler ve açık uyarılar
 * (sayı, tek satırlık sorgu). "⋯" menüsünde, her biri kendi ekranını bu
 * ayla açar; kayıtların kendi uyarıları listede.
 */
function useAttentionLinks(engagement: string, period: string) {
  const { slug, permissions: perms } = useTenant();
  const canReview = perms.includes(permissions.tenant.review.read);
  const canWarnings = perms.includes(permissions.tenant.warnings.read);
  const review = useReviewSuggestions(
    { engagement, period, status: "pending", limit: 1, offset: 0 },
    canReview,
    true,
  );
  const warnings = useWarnings(
    slug,
    { period, status: "open", limit: 1, offset: 0 },
    engagement,
    canWarnings,
  );
  const q = `?period=${encodeURIComponent(period)}`;
  return {
    pending: review.data?.total ?? 0,
    open: Number(warnings.data?.total ?? 0),
    reviewHref: `${routes.tenant.engagementReview(slug, engagement)}${q}`,
    warningsHref: `${routes.tenant.engagementWarnings(slug, engagement)}${q}`,
  };
}

/** Türü boş ayda o türün yükleme / çekme eylemi (#1167 UX). */
const KIND_UPLOAD: Partial<Record<PreviewKind, DropChoice>> = {
  purchase_invoice: "invoices",
  sales_invoice: "invoices",
  expense: "expenses",
  z_report: "zreports",
  bank: "bank",
};

function KindEmpty({
  kind,
  canUpload,
  onPick,
  sync,
}: {
  kind: PreviewKind;
  canUpload: boolean;
  onPick: (c: DropChoice) => void;
  sync: ReturnType<typeof useEinvoiceSync>;
}) {
  const { t } = useLocale();
  const choice = KIND_UPLOAD[kind];
  const invoice = kind === "purchase_invoice" || kind === "sales_invoice";
  const actions: ReactNode[] = [];
  if (canUpload && choice)
    actions.push(
      <Button
        key="upload"
        type="button"
        size="sm"
        onClick={() => onPick(choice)}
        data-testid="month-kind-empty-upload"
      >
        <Upload className="size-4" aria-hidden />
        {t(`office.month.upload_${choice}`)}
      </Button>,
    );
  if (invoice && sync.available && sync.canSync)
    actions.push(
      <Button
        key="sync"
        type="button"
        size="sm"
        variant="outline"
        disabled={sync.pending}
        onClick={() => void sync.run()}
        data-testid="month-kind-empty-sync"
      >
        {sync.pending ? (
          <Loader2 className="size-4 animate-spin" aria-hidden />
        ) : (
          <RefreshCw className="size-4" aria-hidden />
        )}
        {t("office.month.sync_einvoice")}
      </Button>,
    );
  return (
    <div data-testid="month-kind-empty" data-kind={kind}>
      <EmptyState
        className="border-line rounded-lg border"
        title={t("office.month.kind_empty", {
          kind: t(`office.month.kind_short.${kind}`),
        })}
        description={
          actions.length ? t("office.month.kind_empty_hint") : undefined
        }
        action={
          actions.length ? (
            <div className="flex flex-wrap justify-center gap-2">{actions}</div>
          ) : undefined
        }
      />
    </div>
  );
}

/**
 * "Luca Excel'i indir" (#1167 UX): seçili türün (Tümü'de bütün türlerin)
 * Luca fiş Excel'i, sürücünün kendi dosyası. Dosyalar tıklanınca istenir;
 * hiçbir şey kaydedilmez, Luca'ya bir şey gitmez.
 */
function useLucaExcel(engagement: string, period: string, kind: MonthTab) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const [busy, setBusy] = useState(false);
  const download = async () => {
    setBusy(true);
    try {
      const sheet = await journalService.sheet(slug, engagement, period, kind);
      const files = sheet.files ?? [];
      if (!files.length) {
        toast.info(t("office.month_unified.excel_empty"));
        return;
      }
      for (const f of files)
        await journalService.downloadSheet(
          slug,
          engagement,
          period,
          kind,
          f.name,
        );
    } catch {
      toast.error(t("office.luca_sheet.download_error"));
    } finally {
      setBusy(false);
    }
  };
  return { busy, download };
}

/**
 * Görünüm: Liste ya da Düzenle (elektronik tablo). Kayıtların araç
 * satırında, süzgeçlerin yanında; seçim adreste (`duzen=1`).
 */
function ViewToggle({
  edit,
  onChange,
}: {
  edit: boolean;
  onChange: (edit: boolean) => void;
}) {
  const { t } = useLocale();
  const item = (on: boolean) =>
    cn(
      "h-7 gap-1.5 px-2.5 text-xs font-medium max-md:min-h-9",
      on
        ? "bg-card text-foreground hover:bg-card shadow-sm"
        : "text-text-2 hover:text-foreground hover:bg-transparent",
    );
  return (
    <div
      role="group"
      aria-label={t("office.month_unified.view_label")}
      className="border-line bg-surface-2 inline-flex shrink-0 items-center rounded-md border p-0.5"
      data-testid="month-view"
    >
      <Button
        type="button"
        size="sm"
        variant="ghost"
        className={item(!edit)}
        aria-pressed={!edit}
        onClick={() => onChange(false)}
        data-testid="month-view-list"
      >
        <List className="size-3.5" aria-hidden />
        {t("office.month_unified.view_list")}
      </Button>
      <Hint label={t("office.month_unified.edit_mode_hint")}>
        <Button
          type="button"
          size="sm"
          variant="ghost"
          className={item(edit)}
          aria-pressed={edit}
          onClick={() => onChange(!edit)}
          data-testid="month-edit-toggle"
        >
          <Pencil className="size-3.5" aria-hidden />
          {t("office.month_unified.view_edit")}
        </Button>
      </Hint>
    </div>
  );
}

function MonthInner({ engagement }: { engagement: string }) {
  const { t } = useLocale();
  const { slug, permissions: perms } = useTenant();
  const date = useDate();
  const { singleEntry } = useLedgerType(engagement);
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  // Dönem üst çubuktaki ofis dönemi (tek kaynak); "Tüm dönemler"de bu ay.
  const { period: selectedPeriod } = useUrlOfficePeriod();
  const period = selectedPeriod ?? thisMonth();

  const canEdit = perms.includes(permissions.tenant.journals.write);
  const canExport = perms.includes(permissions.tenant.journals.export);
  const canUpload =
    perms.includes(permissions.tenant.invoices.write) ||
    perms.includes(permissions.tenant.receipts.write) ||
    perms.includes(permissions.tenant.bank.write);

  // Adres: tür, dikkat süzgeci, düzenleme modu (yenileyince ve bağlantıyla
  // kalır).
  const setParam = (key: string, value: string | null) => {
    const next = new URLSearchParams(params.toString());
    if (value) next.set(key, value);
    else next.delete(key);
    const qs = next.toString();
    router.replace(qs ? `${pathname}?${qs}` : pathname, { scroll: false });
  };
  const search = params.toString();
  // Eski adresler: "Fişler" (view=fis) tek listeye, "Excel" (view=excel)
  // düzenleme moduna yönlenir.
  const legacy = legacyViewQuery(search);
  useEffect(() => {
    if (legacy === null) return;
    router.replace(legacy ? `${pathname}?${legacy}` : pathname, {
      scroll: false,
    });
  }, [legacy, pathname, router]);
  const editMode = editModeOf(search);
  const rawKind = params.get(MONTH_KIND_PARAM) ?? "";
  const tab: MonthTab = (PREVIEW_KINDS as string[]).includes(rawKind)
    ? (rawKind as PreviewKind)
    : "";
  const problemsOnly = params.get(MONTH_PROBLEMS_PARAM) === "1";
  const rawFilter = params.get(RECORD_FILTER_PARAM);
  const recordFilter =
    rawFilter === "low" || rawFilter === "warnings" ? rawFilter : "";
  const changePanel = params.get(PANEL_PARAM) === ACCOUNT_CHANGE_PANEL;

  const [dragging, setDragging] = useState(false);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const bankDrop = useRef<BankDropHandle>(null);
  const dropRef = useRef<SmartDropHandle>(null);

  const preview = useJournalPreview(slug, engagement, period);
  const refresh = useCallback(() => void preview.refetch(), [preview]);
  const processDrop = useSmartDropProcessor(engagement, {
    onRecords: refresh,
    bank: bankDrop,
  });

  // Luca aktarımlarının ay durumu (LucaSendButton ile aynı sorgular).
  const settings = useQuery({
    queryKey: agentTaskKeys.settings(slug),
    queryFn: () => agentTaskService.settings(slug),
    enabled: canExport,
    staleTime: 60_000,
  });
  const lucaOn = canExport && !singleEntry && !!settings.data?.luca_enabled;
  const month = useMonthTransfers(slug, engagement, period, lucaOn);
  const kindStates = useMemo(
    () => monthKindStates(month.data?.items ?? [], period, LUCA_KIND_ORDER),
    [month.data, period],
  );
  const stateOf = (k: PreviewKind) =>
    kindStates.find((s) => s.kind === LUCA_KIND_OF[k]);

  const pages = preview.data?.pages;
  const entries = useMemo(() => (pages ?? []).flatMap((p) => p.items), [pages]);
  const monthRecords = useMonthRecords(engagement, period, entries);
  const records = monthRecords.records;
  // Kart sayıları listelenen kayıtlardan (sayılar listeyle aynı).
  const tabs = useMemo(
    () =>
      recordTabCounts(records, PREVIEW_KINDS).map((x) => ({
        tab: x.tab,
        total: x.total,
        problems: x.attention,
      })),
    [records],
  );
  const all = tabs[0];
  const current = tabs.find((x) => x.tab === tab) ?? all;
  const sync = useEinvoiceSync(engagement);
  const excel = useLucaExcel(engagement, period, tab);
  const canExcel =
    perms.includes(permissions.tenant.journals.read) && !singleEntry;
  const links = useAttentionLinks(engagement, period);
  const pickFiles = (c: DropChoice) => dropRef.current?.pick(dropPageOf(c));

  // Gönderilecek türler: sekmenin türü (seçim varsa seçim çubuğunda).
  const sendKinds = tab ? lucaKindsOf([tab]) : [];

  // Sürüklerken bütün sayfa bırakma alanıdır: üstteki örtü dosyaları alır
  // ve türüne göre yollar (kalıcı bırakma satırı yok, #1167 UX).
  const hasFiles = (e: DragEvent) =>
    Array.from(e.dataTransfer?.types ?? []).includes("Files");
  const onDragOver = (e: DragEvent) => {
    if (!canUpload || !hasFiles(e)) return;
    e.preventDefault();
    if (!dragging) setDragging(true);
  };
  const onDrop = (e: DragEvent) => {
    setDragging(false);
    if (e.defaultPrevented || !e.dataTransfer.files.length) return;
    e.preventDefault();
    dropRef.current?.take(Array.from(e.dataTransfer.files));
  };

  const settingsId = "month-settings";
  const sendLabel = (kinds: readonly LucaKind[]) =>
    kinds.length
      ? t("office.month.send_kinds", {
          kinds: kinds.map((k) => t(`office.luca_helper.file_${k}`)).join(", "),
        })
      : undefined;
  // Luca yardımcısı kapalıysa aktarım Fişler ekranından (mevcut akış).
  const journalsHref = `${routes.tenant.engagementJournals(slug, engagement)}?period=${encodeURIComponent(period)}`;

  const loadingAll =
    preview.isLoading || (monthRecords.isLoading && !records.length);

  return (
    <div
      className="relative space-y-3"
      onDragEnter={onDragOver}
      onDragOver={onDragOver}
      onDrop={onDrop}
      data-testid="month-page"
      data-mode={editMode ? "edit" : "list"}
    >
      {/* Sürüklerken bütün sayfa: "Bırakın" örtüsü. */}
      {dragging ? (
        <div
          className="bg-brand-tint/50 fixed inset-0 z-50 flex items-center justify-center p-6 backdrop-blur-[1px]"
          onDragOver={(e) => e.preventDefault()}
          onDragLeave={(e) => {
            const to = e.relatedTarget as Node | null;
            if (!to || !e.currentTarget.contains(to)) setDragging(false);
          }}
          data-testid="month-drop-overlay"
        >
          <div className="border-brand bg-background pointer-events-none flex max-w-md flex-col items-center gap-2 rounded-xl border-2 border-dashed px-8 py-6 text-center shadow-lg">
            <FileUp className="text-brand size-8" aria-hidden />
            <p className="text-lg font-semibold">
              {t("office.month.drop_overlay")}
            </p>
            <p className="text-muted-foreground text-sm">
              {t("office.month.drop_overlay_hint")}
            </p>
          </div>
        </div>
      ) : null}

      {/* Tek araç satırı: solda türler (sayı bir kez; sarı nokta dikkat
          isteyen kayıt, simge Luca aktarımı), sağda Yükle, asıl eylem
          (Luca'ya aktar / Fişler ve aktarım) ve "⋯" (Luca Excel'i, toplu
          hesap değişikliği, ayarlar, entegratörden çekme). Dönem üstteki ay
          şeridinde; arama, dikkat süzgeci ve Liste | Düzenle listenin
          üstünde. */}
      <div
        className="border-line flex flex-col-reverse gap-2 border-b md:flex-row md:items-end"
        data-testid="month-actions"
      >
        <TabStrip
          aria-label={t("office.month.kinds_label")}
          // relative: sekmelerdeki ekran okuyucu metni kaydırma alanının
          // dışına taşıp sayfayı telefonda yana genişletmez.
          className="relative min-w-0 flex-1 border-b-0"
          data-testid="month-tabs"
        >
          {tabs.map((x) => {
            const st = x.tab ? stateOf(x.tab) : undefined;
            const sent = transferText(t, st, date);
            const empty = !!x.tab && !x.total;
            const label = x.tab
              ? t(`office.month.kind_short.${x.tab}`)
              : t("office.month.tab_all");
            const state = x.problems
              ? t("office.month_records.tab_attention", { count: x.problems })
              : x.total
                ? t("office.month.tab_clean")
                : t("office.month.tab_empty");
            return (
              <TabStripItem
                key={x.tab || "all"}
                selected={x.tab === tab}
                onClick={() => setParam(MONTH_KIND_PARAM, x.tab || null)}
                title={[label, state, sent].filter(Boolean).join(" · ")}
                className={cn(
                  "inline-flex items-center gap-1.5 px-2.5",
                  empty && x.tab !== tab && "text-muted-foreground/70",
                )}
                data-testid={`month-tab-${x.tab || "all"}`}
                data-total={x.total}
                data-problems={x.problems}
                data-empty={empty || undefined}
              >
                <span>
                  {label}{" "}
                  <Figure className="text-muted-foreground font-normal">
                    {x.total}
                  </Figure>
                </span>
                {x.problems ? (
                  <span
                    className="bg-status-warning size-1.5 shrink-0 rounded-full"
                    aria-hidden
                  />
                ) : null}
                <span className="sr-only">{state}</span>
                {sent ? (
                  <span
                    className={cn(
                      "inline-flex",
                      isOpenState(st)
                        ? "text-status-review"
                        : "text-muted-foreground",
                    )}
                    data-testid={`month-tab-transfer-${x.tab}`}
                    data-state={st?.state}
                  >
                    {st?.state === "running" ? (
                      <Loader2 className="size-3 animate-spin" aria-hidden />
                    ) : isOpenState(st) ? (
                      <Clock className="size-3" aria-hidden />
                    ) : (
                      <CheckCheck className="size-3" aria-hidden />
                    )}
                    <span className="sr-only">{sent}</span>
                  </span>
                ) : null}
              </TabStripItem>
            );
          })}
        </TabStrip>
        <div className="flex shrink-0 items-center gap-2 pt-0.5 md:ml-auto md:pb-1.5">
          {perms.includes(permissions.tenant.bank.write) ? (
            // Ekstrenin pencereleri (hesap seçimi, kolon eşleme, geri al);
            // ekstre "Yükle"den ya da bırakılarak gelir.
            <BankStatementUpload
              engagement={engagement}
              variant="outline"
              size="sm"
              allowUndo
              hideTrigger
              dropHandle={bankDrop}
              onImported={refresh}
            />
          ) : null}
          {canUpload ? (
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  aria-label={t("office.month.upload")}
                  data-testid="month-upload"
                >
                  <Upload className="size-4" aria-hidden />
                  <span className="max-sm:sr-only">
                    {t("office.month.upload")}
                  </span>
                  <ChevronDown className="size-3.5 max-sm:hidden" aria-hidden />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent
                align="end"
                className="w-72"
                data-testid="month-upload-menu"
              >
                <DropdownMenuItem
                  onSelect={() => pickFiles("auto")}
                  data-testid="month-upload-auto"
                >
                  <FileUp className="size-4" aria-hidden />
                  {t("office.month.upload_pick")}
                </DropdownMenuItem>
                <p className="text-muted-foreground px-2 pb-1.5 text-xs">
                  {t("office.month.drop_hint_auto")}
                </p>
                <DropdownMenuSeparator />
                <DropdownMenuLabel className="text-muted-foreground text-xs font-normal">
                  {t("office.month.upload_as")}
                </DropdownMenuLabel>
                {DROP_CHOICES.filter((c) => c !== "auto").map((c) => (
                  <DropdownMenuItem
                    key={c}
                    onSelect={() => pickFiles(c)}
                    title={t(`office.month.drop_hint_${c}`)}
                    data-testid={`month-upload-${c}`}
                  >
                    {t(`office.month.drop_${c}`)}
                  </DropdownMenuItem>
                ))}
              </DropdownMenuContent>
            </DropdownMenu>
          ) : null}
          {lucaOn ? (
            <LucaSendButton
              engagement={engagement}
              period={period}
              page="month"
              presetKinds={sendKinds}
              hideStates
              variant="default"
              label={sendLabel(sendKinds)}
            />
          ) : (
            <Button asChild size="sm" className="max-sm:hidden">
              <Link href={journalsHref} data-testid="month-to-journals">
                {t("office.month.to_journals")}
              </Link>
            </Button>
          )}
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button
                type="button"
                size="sm"
                variant="ghost"
                className="px-2"
                aria-label={t("office.month.more")}
                data-testid="month-more"
              >
                <MoreHorizontal className="size-4" aria-hidden />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent
              align="end"
              className="w-64"
              data-testid="month-more-menu"
            >
              {!lucaOn ? (
                <DropdownMenuItem asChild className="sm:hidden">
                  <Link href={journalsHref}>
                    {t("office.month.to_journals")}
                  </Link>
                </DropdownMenuItem>
              ) : null}
              {canExcel ? (
                <DropdownMenuItem
                  disabled={excel.busy}
                  onSelect={() => void excel.download()}
                  className="items-start"
                  data-testid="month-excel-download"
                >
                  {excel.busy ? (
                    <Loader2
                      className="mt-0.5 size-4 animate-spin"
                      aria-hidden
                    />
                  ) : (
                    <Download className="mt-0.5 size-4" aria-hidden />
                  )}
                  <span className="flex flex-col">
                    {t("office.month_unified.excel_download")}
                    <span className="text-muted-foreground text-xs">
                      {t("office.month_unified.excel_download_hint")}
                    </span>
                  </span>
                </DropdownMenuItem>
              ) : null}
              {canEdit ? (
                <DropdownMenuItem
                  onSelect={() => setParam(PANEL_PARAM, ACCOUNT_CHANGE_PANEL)}
                  data-testid="month-account-change"
                >
                  <Replace className="size-4" aria-hidden />
                  {t("office.account_change.open")}
                </DropdownMenuItem>
              ) : null}
              <DropdownMenuItem
                onSelect={() => setSettingsOpen((o) => !o)}
                aria-expanded={settingsOpen}
                aria-controls={settingsId}
                data-testid="month-settings-toggle"
              >
                <Settings2 className="size-4" aria-hidden />
                {t("office.month.settings")}
              </DropdownMenuItem>
              {sync.available ? (
                <DropdownMenuItem
                  disabled={!sync.canSync || sync.pending}
                  onSelect={() => void sync.run()}
                  className="items-start"
                  data-testid="month-sync-now"
                >
                  {sync.pending ? (
                    <Loader2
                      className="mt-0.5 size-4 animate-spin"
                      aria-hidden
                    />
                  ) : (
                    <RefreshCw className="mt-0.5 size-4" aria-hidden />
                  )}
                  <span className="flex flex-col">
                    {t("office.month.sync_now")}
                    <span
                      className="text-muted-foreground text-xs"
                      data-testid="month-sync"
                    >
                      {sync.lastText}
                    </span>
                  </span>
                </DropdownMenuItem>
              ) : null}
              {links.pending || links.open ? <DropdownMenuSeparator /> : null}
              {links.pending ? (
                <DropdownMenuItem asChild>
                  <Link
                    href={links.reviewHref}
                    data-testid="month-attention-review"
                  >
                    <CircleAlert className="size-4" aria-hidden />
                    {t("office.month.attention_review", {
                      count: links.pending,
                    })}
                  </Link>
                </DropdownMenuItem>
              ) : null}
              {links.open ? (
                <DropdownMenuItem asChild>
                  <Link
                    href={links.warningsHref}
                    data-testid="month-attention-warnings"
                  >
                    <CircleAlert className="size-4" aria-hidden />
                    {t("office.month.attention_warnings", {
                      count: links.open,
                    })}
                  </Link>
                </DropdownMenuItem>
              ) : null}
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </div>

      {/* Ayarlar: fatura satır düzeni ve dönemin fişlerini yeniden kurma. */}
      {settingsOpen && engagement ? (
        <div
          id={settingsId}
          className="border-line bg-surface-2 rounded-lg border px-3 py-2"
          data-testid="month-settings"
        >
          <LucaLineModeControl
            key={engagement}
            engagement={engagement}
            period={period}
            canChange={canExport}
            canRebuild={canEdit}
          />
        </div>
      ) : null}

      {/* Dosyalar "Yükle"den seçilir ya da sayfaya bırakılır; burada yalnız
          sonuçlar görünür. */}
      {canUpload ? (
        <SmartDropZone
          bare
          handle={dropRef}
          page={dropPageOf("auto")}
          canUpload
          hint={t("office.month.drop_hint_auto")}
          process={processDrop}
          onSettled={refresh}
        />
      ) : null}

      {loadingAll ? (
        <Skeleton
          className="h-96 w-full"
          role="status"
          aria-label={t("office.month_sheet.loading")}
          data-testid="month-loading"
        />
      ) : preview.isError && monthRecords.isError ? (
        <LoadErrorState
          error={preview.error}
          onRetry={() => {
            void preview.refetch();
            monthRecords.refetch();
          }}
          testId="month-preview-error"
        />
      ) : !records.length && !tab ? (
        <div data-testid="month-empty">
          <EmptyState
            title={t("office.month.empty", { count: 0 })}
            description={t("office.month.empty_hint")}
          />
        </div>
      ) : tab && !current.total ? (
        <KindEmpty
          kind={tab}
          canUpload={canUpload}
          onPick={pickFiles}
          sync={sync}
        />
      ) : (
        <MonthRecordsView
          key={`${engagement}:${period}:${tab}`}
          engagement={engagement}
          period={period}
          kind={tab}
          mode={editMode ? "edit" : "list"}
          viewToggle={
            <ViewToggle
              edit={editMode}
              onChange={(on) => setParam(EDIT_PARAM, on ? "1" : null)}
            />
          }
          attention={problemsOnly}
          onAttention={(on) => setParam(MONTH_PROBLEMS_PARAM, on ? "1" : null)}
          filter={recordFilter}
          onFilter={(f) => setParam(RECORD_FILTER_PARAM, f || null)}
          records={records}
          entries={entries}
          loading={monthRecords.isFetching}
          sendBar={(kinds) => {
            const ks = lucaKindsOf(kinds);
            return lucaOn ? (
              <LucaSendButton
                engagement={engagement}
                period={period}
                page="month"
                presetKinds={ks}
                hideStates
                variant="default"
                label={sendLabel(ks)}
              />
            ) : (
              <Button asChild size="sm">
                <Link href={journalsHref} data-testid="month-to-journals">
                  <Upload className="size-4" aria-hidden />
                  {t("office.luca_send.button")}
                </Link>
              </Button>
            );
          }}
        />
      )}

      {changePanel && canEdit ? (
        <AccountChangePanel
          slug={slug}
          engagement={engagement}
          period={period}
          initialChange={params.get(CHANGE_PARAM)}
          onClose={() => {
            const next = new URLSearchParams(params.toString());
            next.delete(PANEL_PARAM);
            next.delete(CHANGE_PARAM);
            const qs = next.toString();
            router.replace(qs ? `${pathname}?${qs}` : pathname, {
              scroll: false,
            });
          }}
        />
      ) : null}
    </div>
  );
}

/**
 * Ay ekranı (#1167): mükellefin seçili ayı tek çalışma alanında. Ayın
 * kayıtları tür kartlarıyla (kaç kayıt, kaçı dikkat istiyor, Luca'ya gitti
 * mi); her satır kaydın kendisi ve fişi: satır açılınca fişin satırları,
 * belgesi ve uyarıları düzeltme eylemleriyle. "Düzenleme modu" aynı
 * kayıtları elektronik tablo gibi düzenletir (eski Excel görünümü); eski
 * "Fişler" ve "Excel" adresleri buraya yönlenir. Dosyalar ekrana bırakılır,
 * entegratörden fatura çekilir, seçilen türler Luca'ya aktarılır. Hiçbir
 * şey Luca'ya bu ekrandan kendiliğinden gitmez.
 */
export function TaxpayerMonthPage({ engagement }: { engagement: string }) {
  return (
    <Suspense fallback={<Skeleton className="h-64 w-full" />}>
      <MonthInner engagement={engagement} />
    </Suspense>
  );
}
