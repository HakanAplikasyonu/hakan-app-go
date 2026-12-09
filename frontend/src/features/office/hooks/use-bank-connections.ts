"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import type { components } from "@/generated/api";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { tenantRequest } from "@/lib/api/tenant-request";

import { downloadFile } from "../services/download";

export type BankService = components["schemas"]["BankService"];
export type BankCatalogEntry = components["schemas"]["BankCatalogEntry"];
export type BankServiceList =
  components["schemas"]["EnvelopeBankServiceList"]["data"];
export type BankConnection = components["schemas"]["BankConnection"];
export type BankCredentialField = components["schemas"]["BankCredentialField"];
export type BankSyncResult =
  components["schemas"]["EnvelopeBankSyncResult"]["data"];

const base = (engagement: string) =>
  `/v1/tenant/engagements/${encodeURIComponent(engagement)}/bank-connections`;

/**
 * Bağlantının sıradaki adımı (20 §5.2): talimat → şubeye teslim → servis
 * kullanıcısı → aktif. `failed` bağlantı kimlik bilgisini yeniden ister.
 */
export type BankStep = "instruction" | "submit" | "credentials" | "active";

export function bankStep(conn: Pick<BankConnection, "setup_state">): BankStep {
  switch (conn.setup_state) {
    case "draft":
      return "instruction";
    case "form_ready":
      return "submit";
    case "active":
      return "active";
    default:
      // submitted_to_bank, credentials_entered, verifying, failed
      return "credentials";
  }
}

/** Boşluk ve satır sonlarıyla ayrılmış IBAN'lar (boşluklu yazım korunmaz). */
export function splitIBANs(text: string): string[] {
  const out: string[] = [];
  for (const line of text.split(/[\n,;]+/)) {
    const v = line.replace(/\s+/g, "").toUpperCase();
    if (v && !out.includes(v)) out.push(v);
  }
  return out;
}

/**
 * Web servisi olmayan, yalnız ekstre yüklemesiyle çalışan bankalar: katalogda
 * "ekstre yükleme ile" diye gösterilir; canlı bağlantı varmış gibi sunulmaz.
 */
export function uploadOnlyBanks(catalog: readonly BankCatalogEntry[]) {
  return catalog.filter((b) => !b.live && b.statement_upload);
}

/**
 * Katalog rozeti: web servisi, banka test ortamında doğrulanmamış web
 * servisi (Denizbank, Garanti BBVA, Kuveyt Türk) ya da ekstre yükleme.
 */
export function catalogBadgeKey(
  b: Pick<BankCatalogEntry, "live" | "verified">,
) {
  if (!b.live) return "sources.bank.catalog_upload";
  return b.verified
    ? "sources.bank.catalog_live"
    : "sources.bank.catalog_live_unverified";
}

/** Son n gün (bugün dahil), YYYY-MM-DD: "şimdi çek" aralığı. */
export function lastDays(n: number, today = new Date()) {
  const iso = (d: Date) =>
    `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
  const from = new Date(today);
  from.setDate(from.getDate() - (n - 1));
  return { from: iso(from), to: iso(today) };
}

/** Mükellefin banka web servisi bağlantıları (#518, A2). */
export function useBankConnections(engagement: string) {
  const { slug } = useTenant();
  const qc = useQueryClient();
  const key = ["tenant", slug.toLowerCase(), "bank-connections", engagement];

  const services = useQuery({
    queryKey: ["tenant", slug.toLowerCase(), "bank-services"],
    queryFn: () =>
      tenantRequest<BankServiceList>(slug, "GET", "/v1/tenant/bank-services"),
    staleTime: 5 * 60_000,
  });
  const connections = useQuery({
    queryKey: key,
    queryFn: () =>
      tenantRequest<{ items: BankConnection[] }>(slug, "GET", base(engagement)),
  });

  const invalidate = () => qc.invalidateQueries({ queryKey: key });
  const one = (uuid: string) =>
    `${base(engagement)}/${encodeURIComponent(uuid)}`;

  const create = useMutation({
    mutationFn: (body: { bank_id: string; ibans: string[] }) =>
      tenantRequest<BankConnection>(slug, "POST", base(engagement), {
        body,
        silent: true,
      }),
    onSuccess: invalidate,
  });
  const instruction = useMutation({
    mutationFn: (uuid: string) =>
      downloadFile(slug, `${one(uuid)}/instruction`, {}, "banka-talimati.pdf"),
    // `draft` → `form_ready`.
    onSuccess: invalidate,
  });
  const submitted = useMutation({
    mutationFn: (uuid: string) =>
      tenantRequest<BankConnection>(slug, "POST", `${one(uuid)}/submitted`, {
        silent: true,
      }),
    onSuccess: invalidate,
  });
  const credentials = useMutation({
    mutationFn: (v: { uuid: string; values: Record<string, string> }) =>
      tenantRequest<BankConnection>(slug, "PUT", `${one(v.uuid)}/credentials`, {
        body: { values: v.values },
        silent: true,
      }),
    onSuccess: invalidate,
  });
  const sync = useMutation({
    mutationFn: (v: { uuid: string; from: string; to: string }) =>
      tenantRequest<BankSyncResult>(slug, "POST", `${one(v.uuid)}/sync`, {
        body: { from: v.from, to: v.to },
        silent: true,
      }),
    onSuccess: invalidate,
  });

  // Bağlantıyı kaldırır: çekilmiş hareketler kalır, kimlik silinir.
  const remove = useMutation({
    mutationFn: (uuid: string) =>
      tenantRequest<void>(slug, "DELETE", one(uuid), { silent: true }),
    onSuccess: invalidate,
  });

  return {
    services,
    connections,
    create,
    instruction,
    submitted,
    credentials,
    sync,
    remove,
  };
}
