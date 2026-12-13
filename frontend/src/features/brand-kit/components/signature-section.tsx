"use client";

import { Code2, Copy } from "lucide-react";
import { useMemo, useState } from "react";
import { toast } from "sonner";

import { EntitySectionCard } from "@/components/entity";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";

import { normalizeWebsite } from "../lib/brand";
import { signatureHtml, signatureText } from "../lib/email-signature";
import { initials } from "../lib/square-card";
import type { BrandKitInput } from "../services/brand-kit.service";
import { SignaturePreview, type PreviewBrand } from "./brand-preview";

type Person = { name: string; role: string };

function storageKey(slug: string) {
  return `brand-signature:${slug.toLowerCase()}`;
}

function readPerson(slug: string): Person {
  const empty = { name: "", role: "" };
  if (typeof window === "undefined") return empty;
  try {
    const raw = window.localStorage.getItem(storageKey(slug));
    return raw ? { ...empty, ...(JSON.parse(raw) as Partial<Person>) } : empty;
  } catch {
    return empty; // Bozuk kayıt: boş başlar.
  }
}

/**
 * E-posta imzası (#1167): kişinin adı ve unvanı bu tarayıcıda saklanır
 * (her çalışan kendi imzasını yapar); ofis bilgileri kurumsal kimlikten.
 * "İmzayı kopyala" biçimli kopyalar (Gmail / Outlook imza alanına
 * yapıştırılır); "HTML" kodu ister.
 */
export function SignatureSection({
  brand,
  kit,
  logoUrl,
}: {
  brand: PreviewBrand;
  kit: BrandKitInput;
  logoUrl?: string;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const [person, setPerson] = useState<Person>(() => readPerson(slug));

  const update = (patch: Partial<Person>) =>
    setPerson((p) => {
      const next = { ...p, ...patch };
      try {
        window.localStorage.setItem(storageKey(slug), JSON.stringify(next));
      } catch {
        // Depolama kapalı: yalnız bu oturumda.
      }
      return next;
    });

  const input = useMemo(
    () => ({
      person: person.name,
      role: person.role,
      office: brand.name,
      slogan: brand.slogan,
      phone: kit.phone ?? "",
      email: kit.email ?? "",
      website: normalizeWebsite(kit.website ?? ""),
      address: kit.address ?? "",
      primary: brand.primary,
      secondary: brand.secondary,
      logoUrl:
        logoUrl && typeof window !== "undefined"
          ? new URL(logoUrl, window.location.origin).toString()
          : undefined,
      initials: initials(brand.name),
    }),
    [person, brand, kit, logoUrl],
  );
  const html = signatureHtml(input);
  // Ad ve unvan boşken önizleme örnek bir adla görünür (kopyalanan imza
  // girilen bilgileri kullanır).
  const previewHtml = useMemo(
    () =>
      signatureHtml({
        ...input,
        person: input.person.trim() || t("brandkit.signature_sample_name"),
        role: input.role.trim() || t("brandkit.signature_sample_role"),
      }),
    [input, t],
  );

  const copyRich = async () => {
    try {
      if (typeof ClipboardItem !== "undefined" && navigator.clipboard.write) {
        await navigator.clipboard.write([
          new ClipboardItem({
            "text/html": new Blob([html], { type: "text/html" }),
            "text/plain": new Blob([signatureText(input)], {
              type: "text/plain",
            }),
          }),
        ]);
      } else {
        await navigator.clipboard.writeText(signatureText(input));
      }
      toast.success(t("brandkit.signature_copied"));
    } catch {
      toast.error(t("brandkit.copy_failed"));
    }
  };
  const copyHtml = async () => {
    try {
      await navigator.clipboard.writeText(html);
      toast.success(t("brandkit.signature_html_copied"));
    } catch {
      toast.error(t("brandkit.copy_failed"));
    }
  };

  return (
    <EntitySectionCard title={t("brandkit.signature")}>
      <p className="text-text-3 mb-4 text-xs">{t("brandkit.signature_hint")}</p>
      <div className="grid gap-4 sm:grid-cols-2">
        <div className="flex flex-col gap-1.5">
          <Label htmlFor="signature-name">{t("brandkit.signature_name")}</Label>
          <Input
            id="signature-name"
            value={person.name}
            maxLength={80}
            placeholder={t("brandkit.signature_sample_name")}
            onChange={(e) => update({ name: e.target.value })}
            data-testid="signature-name"
          />
        </div>
        <div className="flex flex-col gap-1.5">
          <Label htmlFor="signature-role">{t("brandkit.signature_role")}</Label>
          <Input
            id="signature-role"
            value={person.role}
            maxLength={80}
            placeholder={t("brandkit.signature_role_placeholder")}
            onChange={(e) => update({ role: e.target.value })}
          />
        </div>
      </div>
      <div className="mt-4">
        <SignaturePreview html={previewHtml} />
      </div>
      <div className="mt-3 flex flex-wrap gap-2">
        <Button
          size="sm"
          onClick={() => void copyRich()}
          data-testid="signature-copy"
        >
          <Copy className="size-4" aria-hidden />
          {t("brandkit.signature_copy")}
        </Button>
        <Button size="sm" variant="outline" onClick={() => void copyHtml()}>
          <Code2 className="size-4" aria-hidden />
          {t("brandkit.signature_copy_html")}
        </Button>
      </div>
    </EntitySectionCard>
  );
}
