import { createHash } from "node:crypto";

import { expect, test } from "@playwright/test";

import { Api, DEMO } from "./lib";

/**
 * Masaüstü yardımcısının ekran haritaları sunucudan sürümlü iner. Yardımcı
 * (masaüstü ajan oturumu) GET /v1/tenant/desktop-helper-maps/{site} ile
 * haritayı, sürümünü ve içerik özetini alır; özet tutmazsa ya da sürüm
 * uygulamayla gelenden yeni değilse gömülü haritayı kullanır. Bilinmeyen
 * site 404 döner (yardımcı gömülü haritada kalır). Yardımcı anladığı harita
 * şemasını ?schema=N ile bildirir; canlı Luca haritası (cari listesini
 * sınıf sınıf okuyan harita, şema 4) yalnız bu şemayı anlayan yardımcıya
 * verilir, eskisine 404 döner. Güncel yardımcı şema 4 gönderir
 * (desktop/sidecar/helper/sel.go, MapSchema).
 */
const HELPER_SCHEMA = 4;
type HelperMap = { site: string; revision: number; version: string; sha256: string; content: string };

test("masaüstü yardımcısı ekran haritasını sürüm ve özetle sunucudan alır", async () => {
  const api = await Api.login(DEMO.owner);
  try {
    for (const site of ["luca", "sgk"]) {
      const m = await api.json<HelperMap>(await api.get(`/v1/tenant/desktop-helper-maps/${site}?schema=${HELPER_SCHEMA}`));
      expect(m.site).toBe(site);
      expect(m.revision).toBeGreaterThan(0);
      expect(m.version).not.toBe("");
      expect(createHash("sha256").update(m.content, "utf8").digest("hex")).toBe(m.sha256);
      const parsed = JSON.parse(m.content);
      expect(parsed.name).toBe(site);
      expect(parsed.revision).toBe(m.revision);
      expect(parsed.allowed_hosts.length).toBeGreaterThan(0);
    }
    for (const query of ["", "?schema=2", "?schema=3"]) {
      const old = await api.get(`/v1/tenant/desktop-helper-maps/luca${query}`);
      expect(old.status()).toBe(404);
    }
    const missing = await api.get("/v1/tenant/desktop-helper-maps/gib");
    expect(missing.status()).toBe(404);
  } finally {
    await api.dispose();
  }
});
