import { describe, expect, it } from "vitest";

import {
  canCompleteManually,
  canRetry,
  filesToUpload,
  lucaNotReady,
  recoveryReason,
  splitDocuments,
  suggestsManual,
  waitingLucaFiles,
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
    expect(recoveryReason(task({ status: "failed", error_code: "PERIOD_MISMATCH" }))).toBe("period");
    expect(recoveryReason(task({ status: "failed", error_code: "LOGIN_TIMEOUT" }))).toBe("session");
    expect(recoveryReason(task())).toBe("rejected");
    expect(suggestsManual(task({ status: "failed", error_code: "SCREEN_CHANGED" }))).toBe(true);
    expect(recoveryReason(task({ files: [], error_code: "BILINMEYEN" }))).toBe(null);
  });
});

describe("Luca otomatik aktarımı henüz açılmadı", () => {
  it("yalnız Luca açık ve harita yer tutucuyken", () => {
    expect(lucaNotReady({ luca_enabled: true, luca_map: { placeholder: true } })).toBe(true);
    expect(lucaNotReady({ luca_enabled: false, luca_map: { placeholder: true } })).toBe(false);
    expect(lucaNotReady({ luca_enabled: true, luca_map: { placeholder: false } })).toBe(false);
    expect(lucaNotReady({ luca_enabled: true, luca_map: null })).toBe(false);
    expect(lucaNotReady(undefined)).toBe(false);
  });

  it("bekleyen aktarımın Luca'nın almadığı dosyaları indirilir; mükellefe göre süzülür", () => {
    const open = {
      ...task({ status: "queued" }),
      uuid: "t1",
      engagement_uuid: "e1",
      taxpayer: { title: "Zeytin Gıda" },
    };
    const ended = { ...task({ status: "failed" }), uuid: "t2", engagement_uuid: "e1", taxpayer: { title: "Zeytin Gıda" } };
    const other = { ...task({ status: "running" }), uuid: "t3", engagement_uuid: "e2", taxpayer: { title: "Ahmet" } };
    expect(waitingLucaFiles([open, ended, other], "e1").map((f) => [f.taskId, f.name])).toEqual([
      ["t1", "fatura.xlsx"],
      ["t1", "z.xlsx"],
    ]);
    expect(waitingLucaFiles([open, ended, other]).map((f) => f.taskId)).toEqual(["t1", "t1", "t3", "t3"]);
  });
});
