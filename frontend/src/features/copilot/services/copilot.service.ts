import type { components } from "@/generated/api";
import { tenantRequest } from "@/lib/api/tenant-request";

import { remainingOffsets, WORKFLOW_PAGE_LIMIT } from "../lib/paging";

export type CopilotAction = components["schemas"]["CopilotAction"];
export type CopilotStep = components["schemas"]["CopilotStep"];
export type CopilotStepKey = CopilotStep["key"];
export type CopilotStepStatus = CopilotStep["status"];
export type CopilotWorkflowRow = components["schemas"]["CopilotWorkflowRow"];
export type CopilotWorkflowPage = components["schemas"]["CopilotWorkflowPage"];
export type CopilotWorkflowSummary =
  components["schemas"]["CopilotWorkflowSummary"];
/** Sıradaki iş listesinin süzgeci; step ve summary ofis sayaçları (#780). */
export type CopilotWorkflowQuery = {
  period: string;
  search: string;
  limit: number;
  offset: number;
  step?: CopilotStepKey | null;
  summary?: boolean;
};
export type CopilotPlan = components["schemas"]["CopilotPlan"];
export type CopilotPlanStep = components["schemas"]["CopilotPlanStep"];
export type CopilotNote = components["schemas"]["CopilotNote"];
export type CopilotStepResult = {
  status: "done" | "failed" | "skipped";
  error_code?: string;
};

type WorkflowListQuery = Omit<CopilotWorkflowQuery, "limit" | "offset">;

export const copilotKeys = {
  all: (slug: string) => ["tenant", slug.toLowerCase(), "copilot"] as const,
  workflow: (slug: string, q: CopilotWorkflowQuery) =>
    [...copilotKeys.all(slug), "workflow", q] as const,
  workflowAll: (slug: string, q: WorkflowListQuery) =>
    [...copilotKeys.all(slug), "workflow-all", q] as const,
  engagement: (slug: string, engagement: string, period: string) =>
    [
      ...copilotKeys.all(slug),
      "engagement",
      engagement.toLowerCase(),
      period,
    ] as const,
  plans: (slug: string) => [...copilotKeys.all(slug), "plans"] as const,
};

/**
 * Co-pilot (#392): the period close chain of every engagement and the
 * command bar's action plans. A plan is only a proposal: each step runs
 * through its own existing endpoint after the user approves it
 * (`lib/run-action.ts`), and the outcome is recorded here.
 */
export const copilotService = {
  /**
   * Every row of the list: the first page (with the office counters), then
   * the remaining pages side by side, as many as the server's total says.
   */
  async workflowAll(
    slug: string,
    q: WorkflowListQuery,
  ): Promise<CopilotWorkflowPage> {
    const first = await copilotService.workflow(slug, {
      ...q,
      limit: WORKFLOW_PAGE_LIMIT,
      offset: 0,
    });
    const offsets = remainingOffsets(first.total, WORKFLOW_PAGE_LIMIT);
    if (offsets.length === 0) return first;
    const rest = await Promise.all(
      offsets.map((offset) =>
        copilotService.workflow(slug, {
          ...q,
          summary: false,
          limit: WORKFLOW_PAGE_LIMIT,
          offset,
        }),
      ),
    );
    const items = [first.items, ...rest.map((page) => page.items)].flat();
    return { ...first, items, limit: items.length };
  },
  workflow(slug: string, q: CopilotWorkflowQuery) {
    return tenantRequest<CopilotWorkflowPage>(
      slug,
      "GET",
      "/v1/tenant/copilot/workflow",
      {
        query: {
          period: q.period,
          q: q.search.trim() || undefined,
          limit: q.limit,
          offset: q.offset,
          step: q.step || undefined,
          summary: q.summary ? "true" : undefined,
        },
      },
    );
  },
  engagement(slug: string, engagement: string, period: string) {
    return tenantRequest<CopilotWorkflowRow>(
      slug,
      "GET",
      `/v1/tenant/engagements/${encodeURIComponent(engagement)}/copilot/workflow`,
      // Kart sayfanın yardımcısı: hata olursa kart kalkar, sayfa sürer.
      { query: { period }, silent: true },
    );
  },
  plans(slug: string) {
    return tenantRequest<{ items: CopilotPlan[] }>(
      slug,
      "GET",
      "/v1/tenant/copilot/plans",
      { query: { limit: 10 } },
    );
  },
  /**
   * Plans a command. With engagement (the account change panel of one
   * taxpayer, #1154) only an account change proposal is planned.
   */
  createPlan(
    slug: string,
    command: string,
    period?: string,
    engagement?: string,
  ) {
    return tenantRequest<CopilotPlan>(
      slug,
      "POST",
      "/v1/tenant/copilot/plans",
      {
        body: { command, period, engagement_uuid: engagement || undefined },
        silent: true,
      },
    );
  },
  recordStep(
    slug: string,
    plan: string,
    index: number,
    result: CopilotStepResult,
  ) {
    return tenantRequest<CopilotPlan>(
      slug,
      "POST",
      `/v1/tenant/copilot/plans/${encodeURIComponent(plan)}/steps/${index}`,
      { body: result, silent: true },
    );
  },
  cancel(slug: string, plan: string) {
    return tenantRequest<CopilotPlan>(
      slug,
      "POST",
      `/v1/tenant/copilot/plans/${encodeURIComponent(plan)}/cancel`,
      { silent: true },
    );
  },
};
