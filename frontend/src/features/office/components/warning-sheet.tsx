"use client";

import { ChevronLeft, ChevronRight } from "lucide-react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";

import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";

import { EXCLUSION_WARNINGS } from "../lib/invoice-exclusion";
import { warningRecordKind } from "../lib/related-href";
import { isPendingDecision } from "../lib/warning-decision";
import { sheetPosition } from "../lib/warning-sheet-position";
import { warningTransactions } from "../lib/warning-transactions";
import type { ApiDataWarning } from "../services/warnings.service";
import { Figure, SeverityBadge } from "./office-ui";
import {
  BALANCE_WARNING_CODE,
  BankBalanceCheckPanel,
} from "./bank-balance-check";
import { RecordDetail } from "./record-detail";
import type { OpenRelated } from "./related-records";
import { ApiWarningActions } from "./warning-actions";
import { WarningCodeFix } from "./warning-code-fix";
import { WarningInvoiceExclusion } from "./invoice-exclusion";
import { WarningVatDeduction } from "./vat-deduction-period";
import { WarningTransactions } from "./warning-transactions";
import { useApiWarningText, useEntityLabel } from "./warnings-page";

/** Açık uyarının adres parametresi: dönünce kalınan yer korunur (#529). */
export const WARNING_PARAM = "uyari";
// Kapanan uyarıdan sıradakine geçmeden önce "kapandı" bildiriminin süresi.
const AUTO_NEXT_MS = 2500;

/**
 * Uyarı yan panelinin durumu (#529): hangi uyarının açık olduğu adreste
 * (`?uyari=<uuid>`), süzgeç ve sayfa parametreleri korunur. Açılan uyarı
 * ve sırası ayrıca tutulur: uyarı çözülüp listeden düşse de panel onu
 * gösterir ve "sıradaki" doğru yere gider.
 */
export function useWarningSheet() {
  const params = useSearchParams();
  const pathname = usePathname();
  const router = useRouter();
  const openUuid = params.get(WARNING_PARAM);
  const [last, setLast] = useState<{
    warning: ApiDataWarning;
    index: number;
  } | null>(null);
  const go = useCallback(
    (uuid: string | null) => {
      const next = new URLSearchParams(params.toString());
      if (uuid) next.set(WARNING_PARAM, uuid);
      else next.delete(WARNING_PARAM);
      const qs = next.toString();
      router.replace(`${pathname}${qs ? `?${qs}` : ""}`, { scroll: false });
    },
    [params, pathname, router],
  );
  const open = useCallback(
    (w: ApiDataWarning, index: number) => {
      setLast({ warning: w, index });
      go(w.uuid);
    },
    [go],
  );
  const close = useCallback(() => {
    setLast(null);
    go(null);
  }, [go]);
  return { openUuid, last, open, close };
}

/**
 * Uyarı yan paneli (#529): uyarının ne dediği, kaydın kendisi (banka
 * hareketinde eşleştirme, faturada görüntü), gerekçeli karar ve sıradaki
 * uyarıya geçiş. ← → (ya da k / j) ile gezinilir; karar verilince panel
 * sıradakini açar.
 */
export function WarningSheet({
  items,
  sheet,
}: {
  items: ApiDataWarning[];
  sheet: ReturnType<typeof useWarningSheet>;
}) {
  const { t } = useLocale();
  const text = useApiWarningText();
  const entity = useEntityLabel();
  const { slug } = useTenant();
  const { openUuid, last, open, close } = sheet;
  // Sayfada birden çok liste (grup kartları) olabilir: panel yalnızca açık
  // uyarı bu listedeyse ya da buradan açıldıysa görünür.

  // Karar sunucuya giderken uyarı listede durur (anında gösterim). Panel
  // onu kapanmış gösterir ama karar formunu (yazılan gerekçe) gizli tutar:
  // sunucu kaydetmezse karar geri alınır, form gerekçesiyle geri gelir.
  const live = items;
  const { current, gone, index, prev, next } = sheetPosition(
    live,
    openUuid,
    last,
  );
  const pending = !gone && isPendingDecision(current);
  // İlişkili kayıtlar panelin içinde açılır (#564): açılanlar yığında,
  // "Geri" bir öncekine, en sonunda uyarıya döner. Başka uyarıya geçince
  // yığın kendiliğinden boşalır.
  const [trail, setTrail] = useState<{
    warning: string;
    items: Parameters<OpenRelated>[0][];
  }>({ warning: "", items: [] });
  const stack = current && trail.warning === current.uuid ? trail.items : [];
  const top = stack.at(-1) ?? null;
  const openRelated: OpenRelated = (target) => {
    if (!current) return;
    setTrail({ warning: current.uuid, items: [...stack, target] });
  };
  const back = () => setTrail((s) => ({ ...s, items: s.items.slice(0, -1) }));
  const backRef = useRef<HTMLButtonElement>(null);
  const depth = stack.length;
  useEffect(() => {
    if (depth > 0) backRef.current?.focus();
  }, [depth, top?.uuid]);

  // Karar verilen uyarı listeden düşecek; sıradakine geç.
  const afterDecided = () => {
    if (!current) return;
    const after = live[index + 1] ?? live[index - 1];
    if (after && after.uuid !== current.uuid) open(after, Math.max(index, 0));
    else close();
  };

  const goPrev = () => prev && open(prev, live.indexOf(prev));
  const goNext = () => next && open(next, live.indexOf(next));

  // Panelde yapılan işlem (eşleştirme, hesaba işleme …) uyarıyı kapatınca
  // panel kısa bir bildirimden sonra sıradakine geçer (#570). Yalnız panel
  // açıkken kapanan uyarıda ("gone" ancak listeden açılmış uyarıda olur);
  // "Burada kal" geçişi durdurur.
  const [stay, setStay] = useState<string | null>(null);
  // "Beyan dışı bırak" düğmesine basılan uyarı (#546): form açık gelir.
  const [excluding, setExcluding] = useState<string | null>(null);
  // Kapanan uyarı listenin sonundaysa bir öncekine geçilir.
  const after = gone ? (next ?? prev) : undefined;
  const autoNext = !!after && !!current && stay !== current.uuid && depth === 0;
  const nextUuid = after?.uuid;
  useEffect(() => {
    if (!autoNext || !after) return;
    const timer = window.setTimeout(
      () => open(after, live.indexOf(after)),
      AUTO_NEXT_MS,
    );
    return () => window.clearTimeout(timer);
    // next / items her çizimde yeni dizi; uuid yeter.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [autoNext, nextUuid]);

  const onKey = (e: React.KeyboardEvent) => {
    const el = e.target as HTMLElement;
    if (el.closest("input, textarea, select, [contenteditable=true]")) return;
    if (e.key === "ArrowRight" || e.key === "j") {
      e.preventDefault();
      goNext();
    } else if (e.key === "ArrowLeft" || e.key === "k") {
      e.preventDefault();
      goPrev();
    }
  };

  // Olası mükerrer (#570): aynı görünen öteki fatura(lar) panelden açılır.
  const duplicates =
    current?.code === "POSSIBLE_DUPLICATE" &&
    Array.isArray(current.params?.candidates)
      ? current.params.candidates.filter(
          (x): x is string => typeof x === "string",
        )
      : [];
  const kind = current?.entity_uuid
    ? warningRecordKind(current.entity_type)
    : null;
  return (
    <Sheet open={current !== null} onOpenChange={(o) => !o && close()}>
      <SheetContent
        side="right"
        className="w-full overflow-y-auto sm:max-w-2xl"
        onKeyDown={onKey}
        data-testid="warning-sheet"
      >
        <SheetHeader className="text-left">
          <div className="flex items-center justify-between gap-2 pe-8">
            <SheetTitle>
              {current
                ? t("office.tax_returns.panel_title", {
                    record: entity(current.entity_type),
                  })
                : null}
            </SheetTitle>
            <div className="flex items-center gap-1">
              <span className="text-text-3 text-xs tabular-nums">
                {live.length > 0 && !gone
                  ? t("office.warning_sheet.position", {
                      index: index + 1,
                      total: live.length,
                    })
                  : null}
              </span>
              <Button
                size="icon"
                variant="ghost"
                aria-label={t("office.warning_sheet.prev")}
                aria-keyshortcuts="ArrowLeft"
                disabled={!prev}
                onClick={goPrev}
              >
                <ChevronLeft className="size-4" aria-hidden />
              </Button>
              <Button
                size="icon"
                variant="ghost"
                aria-label={t("office.warning_sheet.next")}
                aria-keyshortcuts="ArrowRight"
                disabled={!next}
                onClick={goNext}
              >
                <ChevronRight className="size-4" aria-hidden />
              </Button>
            </div>
          </div>
          <SheetDescription>{t("office.warning_sheet.hint")}</SheetDescription>
        </SheetHeader>

        {current && top ? (
          <div className="mt-4 space-y-5" data-testid="warning-related-record">
            <div className="space-y-1">
              <Button
                ref={backRef}
                size="sm"
                variant="ghost"
                className="-ms-2"
                onClick={back}
                data-testid="warning-related-back"
              >
                <ChevronLeft className="size-4" aria-hidden />
                {depth > 1
                  ? t("office.warning_sheet.related_back_step")
                  : t("office.warning_sheet.related_back")}
              </Button>
              <h3 className="text-sm font-semibold">
                {t("office.warning_sheet.related_title", {
                  kind: t(`office.related.kind.${top.kind}`),
                  record: top.label || "—",
                })}
              </h3>
            </div>
            <RecordDetail
              key={`${top.kind}:${top.uuid}`}
              engagement={current.engagement_uuid}
              entityType={top.kind}
              kind={top.kind}
              uuid={top.uuid}
              onOpenRelated={openRelated}
            />
          </div>
        ) : !current ? null : (
          <div className="mt-4 space-y-5">
            <section
              className="border-line space-y-2 rounded-xl border p-3"
              aria-live="polite"
            >
              <div className="flex flex-wrap items-center gap-2">
                <SeverityBadge severity={current.severity} />
                {current.period ? (
                  <Figure className="text-text-3 text-xs">
                    {current.period}
                  </Figure>
                ) : null}
              </div>
              <p className="text-sm">{text(current)}</p>
              {duplicates.length > 0 && current.engagement_uuid ? (
                <p className="text-sm" data-testid="duplicate-candidates">
                  {t("office.warning_sheet.duplicate_candidates")}{" "}
                  {duplicates.map((id, i) => (
                    <Link
                      key={id}
                      href={routes.tenant.engagementInvoice(
                        slug,
                        current.engagement_uuid,
                        id,
                      )}
                      className="text-brand-text me-2 underline-offset-4 hover:underline"
                    >
                      {t("office.warning_sheet.duplicate_open", {
                        index: String(i + 1),
                      })}
                    </Link>
                  ))}
                </p>
              ) : null}
              {!gone && kind === "invoice" ? (
                <p
                  className="text-text-3 text-xs"
                  data-testid="invoice-fix-hint"
                >
                  {t("office.warning_sheet.invoice_hint")}
                </p>
              ) : null}
              {gone || pending ? (
                <p className="text-ok text-sm font-medium">
                  {t("office.warning_sheet.closed")}
                </p>
              ) : null}
              {!gone ? (
                <div hidden={pending} data-testid="warning-sheet-actions">
                  <ApiWarningActions
                    warning={pending ? { ...current, status: "open" } : current}
                    requestText={text(current)}
                    onDecided={afterDecided}
                    onExclude={() => setExcluding(current.uuid)}
                  />
                </div>
              ) : null}
              {gone && after ? (
                <div className="flex flex-wrap items-center gap-2">
                  <Button
                    size="sm"
                    onClick={() => open(after, live.indexOf(after))}
                  >
                    {t("office.warning_sheet.next")}
                    <ChevronRight className="size-4" aria-hidden />
                  </Button>
                  {autoNext ? (
                    <>
                      <span
                        className="text-text-3 text-xs"
                        data-testid="warning-auto-next"
                      >
                        {t("office.warning_sheet.auto_next")}
                      </span>
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() => setStay(current.uuid)}
                      >
                        {t("office.warning_sheet.stay")}
                      </Button>
                    </>
                  ) : null}
                </div>
              ) : null}
            </section>
            {/* Fatura kalemi uyarısı (#570): kalemin hesap kodu burada düzeltilir. */}
            {!gone ? (
              <WarningCodeFix
                key={current.uuid}
                warning={current}
                onDone={afterDecided}
              />
            ) : null}
            {/* Fatura uyarısı (#546): beyan dışı bırakmak uyarıyı da kapatır. */}
            {(current.entity_type === "invoice" ||
              current.entity_type === "invoice_item") &&
            current.entity_uuid &&
            current.engagement_uuid ? (
              <WarningInvoiceExclusion
                key={`exclusion-${current.uuid}-${excluding === current.uuid}`}
                engagement={current.engagement_uuid}
                invoice={current.entity_uuid}
                start={
                  excluding === current.uuid
                    ? {
                        reason: EXCLUSION_WARNINGS[current.code]?.reason,
                        duplicate_of: duplicates[0] ?? null,
                      }
                    : undefined
                }
              />
            ) : null}
            {/* Alış faturası uyarısı (#640): KDV indirim dönemi buradan da değişir. */}
            {(current.entity_type === "invoice" ||
              current.entity_type === "invoice_item") &&
            current.entity_uuid &&
            current.engagement_uuid ? (
              <WarningVatDeduction
                key={`vat-${current.uuid}`}
                engagement={current.engagement_uuid}
                invoice={current.entity_uuid}
              />
            ) : null}
            {current.code === BALANCE_WARNING_CODE &&
            current.period &&
            current.engagement_uuid ? (
              <BankBalanceCheckPanel
                engagement={current.engagement_uuid}
                period={current.period}
              />
            ) : null}
            {/* Dönem uyarısı (#570): işaret ettiği hareketler burada çözülür. */}
            {!gone && kind !== "bank_transaction" && current.engagement_uuid ? (
              <WarningTransactions
                key={current.uuid}
                engagement={current.engagement_uuid}
                items={warningTransactions(current.params)}
              />
            ) : null}
            <RecordDetail
              engagement={current.engagement_uuid}
              entityType={current.entity_type}
              kind={kind}
              uuid={current.entity_uuid ?? null}
              warning={current.uuid}
              onOpenRelated={openRelated}
            />
          </div>
        )}
      </SheetContent>
    </Sheet>
  );
}
