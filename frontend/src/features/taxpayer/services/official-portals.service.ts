import type { components } from "@/generated/api";

import { taxpayerRequest } from "./taxpayer.service";

export type TaxpayerOfficialPortals =
  components["schemas"]["TaxpayerOfficialPortals"];

export const officialPortalKeys = {
  list: (uuid: string) =>
    ["taxpayer", uuid.toLowerCase(), "official-portals"] as const,
};

export const officialPortalService = {
  /** Ofisin gösterdiği resmi siteler (#957); boşsa kart çizilmez. */
  list(taxpayer: string) {
    return taxpayerRequest<TaxpayerOfficialPortals>(
      "GET",
      "/v1/taxpayer/official-portals",
      { taxpayer, silent: true },
    );
  },
};
