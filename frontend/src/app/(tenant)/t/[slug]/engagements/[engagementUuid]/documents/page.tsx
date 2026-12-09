import { EngagementDocumentsPage } from "@/features/office/components/engagement-documents-page";

type Props = { params: Promise<{ engagementUuid: string }> };

export default async function EngagementDocumentsRoute({ params }: Props) {
  const { engagementUuid } = await params;
  return <EngagementDocumentsPage engagementUuid={engagementUuid} />;
}
