import { OfficeHome } from "@/features/office/components/office-home";
import { OfficeSetupCard } from "@/features/office-setup";

export default function TenantHomePage() {
  return <OfficeHome notices={<OfficeSetupCard />} />;
}
