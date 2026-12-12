"use client";

import { CheckCircle2, Send } from "lucide-react";
import { useState, type FormEvent } from "react";

import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { isApiError } from "@/lib/api";
import { useLocale } from "@/providers/locale-provider";

import { paragraphs } from "../lib/blocks";
import {
  applyToSite,
  type OfficeSiteApplyInput,
} from "../services/office-site.service";

const EMPTY: OfficeSiteApplyInput = {
  name: "",
  phone: "",
  email: "",
  company: "",
  message: "",
  consent: false,
  website: "",
};

/**
 * "Mükellefimiz olun" formu (#1167). Ziyaretçi aydınlatma notunu onaylar;
 * telefon ya da e-postadan biri yeter. `website` alanı insanlara görünmez
 * (bot tuzağı). Önizlemede (subdomain yok) form çalışmaz.
 */
export function SignupForm({
  subdomain,
  consentText,
}: {
  subdomain?: string;
  consentText?: string;
}) {
  const { t } = useLocale();
  const [form, setForm] = useState<OfficeSiteApplyInput>(EMPTY);
  const [state, setState] = useState<"idle" | "sending" | "sent">("idle");
  const [error, setError] = useState("");
  const set = (patch: Partial<OfficeSiteApplyInput>) =>
    setForm((f) => ({ ...f, ...patch }));
  const preview = !subdomain;

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!subdomain || state === "sending") return;
    if (!form.name.trim()) return setError(t("site.signup.need_name"));
    if (!form.phone?.trim() && !form.email?.trim())
      return setError(t("site.signup.need_contact"));
    if (!form.consent) return setError(t("site.signup.need_consent"));
    setError("");
    setState("sending");
    try {
      await applyToSite(subdomain, form);
      setState("sent");
      setForm(EMPTY);
    } catch (err) {
      setState("idle");
      setError(
        isApiError(err) && err.status === 429
          ? t("site.signup.too_many")
          : isApiError(err) && err.status === 400 && err.message
            ? err.message
            : t("site.signup.failed"),
      );
    }
  };

  if (state === "sent") {
    return (
      <div
        className="flex items-start gap-3 rounded-xl border bg-white p-6 text-gray-900"
        role="status"
        data-testid="site-signup-sent"
      >
        <CheckCircle2
          className="mt-0.5 size-6 shrink-0"
          style={{ color: "var(--site-color)" }}
          aria-hidden
        />
        <div>
          <p className="font-semibold">{t("site.signup.sent_title")}</p>
          <p className="mt-1 text-sm text-gray-600">{t("site.signup.sent")}</p>
        </div>
      </div>
    );
  }

  const id = (f: string) => `site-signup-${f}`;
  return (
    <form
      onSubmit={(e) => void submit(e)}
      className="relative grid gap-4 rounded-xl border bg-white p-5 text-gray-900 shadow-sm sm:grid-cols-2 sm:p-6"
      noValidate
      data-testid="site-signup-form"
    >
      <div className="flex flex-col gap-1.5">
        <Label htmlFor={id("name")}>{t("site.signup.name")}</Label>
        <Input
          id={id("name")}
          autoComplete="name"
          maxLength={120}
          value={form.name}
          disabled={preview}
          onChange={(e) => set({ name: e.target.value })}
        />
      </div>
      <div className="flex flex-col gap-1.5">
        <Label htmlFor={id("company")}>{t("site.signup.company")}</Label>
        <Input
          id={id("company")}
          autoComplete="organization"
          maxLength={160}
          value={form.company}
          disabled={preview}
          onChange={(e) => set({ company: e.target.value })}
        />
      </div>
      <div className="flex flex-col gap-1.5">
        <Label htmlFor={id("phone")}>{t("site.signup.phone")}</Label>
        <Input
          id={id("phone")}
          type="tel"
          autoComplete="tel"
          maxLength={30}
          value={form.phone}
          disabled={preview}
          onChange={(e) => set({ phone: e.target.value })}
        />
      </div>
      <div className="flex flex-col gap-1.5">
        <Label htmlFor={id("email")}>{t("site.signup.email")}</Label>
        <Input
          id={id("email")}
          type="email"
          autoComplete="email"
          maxLength={254}
          value={form.email}
          disabled={preview}
          onChange={(e) => set({ email: e.target.value })}
        />
      </div>
      <div className="flex flex-col gap-1.5 sm:col-span-2">
        <Label htmlFor={id("message")}>{t("site.signup.message")}</Label>
        <Textarea
          id={id("message")}
          rows={3}
          maxLength={2000}
          value={form.message}
          disabled={preview}
          onChange={(e) => set({ message: e.target.value })}
        />
      </div>
      {/* Bot tuzağı: ekranda ve klavye sırasında yok. */}
      <div
        className="absolute -left-[9999px] h-px w-px overflow-hidden"
        aria-hidden
      >
        <Label htmlFor={id("website")}>Website</Label>
        <Input
          id={id("website")}
          tabIndex={-1}
          autoComplete="off"
          value={form.website}
          onChange={(e) => set({ website: e.target.value })}
        />
      </div>
      <div className="flex items-start gap-3 sm:col-span-2">
        <Checkbox
          id={id("consent")}
          checked={form.consent}
          disabled={preview}
          onCheckedChange={(v) => set({ consent: v === true })}
          className="mt-0.5"
          data-testid="site-signup-consent"
        />
        <Label
          htmlFor={id("consent")}
          className="block text-sm leading-relaxed font-normal text-gray-700"
        >
          {paragraphs(consentText).map((p, i) => (
            <span key={i} className="block">
              {p}
            </span>
          ))}
          <span className="mt-1 block font-medium text-gray-900">
            {t("site.signup.consent")}
          </span>
        </Label>
      </div>
      {error ? (
        <p
          className="text-sm text-red-700 sm:col-span-2"
          role="alert"
          data-testid="site-signup-error"
        >
          {error}
        </p>
      ) : null}
      <div className="flex flex-wrap items-center gap-3 sm:col-span-2">
        <Button
          type="submit"
          disabled={preview || state === "sending"}
          className="border-0"
          style={{
            background: "var(--site-color)",
            color: "var(--site-on-color)",
          }}
          data-testid="site-signup-submit"
        >
          <Send className="size-4" aria-hidden />
          {state === "sending"
            ? t("site.signup.sending")
            : t("site.signup.submit")}
        </Button>
        {preview ? (
          <span className="text-xs text-gray-500">
            {t("site.signup.preview")}
          </span>
        ) : null}
      </div>
    </form>
  );
}
