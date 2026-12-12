import { describe, expect, it } from "vitest";

import { normalizeWebsite } from "./brand";
import { escapeHtml, signatureHtml, signatureText } from "./email-signature";

describe("e-mail signature", () => {
  const base = {
    person: "Ayşe <Örnek>",
    role: "Mali Müşavir",
    office: "Örnek & Ortakları",
    slogan: "",
    phone: "555 00 00",
    email: "info@ornek.example",
    website: "https://www.ornek.example",
    address: "Örnek Mah.\nİstanbul",
    primary: "#1f4e79",
    secondary: "#e0a526",
    initials: "ÖO",
  };

  it("escapes text and links the contact details", () => {
    const html = signatureHtml(base);
    expect(html).toContain("Ayşe &lt;Örnek&gt;");
    expect(html).toContain("Örnek &amp; Ortakları");
    expect(html).toContain('href="tel:5550000"');
    expect(html).toContain('href="mailto:info@ornek.example"');
    expect(html).toContain(">www.ornek.example</a>");
    expect(html).toContain("Örnek Mah., İstanbul");
    expect(html).not.toContain("<img");
    expect(
      signatureHtml({ ...base, logoUrl: "https://app.example/l.png" }),
    ).toContain('<img src="https://app.example/l.png"');
  });

  it("has a plain text version", () => {
    expect(signatureText(base)).toBe(
      "Ayşe <Örnek>\nMali Müşavir\nÖrnek & Ortakları\n555 00 00 | info@ornek.example | www.ornek.example\nÖrnek Mah., İstanbul",
    );
    expect(escapeHtml(`"'`)).toBe("&quot;&#39;");
    expect(normalizeWebsite("www.ornek.example")).toBe(
      "https://www.ornek.example",
    );
    expect(normalizeWebsite("")).toBe("");
  });
});
