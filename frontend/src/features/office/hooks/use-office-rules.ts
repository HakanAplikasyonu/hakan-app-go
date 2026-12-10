"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { useTenant } from "@/features/tenant/providers/tenant-provider";

import type { AccountRuleInput } from "../services/account-memory.service";
import {
  officeRulesKeys,
  officeRulesService,
} from "../services/office-rules.service";

export function useOfficeRules(enabled = true) {
  const { slug } = useTenant();
  return useQuery({
    queryKey: officeRulesKeys.all(slug),
    queryFn: () => officeRulesService.list(slug),
    enabled,
  });
}

export function useOfficeRuleActions() {
  const { slug } = useTenant();
  const qc = useQueryClient();
  const refresh = () =>
    qc.invalidateQueries({ queryKey: officeRulesKeys.all(slug) });
  return {
    save: useMutation({
      mutationFn: ({
        ruleKey,
        input,
      }: {
        ruleKey?: string;
        input: AccountRuleInput;
      }) =>
        ruleKey
          ? officeRulesService.update(slug, ruleKey, input)
          : officeRulesService.create(slug, input),
      onSuccess: refresh,
    }),
    retire: useMutation({
      mutationFn: (ruleKey: string) => officeRulesService.retire(slug, ruleKey),
      onSuccess: refresh,
    }),
  };
}
