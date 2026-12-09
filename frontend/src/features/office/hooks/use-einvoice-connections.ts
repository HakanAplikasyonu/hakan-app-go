"use client";

import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";

import type { components } from "@/generated/api";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { tenantRequest } from "@/lib/api/tenant-request";

export type EinvoiceIntegrator = components["schemas"]["EinvoiceIntegrator"];
export type EinvoiceConnection = components["schemas"]["EinvoiceConnection"];
export type EinvoiceConnectionTest =
  components["schemas"]["EinvoiceConnectionTest"];
export type EinvoiceCompleteness =
  components["schemas"]["EinvoiceCompleteness"];
export type EinvoiceGapDocument = components["schemas"]["EinvoiceGapDocument"];
export type EinvoiceRetryMissing =
  components["schemas"]["EinvoiceRetryMissing"];

/**
 * Panele inmeyen belgenin nedeninin çeviri anahtarı
 * (sources.einvoice.gap_reason_*): backend gapReason kodları sade
 * Türkçe nedenlere iner.
 */
export function gapReasonKey(reason?: string | null): string {
  switch (reason) {
    case "not_available":
      return "gap_reason_not_available";
    case "fetch_failed":
      return "gap_reason_fetch";
    case "payload_unknown":
    case "mapping_failed":
    case "uuid_mismatch":
      return "gap_reason_unreadable";
    case "party_mismatch":
      return "gap_reason_party";
    case "store_failed":
      return "gap_reason_store";
    default:
      return "gap_reason_unknown";
  }
}

/**
 * Dönem özeti durumu (#780): eksik ya da entegratörde artık görünmeyen
 * belge varsa "eksik", yalnız inmekte olan varsa "iniyor", belge yoksa
 * "boş", hepsi paneldeyse "tam". Kilitli dönemin değişiklik talebinde
 * bekleyen belge (held, #1130) panelde değildir: "iniyor" gibi beklemededir.
 */
export function completenessState(
  c: Pick<
    EinvoiceCompleteness,
    "listed" | "missing" | "pending" | "held" | "not_at_source"
  >,
): "missing" | "pending" | "empty" | "complete" {
  if (c.missing > 0 || c.not_at_source > 0) return "missing";
  if (c.pending > 0 || c.held > 0) return "pending";
  if (c.listed === 0) return "empty";
  return "complete";
}

/**
 * Entegratör hatasının ekrandaki türü (sources.einvoice.test_*): bağlantı
 * testinin `kind` değeri de son çekimin go-ubltr hata türü de buraya iner.
 */
export function failureKind(kind?: string | null) {
  switch (kind) {
    case "auth":
    case "permission":
    case "timeout":
    case "unavailable":
      return kind;
    case "transport":
      return "unavailable";
    case "rate_limit":
    case "rate-limit":
      return "rate_limit";
    // Doğrulanmamış uyarlayıcı (QNB eFinans): yanıt okunamadı ya da canlı
    // servis adresi girilmedi.
    case "unexpected_response":
    case "endpoint_missing":
      return kind;
    default:
      return "unknown";
  }
}

/**
 * Bağlantı testi sonucunun çeviri anahtarı (sources.einvoice.*). IP ile
 * yetkilendiren entegratörde (İşNet) kullanıcı yoktur: başarı ve izin
 * hatası IP/VKN diliyle söylenir.
 */
export function testOutcomeKey(
  result: { ok: boolean; kind?: string | null },
  ipFiltered: boolean,
): string {
  if (result.ok) return ipFiltered ? "test_ok_ip" : "test_ok";
  const kind = failureKind(result.kind);
  if (kind === "permission" && ipFiltered) return "ip_not_allowed";
  return `test_${kind}`;
}

/**
 * Bağlantının son hatasının çeviri anahtarı. auth_failed durumu izin
 * hatasından da gelir (İşNet'te IP tanımsız, EDM'de web servis yetkisi
 * yok): o zaman "kullanıcı adı veya şifre yanlış" denmez.
 */
export function connectionErrorKey(conn: {
  state: string;
  ip_filtered: boolean;
  error?: { kind?: string | null; code?: string | null } | null;
}): string {
  const kind = failureKind(errorCodeKind(conn.error?.code) ?? conn.error?.kind);
  if (
    conn.ip_filtered &&
    (kind === "permission" || conn.state === "auth_failed")
  )
    return "ip_not_allowed";
  if (kind === "permission") return "test_permission";
  if (conn.state === "auth_failed") return "auth_failed";
  if (kind === "unknown") return "last_error";
  return `test_${kind}`;
}

/**
 * Çekim hatasının kodu kendi türünü seçer (backend entegrator.Code*): son
 * çekimin go-ubltr türü "unknown" / "invalid-request" olsa da ofis yanıtın
 * okunamadığını ya da servis adresinin eksik olduğunu görür.
 */
function errorCodeKind(code?: string | null) {
  switch (code) {
    case "UNEXPECTED_RESPONSE":
      return "unexpected_response";
    case "ENDPOINT_MISSING":
      return "endpoint_missing";
  }
  return null;
}

const base = (engagement: string) =>
  `/v1/tenant/engagements/${encodeURIComponent(engagement)}/einvoice-connections`;

/** Formdan gelen değerler: boşlukları kırpılmış, boş olanlar atılmış. */
export function cleanValues(values: Record<string, string>) {
  const out: Record<string, string> = {};
  for (const [k, v] of Object.entries(values)) {
    const s = v.trim();
    if (s) out[k] = s;
  }
  return out;
}

/**
 * Bağlantı bekliyor mu: kimlik girildi, ilk çekim sırada ya da sürüyor.
 * Bu sürede liste kendini yeniler; sonuç (aktif / reddedildi) işçiden gelir.
 */
export function isWaiting(conn: Pick<EinvoiceConnection, "state">) {
  return conn.state === "waiting";
}

/**
 * İlk yükleme sürüyor mu (#780): sırada, son iki ay geliyor ya da geçmiş
 * aylar listeleniyor. Bu sürede kart canlı ilerleme gösterir.
 */
export function isLoadingHistory(conn: Pick<EinvoiceConnection, "progress">) {
  return !!conn.progress && conn.progress.phase !== "done";
}

/** Mükellefin e-fatura entegratör bağlantıları (#518, A1). */
export function useEinvoiceConnections(engagement: string) {
  const { slug } = useTenant();
  const qc = useQueryClient();
  const key = [
    "tenant",
    slug.toLowerCase(),
    "einvoice-connections",
    engagement,
  ];

  const integrators = useQuery({
    queryKey: ["tenant", slug.toLowerCase(), "einvoice-integrators"],
    queryFn: () =>
      tenantRequest<{ items: EinvoiceIntegrator[] }>(
        slug,
        "GET",
        "/v1/tenant/einvoice-integrators",
      ),
    staleTime: 5 * 60_000,
  });
  const connections = useQuery({
    queryKey: key,
    queryFn: () =>
      tenantRequest<{ items: EinvoiceConnection[] }>(
        slug,
        "GET",
        base(engagement),
      ),
    // İlk yükleme sürerken ilerleme 5 sn'de bir, başka bekleme 10 sn'de
    // bir yenilenir (#780).
    refetchInterval: (q) =>
      q.state.data?.items.some(isLoadingHistory)
        ? 5_000
        : q.state.data?.items.some(isWaiting)
          ? 10_000
          : false,
  });

  const invalidate = () => qc.invalidateQueries({ queryKey: key });
  const one = (uuid: string) =>
    `${base(engagement)}/${encodeURIComponent(uuid)}`;

  const create = useMutation({
    mutationFn: (body: { integrator_id: string; environment: string }) =>
      tenantRequest<EinvoiceConnection>(slug, "POST", base(engagement), {
        body,
        silent: true,
      }),
    onSuccess: invalidate,
  });
  const credentials = useMutation({
    mutationFn: (v: { uuid: string; values: Record<string, string> }) =>
      tenantRequest<EinvoiceConnection>(
        slug,
        "PUT",
        `${one(v.uuid)}/credentials`,
        { body: { values: cleanValues(v.values) }, silent: true },
      ),
    onSuccess: invalidate,
  });
  const sync = useMutation({
    mutationFn: (uuid: string) =>
      tenantRequest<EinvoiceConnection>(slug, "POST", `${one(uuid)}/sync`, {
        silent: true,
      }),
    onSuccess: invalidate,
  });

  const test = useMutation({
    mutationFn: (v: { uuid: string; values?: Record<string, string> }) =>
      tenantRequest<EinvoiceConnectionTest>(
        slug,
        "POST",
        `${one(v.uuid)}/test`,
        {
          body: { values: cleanValues(v.values ?? {}) },
          silent: true,
        },
      ),
  });

  const retryMissing = useMutation({
    mutationFn: (v: { uuid: string; period?: string }) =>
      tenantRequest<EinvoiceRetryMissing>(
        slug,
        "POST",
        `${one(v.uuid)}/retry-missing`,
        { body: v.period ? { period: v.period } : {}, silent: true },
      ),
    onSuccess: (_d, v) => {
      void invalidate();
      void qc.invalidateQueries({ queryKey: [...key, v.uuid, "completeness"] });
    },
  });

  // Bağlantıyı kaldırır: çekilmiş faturalar kalır, kimlik silinir.
  const remove = useMutation({
    mutationFn: (uuid: string) =>
      tenantRequest<void>(slug, "DELETE", one(uuid), { silent: true }),
    onSuccess: invalidate,
  });

  return {
    integrators,
    connections,
    create,
    credentials,
    sync,
    test,
    retryMissing,
    remove,
  };
}

/**
 * Bağlantının dönem özeti (#780): entegratörde listelenen, panele inen ve
 * eksik belgeler. period boşsa içinde bulunulan ay.
 */
export function useEinvoiceCompleteness(
  engagement: string,
  uuid: string,
  period: string,
  enabled = true,
) {
  const { slug } = useTenant();
  return useQuery({
    queryKey: [
      "tenant",
      slug.toLowerCase(),
      "einvoice-connections",
      engagement,
      uuid,
      "completeness",
      period,
    ],
    queryFn: () =>
      tenantRequest<EinvoiceCompleteness>(
        slug,
        "GET",
        `${base(engagement)}/${encodeURIComponent(uuid)}/completeness${
          period ? `?period=${encodeURIComponent(period)}` : ""
        }`,
        { silent: true },
      ),
    enabled,
    // Dönem değişirken önceki özet görünür kalır.
    placeholderData: keepPreviousData,
  });
}
