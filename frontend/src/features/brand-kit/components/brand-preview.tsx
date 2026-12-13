"use client";

import { useEffect, useRef, useState } from "react";

import type { components } from "@/generated/api";
import { resolveLogoSrc } from "@/lib/branding/logo-url";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import { fontStack, readableOn } from "../lib/brand";
import {
  CARD_SIZE,
  STORY_HEIGHT,
  type CardFormat,
  drawSquareCard,
  initials,
  loadImage,
  type CardInput,
} from "../lib/square-card";

type Brand = components["schemas"]["Brand"];

export type PreviewBrand = {
  name: string;
  primary: string;
  secondary: string;
  font: string;
  slogan: string;
  contact: string;
  logoLight?: string;
  logoDark?: string;
};

/** Kayıtlı kurumsal kimlikten önizleme markası (başka ekranlar için). */
export function previewBrandOf(view: Brand): PreviewBrand {
  return {
    name: view.name,
    primary: view.primary_color,
    secondary: view.secondary_color,
    font: view.font,
    slogan: view.slogan.trim(),
    contact: view.contact_line,
    logoLight: resolveLogoSrc(view.logo_light_url),
    logoDark: resolveLogoSrc(view.logo_dark_url),
  };
}

function Mark({ brand, dark }: { brand: PreviewBrand; dark?: boolean }) {
  const src = dark ? (brand.logoDark ?? brand.logoLight) : brand.logoLight;
  if (src) {
    // eslint-disable-next-line @next/next/no-img-element
    return <img src={src} alt="" className="h-full w-auto object-contain" />;
  }
  return (
    <span
      className="flex aspect-square h-full items-center justify-center rounded-md font-bold"
      style={{
        background: dark ? brand.secondary : brand.primary,
        color: readableOn(dark ? brand.secondary : brand.primary),
      }}
    >
      {initials(brand.name)}
    </span>
  );
}

/** Antetli kağıdın gövdesi: başlık, tarih, paragraflar, kaynak satırı. */
export type LetterheadDoc = {
  kind?: string;
  title: string;
  date?: string;
  paragraphs: string[];
  source?: string;
  /** Kapanış (ör. "Saygılarımızla,"); imza ofisin adıdır. */
  closing?: string;
};

/**
 * A4 antetli kağıdın küçük önizlemesi (PDF ile aynı düzen). Gövde
 * verilmezse örnek bir mevzuat duyurusu gösterilir: boş sayfa yerine
 * çıktının gerçek görünüşü.
 */
export function LetterheadPreview({
  brand,
  doc,
  className,
}: {
  brand: PreviewBrand;
  doc?: LetterheadDoc;
  className?: string;
}) {
  const { t, locale } = useLocale();
  const body: LetterheadDoc = doc ?? {
    kind: t("brandkit.sample_kind"),
    title: t("brandkit.sample_title"),
    date: new Intl.DateTimeFormat(locale === "tr" ? "tr-TR" : "en-GB", {
      day: "numeric",
      month: "long",
      year: "numeric",
    }).format(new Date()),
    paragraphs: [t("brandkit.sample_body_1"), t("brandkit.sample_body_2")],
    source: t("brandkit.sample_source"),
    closing: t("brandkit.sample_closing"),
  };
  return (
    <div
      className={cn(
        "relative mx-auto flex aspect-[210/297] w-full max-w-[340px] flex-col overflow-hidden rounded-sm bg-white text-gray-900 shadow-md ring-1 ring-black/5",
        className,
      )}
      style={{ fontFamily: fontStack(brand.font) }}
      data-testid="brand-preview-letterhead"
    >
      <div className="flex items-center gap-2.5 px-[9.5%] pt-[7.5%]">
        <div className="h-8">
          <Mark brand={brand} />
        </div>
        <div className="min-w-0">
          <p
            className="truncate text-[11px] leading-tight font-bold"
            style={{ color: brand.primary }}
          >
            {brand.name}
          </p>
          {brand.slogan ? (
            <p className="truncate text-[8px] text-gray-500">{brand.slogan}</p>
          ) : null}
        </div>
      </div>
      <div
        className="relative mx-[9.5%] mt-[5%] h-[2px]"
        style={{ background: brand.primary }}
      >
        <span
          className="absolute top-[-1px] left-0 h-[4px] w-[16%]"
          style={{ background: brand.secondary }}
        />
      </div>
      <div
        className="flex min-h-0 flex-1 flex-col gap-[0.6em] overflow-hidden px-[9.5%] pt-[6%] text-[7.5px] leading-[1.5]"
        data-testid="letterhead-body"
      >
        <div className="flex items-baseline justify-between gap-2 text-[6.5px] text-gray-500">
          {body.kind ? (
            <span
              className="font-semibold tracking-wide uppercase"
              style={{ color: brand.primary }}
            >
              {body.kind}
            </span>
          ) : (
            <span />
          )}
          {body.date ? <span>{body.date}</span> : null}
        </div>
        <p className="text-[10px] leading-snug font-bold text-gray-900">
          {body.title}
        </p>
        {body.paragraphs.map((p, i) => (
          <p key={i} className="text-gray-700">
            {p}
          </p>
        ))}
        {body.closing ? (
          <p className="pt-[0.4em] text-gray-700">
            {body.closing}
            <span className="block font-semibold text-gray-900">
              {brand.name}
            </span>
          </p>
        ) : null}
        {body.source ? (
          <p className="mt-auto pb-[0.6em] text-[6.5px] text-gray-500">
            {body.source}
          </p>
        ) : null}
      </div>
      <p className="mx-[9.5%] border-t border-gray-200 py-1.5 text-center text-[7px] text-gray-500">
        {brand.contact || t("brandkit.preview_contact_empty")}
      </p>
      <div className="flex h-[1.7%]">
        <span className="flex-1" style={{ background: brand.primary }} />
        <span className="w-1/5" style={{ background: brand.secondary }} />
      </div>
    </div>
  );
}

/** Kare gönderi önizlemesi: indirilen PNG ile aynı çizim. */
export function SquareCardPreview({
  input,
  logoSrc,
  format = "square",
}: {
  input: Omit<CardInput, "logo">;
  logoSrc?: string;
  format?: CardFormat;
}) {
  const ref = useRef<HTMLCanvasElement>(null);
  const [logo, setLogo] = useState<HTMLImageElement | null>(null);

  useEffect(() => {
    let live = true;
    void loadImage(logoSrc).then((img) => {
      if (live) setLogo(img);
    });
    return () => {
      live = false;
    };
  }, [logoSrc]);

  useEffect(() => {
    const ctx = ref.current?.getContext("2d");
    if (!ctx) return;
    drawSquareCard(ctx, { ...input, logo }, format);
  }, [input, logo, format]);

  return (
    <canvas
      ref={ref}
      width={CARD_SIZE}
      height={format === "story" ? STORY_HEIGHT : CARD_SIZE}
      className={
        format === "story"
          ? "mx-auto aspect-[9/16] w-full max-w-[220px] rounded-md shadow-md"
          : "mx-auto aspect-square w-full max-w-[340px] rounded-md shadow-md"
      }
      data-testid={
        format === "story" ? "brand-preview-story" : "brand-preview-card"
      }
      aria-label={input.title}
      role="img"
    />
  );
}

/** WhatsApp mesajı önizlemesi. */
export function MessagePreview({ text }: { text: string }) {
  return (
    <div className="mx-auto w-full max-w-[340px] rounded-lg bg-[#e5ddd5] p-3 dark:bg-[#0b141a]">
      <div className="ml-auto max-w-[92%] rounded-lg rounded-tr-none bg-[#d9fdd3] px-3 py-2 text-[13px] whitespace-pre-wrap text-gray-900 shadow-sm dark:bg-[#005c4b] dark:text-gray-50">
        {text
          .split(/(\*[^*\n]+\*)/g)
          .map((part, i) =>
            part.startsWith("*") && part.endsWith("*") && part.length > 2 ? (
              <strong key={i}>{part.slice(1, -1)}</strong>
            ) : (
              <span key={i}>{part}</span>
            ),
          )}
      </div>
    </div>
  );
}

/** Koyu zeminde logo kontrolü (koyu logo yoksa açık logo kullanılır). */
export function DarkMarkPreview({ brand }: { brand: PreviewBrand }) {
  return (
    <div
      className="flex h-16 items-center gap-3 rounded-md px-4"
      style={{ background: brand.primary, fontFamily: fontStack(brand.font) }}
    >
      <div className="h-9">
        <Mark brand={brand} dark />
      </div>
      <span
        className="truncate text-sm font-semibold"
        style={{ color: readableOn(brand.primary) }}
      >
        {brand.name}
      </span>
    </div>
  );
}

/** E-posta imzası önizlemesi: yalıtılmış çerçevede (sayfanın stilleri karışmaz). */
export function SignaturePreview({ html }: { html: string }) {
  const { t } = useLocale();
  return (
    <iframe
      title={t("brandkit.signature")}
      srcDoc={`<!doctype html><html><body style="margin:16px;background:#fff">${html}</body></html>`}
      sandbox=""
      className="h-40 w-full rounded-md border bg-white"
      data-testid="brand-preview-signature"
    />
  );
}
