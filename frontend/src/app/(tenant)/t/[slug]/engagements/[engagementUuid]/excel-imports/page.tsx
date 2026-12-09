import { EngagementExcelImportsPage } from "@/features/office/components/engagement-excel-imports-page";

type Props = { params: Promise<{ engagementUuid: string }> };

/** `/t/{slug}/engagements/{uuid}/excel-imports`: Excel içe aktarma (#518). */
export default async function EngagementExcelImportsRoute({ params }: Props) {
  const { engagementUuid } = await params;
  return <EngagementExcelImportsPage engagement={engagementUuid} />;
}
