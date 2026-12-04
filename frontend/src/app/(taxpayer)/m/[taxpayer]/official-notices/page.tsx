"use client";

import { use } from "react";

import { TaxpayerNoticesPage } from "@/features/official-notices";
import { TaxpayerShell } from "@/features/taxpayer";

type PageProps = {
  params: Promise<{ taxpayer: string }>;
};

export default function Page({ params }: PageProps) {
  const { taxpayer } = use(params);
  return (
    <TaxpayerShell taxpayer={taxpayer}>
      {() => <TaxpayerNoticesPage taxpayer={taxpayer} />}
    </TaxpayerShell>
  );
}
