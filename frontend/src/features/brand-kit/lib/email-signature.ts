/**
 * E-posta imzası (#1167): e-posta programlarının çoğunda doğru görünen
 * tablo düzeni ve satır içi stiller (Gmail, Outlook, Apple Mail).
 */

import { readableOn, websiteLabel } from "./brand";

export type SignatureInput = {
  person: string;
  role: string;
  office: string;
  slogan: string;
  phone: string;
  email: string;
  website: string;
  address: string;
  primary: string;
  secondary: string;
  /** Mutlak logo adresi (yoksa baş harfler). */
  logoUrl?: string;
  initials: string;
};

export function escapeHtml(s: string): string {
  return s
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#39;");
}

const FONT = "Arial, Helvetica, sans-serif";

function telHref(phone: string): string {
  return `tel:${phone.replace(/[^0-9+]/g, "")}`;
}

/** İmzanın HTML'i (yapıştırılmaya hazır). */
export function signatureHtml(s: SignatureInput): string {
  const e = escapeHtml;
  const mark = s.logoUrl
    ? `<img src="${e(s.logoUrl)}" alt="${e(s.office)}" height="56" style="display:block;height:56px;width:auto;max-width:160px;border:0;">`
    : `<div style="width:56px;height:56px;line-height:56px;border-radius:10px;background:${s.primary};color:${readableOn(s.primary)};font:bold 20px ${FONT};text-align:center;">${e(s.initials)}</div>`;
  const contact: string[] = [];
  if (s.phone.trim())
    contact.push(
      `<a href="${e(telHref(s.phone))}" style="color:#374151;text-decoration:none;">${e(s.phone.trim())}</a>`,
    );
  if (s.email.trim())
    contact.push(
      `<a href="mailto:${e(s.email.trim())}" style="color:#374151;text-decoration:none;">${e(s.email.trim())}</a>`,
    );
  if (s.website.trim())
    contact.push(
      `<a href="${e(s.website.trim())}" style="color:${s.primary};text-decoration:none;font-weight:bold;">${e(websiteLabel(s.website.trim()))}</a>`,
    );
  const person = s.person.trim()
    ? `<div style="font:bold 15px ${FONT};color:#111827;">${e(s.person.trim())}</div>`
    : "";
  const role = s.role.trim()
    ? `<div style="font:13px ${FONT};color:#6b7280;margin-top:2px;">${e(s.role.trim())}</div>`
    : "";
  const address = s.address.trim()
    ? `<div style="font:12px ${FONT};color:#6b7280;margin-top:4px;">${e(s.address.trim().replace(/\n/g, ", "))}</div>`
    : "";
  const slogan = s.slogan.trim()
    ? `<div style="font:italic 12px ${FONT};color:#6b7280;margin-top:2px;">${e(s.slogan.trim())}</div>`
    : "";
  return [
    `<table cellpadding="0" cellspacing="0" border="0" style="border-collapse:collapse;font-family:${FONT};">`,
    `<tr>`,
    `<td style="padding:0 14px 0 0;vertical-align:top;">${mark}</td>`,
    `<td style="padding:0 0 0 14px;border-left:3px solid ${s.secondary};vertical-align:top;">`,
    person,
    role,
    `<div style="font:bold 14px ${FONT};color:${s.primary};margin-top:${person || role ? "8px" : "0"};">${e(s.office)}</div>`,
    slogan,
    contact.length
      ? `<div style="font:12px ${FONT};color:#374151;margin-top:6px;">${contact.join(' <span style="color:#d1d5db;">|</span> ')}</div>`
      : "",
    address,
    `</td>`,
    `</tr>`,
    `</table>`,
  ].join("");
}

/** Düz metin imza (HTML desteklemeyen programlar için). */
export function signatureText(s: SignatureInput): string {
  return [
    s.person.trim(),
    s.role.trim(),
    s.office,
    s.slogan.trim(),
    [s.phone.trim(), s.email.trim(), websiteLabel(s.website.trim())]
      .filter(Boolean)
      .join(" | "),
    s.address.trim().replace(/\n/g, ", "),
  ]
    .filter(Boolean)
    .join("\n");
}
