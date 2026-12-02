import { describe, expect, it } from "vitest";

import {
  canCompleteManually,
  canRetry,
  filesToUpload,
  discoveryPaused,
  lucaNotReady,
  recoveryReason,
  splitDocuments,
  suggestsManual,
  waitingLucaTasks,
  type RecoveryTask,
} from "./luca-recovery";

const doc = (key: string, no: string) => ({ document_key: key, document_no: no, document_date: "2026-10-03" });

const task = (over: Partial<RecoveryTask> = {}): RecoveryTask => ({
  kind: "luca_bulk_export",
  status: "partial",
  resolution: null,
  files: [
    { uuid: "f1", name: "banka.xlsx", status: "ok", documents: [doc("bank:1", "B1")], entry_results: [] },
    {
      uuid: "f2",
      name: "fatura.xlsx",
      status: "failed",
      imported_count: 1,
      documents: [doc("ettn:a", "A1"), doc("ettn:b", "A2")],
      entry_results: [{ document_key: "ettn:b", status: "failed", reason: "Hesap kodu bulunamadı" }],
    },
    { uuid: "f3", name: "z.xlsx", status: "failed", documents: [doc("z:1", "Z1")], entry_results: [] },
  ],
  ...over,
});

describe("Luca hata yönetimi", () => {
  it("kısmi başarıda gönderilen ve gönderilmeyen belgeler ayrı listelenir", () => {
    const { sent, notSent, manual } = splitDocuments(task());
    expect(sent.map((d) => d.no)).toEqual(["B1", "A1"]);
    expect(notSent.map((d) => [d.no, d.reason])).toEqual([
      ["A2", "Hesap kodu bulunamadı"],
      ["Z1", undefined],
    ]);
    expect(manual).toEqual([]);
  });

  it("tekrar dene yalnız Luca'nın hiç almadığı dosya varsa", () => {
    expect(canRetry(task())).toBe(true);
    const onlyPartial = task();
    onlyPartial.files = onlyPartial.files.slice(0, 2);
    expect(canRetry(onlyPartial)).toBe(false);
    expect(canRetry(task({ resolution: "manual" }))).toBe(false);
    expect(canRetry(task({ status: "needs_check" }))).toBe(false);
  });

  it("elle tamamlanan görev bir daha gönderilmez", () => {
    expect(canCompleteManually(task())).toBe(true);
    expect(canCompleteManually(task({ status: "needs_check" }))).toBe(true);
    expect(canCompleteManually(task({ resolution: "manual" }))).toBe(false);
    expect(canCompleteManually(task({ status: "done" }))).toBe(false);
    expect(canCompleteManually(task({ kind: "luca_cari_sync" }))).toBe(false);
    const done = task({ resolution: "manual" });
    done.files = done.files.map((f) => (f.status === "ok" ? f : { ...f, status: "manual" }));
    expect(filesToUpload(done)).toEqual([]);
    expect(splitDocuments(done).manual.map((d) => d.no)).toEqual(["A1", "A2", "Z1"]);
  });

  it("hata koduna göre sade neden; ekran tanınmadıysa elle yol önerilir", () => {
    expect(recoveryReason(task({ status: "failed", error_code: "FIRM_MISMATCH" }))).toBe("firm");
    expect(recoveryReason(task({ status: "failed", error_code: "FIRM_NOT_IN_LUCA" }))).toBe("firm_not_in_luca");
    expect(recoveryReason(task({ status: "failed", error_code: "PERIOD_MISMATCH" }))).toBe("period");
    expect(recoveryReason(task({ status: "failed", error_code: "LOGIN_TIMEOUT" }))).toBe("session");
    expect(recoveryReason(task())).toBe("rejected");
    expect(suggestsManual(task({ status: "failed", error_code: "SCREEN_CHANGED" }))).toBe(true);
    expect(recoveryReason(task({ files: [], error_code: "BILINMEYEN" }))).toBe(null);
  });
});

describe("Luca otomatik aktarımı henüz açılmadı", () => {
  it("yalnız Luca açık ve harita yer tutucuyken", () => {
    expect(discoveryPaused({ helper: { discovery_active: true } })).toBe(true);
    expect(discoveryPaused({ helper: { discovery_active: false } })).toBe(false);
    expect(discoveryPaused({ helper: null })).toBe(false);
    expect(discoveryPaused(null)).toBe(false);
    expect(lucaNotReady({ luca_enabled: true, luca_map: { placeholder: true } })).toBe(true);
    expect(lucaNotReady({ luca_enabled: false, luca_map: { placeholder: true } })).toBe(false);
    expect(lucaNotReady({ luca_enabled: true, luca_map: { placeholder: false } })).toBe(false);
    expect(lucaNotReady({ luca_enabled: true, luca_map: null })).toBe(false);
    expect(lucaNotReady(undefined)).toBe(false);
  });

  it("bekleyen aktarım: dosyalar, hazırlama ve elle tamamlama; mükellefe göre süzülür", () => {
    const meta = (uuid: string, eng: string) => ({ uuid, engagement_uuid: eng, taxpayer: { title: "Zeytin Gıda" } });
    const queued = { ...task({ status: "queued" }), ...meta("t1", "e1") };
    const unbuilt = { ...task({ status: "queued", files: [] }), ...meta("t4", "e1") };
    const ended = { ...task({ status: "failed" }), ...meta("t2", "e1") };
    const running = { ...task({ status: "running" }), ...meta("t3", "e2") };
    const got = waitingLucaTasks([queued, unbuilt, ended, running], "e1");
    expect(got.map((w) => [w.taskId, w.files.map((f) => f.name), w.canPrepare, w.canComplete])).toEqual([
      ["t1", ["fatura.xlsx", "z.xlsx"], true, true],
      ["t4", [], true, false],
    ]);
    const all = waitingLucaTasks([queued, running]);
    expect(all.map((w) => [w.taskId, w.canPrepare, w.canComplete])).toEqual([
      ["t1", true, true],
      ["t3", false, false],
    ]);
  });
});

describe("yardımcının almadığı görev", () => {
  it("Tekrar dene açık, neden not_taken", () => {
    const t = task({ status: "failed", error_code: "HELPER_DID_NOT_TAKE", files: [] });
    expect(canRetry(t)).toBe(true);
    expect(recoveryReason(t)).toBe("not_taken");
  });
  it("rapor görevinde de Tekrar dene açık", () => {
    for (const kind of ["luca_trial_balance_export", "luca_payroll_export"]) {
      const t = task({ kind, status: "failed", error_code: "HELPER_DID_NOT_TAKE", files: [] });
      expect(canRetry(t)).toBe(true);
      expect(canRetry({ ...t, resolution: "manual" })).toBe(false);
      expect(canRetry({ ...t, error_code: "LOGIN_TIMEOUT" })).toBe(false);
    }
  });
});
