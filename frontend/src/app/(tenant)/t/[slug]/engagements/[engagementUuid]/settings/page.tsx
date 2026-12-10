import { EngagementSettingsPage } from "@/features/office/components/engagement-settings-page";

type Props = { params: Promise<{ engagementUuid: string }> };

/** `/t/{slug}/engagements/{uuid}/settings`: mükellef ayarları (#1167). */
export default async function EngagementSettingsRoute({ params }: Props) {
  const { engagementUuid } = await params;
  return <EngagementSettingsPage engagement={engagementUuid} />;
}
