import { describe, expect, it } from "vitest";

import office from "@/locales/tr/office.json";
import sources from "@/locales/tr/sources.json";

import {
  CHANGE_FIELDS,
  canChooseTargetMonth,
  changeEntity,
  changeEntityLabel,
  changeFieldLabel,
  changeFieldValue,
  changeNumberLabel,
  changeSentence,
  decisionText,
} from "./change-request-text";

const dict: Record<string, Record<string, string>> = { office, sources };

/** Gerçek Türkçe sözlükle t; {{x}} değişkenleri yerine konur. */
const t = (key: string, vars?: Record<string, string | number>) => {
  const [ns, ...rest] = key.split(".");
  const v = dict[ns]?.[rest.join(".")];
  if (v === undefined) return key;
  return v.replace(/\{\{(\w+)\}\}/g, (_, k) => String(vars?.[k] ?? ""));
};

/** Ekranda görünmemesi gereken ham kod: snake_case, i18n anahtarı, enum. */
const RAW =
  /\b[a-z]+(?:_[a-z0-9]+)+\b|\b(?:office|sources|common)\.[a-z_.]+|\b(?:SATIS|ALIS|IADE|TEVKIFAT|ISTISNA|TRY|incoming|outgoing)\b/;

describe("değişiklik talebi Türkçe (#710)", () => {
  it("sunucunun her alanının Türkçe adı var", () => {
    for (const f of CHANGE_FIELDS) {
      const label = changeFieldLabel(f, t);
      expect(label, f).not.toBe("Diğer bilgi");
      expect(label, f).not.toMatch(RAW);
    }
    expect(changeFieldLabel("yeni_alan", t)).toBe("Diğer bilgi");
  });

  it("değerler sade metin", () => {
    const v = (f: string, x: string) => changeFieldValue(f, x, t, "tr");
    expect(v("direction", "outgoing")).toBe("Satış");
    expect(v("direction", "incoming")).toBe("Alış");
    expect(v("type", "SATIS")).toBe("Satış");
    expect(v("currency", "TRY")).toBe("TL");
    expect(v("payable_amount", "492.00")).toBe("₺ 492,00");
    expect(v("period", "2026-08")).toBe("Ağustos 2026");
    expect(v("issue_date", "2026-08-14")).toBe("14.08.2026");
    expect(v("source", "manual_upload/ubl_upload")).toBe(
      "Elle yükleme · UBL dosyası",
    );
    expect(v("source", "entegrator_izibiz/api")).toBe(
      "Izibiz entegratörü · Otomatik bağlantı",
    );
    expect(v("source", "bank_ziraat/mt940")).toBe(
      "Ziraat bankası dosyası · MT940 ekstresi",
    );
    expect(v("tax_amount", "—")).toBe("—");
  });

  it("bilinmeyen kaynak da ham görünmez", () => {
    const out = changeFieldValue("source", "yeni_sistem/yeni_yol", t, "tr");
    expect(out).toBe("Diğer kaynak · Diğer yol");
    expect(out).not.toMatch(RAW);
  });
});

describe("değişiklik talebi cümlesi (#710)", () => {
  const sum = {
    number: "GEC2026000000128",
    direction: "outgoing",
    counterparty: "Ali Yılmaz",
    payable: "492.00",
    currency: "TRY",
  };
  it("yeni fatura", () => {
    expect(changeSentence("create", "2026-08", sum, 9, t, "tr")).toBe(
      "Kapalı Ağustos 2026 dönemine yeni bir satış faturası geldi: GEC2026000000128, Ali Yılmaz, ₺ 492,00.",
    );
  });
  it("değişen fatura", () => {
    const out = changeSentence(
      "update",
      "2026-08",
      { ...sum, direction: "incoming" },
      2,
      t,
      "tr",
    );
    expect(out).toBe(
      "Kapalı Ağustos 2026 dönemindeki alış faturası değişmiş olarak yeniden geldi: GEC2026000000128, Ali Yılmaz, ₺ 492,00. 2 bilgi farklı.",
    );
    expect(out).not.toMatch(RAW);
  });
});

describe("decisionText", () => {
  it("says which option was chosen and the month", () => {
    expect(
      decisionText(
        {
          status: "applied",
          period: "2026-10",
          decision: "target_period",
          target_period: "2026-12",
        },
        t,
        "tr",
      ),
    ).toBe("Aralık 2026 ayına uygulandı");
    expect(
      decisionText(
        { status: "applied", period: "2026-10", decision: "correction" },
        t,
        "tr",
      ),
    ).toBe("Ekim 2026 dönemine düzeltme olarak işlendi");
    expect(
      decisionText(
        { status: "rejected", period: "2026-10", decision: "reject" },
        t,
        "tr",
      ),
    ).toBe("Reddedildi; kayıt değişmedi");
  });

  it("falls back to the status for old records", () => {
    expect(
      decisionText({ status: "applied", period: "2026-10" }, t, "tr"),
    ).toBe("Ekim 2026 dönemine uygulandı");
  });
});

describe("fatura dışı kayıtlar (#1130)", () => {
  it("tür adı ve numaranın adı", () => {
    expect(changeEntity("expense")).toBe("expense");
    expect(changeEntity(undefined)).toBe("invoice");
    expect(changeEntity("yeni_tur")).toBe("invoice");
    const rows = (
      ["invoice", "expense", "retail_sale", "financial_transaction"] as const
    ).map((e) => [changeEntityLabel(e, t), changeNumberLabel(e, t)]);
    expect(rows).toEqual([
      ["Fatura", "Fatura no"],
      ["Masraf", "Fiş no"],
      ["Z raporu", "Z no"],
      ["Finansal hareket", "Belge no"],
    ]);
  });

  it("seçilen aya uygula yalnız faturada", () => {
    expect(canChooseTargetMonth("invoice", "create")).toBe(true);
    expect(canChooseTargetMonth("invoice", "update")).toBe(true);
    expect(canChooseTargetMonth("invoice", "exclude")).toBe(false);
    expect(canChooseTargetMonth("expense", "create")).toBe(false);
    expect(canChooseTargetMonth("retail_sale", "update")).toBe(false);
    expect(canChooseTargetMonth("financial_transaction", "create")).toBe(false);
  });

  it("cümlede kaydın adı geçer", () => {
    const sum = {
      number: "Z-0042",
      direction: "",
      counterparty: "",
      payable: "1250.50",
      currency: "TRY",
    };
    expect(
      changeSentence("create", "2026-10", sum, 4, t, "tr", "retail_sale"),
    ).toBe(
      "Kapalı Ekim 2026 dönemine yeni bir Z raporu geldi: Z-0042, ₺ 1.250,50.",
    );
    const out = changeSentence(
      "update",
      "2026-10",
      { ...sum, number: "F-12", counterparty: "Örnek Kırtasiye" },
      2,
      t,
      "tr",
      "expense",
    );
    expect(out).toBe(
      "Kapalı Ekim 2026 dönemindeki masraf değişmiş olarak yeniden geldi: F-12, Örnek Kırtasiye, ₺ 1.250,50. 2 bilgi farklı.",
    );
    expect(out).not.toMatch(RAW);
  });

  it("alanlar ve değerler sade", () => {
    const v = (f: string, x: string) => changeFieldValue(f, x, t, "tr");
    expect(v("expense_date", "2026-10-03")).toBe("03.10.2026");
    expect(v("total_amount", "1250.50")).toBe("₺ 1.250,50");
    expect(v("direction", "in")).toBe("Giriş");
    expect(v("direction", "out")).toBe("Çıkış");
    expect(changeFieldLabel("z_report_number", t)).toBe("Z no");
    expect(changeFieldLabel("vendor_name", t)).toBe("Satıcı");
  });
});
