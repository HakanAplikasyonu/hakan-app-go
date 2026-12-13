"use client";

import { Layers, Loader2, RefreshCw } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";

import {
  useInvoiceRebuildPlan,
  useJournalActions,
  useJournalSettings,
} from "../hooks/use-journals";
import { journalErrorText } from "../lib/journal-error";
import {
  LUCA_INVOICE_LINE_MODES,
  isGroupedMode,
  lineModeOf,
  rebuildSummary,
  withLineMode,
  type LucaInvoiceLineMode,
} from "../lib/luca-line-mode";
import { periodLabel } from "../period";
import { LucaInvoiceGroupsPreview } from "./luca-invoice-groups";

/**
 * "Fatura satırları" on the Luca önizleme (#1160): the taxpayer's invoice
 * line layout as a compact segmented control, for purchase and sales
 * invoices alike. Choosing the other layout saves it (only this field) and
 * offers to rebuild the period's invoice fişleri; the button does the same
 * without a change. Nothing is sent to Luca.
 */
export function LucaLineModeControl({
  engagement,
  period,
  canChange,
  canRebuild,
}: {
  engagement: string;
  period: string;
  /** May save the export settings (journals.export). */
  canChange: boolean;
  /** May rebuild drafts (journals.write). */
  canRebuild: boolean;
}) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const settings = useJournalSettings(slug, engagement);
  const { saveSettings } = useJournalActions(slug, engagement);
  // The layout the rebuild dialog is open for (null = closed): the one just
  // chosen, before the settings are read again.
  const [rebuildFor, setRebuildFor] = useState<LucaInvoiceLineMode | null>(
    null,
  );
  // Aylık toplu fiş önizlemesi (#1167): read only, for every user.
  const [groupsOpen, setGroupsOpen] = useState(false);

  const saved = settings.data;
  const current = lineModeOf(saved?.luca_invoice_line_mode);
  const choose = (mode: LucaInvoiceLineMode) => {
    if (!saved || mode === current || saveSettings.isPending) return;
    saveSettings.mutate(withLineMode(saved, mode), {
      onSuccess: () => {
        toast.success(
          t("office.luca_preview.line_mode.saved", {
            mode: t(`office.luca_preview.line_mode.${mode}`),
          }),
        );
        if (canRebuild) setRebuildFor(mode);
      },
      onError: (err) =>
        toast.error(
          journalErrorText(
            t,
            err,
            t("office.luca_preview.line_mode.save_error"),
          ),
        ),
    });
  };

  return (
    <div
      className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs"
      data-testid="luca-preview-line-mode"
    >
      <span className="text-muted-foreground" id="luca-preview-line-mode-label">
        {t("office.luca_preview.line_mode.label")}
      </span>
      <div
        role="radiogroup"
        aria-labelledby="luca-preview-line-mode-label"
        className="border-line bg-surface-2 flex flex-wrap items-center rounded-md border p-0.5"
      >
        {LUCA_INVOICE_LINE_MODES.filter((m) => canChange || m === current).map(
          (m) => (
            <Button
              key={m}
              type="button"
              role="radio"
              size="sm"
              variant={m === current ? "secondary" : "ghost"}
              className="h-7 px-3 text-xs"
              aria-checked={m === current}
              disabled={!canChange || !saved || saveSettings.isPending}
              onClick={() => choose(m)}
              data-testid={`luca-preview-line-mode-${m}`}
            >
              {saveSettings.isPending &&
              saveSettings.variables?.luca_invoice_line_mode === m ? (
                <Loader2 className="size-3.5 animate-spin" aria-hidden />
              ) : null}
              {t(`office.luca_preview.line_mode.${m}`)}
            </Button>
          ),
        )}
      </div>
      <span className="text-muted-foreground">
        {isGroupedMode(current)
          ? t("office.luca_preview.line_mode.monthly_applies")
          : t("office.luca_preview.line_mode.applies")}
      </span>
      <Button
        type="button"
        size="sm"
        variant="ghost"
        className="h-7 px-2 text-xs"
        onClick={() => setGroupsOpen(true)}
        disabled={!period}
        data-testid="luca-preview-groups"
      >
        <Layers className="size-3.5" aria-hidden />
        {t("office.luca_groups.open")}
      </Button>
      {groupsOpen ? (
        <Dialog open onOpenChange={(open) => !open && setGroupsOpen(false)}>
          <DialogContent
            className="sm:max-w-3xl"
            data-testid="luca-groups-dialog"
          >
            <DialogHeader>
              <DialogTitle>{t("office.luca_groups.title")}</DialogTitle>
              <DialogDescription>
                {t("office.luca_groups.description", {
                  period: periodLabel(period, locale),
                })}
              </DialogDescription>
            </DialogHeader>
            {isGroupedMode(current) ? null : (
              <p
                className="text-status-warning text-xs"
                data-testid="luca-groups-not-chosen"
              >
                {t("office.luca_groups.not_chosen")}
              </p>
            )}
            <LucaInvoiceGroupsPreview engagement={engagement} period={period} />
            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                onClick={() => setGroupsOpen(false)}
                data-testid="luca-groups-close"
              >
                {t("office.luca_groups.close")}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      ) : null}
      {canRebuild ? (
        <Button
          type="button"
          size="sm"
          variant="ghost"
          className="h-7 px-2 text-xs"
          onClick={() => setRebuildFor(current)}
          data-testid="luca-preview-rebuild"
        >
          <RefreshCw className="size-3.5" aria-hidden />
          {t("office.luca_preview.rebuild.open")}
        </Button>
      ) : null}
      {rebuildFor ? (
        <RebuildDialog
          engagement={engagement}
          period={period}
          mode={rebuildFor}
          onClose={() => setRebuildFor(null)}
        />
      ) : null}
    </div>
  );
}

/**
 * Confirmation of the rebuild: the dry run's counts ("N fiş yeniden
 * kurulacak, M fiş elle düzenlendiği / onaylandığı için atlanacak") and the
 * skipped fişler with their reason; confirming rebuilds and refreshes the
 * preview and the Excel view.
 */
function RebuildDialog({
  engagement,
  period,
  mode,
  onClose,
}: {
  engagement: string;
  period: string;
  mode: LucaInvoiceLineMode;
  onClose: () => void;
}) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const plan = useInvoiceRebuildPlan(slug, engagement, period, mode, true);
  const { rebuildInvoiceEntries } = useJournalActions(slug, engagement);
  const summary = plan.data ? rebuildSummary(plan.data) : null;
  const pending = rebuildInvoiceEntries.isPending;

  const confirm = () =>
    rebuildInvoiceEntries.mutate(period, {
      onSuccess: (res) => {
        toast.success(
          res.skipped
            ? t("office.luca_preview.rebuild.done_skipped", {
                count: res.rebuilt,
                skipped: res.skipped,
              })
            : t("office.luca_preview.rebuild.done", { count: res.rebuilt }),
        );
        onClose();
      },
    });

  return (
    <Dialog open onOpenChange={(open) => !open && !pending && onClose()}>
      <DialogContent className="sm:max-w-lg" data-testid="luca-rebuild-dialog">
        <DialogHeader>
          <DialogTitle>{t("office.luca_preview.rebuild.title")}</DialogTitle>
          <DialogDescription>
            {t("office.luca_preview.rebuild.description", {
              period: periodLabel(period, locale),
              mode: t(`office.luca_preview.line_mode.${mode}`),
            })}
          </DialogDescription>
        </DialogHeader>
        {plan.isLoading ? (
          <p className="text-muted-foreground flex items-center gap-2 text-sm">
            <Loader2 className="size-4 animate-spin" aria-hidden />
            {t("office.luca_preview.rebuild.loading")}
          </p>
        ) : plan.isError ? (
          <p className="text-status-blocking text-sm">
            {journalErrorText(
              t,
              plan.error,
              t("office.luca_preview.rebuild.error"),
            )}
          </p>
        ) : summary ? (
          <div className="space-y-2 text-sm" data-testid="luca-rebuild-summary">
            {summary.rebuild || summary.skipped || summary.unchanged ? (
              <>
                <p
                  data-count={summary.rebuild}
                  data-testid="luca-rebuild-count"
                >
                  {t("office.luca_preview.rebuild.summary_rebuild", {
                    count: summary.rebuild,
                  })}
                  {summary.skipped
                    ? ` ${t("office.luca_preview.rebuild.summary_skipped", {
                        count: summary.skipped,
                      })}`
                    : ""}
                </p>
                {summary.unchanged ? (
                  <p className="text-muted-foreground text-xs">
                    {t("office.luca_preview.rebuild.summary_unchanged", {
                      count: summary.unchanged,
                    })}
                  </p>
                ) : null}
              </>
            ) : (
              <p className="text-muted-foreground">
                {t("office.luca_preview.rebuild.nothing")}
              </p>
            )}
            {plan.data?.truncated ? (
              <p className="text-status-warning text-xs">
                {t("office.luca_preview.rebuild.truncated")}
              </p>
            ) : null}
            {summary.skippedItems.length ? (
              <div>
                <p className="text-muted-foreground mb-1 text-xs font-medium">
                  {t("office.luca_preview.rebuild.skipped_title")}
                </p>
                <ul
                  className="border-line max-h-48 space-y-0.5 overflow-auto rounded-md border px-3 py-2 text-xs"
                  data-testid="luca-rebuild-skipped"
                >
                  {summary.skippedItems.map((it) => (
                    <li
                      key={it.draft_uuid}
                      className="flex justify-between gap-3"
                      data-reason={it.reason}
                    >
                      <span className="truncate tabular-nums">
                        {t("office.luca_preview.rebuild.entry", {
                          no: it.entry_no,
                          invoice: it.invoice_number,
                        })}
                      </span>
                      <span className="text-muted-foreground shrink-0">
                        {it.reason
                          ? t(`office.luca_preview.rebuild.reason.${it.reason}`)
                          : ""}
                      </span>
                    </li>
                  ))}
                </ul>
              </div>
            ) : null}
          </div>
        ) : null}
        {rebuildInvoiceEntries.error ? (
          <p className="text-status-blocking text-sm">
            {journalErrorText(
              t,
              rebuildInvoiceEntries.error,
              t("office.luca_preview.rebuild.error"),
            )}
          </p>
        ) : null}
        <DialogFooter>
          <Button
            type="button"
            variant="outline"
            onClick={onClose}
            disabled={pending}
          >
            {t("office.luca_preview.rebuild.cancel")}
          </Button>
          <Button
            type="button"
            onClick={confirm}
            disabled={pending || !summary || summary.rebuild === 0}
            data-testid="luca-rebuild-confirm"
          >
            {pending ? (
              <Loader2 className="size-4 animate-spin" aria-hidden />
            ) : (
              <RefreshCw className="size-4" aria-hidden />
            )}
            {t("office.luca_preview.rebuild.confirm")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
