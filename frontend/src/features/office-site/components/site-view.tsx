"use client";

import { ArrowRight, ArrowUpRight, LogIn } from "lucide-react";
import type { CSSProperties, ReactNode } from "react";

import { kindTitle, readableOn } from "@/features/brand-kit/lib/brand";
import { initials } from "@/features/brand-kit/lib/square-card";
import type { Brand } from "@/features/brand-kit/services/brand-kit.service";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import {
  longDate,
  paragraphs,
  safeHref,
  SECTION_ANCHOR,
  siteTheme,
  telLink,
  whatsappLink,
  type SiteTheme,
} from "../lib/blocks";
import type {
  OfficeSite,
  OfficeSiteBlock,
  PublicLegislationPostRef,
} from "../services/office-site.service";
import { SignupForm } from "./signup-form";

/** Görünümün dış verileri: önizlemede ve yayında farklı kaynaktan gelir. */
export type SiteViewData = {
  /** Kurumsal kimlik (kayıtlıysa): renk, yazı tipi, slogan, logo. */
  brand?: Brand | null;
  /** Mevzuat bloğundaki son paylaşımlar. */
  legislation?: PublicLegislationPostRef[];
  /** Ofisin kısa adı ("Tümü" bağlantısı). */
  slug?: string;
  /** Görsel uuid → adres. */
  images?: Record<string, string>;
  /** Yayındaki sitenin alt alan adı; yoksa (önizleme) form çalışmaz. */
  subdomain?: string;
};

/**
 * Ofis web sitesinin görünümü (O1, #1167): paneldeki önizleme ve herkese
 * açık site aynı bileşeni kullanır. Üç şablon (klasik, modern, sade)
 * kurumsal kimliğin renkleri ve yazı tipiyle çizilir. İçerik düz metindir;
 * bağlantılar yalnız güvenli türlerdir (safeHref). Gizli bloklar çizilmez.
 */
export function SiteView({
  site,
  name,
  logoSrc,
  loginHref,
  data = {},
}: {
  site: OfficeSite;
  /** Ofisin adı (alt bilgi ve logo metni). */
  name: string;
  logoSrc?: string;
  /** "Mükellef girişi" bağlantısı; yoksa (önizleme) etkisiz görünür. */
  loginHref?: string;
  data?: SiteViewData;
}) {
  const { t } = useLocale();
  const theme = siteTheme(site, data.brand);
  const style = {
    "--site-color": theme.primary,
    "--site-on-color": theme.onPrimary,
    "--site-secondary": theme.secondary,
    "--site-tint": theme.tint,
    fontFamily: theme.font,
  } as CSSProperties;
  const blocks = site.blocks.filter((b) => !b.hidden);
  const nav = blocks.filter(
    (b) => b.kind !== "banner" && b.kind !== "signup" && b.title,
  );
  const signup = blocks.find((b) => b.kind === "signup");
  const plain = theme.template === "sade";
  const modern = theme.template === "modern";
  const brandContact = data.brand?.contact_line;

  return (
    <div
      className="min-h-full bg-white text-gray-900"
      style={style}
      data-testid="office-site"
      data-template={theme.template}
    >
      <header
        className={cn(
          "sticky top-0 z-10",
          modern ? "" : "border-b bg-white/95 backdrop-blur",
        )}
        style={
          modern
            ? { background: theme.primary, color: theme.onPrimary }
            : undefined
        }
      >
        <div
          className={cn(
            "mx-auto flex items-center justify-between gap-4 px-4 py-3",
            plain ? "max-w-3xl" : "max-w-6xl",
          )}
        >
          <a href="#giris" className="flex min-w-0 items-center gap-3">
            <Logo src={logoSrc} name={name} theme={theme} />
            <span className="min-w-0">
              <span className="block truncate text-lg leading-tight font-semibold">
                {site.title || name}
              </span>
              {theme.slogan && !plain ? (
                <span className="block truncate text-xs opacity-70">
                  {theme.slogan}
                </span>
              ) : null}
            </span>
          </a>
          <nav className="hidden items-center gap-5 text-sm lg:flex">
            {nav.slice(0, 5).map((b) => (
              <a
                key={b.id}
                href={`#${SECTION_ANCHOR[b.kind]}`}
                className="opacity-80 hover:opacity-100"
              >
                {b.title}
              </a>
            ))}
          </nav>
          <div className="flex shrink-0 items-center gap-2">
            {signup ? (
              <a
                href={`#${SECTION_ANCHOR.signup}`}
                className={cn(
                  "hidden rounded-md px-3 py-2 text-sm font-medium sm:inline-block",
                  modern ? "ring-1 ring-current/40" : "border",
                )}
              >
                {signup.title || t("site.kind.signup")}
              </a>
            ) : null}
            <a
              href={loginHref}
              aria-disabled={!loginHref}
              className="inline-flex items-center gap-1.5 rounded-md px-3 py-2 text-sm font-medium"
              style={
                modern
                  ? {
                      background: theme.secondary,
                      color: readableOn(theme.secondary),
                    }
                  : { background: theme.primary, color: theme.onPrimary }
              }
              data-testid="office-site-login"
            >
              <LogIn className="size-4" aria-hidden />
              {t("site.view.login")}
            </a>
          </div>
        </div>
      </header>
      <main>
        {blocks.map((b, i) => (
          // Düzenleyicideki canlı önizleme tıklanan bloğu bununla bulur;
          // `contents` düzeni değiştirmez.
          <div key={b.id} className="contents" data-site-block={b.id}>
            <Block
              block={b}
              theme={theme}
              data={data}
              tinted={!plain && i % 2 === 1}
            />
          </div>
        ))}
      </main>
      <footer
        style={{ background: theme.primary, color: theme.onPrimary }}
        data-testid="office-site-footer"
      >
        <div
          className={cn(
            "mx-auto flex flex-col gap-3 px-4 py-8 text-sm sm:flex-row sm:items-end sm:justify-between",
            plain ? "max-w-3xl" : "max-w-6xl",
          )}
        >
          <div>
            <p className="text-base font-semibold">{name}</p>
            {theme.slogan ? <p className="opacity-80">{theme.slogan}</p> : null}
            {brandContact ? (
              <p className="mt-2 opacity-80">{brandContact}</p>
            ) : null}
          </div>
          <p className="opacity-70">
            © {new Date().getFullYear()} {name}
          </p>
        </div>
      </footer>
    </div>
  );
}

function Logo({
  src,
  name,
  theme,
}: {
  src?: string;
  name: string;
  theme: SiteTheme;
}) {
  if (src) {
    return (
      // Logo ofisin yüklediği raster görseldir; boyutu bilinmez.
      // eslint-disable-next-line @next/next/no-img-element
      <img
        src={src}
        alt={name}
        className={cn(
          "h-10 w-auto max-w-[160px] object-contain",
          theme.template === "modern" && "rounded bg-white p-1",
        )}
      />
    );
  }
  return (
    <span
      className="flex size-10 shrink-0 items-center justify-center rounded-lg text-sm font-bold"
      style={
        theme.template === "modern"
          ? { background: theme.secondary, color: readableOn(theme.secondary) }
          : { background: theme.primary, color: theme.onPrimary }
      }
      aria-hidden
    >
      {initials(name)}
    </span>
  );
}

function Section({
  block,
  children,
  tinted,
  theme,
  action,
}: {
  block: OfficeSiteBlock;
  children: ReactNode;
  tinted?: boolean;
  theme: SiteTheme;
  action?: ReactNode;
}) {
  const plain = theme.template === "sade";
  return (
    <section
      id={SECTION_ANCHOR[block.kind]}
      className="scroll-mt-20"
      style={tinted ? { background: "var(--site-tint)" } : undefined}
      data-testid={`office-site-${block.kind}`}
    >
      <div
        className={cn(
          "mx-auto px-4",
          plain ? "max-w-3xl py-12" : "max-w-6xl py-14 sm:py-16",
        )}
      >
        {block.title || action ? (
          <div className="mb-8 flex flex-wrap items-end justify-between gap-3">
            <div>
              {theme.template === "modern" ? (
                <span
                  className="mb-3 block h-1 w-10 rounded-full"
                  style={{ background: "var(--site-color)" }}
                  aria-hidden
                />
              ) : null}
              {block.title ? (
                <h2
                  className={cn(
                    "font-semibold tracking-tight",
                    plain ? "text-xl" : "text-2xl sm:text-3xl",
                  )}
                  style={plain ? { color: "var(--site-color)" } : undefined}
                >
                  {block.title}
                </h2>
              ) : null}
              {block.subtitle && block.kind !== "banner" ? (
                <p className="mt-2 max-w-2xl text-gray-600">{block.subtitle}</p>
              ) : null}
            </div>
            {action}
          </div>
        ) : null}
        {children}
      </div>
    </section>
  );
}

function Text({ text, className }: { text?: string; className?: string }) {
  return (
    <>
      {paragraphs(text).map((p, i) => (
        <p
          key={i}
          className={cn("mb-3 leading-relaxed whitespace-pre-line", className)}
        >
          {p}
        </p>
      ))}
    </>
  );
}

function Banner({
  block,
  theme,
  image,
}: {
  block: OfficeSiteBlock;
  theme: SiteTheme;
  image?: string;
}) {
  const href = safeHref(block.button_url);
  const button =
    href && block.button_label ? (
      <a
        href={href}
        className="mt-8 inline-flex items-center gap-2 rounded-md px-5 py-3 font-medium shadow-sm"
        style={
          theme.template === "sade"
            ? { background: theme.primary, color: theme.onPrimary }
            : {
                background: theme.secondary,
                color: readableOn(theme.secondary),
              }
        }
        data-testid="office-site-banner-button"
      >
        {block.button_label}
        <ArrowRight className="size-4" aria-hidden />
      </a>
    ) : null;

  if (theme.template === "sade") {
    return (
      <section
        id={SECTION_ANCHOR.banner}
        className="border-b"
        data-testid="office-site-banner"
      >
        <div className="mx-auto max-w-3xl px-4 py-16 sm:py-20">
          <h1
            className="text-3xl font-bold tracking-tight sm:text-5xl"
            style={{ color: "var(--site-color)" }}
          >
            {block.title}
          </h1>
          {block.subtitle ? (
            <p className="mt-5 text-lg text-gray-600">{block.subtitle}</p>
          ) : null}
          {button}
          {image ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img
              src={image}
              alt=""
              className="mt-10 aspect-[16/7] w-full rounded-xl object-cover"
            />
          ) : null}
        </div>
      </section>
    );
  }

  if (theme.template === "modern") {
    return (
      <section
        id={SECTION_ANCHOR.banner}
        style={{ background: theme.primary, color: theme.onPrimary }}
        data-testid="office-site-banner"
      >
        <div className="mx-auto grid max-w-6xl items-center gap-10 px-4 py-16 sm:py-24 lg:grid-cols-2">
          <div>
            <h1 className="text-4xl leading-tight font-bold tracking-tight sm:text-5xl">
              {block.title}
            </h1>
            {block.subtitle ? (
              <p className="mt-5 max-w-xl text-lg opacity-90">
                {block.subtitle}
              </p>
            ) : null}
            {button}
          </div>
          {image ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img
              src={image}
              alt=""
              className="aspect-[4/3] w-full rounded-2xl object-cover shadow-xl ring-4"
              style={{ ["--tw-ring-color" as string]: theme.secondary }}
            />
          ) : (
            <div
              className="hidden aspect-[4/3] w-full rounded-2xl lg:block"
              style={{
                background: `linear-gradient(135deg, ${theme.secondary}, transparent)`,
                opacity: 0.35,
              }}
              aria-hidden
            />
          )}
        </div>
      </section>
    );
  }

  // Klasik: görsel tam genişlik arka plan, üstünde koyu örtü.
  return (
    <section
      id={SECTION_ANCHOR.banner}
      className="relative overflow-hidden"
      style={{
        background: theme.primary,
        color: image ? "#ffffff" : theme.onPrimary,
      }}
      data-testid="office-site-banner"
    >
      {image ? (
        <>
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img
            src={image}
            alt=""
            className="absolute inset-0 h-full w-full object-cover"
          />
          <div
            className="absolute inset-0"
            style={{
              background: `linear-gradient(90deg, rgba(17,24,39,0.82), rgba(17,24,39,0.35))`,
            }}
            aria-hidden
          />
        </>
      ) : null}
      <div className="relative mx-auto max-w-6xl px-4 py-20 sm:py-28">
        <h1 className="max-w-3xl text-3xl font-bold sm:text-5xl">
          {block.title}
        </h1>
        {block.subtitle ? (
          <p className="mt-5 max-w-2xl text-lg opacity-90">{block.subtitle}</p>
        ) : null}
        {button}
      </div>
      <div
        className="relative h-1.5"
        style={{ background: theme.secondary }}
        aria-hidden
      />
    </section>
  );
}

function Block({
  block,
  theme,
  data,
  tinted,
}: {
  block: OfficeSiteBlock;
  theme: SiteTheme;
  data: SiteViewData;
  tinted: boolean;
}) {
  const { t, locale } = useLocale();
  const image = block.image ? data.images?.[block.image] : undefined;
  switch (block.kind) {
    case "banner":
      return <Banner block={block} theme={theme} image={image} />;
    case "about":
      return (
        <Section block={block} theme={theme} tinted={tinted}>
          <div
            className={cn(
              "grid gap-10",
              image && "items-center lg:grid-cols-[3fr_2fr]",
            )}
          >
            <div className="max-w-3xl text-gray-700">
              <Text text={block.text} />
            </div>
            {image ? (
              // eslint-disable-next-line @next/next/no-img-element
              <img
                src={image}
                alt=""
                className="aspect-[4/3] w-full rounded-xl object-cover shadow-sm"
              />
            ) : null}
          </div>
        </Section>
      );
    case "services":
      return (
        <Section block={block} theme={theme} tinted={tinted}>
          <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {(block.items ?? []).map((it, i) => (
              <li
                key={i}
                className="rounded-xl border bg-white p-6 shadow-sm"
                style={
                  theme.template === "modern"
                    ? { borderTop: `3px solid ${theme.primary}` }
                    : undefined
                }
              >
                <h3
                  className="mb-2 font-semibold"
                  style={{ color: "var(--site-color)" }}
                >
                  {it.title}
                </h3>
                <Text text={it.text} className="text-sm text-gray-600" />
              </li>
            ))}
          </ul>
        </Section>
      );
    case "team":
      return (
        <Section block={block} theme={theme} tinted={tinted}>
          <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            {(block.items ?? []).map((it, i) => (
              <li
                key={i}
                className="flex items-center gap-3 rounded-xl border bg-white p-5"
              >
                <span
                  className="flex size-11 shrink-0 items-center justify-center rounded-full text-sm font-semibold"
                  style={{ background: theme.primary, color: theme.onPrimary }}
                  aria-hidden
                >
                  {initials(it.title)}
                </span>
                <span className="min-w-0">
                  <span className="block font-semibold">{it.title}</span>
                  {it.text ? (
                    <span className="block text-sm text-gray-600">
                      {it.text}
                    </span>
                  ) : null}
                </span>
              </li>
            ))}
          </ul>
        </Section>
      );
    case "announcements":
    case "articles":
      return (
        <Section block={block} theme={theme} tinted={tinted}>
          <ul
            className={cn(
              "grid gap-4",
              block.kind === "articles" && "md:grid-cols-2",
            )}
          >
            {(block.items ?? []).map((it, i) => (
              <li
                key={i}
                className="rounded-xl border bg-white p-6"
                data-testid={`office-site-${block.kind}-item`}
              >
                {it.date ? (
                  <p className="mb-1 text-sm text-gray-500">
                    {longDate(it.date, locale)}
                  </p>
                ) : null}
                <h3 className="mb-2 text-lg font-semibold">{it.title}</h3>
                <Text text={it.text} className="text-gray-700" />
              </li>
            ))}
          </ul>
        </Section>
      );
    case "legislation": {
      const posts = data.legislation ?? [];
      const all = data.slug ? `/mevzuat/${data.slug}` : undefined;
      return (
        <Section
          block={block}
          theme={theme}
          tinted={tinted}
          action={
            all && posts.length > 0 ? (
              <a
                href={all}
                className="inline-flex items-center gap-1 text-sm font-medium"
                style={{ color: "var(--site-color)" }}
                data-testid="office-site-legislation-all"
              >
                {t("site.view.legislation_all")}
                <ArrowRight className="size-4" aria-hidden />
              </a>
            ) : undefined
          }
        >
          {posts.length === 0 ? (
            <p className="rounded-xl border border-dashed bg-white p-6 text-sm text-gray-500">
              {t("site.view.legislation_empty")}
            </p>
          ) : (
            <ul className="divide-y rounded-xl border bg-white">
              {posts.map((p) => (
                <li key={p.uuid}>
                  <a
                    href={p.path}
                    className="flex items-start gap-4 p-5 hover:bg-gray-50"
                    data-testid="office-site-legislation-item"
                  >
                    <span className="min-w-0 flex-1">
                      <span className="flex flex-wrap items-center gap-2 text-xs text-gray-500">
                        <span
                          className="rounded-full px-2 py-0.5 font-semibold"
                          style={{
                            background: "var(--site-tint)",
                            color: "var(--site-color)",
                          }}
                        >
                          {kindTitle(p.kind)}
                        </span>
                        {longDate(p.issue_date, locale)}
                      </span>
                      <span className="mt-1.5 block font-semibold">
                        {p.title}
                      </span>
                      {p.note ? (
                        <span className="mt-1 line-clamp-2 block text-sm text-gray-600">
                          {p.note}
                        </span>
                      ) : null}
                    </span>
                    <ArrowUpRight
                      className="mt-1 size-4 shrink-0 text-gray-400"
                      aria-hidden
                    />
                  </a>
                </li>
              ))}
            </ul>
          )}
        </Section>
      );
    }
    case "signup":
      return (
        <section
          id={SECTION_ANCHOR.signup}
          className="scroll-mt-20"
          style={{
            background:
              theme.template === "sade" ? "var(--site-tint)" : theme.primary,
            color: theme.template === "sade" ? undefined : theme.onPrimary,
          }}
          data-testid="office-site-signup"
        >
          <div
            className={cn(
              "mx-auto grid gap-8 px-4 py-14 sm:py-16",
              theme.template === "sade"
                ? "max-w-3xl"
                : "max-w-6xl lg:grid-cols-[2fr_3fr]",
            )}
          >
            <div>
              <h2 className="text-2xl font-semibold tracking-tight sm:text-3xl">
                {block.title}
              </h2>
              {block.subtitle ? (
                <p className="mt-3 text-lg opacity-90">{block.subtitle}</p>
              ) : null}
            </div>
            <SignupForm subdomain={data.subdomain} consentText={block.text} />
          </div>
        </section>
      );
    case "contact": {
      const c = block.contact ?? {};
      const map = safeHref(c.map_url);
      return (
        <Section block={block} theme={theme} tinted={tinted}>
          <dl className="grid gap-6 sm:grid-cols-2 lg:grid-cols-4">
            {c.address || map ? (
              <Row label={t("site.view.address")}>
                {c.address ? (
                  <span className="whitespace-pre-line">{c.address}</span>
                ) : null}
                {map ? (
                  <a
                    href={map}
                    target="_blank"
                    rel="noopener noreferrer nofollow"
                    className="mt-1 block underline"
                  >
                    {t("site.view.map")}
                  </a>
                ) : null}
              </Row>
            ) : null}
            {c.phone ? (
              <Row label={t("site.view.phone")}>
                <a href={telLink(c.phone)} className="underline">
                  {c.phone}
                </a>
              </Row>
            ) : null}
            {c.email ? (
              <Row label={t("site.view.email")}>
                <a href={`mailto:${c.email}`} className="underline">
                  {c.email}
                </a>
              </Row>
            ) : null}
            {c.whatsapp ? (
              <Row label="WhatsApp">
                <a
                  href={whatsappLink(c.whatsapp)}
                  target="_blank"
                  rel="noopener noreferrer nofollow"
                  className="underline"
                >
                  {t("site.view.whatsapp")}
                </a>
              </Row>
            ) : null}
          </dl>
        </Section>
      );
    }
  }
}

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="rounded-xl border bg-white p-5">
      <dt
        className="text-sm font-medium"
        style={{ color: "var(--site-color)" }}
      >
        {label}
      </dt>
      <dd className="mt-1 text-gray-800">{children}</dd>
    </div>
  );
}
