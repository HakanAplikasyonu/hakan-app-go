import { EngagementSgkPage } from "@/features/office/components/engagement-sgk-page";

type Props = { params: Promise<{ engagementUuid: string }> };

/** `/t/{slug}/engagements/{uuid}/sgk`: SGK borcu yoktur yazısı (#925). */
export default async function EngagementSgkRoute({ params }: Props) {
  const { engagementUuid } = await params;
  return <EngagementSgkPage engagement={engagementUuid} />;
}
