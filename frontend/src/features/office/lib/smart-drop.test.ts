import { describe, expect, it } from "vitest";

import {
  type DetectedFile,
  detectKind,
  extensionOf,
  planJobs,
  routeFor,
  sniffKind,
} from "./smart-drop";

const bytes = (...b: number[]) => new Uint8Array(b);
const text = (s: string) => new TextEncoder().encode(s);
const file = (name: string, type = "") =>
  new File(["x"], name, { type }) as File;

describe("sniffKind", () => {
  it("reads common signatures", () => {
    expect(sniffKind(text("%PDF-1.7"))).toBe("pdf");
    expect(sniffKind(bytes(0xff, 0xd8, 0xff, 0xe0))).toBe("image");
    expect(sniffKind(bytes(0x89, 0x50, 0x4e, 0x47, 0x0d))).toBe("image");
    expect(sniffKind(text("RIFF\0\0\0\0WEBPVP8 "))).toBe("image");
    expect(sniffKind(text("\0\0\0\x18ftypheic\0\0\0\0"))).toBe("heic");
    expect(sniffKind(bytes(0xd0, 0xcf, 0x11, 0xe0, 0xa1))).toBe("xls");
    expect(sniffKind(bytes(0x50, 0x4b, 0x03, 0x04))).toBe("zip_container");
    expect(sniffKind(text('﻿  <?xml version="1.0"?>'))).toBe("xml");
    expect(sniffKind(text(":20:STMT\n:25:ACC\n:61:2603010301C100,00"))).toBe(
      "mt940",
    );
  });

  it("returns null for plain text", () => {
    expect(sniffKind(text("Tarih;Toplam\n01.03.2026;100"))).toBeNull();
    expect(sniffKind(new Uint8Array())).toBeNull();
  });
});

describe("detectKind", () => {
  it("tells xlsx from zip by the extension", () => {
    const pk = bytes(0x50, 0x4b, 0x03, 0x04);
    expect(detectKind("liste.xlsx", "", pk)).toBe("sheet");
    expect(detectKind("faturalar.zip", "", pk)).toBe("zip");
    // Uzantısız .xlsx (ör. indirilen geçici dosya): "xl/" girdileri.
    const xlsx = new Uint8Array([...pk, ...text("\0\0\0\0xl/workbook.xml")]);
    expect(detectKind("indirilen", "", xlsx)).toBe("sheet");
    expect(detectKind("indirilen", "", pk)).toBe("zip");
    expect(
      detectKind(
        "adsiz",
        "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
        pk,
      ),
    ).toBe("sheet");
  });

  it("trusts the bytes over a wrong extension", () => {
    expect(detectKind("fis.jpg", "image/jpeg", text("%PDF-1.4"))).toBe("pdf");
    expect(detectKind("liste.xlsx", "", bytes(0xd0, 0xcf, 0x11, 0xe0))).toBe(
      "xls",
    );
  });

  it("falls back to extension, then MIME", () => {
    expect(detectKind("z.CSV", "")).toBe("sheet");
    expect(detectKind("ekstre.sta", "")).toBe("mt940");
    expect(detectKind("IMG_0001.HEIC", "")).toBe("heic");
    expect(detectKind("adsiz", "image/heif")).toBe("heic");
    expect(detectKind("adsiz", "image/png")).toBe("image");
    expect(detectKind("adsiz", "application/pdf")).toBe("pdf");
    expect(detectKind("adsiz", "text/csv")).toBe("sheet");
    expect(detectKind("adsiz", "application/xml")).toBe("xml");
    expect(detectKind("adsiz", "application/x-zip-compressed")).toBe("zip");
    expect(detectKind("notlar.docx", "")).toBe("unknown");
  });

  it("reads a .txt as a statement only with MT940 fields", () => {
    expect(detectKind("ekstre.txt", "", text(":20:A\n:61:B"))).toBe("mt940");
    expect(detectKind("liste.txt", "", text("Tarih,Toplam"))).toBe("sheet");
  });

  it("handles names without an extension", () => {
    expect(extensionOf("rapor")).toBe("");
    expect(extensionOf("rapor.")).toBe("");
    expect(extensionOf("a.b.PDF")).toBe("pdf");
  });
});

describe("routeFor", () => {
  it("routes Z report files", () => {
    expect(routeFor("zreports", "image").route).toBe("z_capture");
    expect(routeFor("zreports", "heic").route).toBe("z_capture");
    expect(routeFor("zreports", "pdf").route).toBe("z_capture");
    expect(routeFor("zreports", "sheet").route).toBe("z_sheet");
    expect(routeFor("zreports", "xls").route).toBe("z_sheet");
    expect(routeFor("expenses", "xls").route).toBe("expense_sheet");
    expect(routeFor("zreports", "xml").reason).toBe("invoice_file");
    expect(routeFor("zreports", "mt940").reason).toBe("bank_file");
  });

  it("routes expense files", () => {
    expect(routeFor("expenses", "image").route).toBe("expense_capture");
    expect(routeFor("expenses", "pdf").route).toBe("expense_capture");
    expect(routeFor("expenses", "sheet").route).toBe("expense_sheet");
    expect(routeFor("expenses", "zip").reason).toBe("invoice_file");
    expect(routeFor("expenses", "unknown").reason).toBe("unknown");
  });

  it("routes bank statements and their photos", () => {
    for (const k of ["sheet", "xls", "pdf", "mt940"] as const)
      expect(routeFor("bank", k).route).toBe("bank_statement");
    expect(routeFor("bank", "image").route).toBe("bank_photo");
    expect(routeFor("bank", "heic").route).toBe("bank_photo");
    expect(routeFor("bank", "xml").reason).toBe("invoice_file");
  });

  it("routes invoice files", () => {
    expect(routeFor("invoices", "xml").route).toBe("ubl_upload");
    expect(routeFor("invoices", "zip").route).toBe("ubl_upload");
    expect(routeFor("invoices", "pdf").route).toBe("invoice_pdf");
    expect(routeFor("invoices", "image").route).toBe("invoice_capture");
    expect(routeFor("invoices", "sheet").route).toBe("invoice_sheet");
    expect(routeFor("invoices", "xls").route).toBe("invoice_sheet");
  });

  it("routes e-Müstahsil files to the UBL upload only", () => {
    for (const k of ["xml", "zip", "pdf"] as const)
      expect(routeFor("mustahsil", k).route).toBe("mustahsil_ubl");
    expect(routeFor("mustahsil", "sheet").route).toBe("mustahsil_list");
    expect(routeFor("mustahsil", "xls").reason).toBe("mustahsil_xls");
    expect(routeFor("mustahsil", "image").reason).toBe("mustahsil_photo");
    expect(routeFor("mustahsil", "heic").reason).toBe("mustahsil_photo");
    expect(routeFor("mustahsil", "mt940").reason).toBe("bank_file");
    expect(routeFor("mustahsil", "unknown").reason).toBe("unknown");
  });
});

describe("planJobs", () => {
  const photos = (n: number): DetectedFile[] =>
    Array.from({ length: n }, (_, i) => ({
      file: file(`z${i + 1}.jpg`, "image/jpeg"),
      kind: "image" as const,
    }));

  it("makes one job per file by default", () => {
    const jobs = planJobs("zreports", [
      ...photos(10),
      { file: file("liste.xlsx"), kind: "sheet" },
      { file: file("eski.xls"), kind: "xls" },
    ]);
    expect(jobs).toHaveLength(12);
    expect(jobs.filter((j) => j.route === "z_capture")).toHaveLength(10);
    expect(
      jobs
        .filter((j) => j.route === "z_sheet")
        .map((j) => j.files[0].file.name),
    ).toEqual(["liste.xlsx", "eski.xls"]);
    expect(jobs.some((j) => j.reason)).toBe(false);
  });

  it("groups Z photos into parts of one report, at most five", () => {
    const jobs = planJobs(
      "zreports",
      [...photos(7), { file: file("z.pdf"), kind: "pdf" }],
      { zParts: true },
    );
    expect(jobs).toHaveLength(3);
    // PDF tek başına bir belgedir; fotoğraflar sırasıyla 5 + 2 parça.
    expect(jobs[0].files[0].file.name).toBe("z.pdf");
    expect(jobs[1].files.map((f) => f.file.name)).toEqual([
      "z1.jpg",
      "z2.jpg",
      "z3.jpg",
      "z4.jpg",
      "z5.jpg",
    ]);
    expect(jobs[2].files.map((f) => f.file.name)).toEqual(["z6.jpg", "z7.jpg"]);
  });

  it("joins bank photos into one statement in name order", () => {
    const jobs = planJobs("bank", [
      { file: file("sayfa10.jpg", "image/jpeg"), kind: "image" },
      { file: file("ekstre.xlsx"), kind: "sheet" },
      { file: file("sayfa2.heic"), kind: "heic" },
      { file: file("sayfa1.jpg", "image/jpeg"), kind: "image" },
    ]);
    expect(jobs).toHaveLength(2);
    expect(jobs[0].route).toBe("bank_statement");
    expect(jobs[1].route).toBe("bank_photo");
    expect(jobs[1].files.map((f) => f.file.name)).toEqual([
      "sayfa1.jpg",
      "sayfa2.heic",
      "sayfa10.jpg",
    ]);
    const many = planJobs("bank", photos(12));
    expect(many.map((j) => j.files.length)).toEqual([10, 2]);
  });

  it("ignores the parts option on other pages", () => {
    const jobs = planJobs("expenses", photos(3), { zParts: true });
    expect(jobs).toHaveLength(3);
    expect(jobs.every((j) => j.route === "expense_capture")).toBe(true);
  });
});

describe("routeFor month", () => {
  it("sends each kind of the month screen to its existing path", () => {
    expect(routeFor("month", "xml")).toEqual({ route: "ubl_upload" });
    expect(routeFor("month", "zip")).toEqual({ route: "ubl_upload" });
    expect(routeFor("month", "sheet")).toEqual({ route: "bank_statement" });
    expect(routeFor("month", "xls")).toEqual({ route: "bank_statement" });
    expect(routeFor("month", "mt940")).toEqual({ route: "bank_statement" });
    expect(routeFor("month", "pdf")).toEqual({ route: "invoice_pdf" });
    expect(routeFor("month", "image")).toEqual({ route: "expense_capture" });
    expect(routeFor("month", "heic")).toEqual({ route: "expense_capture" });
    expect(routeFor("month", "unknown")).toEqual({ reason: "unknown" });
  });

  it("plans one job per file on the month screen", () => {
    const jobs = planJobs("month", [
      { file: file("a.xml"), kind: "xml" },
      { file: file("b.jpg"), kind: "image" },
      { file: file("c.jpg"), kind: "image" },
    ]);
    expect(jobs.map((j) => j.route)).toEqual([
      "ubl_upload",
      "expense_capture",
      "expense_capture",
    ]);
  });
});
