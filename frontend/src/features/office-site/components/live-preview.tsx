"use client";

import { MousePointerClick } from "lucide-react";
import {
  type ReactNode,
  useCallback,
  useEffect,
  useRef,
  useState,
} from "react";
import { createPortal } from "react-dom";

import { useLocale } from "@/providers/locale-provider";

/** Önizlemenin çizildiği masaüstü genişliği (site bu genişlikte görünür). */
const PAGE_WIDTH = 1280;

const BLANK =
  '<!doctype html><html><head><meta charset="utf-8"></head><body style="margin:0;overflow:hidden"></body></html>';

/** Uygulamanın stillerini ve yazı tipi sınıflarını çerçeveye kopyalar. */
function adoptStyles(target: Document) {
  const base = target.createElement("base");
  base.href = window.location.origin + "/";
  target.head.appendChild(base);
  document
    .querySelectorAll('link[rel="stylesheet"], style')
    .forEach((node) => target.head.appendChild(node.cloneNode(true)));
  target.documentElement.className = document.documentElement.className;
  target.body.className = document.body.className;
}

/**
 * Düzenleyicinin yanındaki canlı önizleme (masaüstü): kaydedilmemiş taslak,
 * sitenin kendi görünümüyle bir çerçevede (iframe) masaüstü genişliğinde
 * çizilir ve panele sığacak kadar küçültülür; her değişiklik hemen görünür.
 * Çerçeve etkisizdir (bağlantılar gezinmez, klavye odağı formda kalır); bir
 * bölüme tıklayınca o blok düzenlemeye açılır.
 */
export function LivePreview({
  children,
  url,
  onPick,
}: {
  children: ReactNode;
  /** Adres çubuğunda görünen site adresi. */
  url: string;
  onPick: (blockId: string) => void;
}) {
  const { t } = useLocale();
  const box = useRef<HTMLDivElement>(null);
  const frame = useRef<HTMLIFrameElement>(null);
  const [doc, setDoc] = useState<Document | null>(null);
  const [scale, setScale] = useState(0.5);
  const [height, setHeight] = useState(800);

  const onLoad = useCallback(() => {
    const d = frame.current?.contentDocument;
    if (!d || !d.body || d.body.dataset.ready) return;
    d.body.dataset.ready = "1";
    adoptStyles(d);
    setDoc(d);
  }, []);

  // Çerçeve bazen React olay dinleyicisinden önce yüklenir.
  useEffect(() => {
    const d = frame.current?.contentDocument;
    if (d?.readyState === "complete" && d.body?.childElementCount === 0)
      onLoad();
  }, [onLoad]);

  useEffect(() => {
    const b = box.current;
    if (!b || !doc || typeof ResizeObserver === "undefined") return;
    const measure = () => {
      setScale(b.clientWidth / PAGE_WIDTH);
      setHeight(Math.max(200, doc.body.scrollHeight));
    };
    const ro = new ResizeObserver(measure);
    ro.observe(b);
    ro.observe(doc.body);
    measure();
    return () => ro.disconnect();
  }, [doc]);

  return (
    <section
      className="bg-card flex min-h-0 flex-1 flex-col overflow-hidden rounded-xl border"
      aria-label={t("site.live_preview")}
      data-testid="site-live-preview"
    >
      <div className="bg-surface-2 flex items-center gap-2 border-b px-3 py-2">
        <span className="flex gap-1" aria-hidden>
          <span className="size-2.5 rounded-full bg-red-400/70" />
          <span className="size-2.5 rounded-full bg-amber-400/70" />
          <span className="size-2.5 rounded-full bg-emerald-400/70" />
        </span>
        <span className="bg-background text-text-2 min-w-0 flex-1 truncate rounded-md border px-2 py-0.5 font-mono text-xs">
          {url}
        </span>
      </div>
      <p className="text-text-3 flex items-center gap-1.5 border-b px-3 py-1.5 text-xs">
        <MousePointerClick className="size-3.5" aria-hidden />
        {t("site.live_preview_hint")}
      </p>
      <div
        ref={box}
        // Klavyeyle kaydırılabilsin (çerçeve etkisiz olduğundan odak alır).
        tabIndex={0}
        className="focus-visible:ring-ring/50 min-h-0 flex-1 cursor-pointer overflow-x-hidden overflow-y-auto outline-none focus-visible:ring-[3px]"
        onClick={(e) => {
          // Çerçeve etkisiz (inert): tıklanan yer, bölümlerin kutularıyla
          // karşılaştırılır (çerçeve küçültülmüş, içinde kaydırma yok).
          const f = frame.current;
          if (!f || !doc) return;
          const y = (e.clientY - f.getBoundingClientRect().top) / scale;
          for (const el of doc.querySelectorAll<HTMLElement>(
            "[data-site-block]",
          )) {
            const r = el.firstElementChild?.getBoundingClientRect();
            if (r && y >= r.top && y <= r.bottom && el.dataset.siteBlock) {
              onPick(el.dataset.siteBlock);
              return;
            }
          }
        }}
      >
        <div style={{ height: height * scale }}>
          <iframe
            ref={frame}
            title={t("site.live_preview")}
            srcDoc={BLANK}
            onLoad={onLoad}
            inert
            tabIndex={-1}
            className="origin-top-left border-0 bg-white"
            style={{
              width: PAGE_WIDTH,
              height,
              transform: `scale(${scale})`,
            }}
          />
        </div>
      </div>
      {doc ? createPortal(children, doc.body) : null}
    </section>
  );
}
