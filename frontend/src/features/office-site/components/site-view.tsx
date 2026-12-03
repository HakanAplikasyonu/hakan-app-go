"use client";

import Image from "next/image";
import type { CSSProperties, ReactNode } from "react";

import { useLocale } from "@/providers/locale-provider";

import {
  paragraphs,
  safeHref,
  SECTION_ANCHOR,
  telLink,
  textOn,
  whatsappLink,
} from "../lib/blocks";
import type {
  OfficeSite,
  OfficeSiteBlock,
} from "../services/office-site.service";

/**
 * Ofis web sitesinin görünümü (O1): paneldeki önizleme ve herkese açık
 * site aynı bileşeni kullanır. İçerik düz metindir; bağlantılar yalnız
 * güvenli türlerdir (safeHref). Gizli bloklar çizilmez.
 */
export function SiteView({
  site,
  name,
  logoSrc,
  loginHref,
}: {
  site: OfficeSite;
  /** Ofisin adı (alt bilgi ve logo metni). */
  name: string;
  logoSrc?: string;
  /** "Mükellef girişi" bağlantısı; yoksa (önizleme) etkisiz görünür. */
  loginHref?: string;
}) {
  const { t } = useLocale();
  const color = site.color || "#1f6f5c";
  const style = {
    "--site-color": color,
    "--site-on-color": textOn(color),
  } as CSSProperties;
  const blocks = site.blocks.filter((b) => !b.hidden);
  return (
    <div
      className="bg-background text-foreground min-h-full"
      style={style}
      data-testid="office-site"
    >
      <header className="border-b">
        <div className="mx-auto flex max-w-5xl items-center justify-between gap-4 px-4 py-3">
          <div className="flex min-w-0 items-center gap-3">
            {logoSrc ? (
              <Image
                src={logoSrc}
                alt={name}
                width={160}
                height={40}
                unoptimized
                className="h-10 w-auto object-contain"
              />
            ) : null}
            <span className="truncate text-lg font-semibold">
              {site.title || name}
            </span>
          </div>
          <a
            href={loginHref}
            aria-disabled={!loginHref}
            className="shrink-0 rounded-md px-3 py-2 text-sm font-medium"
            style={{
              background: "var(--site-color)",
              color: "var(--site-on-color)",
            }}
            data-testid="office-site-login"
          >
            {t("site.view.login")}
          </a>
        </div>
      </header>
      <main>
        {blocks.map((b) => (
          <Block key={b.id} block={b} />
        ))}
      </main>
      <footer className="text-muted-foreground border-t">
        <div className="mx-auto max-w-5xl px-4 py-6 text-sm">
          © {new Date().getFullYear()} {name}
        </div>
      </footer>
    </div>
  );
}

function Section({
  block,
  children,
  tinted,
}: {
  block: OfficeSiteBlock;
  children: ReactNode;
  tinted?: boolean;
}) {
  return (
    <section
      id={SECTION_ANCHOR[block.kind]}
      className={tinted ? "bg-muted/40" : undefined}
      data-testid={`office-site-${block.kind}`}
    >
      <div className="mx-auto max-w-5xl px-4 py-12">
        {block.title ? (
          <h2 className="mb-6 text-2xl font-semibold">{block.title}</h2>
        ) : null}
        {children}
      </div>
    </section>
  );
}

function Text({ text }: { text?: string }) {
  return (
    <>
      {paragraphs(text).map((p, i) => (
        <p key={i} className="mb-3 leading-relaxed whitespace-pre-line">
          {p}
        </p>
      ))}
    </>
  );
}

function Block({ block }: { block: OfficeSiteBlock }) {
  const { t, locale } = useLocale();
  switch (block.kind) {
    case "banner": {
      const href = safeHref(block.button_url);
      return (
        <section
          id={SECTION_ANCHOR.banner}
          style={{
            background: "var(--site-color)",
            color: "var(--site-on-color)",
          }}
          data-testid="office-site-banner"
        >
          <div className="mx-auto max-w-5xl px-4 py-16 sm:py-24">
            <h1 className="text-3xl font-bold sm:text-4xl">{block.title}</h1>
            {block.subtitle ? (
              <p className="mt-4 max-w-2xl text-lg opacity-90">
                {block.subtitle}
              </p>
            ) : null}
            {href && block.button_label ? (
              <a
                href={href}
                className="mt-8 inline-block rounded-md border-2 border-current px-5 py-2.5 font-medium"
              >
                {block.button_label}
              </a>
            ) : null}
          </div>
        </section>
      );
    }
    case "about":
      return (
        <Section block={block}>
          <div className="max-w-3xl">
            <Text text={block.text} />
          </div>
        </Section>
      );
    case "services":
      return (
        <Section block={block} tinted>
          <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {(block.items ?? []).map((it, i) => (
              <li key={i} className="bg-background rounded-lg border p-5">
                <h3
                  className="mb-2 font-semibold"
                  style={{ color: "var(--site-color)" }}
                >
                  {it.title}
                </h3>
                <Text text={it.text} />
              </li>
            ))}
          </ul>
        </Section>
      );
    case "team":
      return (
        <Section block={block}>
          <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            {(block.items ?? []).map((it, i) => (
              <li key={i} className="rounded-lg border p-5">
                <p className="font-semibold">{it.title}</p>
                {it.text ? (
                  <p className="text-muted-foreground text-sm">{it.text}</p>
                ) : null}
              </li>
            ))}
          </ul>
        </Section>
      );
    case "announcements":
      return (
        <Section block={block} tinted>
          <ul className="flex flex-col gap-4">
            {(block.items ?? []).map((it, i) => (
              <li key={i} className="bg-background rounded-lg border p-5">
                {it.date ? (
                  <p className="text-muted-foreground mb-1 text-sm">
                    {new Date(`${it.date}T00:00:00`).toLocaleDateString(
                      locale === "en" ? "en-GB" : "tr-TR",
                      { day: "numeric", month: "long", year: "numeric" },
                    )}
                  </p>
                ) : null}
                <h3 className="mb-2 font-semibold">{it.title}</h3>
                <Text text={it.text} />
              </li>
            ))}
          </ul>
        </Section>
      );
    case "contact": {
      const c = block.contact ?? {};
      const map = safeHref(c.map_url);
      return (
        <Section block={block}>
          <dl className="grid gap-4 sm:grid-cols-2">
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
    <div>
      <dt className="text-muted-foreground text-sm">{label}</dt>
      <dd className="mt-1">{children}</dd>
    </div>
  );
}
