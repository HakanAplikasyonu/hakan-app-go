import { tenantRequest } from "@/lib/api/tenant-request";

import type { AccountRule, AccountRuleInput } from "./account-memory.service";

const BASE = "/v1/tenant/account-rules";

export const officeRulesKeys = {
  all: (slug: string) =>
    ["tenant", slug.toLowerCase(), "office-account-rules"] as const,
};

/**
 * Ofis geneli hazır kurallar (#1167): engagement_id'siz kurallar her
 * mükellefin faturasına, mükellefin kendi kuralı uymadığında uygulanır.
 */
export const officeRulesService = {
  list(slug: string) {
    return tenantRequest<{ items: AccountRule[] }>(slug, "GET", BASE);
  },
  create(slug: string, input: AccountRuleInput) {
    return tenantRequest<AccountRule>(slug, "POST", BASE, { body: input });
  },
  /** Yeni sürüm; önceki sürüm geçmişte kalır. */
  update(slug: string, ruleKey: string, input: AccountRuleInput) {
    return tenantRequest<AccountRule>(
      slug,
      "PUT",
      `${BASE}/${encodeURIComponent(ruleKey)}`,
      { body: input },
    );
  },
  retire(slug: string, ruleKey: string) {
    return tenantRequest<void>(
      slug,
      "DELETE",
      `${BASE}/${encodeURIComponent(ruleKey)}`,
    );
  },
};
