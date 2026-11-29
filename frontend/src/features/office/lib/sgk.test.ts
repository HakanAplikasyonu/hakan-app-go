import { describe, expect, it } from "vitest";

import en from "@/locales/en/office.json";
import tr from "@/locales/tr/office.json";

import {
  cleanCode,
  countdownLabel,
  isOpenTask,
  lastDocument,
  latestByWorkplace,
  maskedSicil,
  secondsLeft,
  SGK_STATUS_TONE,
  sgkApiErrorKey,
  sgkStatusKey,
  sgkTaskError,
  sgkWarnings,
  waitingCaptcha,
  type SgkTaskLike,
} from "./sgk";

const WP = "11111111-1111-4111-8111-111111111111";
const WP2 = "22222222-2222-4222-8222-222222222222";

function task(over: Partial<SgkTaskLike> = {}): SgkTaskLike {
  return {
    uuid: "t-1",
    status: "queued",
    created_at: "2026-11-29T09:00:00Z",
    sgk: { workplace_uuid: WP, captcha: null, document: null },
    ...over,
  };
}

const captcha = (answered: boolean, attempt = 1) => ({
  uuid: `c-${attempt}`,
  answered,
  attempt,
});

/** Çeviri anahtarı iki dilde de var (`office.` öneki dosya adı). */
function hasKey(key: string) {
  const k = key.replace(/^office\./, "");
  return k in tr && k in en;
}

describe("sgkStatusKey: beş durum", () => {
  it("bekliyor / çalışıyor / kod / tamamlandı / hata", () => {
    expect(sgkStatusKey(task({ status: "queued" }))).toBe("queued");
    expect(sgkStatusKey(task({ status: "claimed" }))).toBe("running");
    expect(sgkStatusKey(task({ status: "running" }))).toBe("running");
    expect(
      sgkStatusKey(
        task({
          status: "waiting_user",
          sgk: { workplace_uuid: WP, captcha: captcha(false), document: null },
        }),
      ),
    ).toBe("captcha");
    expect(sgkStatusKey(task({ status: "done" }))).toBe("done");
    expect(sgkStatusKey(task({ status: "failed" }))).toBe("failed");
    expect(sgkStatusKey(task({ status: "needs_check" }))).toBe("failed");
    expect(sgkStatusKey(task({ status: "cancelled" }))).toBe("cancelled");
  });

  it("kod gönderildikten sonra yardımcı çalışıyor sayılır", () => {
    const t = task({
      status: "waiting_user",
      sgk: { workplace_uuid: WP, captcha: captcha(true), document: null },
    });
    expect(waitingCaptcha(t)).toBe(false);
    expect(sgkStatusKey(t)).toBe("running");
  });

  it("her durumun tonu ve iki dilde metni var", () => {
    for (const s of Object.keys(SGK_STATUS_TONE))
      expect(hasKey(`office.sgk.status_${s}`)).toBe(true);
  });

  it("açık görev düğmeyi pasif yapar", () => {
    for (const s of ["queued", "claimed", "waiting_user", "running"])
      expect(isOpenTask(s)).toBe(true);
    for (const s of ["done", "failed", "needs_check", "cancelled", "partial"])
      expect(isOpenTask(s)).toBe(false);
  });
});

describe("sgkTaskError: açık Türkçe hata", () => {
  const failed = (error_code?: string, error_message?: string) =>
    sgkTaskError(task({ status: "failed", error_code, error_message }));

  it("şifre hatalı: masaüstünde güncelleme önerir", () => {
    const e = failed("SGK_WRONG_PASSWORD", "Kullanıcı adı veya şifre hatalı");
    expect(e).toEqual({ key: "office.sgk.error_wrong_password" });
    expect(tr["sgk.error_wrong_password"]).toContain(
      "Masaüstü yardımcısında SGK şifresini güncelleyin",
    );
  });

  it("aktivasyon yok, süre doldu, giriş yok", () => {
    expect(failed("SGK_NOT_ACTIVATED")?.key).toBe(
      "office.sgk.error_not_activated",
    );
    expect(failed("CAPTCHA_EXPIRED")?.key).toBe(
      "office.sgk.error_captcha_expired",
    );
    expect(failed("SGK_LOGIN_REMOVED")?.key).toBe(
      "office.sgk.error_login_missing",
    );
    expect(failed("SGK_LOGIN_MISSING")?.key).toBe(
      "office.sgk.error_login_missing",
    );
  });

  it("borç var / belge verilmedi: SGK'nın gerekçesi gösterilir", () => {
    expect(failed("SGK_DEBT_FOUND", " 2026/10 prim borcu ")).toEqual({
      key: "office.sgk.error_debt_found",
      reason: "2026/10 prim borcu",
    });
    expect(failed("SGK_DOCUMENT_REFUSED", "Yapılandırma var")).toEqual({
      key: "office.sgk.error_refused",
      reason: "Yapılandırma var",
    });
  });

  it("bilinmeyen kodda sunucunun metni, o da yoksa genel metin", () => {
    expect(failed("BROWSER", "Tarayıcı açılamadı")).toEqual({
      key: "office.sgk.error_other",
      reason: "Tarayıcı açılamadı",
    });
    expect(failed()).toEqual({ key: "office.sgk.error_generic" });
  });

  it("bitmemiş ya da başarılı görevde hata yok", () => {
    expect(sgkTaskError(task({ status: "running" }))).toBeNull();
    expect(sgkTaskError(task({ status: "done" }))).toBeNull();
  });

  it("bütün hata anahtarları iki dilde var", () => {
    for (const code of [
      "SGK_WRONG_PASSWORD",
      "SGK_NOT_ACTIVATED",
      "SGK_DEBT_FOUND",
      "SGK_DOCUMENT_REFUSED",
      "SGK_LOGIN_MISSING",
      "CAPTCHA_EXPIRED",
      "CAPTCHA_REJECTED",
      "OTHER",
    ]) {
      const e = failed(code, "x");
      expect(e && hasKey(e.key)).toBe(true);
    }
    expect(hasKey("office.sgk.error_generic")).toBe(true);
  });
});

describe("sgkApiErrorKey: uç hata kodları", () => {
  it("ajan kapalı, açık görev, giriş yok, kod süresi ve yeni resim", () => {
    for (const code of [
      "HELPER_DISABLED",
      "SGK_TASK_OPEN",
      "SGK_NO_WORKPLACE",
      "CAPTCHA_EXPIRED",
      "CAPTCHA_ANSWERED",
      "NOT_FOUND",
      "VALIDATION_ERROR",
    ]) {
      const key = sgkApiErrorKey(code);
      expect(key).toBe(`office.sgk.api_${code}`);
      expect(hasKey(key!)).toBe(true);
    }
    expect(sgkApiErrorKey("SOMETHING_ELSE")).toBeNull();
    expect(sgkApiErrorKey(undefined)).toBeNull();
  });
});

describe("sgkWarnings", () => {
  it("ayar gelmeden uyarı yok", () => {
    expect(sgkWarnings(undefined)).toEqual([]);
  });
  it("her şey yolundaysa uyarı yok", () => {
    expect(
      sgkWarnings({
        sgk_enabled: true,
        luca_runner: { online: true },
        sgk_map: { placeholder: false },
      }),
    ).toEqual([]);
  });
  it("ofiste çevrimiçi yardımcı yok", () => {
    expect(sgkWarnings({ sgk_enabled: true, luca_runner: null })).toEqual([
      "no_runner",
    ]);
    expect(
      sgkWarnings({ sgk_enabled: true, luca_runner: { online: false } }),
    ).toEqual(["no_runner"]);
    expect(tr["sgk.warning_no_runner"]).toMatch(
      /^Ofiste çalışan masaüstü yardımcısı yok\./,
    );
  });
  it("SGK ekran haritası yer tutucu; eski masaüstü (bilinmiyor) uyarmaz", () => {
    expect(
      sgkWarnings({
        sgk_enabled: true,
        luca_runner: { online: true },
        sgk_map: { placeholder: true },
      }),
    ).toEqual(["map_placeholder"]);
    expect(
      sgkWarnings({
        sgk_enabled: true,
        luca_runner: { online: true },
        sgk_map: null,
      }),
    ).toEqual([]);
    expect(tr["sgk.warning_map_placeholder"]).toBe(
      "SGK ekranları henüz tanıtılmadı; masaüstünde Ayarlar → SGK girişleri → 'SGK ekranlarını tanıt'.",
    );
  });
  it("kapalı yardımcı da uyarılır", () => {
    expect(
      sgkWarnings({ sgk_enabled: false, luca_runner: { online: true } }),
    ).toEqual(["disabled"]);
  });
});

describe("işyeri ve belge", () => {
  it("işyerinin en yeni görevi seçilir", () => {
    const old = task({ uuid: "old", status: "done" });
    const fresh = task({
      uuid: "new",
      status: "running",
      created_at: "2026-11-29T10:00:00Z",
    });
    const other = task({
      uuid: "other",
      sgk: { workplace_uuid: WP2, captcha: null, document: null },
    });
    const m = latestByWorkplace([old, fresh, other]);
    expect(m.get(WP)?.uuid).toBe("new");
    expect(m.get(WP2)?.uuid).toBe("other");
  });

  it("son belge tarihiyle gelir", () => {
    const doc = (uuid: string, at: string) =>
      task({
        uuid,
        status: "done",
        finished_at: at,
        sgk: {
          workplace_uuid: WP,
          captcha: null,
          document: { uuid: `d-${uuid}`, title: uuid, file_name: "a.pdf" },
        },
      });
    expect(lastDocument([task()])).toBeNull();
    const got = lastDocument([
      doc("a", "2026-10-01T08:00:00Z"),
      doc("b", "2026-11-01T08:00:00Z"),
    ]);
    expect(got?.task.uuid).toBe("b");
    expect(got?.at).toBe("2026-11-01T08:00:00Z");
  });

  it("sicil yalnız son haneleriyle görünür", () => {
    expect(maskedSicil("4821")).toBe("•••• 4821");
    expect(maskedSicil("123456789")).toBe("•••• 23456789");
  });
});

describe("güvenlik kodu akışı", () => {
  it("kod temizlenir ve sunucu kuralıyla denetlenir", () => {
    expect(cleanCode(" a b 3 4 ")).toEqual({ code: "ab34", valid: true });
    expect(cleanCode("ab").valid).toBe(false);
    expect(cleanCode("ab-12").valid).toBe(false);
    expect(cleanCode("x".repeat(13)).valid).toBe(false);
  });

  it("yanlış kodda yeni resim: ikinci deneme ayrı resim kimliğidir", () => {
    const first = task({
      status: "waiting_user",
      sgk: { workplace_uuid: WP, captcha: captcha(false, 1), document: null },
    });
    const second = task({
      status: "waiting_user",
      sgk: { workplace_uuid: WP, captcha: captcha(false, 2), document: null },
    });
    expect(waitingCaptcha(first) && waitingCaptcha(second)).toBe(true);
    expect(first.sgk?.captcha?.uuid).not.toBe(second.sgk?.captcha?.uuid);
    expect(hasKey("office.sgk.captcha_retry")).toBe(true);
  });

  it("kalan süre ve sayaç", () => {
    const now = Date.parse("2026-11-29T09:00:00Z");
    expect(secondsLeft("2026-11-29T09:04:32Z", now)).toBe(272);
    expect(secondsLeft("2026-11-29T08:59:00Z", now)).toBe(0);
    expect(secondsLeft(null, now)).toBe(0);
    expect(secondsLeft("bozuk", now)).toBe(0);
    expect(countdownLabel(272)).toBe("4:32");
    expect(countdownLabel(5)).toBe("0:05");
  });
});
