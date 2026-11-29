import { describe, expect, it } from "vitest";

import { isStatementUpload } from "./doc-task-submission";

// #780: mükellefin belge isteğine gönderdiği ekstre "Bankaya aktar" ile
// panelin ekstre içe aktarımına gider; fotoğraf aktarılmaz.
describe("isStatementUpload", () => {
  const up = (kind: string) => ({ uuid: "u", file_name: "x", kind });

  it("offers Excel / CSV / MT940 files on any request", () => {
    expect(isStatementUpload(up("source_file"))).toBe(true);
    expect(isStatementUpload(up("source_file"), "Kira sözleşmesi")).toBe(true);
  });

  it("offers a PDF only on a statement request", () => {
    expect(
      isStatementUpload(up("pdf"), "Akbank TRY hesabı – Ekim 2026 ekstresi"),
    ).toBe(true);
    expect(
      isStatementUpload(up("pdf"), "EKİM 2026 AKBANK BANKA EKSTRESİ"),
    ).toBe(true);
    expect(isStatementUpload(up("pdf"), "Kira sözleşmesi")).toBe(false);
    expect(isStatementUpload(up("pdf"))).toBe(false);
  });

  it("never offers a photo", () => {
    expect(isStatementUpload(up("image"), "Ekim 2026 ekstresi")).toBe(false);
  });
});
