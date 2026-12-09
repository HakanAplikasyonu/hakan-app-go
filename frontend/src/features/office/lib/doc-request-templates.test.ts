import { describe, expect, it } from "vitest";

import {
  applyTemplate,
  BUILTIN_TEMPLATES,
  fillMonth,
  openRequestsMessage,
  readOfficeTemplates,
  templateChips,
} from "./doc-request-templates";

const tr: Record<string, string> = {
  "office.doc_request.tpl_bank_statement_label": "Banka ekstresi",
  "office.doc_request.tpl_bank_statement_title": "{{month}} banka ekstresi",
  "office.doc_request.tpl_bank_statement_note": "{{month}} hareketleri",
  "office.doc_request.copy_greeting": "Merhaba,",
  "office.doc_request.copy_greeting_named": "Merhaba {{name}},",
  "office.doc_request.copy_intro": "Bekleyen {{count}} belge:",
  "office.doc_request.copy_item": "• {{title}}",
  "office.doc_request.copy_item_due": "• {{title}} (son tarih {{date}})",
  "office.doc_request.copy_upload_app": "Uygulamadan yükleyebilirsiniz.",
  "office.doc_request.copy_upload_link": "Yüklemek için: {{link}}",
  "office.doc_request.copy_closing": "Teşekkürler.",
  "office.doc_request.copy_closing_office": "Teşekkürler, {{office}}",
};

const t = (key: string, vars?: Record<string, string | number>) => {
  const s = tr[key] ?? key;
  return s.replace(/\{\{(\w+)\}\}/g, (_, k: string) => String(vars?.[k] ?? ""));
};

describe("belge isteği şablonları", () => {
  it("ofis şablonları ayardan okunur, bozuklar atlanır", () => {
    expect(
      readOfficeTemplates({
        doc_request_templates: [
          { title: " Kira faturası {ay} ", note: "PDF", due_days: 4 },
          { title: "" },
          "x",
          { title: "Kasa", due_days: -1 },
        ],
      }),
    ).toEqual([
      { title: "Kira faturası {ay}", note: "PDF", due_days: 4 },
      { title: "Kasa", note: "" },
    ]);
    expect(readOfficeTemplates({ doc_request_templates: "x" })).toEqual([]);
    expect(readOfficeTemplates(undefined)).toEqual([]);
  });

  it("ay adı yerleşir", () => {
    expect(fillMonth("{ay} kira", "Kasım 2026")).toBe("Kasım 2026 kira");
    expect(fillMonth("{{month}} rent", "November 2026")).toBe(
      "November 2026 rent",
    );
  });

  it("ofisin şablonları önce; aynı başlık bir kez", () => {
    const chips = templateChips(
      [
        { title: "Kira faturası {ay}", note: "{ay} için", due_days: 3 },
        { title: "{ay} banka ekstresi", note: "" },
      ],
      "2026-11",
      t,
      "tr",
    );
    expect(chips[0]).toMatchObject({
      own: true,
      label: "Kira faturası Kasım 2026",
      template: { title: "Kira faturası Kasım 2026", note: "Kasım 2026 için" },
    });
    expect(chips[1].label).toBe("Kasım 2026 banka ekstresi");
    // Hazır "banka ekstresi" ofisinkiyle aynı başlık: tekrar edilmez.
    expect(chips.filter((c) => c.id === "bank_statement")).toHaveLength(0);
    expect(chips).toHaveLength(2 + BUILTIN_TEMPLATES.length - 1);
  });

  it("hazır şablon başlık, açıklama ve son tarihi doldurur", () => {
    const chip = templateChips([], "2026-11", t, "tr").find(
      (c) => c.id === "bank_statement",
    )!;
    expect(chip.label).toBe("Banka ekstresi");
    const got = applyTemplate(chip.template, new Date(2026, 11, 9));
    expect(got).toEqual({
      title: "Kasım 2026 banka ekstresi",
      note: "Kasım 2026 hareketleri",
      due: "2026-12-14",
    });
    // Gün yoksa 7, sınırlar dışı kırpılır.
    expect(
      applyTemplate({ title: "A", note: "" }, new Date(2026, 11, 9)).due,
    ).toBe("2026-12-16");
    expect(
      applyTemplate(
        { title: "A", note: "", due_days: 500 },
        new Date(2026, 0, 1),
      ).due,
    ).toBe("2026-04-01");
  });
});

describe("mesajı kopyala", () => {
  it("açık istekler en yakın son tarih önce, bağlantıyla", () => {
    const text = openRequestsMessage(
      {
        taxpayer: "Örnek Ticaret",
        office: "Deneme Müşavirlik",
        requests: [
          { title: "Z raporları", due_at: "2026-12-20T20:59:59Z" },
          {
            title: "Banka ekstresi",
            due_at: "2026-12-14T20:59:59Z",
            link: "https://app.test/m/x/tasks/1",
          },
        ],
        link: "https://app.test/m/x/tasks",
      },
      t,
      "tr",
    );
    expect(text).toBe(
      [
        "Merhaba Örnek Ticaret,",
        "",
        "Bekleyen 2 belge:",
        "• Banka ekstresi (son tarih 14.12.2026) https://app.test/m/x/tasks/1",
        "• Z raporları (son tarih 20.12.2026)",
        "",
        "Yüklemek için: https://app.test/m/x/tasks",
        "",
        "Teşekkürler, Deneme Müşavirlik",
      ].join("\n"),
    );
  });

  it("bağlantı ve ad yoksa genel metin", () => {
    const text = openRequestsMessage(
      { requests: [{ title: "Kira sözleşmesi" }] },
      t,
      "tr",
    );
    expect(text).toBe(
      [
        "Merhaba,",
        "",
        "Bekleyen 1 belge:",
        "• Kira sözleşmesi",
        "",
        "Uygulamadan yükleyebilirsiniz.",
        "",
        "Teşekkürler.",
      ].join("\n"),
    );
  });
});
