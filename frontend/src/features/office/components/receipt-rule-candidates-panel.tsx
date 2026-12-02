"use client";

import { Check, X } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { permissions } from "@/config/permissions";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { datetime } from "@/lib/utils/format";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import {
  useDecideReceiptRule,
  useReceiptRuleCandidates,
} from "../hooks/use-account-memory";
import type { ReceiptRuleCandidate } from "../services/account-memory.service";
import { Panel } from "./office-ui";

/**
 * Fiş kural adayları (#780): onaylı masraflarda aynı satıcı aynı hesaba
 * ofisin eşiği kadar işlenince "Kural yapılsın mı?" sorulur. Kabul: o
 * satıcının sonraki fişleri bu hesapla önerilir. Ret: bir daha sorulmaz.
 */
export function ReceiptRuleCandidatesPanel({
  engagement,
}: {
  engagement: string;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const query = useReceiptRuleCandidates(slug, engagement);
  const decide = useDecideReceiptRule(slug, engagement);
  const items = query.data?.items ?? [];
  const rules = query.data?.rules ?? [];
  const canDecide = can(permissions.tenant.receipts.approve);
  const answer = (c: ReceiptRuleCandidate, decision: "accepted" | "rejected") =>
    decide.mutate({
      vendor_tax_number: c.vendor_tax_number,
      vendor_name: c.vendor_name,
      account_code: c.account_code,
      decision,
    });
  return (
    <Panel
      title={t("office.memory.receipt_candidates_title", {
        count: items.length,
      })}
      description={t("office.memory.receipt_candidates_description")}
    >
      {query.isLoading ? (
        <Skeleton className="m-4 h-16" />
      ) : items.length === 0 ? (
        <p className="text-muted-foreground p-4 text-sm">
          {t("office.memory.receipt_candidates_empty")}
        </p>
      ) : (
        <ul className="divide-y" data-testid="receipt-rule-candidates">
          {items.map((c) => (
            <li
              key={`${c.vendor_tax_number}|${c.account_code}`}
              className="flex flex-wrap items-center justify-between gap-3 p-4"
            >
              <div className="min-w-0 space-y-0.5">
                <div className="font-medium">{c.vendor_name}</div>
                <div className="text-muted-foreground text-xs">
                  {t("office.memory.receipt_candidate_line", {
                    vkn: c.vendor_tax_number,
                    code: c.account_code,
                    count: c.decisions,
                  })}
                </div>
              </div>
              {canDecide ? (
                <div className="flex gap-2">
                  <Button
                    size="sm"
                    disabled={decide.isPending}
                    onClick={() => answer(c, "accepted")}
                  >
                    <Check className="size-4" />
                    {t("office.memory.receipt_candidate_accept")}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={decide.isPending}
                    onClick={() => answer(c, "rejected")}
                  >
                    <X className="size-4" />
                    {t("office.memory.receipt_candidate_reject")}
                  </Button>
                </div>
              ) : null}
            </li>
          ))}
        </ul>
      )}
      {rules.length > 0 ? (
        <div className="border-t p-4">
          <p className="mb-2 text-sm font-medium">
            {t("office.memory.receipt_rules_title")}
          </p>
          <ul className="text-muted-foreground space-y-1 text-sm">
            {rules.map((r) => (
              <li key={`${r.vendor_tax_number}|${r.account_code}`}>
                {t("office.memory.receipt_rule_line", {
                  vendor: r.vendor_name || r.vendor_tax_number,
                  code: r.account_code,
                  date: datetime(r.decided_at),
                })}
              </li>
            ))}
          </ul>
        </div>
      ) : null}
    </Panel>
  );
}
