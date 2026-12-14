"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { DatePicker } from "@/components/ui/date-picker";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { FieldLegend, FieldSet } from "@/components/ui/field";
import { Label } from "@/components/ui/label";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";

import { usePeriodText } from "../period";
import {
  bankCoverageKeys,
  bankCoverageService,
  type BankStatementGap,
} from "../services/bank-coverage.service";
import {
  DOC_CHANNELS,
  type DocChannel,
  useDocRequestChannelsOn,
} from "./doc-request-channels";

/** Yerel takvimde bugünden n gün sonrası (YYYY-MM-DD). */
function dateAfter(days: number) {
  const d = new Date();
  d.setDate(d.getDate() + days);
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

/** Mükellef başına istenmemiş eksik ekstreler (ilk geliş sırasıyla). */
function byTaxpayer(gaps: readonly BankStatementGap[]) {
  const m = new Map<string, { title: string; gaps: BankStatementGap[] }>();
  for (const g of gaps) {
    if (g.requested) continue;
    const prev = m.get(g.engagement_uuid);
    if (prev) prev.gaps.push(g);
    else m.set(g.engagement_uuid, { title: g.taxpayer_title, gaps: [g] });
  }
  return [...m.entries()].map(([engagement, v]) => ({ engagement, ...v }));
}

/**
 * Ana sayfa "Bugün" → "Eksik ekstre" satırının "Hepsini iste" düğmesi
 * (#1167 UX): henüz istenmemiş eksik ekstreler mükellef mükellef listelenir,
 * tek son tarih ve kanalla hepsi istenir. Her mükellefe tek istek gider
 * (mükellef sayfasındaki "Eksiklerin hepsini iste" ile aynı uç); açık isteği
 * olan ekstre için yenisi açılmaz.
 */
export function BulkStatementRequestDialog({
  gaps,
  open,
  onOpenChange,
}: {
  gaps: readonly BankStatementGap[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const periodText = usePeriodText();
  const qc = useQueryClient();
  const channelsOn = useDocRequestChannelsOn();
  const [due, setDue] = useState(() => dateAfter(5));
  const [channels, setChannels] = useState<DocChannel[]>(["push"]);
  const groups = byTaxpayer(gaps);
  const total = groups.reduce((n, g) => n + g.gaps.length, 0);

  const send = useMutation({
    mutationFn: async () => {
      let created = 0;
      let existing = 0;
      // Sırayla: mükellef başına bir istek (belge toplamadaki gibi).
      for (const g of groups) {
        const r = await bankCoverageService.request(slug, g.engagement, {
          items: [],
          due_date: due,
          ...(channelsOn ? { channels } : {}),
        });
        created += r.created.length;
        existing += r.existing.length;
      }
      return { created, existing };
    },
    onSuccess: (r) => {
      toast.success(t("office.bank.coverage.requested", r));
      onOpenChange(false);
    },
    onError: () => toast.error(t("office.bank.coverage.request_failed")),
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: bankCoverageKeys.gaps(slug) });
      void qc.invalidateQueries({
        queryKey: ["tenant", slug.toLowerCase(), "bank-statement-coverage"],
      });
      for (const g of groups) {
        void qc.invalidateQueries({
          queryKey: bankCoverageKeys.status(slug, g.engagement),
        });
        void qc.invalidateQueries({
          queryKey: ["tenant", slug.toLowerCase(), "doc-tasks", g.engagement],
        });
      }
    },
  });

  const toggle = (c: DocChannel, on: boolean) =>
    setChannels((prev) =>
      DOC_CHANNELS.filter((x) => (x === c ? on : prev.includes(x))),
    );

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        className="max-h-[90vh] max-w-lg overflow-y-auto"
        data-testid="bulk-statement-request"
      >
        <DialogHeader>
          <DialogTitle>
            {t("office.bank.coverage.request_all_title")}
          </DialogTitle>
          <DialogDescription>
            {t("office.today.statements_summary", {
              taxpayers: groups.length,
              count: total,
            })}{" "}
            {t("office.bank.coverage.request_description")}
          </DialogDescription>
        </DialogHeader>
        <form
          className="space-y-3"
          onSubmit={(e) => {
            e.preventDefault();
            send.mutate();
          }}
        >
          <ul
            className="divide-y rounded-lg border text-sm"
            aria-label={t("office.bank.coverage.request_list")}
          >
            {groups.map((g) => (
              <li key={g.engagement} className="px-3 py-2">
                <p className="font-medium">{g.title}</p>
                <p className="text-text-2 text-xs">
                  {g.gaps
                    .map(
                      (x) =>
                        `${
                          x.bank_id
                            ? t(`office.bank.banks.${x.bank_id}`)
                            : x.account_name
                        } ${x.currency} · ${periodText(x.period)}`,
                    )
                    .join(", ")}
                </p>
              </li>
            ))}
          </ul>
          <div className="max-w-xs space-y-1.5">
            <Label htmlFor="bulk-statement-due">
              {t("office.doc_request.due_label")}
            </Label>
            <DatePicker
              id="bulk-statement-due"
              value={due}
              onChange={(v) => setDue(v || dateAfter(5))}
            />
          </div>
          {channelsOn ? (
            <FieldSet className="space-y-2">
              <FieldLegend variant="label" className="mb-0">
                {t("office.doc_request.channels_label")}
              </FieldLegend>
              <div className="flex flex-wrap gap-4">
                {DOC_CHANNELS.map((c) => (
                  <Label
                    key={c}
                    className="flex items-center gap-2 text-sm font-normal"
                    htmlFor={`bulk-statement-channel-${c}`}
                  >
                    <Checkbox
                      id={`bulk-statement-channel-${c}`}
                      checked={channels.includes(c)}
                      onCheckedChange={(v) => toggle(c, v === true)}
                    />
                    {t(`office.doc_request.channel_${c}`)}
                  </Label>
                ))}
              </div>
            </FieldSet>
          ) : null}
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => onOpenChange(false)}
            >
              {t("common.cancel")}
            </Button>
            <Button
              type="submit"
              data-testid="bulk-statement-request-send"
              disabled={
                send.isPending ||
                groups.length === 0 ||
                (channelsOn && channels.length === 0)
              }
            >
              {t("office.today.statements_send", { count: groups.length })}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
