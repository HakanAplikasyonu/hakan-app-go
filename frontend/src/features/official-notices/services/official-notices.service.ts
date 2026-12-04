import { apiConfig } from "@/config/api";
import type { components } from "@/generated/api";
import {
  TAXPAYER_HEADER,
  taxpayerRequest,
} from "@/features/taxpayer/services/taxpayer.service";
import { unwrap } from "@/lib/api";
import { ORGANIZATION_HEADER, tenantRequest } from "@/lib/api/tenant-request";

export type OfficialNotice = components["schemas"]["OfficialNotice"];
export type OfficeOfficialNotice =
  components["schemas"]["OfficeOfficialNotice"];
export type OfficialNoticeInput = components["schemas"]["OfficialNoticeInput"];
export type OfficialNoticeFilter = "open" | "closed" | "all";

/** Listedeki satır; ofis listesinde mükellef de yazar. */
export type NoticeRow = OfficialNotice &
  Partial<
    Pick<
      OfficeOfficialNotice,
      "engagement_uuid" | "taxpayer_uuid" | "taxpayer_title"
    >
  >;
export type NoticePage = {
  items: NoticeRow[];
  total: number;
  limit: number;
  offset: number;
  enabled: boolean;
};
export type NoticeListQuery = {
  status: OfficialNoticeFilter;
  limit: number;
  offset: number;
  engagement?: string;
};

/**
 * Ekranın iki tarafı da (ofis, mükellef) aynı görünümü kullanır; fark adres
 * ve başlıktadır. `engagement` yalnız ofiste anlamlıdır.
 */
export type NoticesApi = {
  key: readonly unknown[];
  list: (q: NoticeListQuery) => Promise<NoticePage>;
  get: (uuid: string, engagement?: string) => Promise<NoticeRow>;
  create: (
    body: OfficialNoticeInput,
    engagement?: string,
  ) => Promise<NoticeRow>;
  update: (
    uuid: string,
    body: OfficialNoticeInput,
    engagement?: string,
  ) => Promise<NoticeRow>;
  upload: (uuid: string, file: File, engagement?: string) => Promise<NoticeRow>;
  download: (n: NoticeRow, engagement?: string) => Promise<void>;
};

const root = () => apiConfig.baseUrl.replace(/\/$/, "");

async function putFile(
  path: string,
  file: File,
  headers: Record<string, string>,
) {
  const form = new FormData();
  form.append("file", file);
  const response = await fetch(`${root()}${path}`, {
    method: "PUT",
    credentials: "include",
    headers: { Accept: "application/json", ...headers },
    body: form,
  });
  const payload = await response.json().catch(() => undefined);
  return unwrap<NoticeRow>({ data: payload, response }, { silent: true });
}

async function saveFile(
  path: string,
  fileName: string,
  headers: Record<string, string>,
) {
  const response = await fetch(`${root()}${path}`, {
    credentials: "include",
    headers,
  });
  if (!response.ok) throw new Error(`download ${response.status}`);
  const url = URL.createObjectURL(await response.blob());
  const a = document.createElement("a");
  a.href = url;
  a.download = fileName;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 10_000);
}

export function officeNoticesApi(slug: string): NoticesApi {
  const base = (engagement = "") =>
    `/v1/tenant/engagements/${encodeURIComponent(engagement)}/official-notices`;
  const one = (uuid: string, engagement?: string) =>
    `${base(engagement)}/${encodeURIComponent(uuid)}`;
  const headers = { [ORGANIZATION_HEADER]: slug };
  return {
    key: ["tenant", slug.toLowerCase(), "official-notices"],
    list: (q) =>
      tenantRequest(slug, "GET", "/v1/tenant/official-notices", { query: q }),
    get: (uuid, engagement) =>
      tenantRequest(slug, "GET", one(uuid, engagement), { silent: true }),
    create: (body, engagement) =>
      tenantRequest(slug, "POST", base(engagement), { body, silent: true }),
    update: (uuid, body, engagement) =>
      tenantRequest(slug, "PATCH", one(uuid, engagement), {
        body,
        silent: true,
      }),
    upload: (uuid, file, engagement) =>
      putFile(`${one(uuid, engagement)}/document`, file, headers),
    download: (n, engagement) =>
      saveFile(
        `${one(n.uuid, engagement)}/document`,
        n.document?.file_name ?? "tebligat",
        headers,
      ),
  };
}

export function taxpayerNoticesApi(taxpayer: string): NoticesApi {
  const base = "/v1/taxpayer/official-notices";
  const one = (uuid: string) => `${base}/${encodeURIComponent(uuid)}`;
  const headers = { [TAXPAYER_HEADER]: taxpayer };
  return {
    key: ["taxpayer", taxpayer.toLowerCase(), "official-notices"],
    list: ({ status, limit, offset }) =>
      taxpayerRequest(
        "GET",
        `${base}?status=${status}&limit=${limit}&offset=${offset}`,
        { taxpayer },
      ),
    get: (uuid) =>
      taxpayerRequest("GET", one(uuid), { taxpayer, silent: true }),
    create: (body) =>
      taxpayerRequest("POST", base, { taxpayer, body, silent: true }),
    update: (uuid, body) =>
      taxpayerRequest("PATCH", one(uuid), { taxpayer, body, silent: true }),
    upload: (uuid, file) => putFile(`${one(uuid)}/document`, file, headers),
    download: (n) =>
      saveFile(
        `${one(n.uuid)}/document`,
        n.document?.file_name ?? "tebligat",
        headers,
      ),
  };
}
