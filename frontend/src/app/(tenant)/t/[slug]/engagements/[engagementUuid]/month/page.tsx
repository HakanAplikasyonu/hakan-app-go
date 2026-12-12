import { TaxpayerMonthPage } from "@/features/office/components/taxpayer-month-page";

type Props = { params: Promise<{ engagementUuid: string }> };

/** `/t/{slug}/engagements/{uuid}/month`: mükellefin ay ekranı (#1167). */
export default async function EngagementMonthRoute({ params }: Props) {
  const { engagementUuid } = await params;
  return <TaxpayerMonthPage engagement={engagementUuid} />;
}
