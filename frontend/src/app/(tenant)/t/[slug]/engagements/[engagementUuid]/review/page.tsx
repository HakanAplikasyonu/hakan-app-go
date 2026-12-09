import { EngagementReviewSettings } from "@/features/office/components/engagement-review-settings";
import { ReviewWorkspace } from "@/features/office/components/review-workspace";

type Props = { params: Promise<{ engagementUuid: string }> };

/** `/t/{slug}/engagements/{uuid}/review`: İnceleme sekmesi (#468). */
export default async function EngagementReviewRoute({ params }: Props) {
  const { engagementUuid } = await params;
  return (
    <div className="space-y-5">
      <EngagementReviewSettings engagement={engagementUuid} />
      <ReviewWorkspace />
    </div>
  );
}
