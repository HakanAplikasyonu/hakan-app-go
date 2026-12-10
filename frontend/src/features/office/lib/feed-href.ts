import { routes } from "@/config/routes";

import type { OfficeDashboardUpload } from "../services/dashboard.service";

/**
 * Where an item of the home page's "Bugün olanlar" feed opens: the
 * taxpayer's page that lists that upload. Receipt captures wait in the
 * taxpayer's inbox, UBL uploads land in its invoices, a document upload
 * opens its document task (or the taxpayer's documents without one).
 */
export function feedHref(
  slug: string,
  u: Pick<OfficeDashboardUpload, "kind" | "engagement_uuid" | "task_uuid">,
): string | null {
  if (!u.engagement_uuid) return null;
  switch (u.kind) {
    case "receipt":
      return routes.tenant.engagementInbox(slug, u.engagement_uuid);
    case "invoice":
      return routes.tenant.engagementInvoices(slug, u.engagement_uuid);
    case "document":
      return u.task_uuid
        ? routes.tenant.engagementDocTask(slug, u.engagement_uuid, u.task_uuid)
        : routes.tenant.engagementDocuments(slug, u.engagement_uuid);
    default:
      return routes.tenant.engagement(slug, u.engagement_uuid);
  }
}
