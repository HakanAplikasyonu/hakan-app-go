import { EngagementMustahsilPage } from "@/features/office/components/engagement-mustahsil-page";

type Props = { params: Promise<{ engagementUuid: string }> };

/** `/t/{slug}/engagements/{uuid}/e-mustahsil`: e-Müstahsil makbuzları (#1167). */
export default async function EngagementMustahsilRoute({ params }: Props) {
  const { engagementUuid } = await params;
  return <EngagementMustahsilPage engagement={engagementUuid} />;
}
