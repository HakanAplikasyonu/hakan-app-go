"use client";

import {
  AlertTriangle,
  Ban,
  CheckCircle2,
  ChevronDown,
  FileUp,
  Loader2,
  XCircle,
} from "lucide-react";
import Link from "next/link";
import {
  type ReactNode,
  type Ref,
  useId,
  useImperativeHandle,
  useRef,
  useState,
} from "react";

import { Button } from "@/components/ui/button";
import { InfoHint } from "@/components/ui/hint";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import {
  type DetectedFile,
  detectKind,
  DROP_ACCEPT,
  type DropJob,
  type DropPage,
  type DropRoute,
  planJobs,
  type UnsupportedReason,
} from "../lib/smart-drop";

/** Bir dosyanın (işin) sonucu. */
export type DropOutcome = {
  state: "done" | "check" | "unsupported" | "failed";
  message: string;
  /** İkinci satır (ör. ilk hatalı satır). */
  detail?: string;
  /** Kaydın / kontrolün görüleceği yer. */
  href?: string;
  linkLabel?: string;
  /** Sayfada sürdürülen adım (ör. ekstrede hesap seçimi). */
  action?: { label: string; run: () => void };
};

type ItemState = "reading" | DropOutcome["state"];

type Item = {
  id: number;
  names: string[];
  state: ItemState;
  outcome?: DropOutcome;
};

/**
 * Sayfanın kendi bırakma yüzeyi (ay ekranı) dosyaları buraya verir; `pick`
 * dosya seçiciyi açar. İkisi de bir kerelik tür alır (yoksa alanın türü).
 */
export type SmartDropHandle = {
  take: (files: File[], page?: DropPage) => void;
  pick: (page?: DropPage) => void;
};

/** Aynı anda okunan dosya (AI okuması uzun sürer; sunucu da sınırlar). */
const PARALLEL = 2;

async function headOf(file: File): Promise<Uint8Array> {
  try {
    return new Uint8Array(await file.slice(0, 4096).arrayBuffer());
  } catch {
    return new Uint8Array();
  }
}

const STATE_LABEL: Record<ItemState, string> = {
  reading: "office.smart_drop.state_reading",
  done: "office.smart_drop.state_done",
  check: "office.smart_drop.state_check",
  unsupported: "office.smart_drop.state_unsupported",
  failed: "office.smart_drop.state_failed",
};

const UNSUPPORTED_TEXT: Record<UnsupportedReason, string> = {
  invoice_file: "office.smart_drop.unsupported_invoice_file",
  bank_file: "office.smart_drop.unsupported_bank_file",
  mustahsil_xls: "office.smart_drop.unsupported_mustahsil_xls",
  mustahsil_photo: "office.smart_drop.unsupported_mustahsil_photo",
  unknown: "office.smart_drop.unsupported_unknown",
};

const STATE_STYLE: Record<ItemState, string> = {
  reading: "bg-surface-3 text-text-2",
  done: "bg-ok-tint text-ok",
  check: "bg-warn-tint text-warn",
  unsupported: "bg-surface-3 text-text-2",
  failed: "bg-danger-tint text-danger",
};

function StateIcon({ state }: { state: ItemState }) {
  const cls = "size-4 shrink-0";
  switch (state) {
    case "reading":
      return <Loader2 className={cn(cls, "animate-spin")} aria-hidden />;
    case "done":
      return <CheckCircle2 className={cn(cls, "text-ok")} aria-hidden />;
    case "check":
      return <AlertTriangle className={cn(cls, "text-warn")} aria-hidden />;
    case "unsupported":
      return <Ban className={cn(cls, "text-text-3")} aria-hidden />;
    case "failed":
      return <XCircle className={cn(cls, "text-danger")} aria-hidden />;
  }
}

/**
 * Tek bırakma alanı (#1167): Excel, PDF, fotoğraf (10 tane bile), XML /
 * ZIP birlikte bırakılır ya da seçilir. Her dosyanın türü bulunur ve
 * sayfanın mevcut yoluna gider; satırında "okunuyor → işlendi / kontrol
 * gerekli / desteklenmiyor" ve nedeni görünür. Eski yollar (Excel şablonu,
 * toplu onay vb.) "Diğer yollar" altında durur.
 */
export function SmartDropZone({
  page,
  canUpload,
  hint,
  process,
  options,
  zParts = false,
  otherWays,
  onSettled,
  compact = false,
  bare = false,
  handle,
}: {
  page: DropPage;
  /** Yükleme yetkisi yoksa yalnız "Diğer yollar" görünür. */
  canUpload: boolean;
  /** Bu sayfada okunan türler (kısa). */
  hint: string;
  process: (route: DropRoute, files: DetectedFile[]) => Promise<DropOutcome>;
  /** Alanın altındaki seçenekler (ör. parçalı Z raporu). */
  options?: ReactNode;
  /** Z raporları: fotoğraflar tek Z raporunun parçaları. */
  zParts?: boolean;
  /** "Diğer yollar" altında duran eski düğmeler. */
  otherWays?: ReactNode;
  /** Bir bırakmanın bütün dosyaları bitince. */
  onSettled?: () => void;
  /** Tek satırlık alan (ay ekranı, #1167): sonuçlar altında kısa liste. */
  compact?: boolean;
  /**
   * Alan çizilmez (ay ekranı, #1167): dosya sayfanın "Yükle" düğmesinden
   * seçilir ya da sayfanın her yerine bırakılır; yalnız sonuçlar görünür.
   */
  bare?: boolean;
  /** Sayfa genelinde bırakılan dosyalar için tutamak. */
  handle?: Ref<SmartDropHandle>;
}) {
  const { t } = useLocale();
  const id = useId();
  const input = useRef<HTMLInputElement>(null);
  const seq = useRef(0);
  const [dragging, setDragging] = useState(false);
  const [items, setItems] = useState<Item[]>([]);
  const [othersOpen, setOthersOpen] = useState(false);
  /** Seçicinin bir kerelik türü ("Yükle" menüsünden). */
  const pickPage = useRef<DropPage | null>(null);

  const update = (itemId: number, outcome: DropOutcome) =>
    setItems((list) =>
      list.map((x) =>
        x.id === itemId ? { ...x, state: outcome.state, outcome } : x,
      ),
    );

  const take = async (
    list: FileList | File[] | null,
    asPage: DropPage = page,
  ) => {
    const files = Array.from(list ?? []);
    if (files.length === 0) return;
    const detected: DetectedFile[] = await Promise.all(
      files.map(async (file) => ({
        file,
        kind: detectKind(file.name, file.type, await headOf(file)),
      })),
    );
    const jobs: { id: number; job: DropJob }[] = planJobs(asPage, detected, {
      zParts,
    }).map((job) => ({ id: ++seq.current, job }));
    setItems((prev) => [
      ...jobs.map(({ id: itemId, job }) => ({
        id: itemId,
        names: job.files.map((f) => f.file.name),
        state: (job.reason ? "unsupported" : "reading") as ItemState,
        outcome: job.reason
          ? {
              state: "unsupported" as const,
              message: t(UNSUPPORTED_TEXT[job.reason]),
            }
          : undefined,
      })),
      ...prev,
    ]);
    const queue = jobs.filter((j) => j.job.route);
    let next = 0;
    const worker = async () => {
      while (next < queue.length) {
        const { id: itemId, job } = queue[next++];
        let out: DropOutcome;
        try {
          out = await process(job.route as DropRoute, job.files);
        } catch {
          out = { state: "failed", message: t("office.smart_drop.failed") };
        }
        update(itemId, out);
      }
    };
    await Promise.all(
      Array.from({ length: Math.min(PARALLEL, queue.length) }, worker),
    );
    if (queue.length) onSettled?.();
  };

  useImperativeHandle(handle, () => ({
    take: (files, asPage) => void take(files, asPage),
    pick: (asPage) => {
      pickPage.current = asPage ?? null;
      input.current?.click();
    },
  }));

  const fileInput = (
    <input
      ref={input}
      type="file"
      multiple
      accept={DROP_ACCEPT}
      className="sr-only"
      tabIndex={-1}
      aria-label={t("office.smart_drop.pick")}
      data-testid="smart-drop-input"
      onChange={(e) => {
        const picked = Array.from(e.target.files ?? []);
        // Aynı dosya yeniden seçilebilsin.
        e.target.value = "";
        const asPage = pickPage.current ?? page;
        pickPage.current = null;
        void take(picked, asPage);
      }}
    />
  );

  const busy = items.some((x) => x.state === "reading");
  const counts = {
    done: items.filter((x) => x.state === "done").length,
    check: items.filter((x) => x.state === "check").length,
    other: items.filter(
      (x) => x.state === "unsupported" || x.state === "failed",
    ).length,
  };

  return (
    <section
      aria-labelledby={`${id}-title`}
      className={cn(
        bare && !items.length
          ? "contents"
          : compact || bare
            ? "space-y-2"
            : "bg-surface border-line space-y-3 rounded-xl border p-4",
      )}
      data-testid="smart-drop"
    >
      {bare ? (
        <>
          <h3 id={`${id}-title`} className="sr-only">
            {t("office.smart_drop.title")}
          </h3>
          {canUpload ? fileInput : null}
        </>
      ) : canUpload ? (
        <div
          data-dragging={dragging || undefined}
          className={cn(
            "border-line data-dragging:border-brand data-dragging:bg-brand-tint/40 flex rounded-lg border-2 border-dashed transition-colors",
            compact
              ? "bg-surface flex-wrap items-center gap-x-2.5 gap-y-1.5 border px-3 py-1.5 text-left"
              : "flex-col items-center gap-2 px-4 py-6 text-center",
          )}
          onDragOver={(e) => {
            e.preventDefault();
            setDragging(true);
          }}
          onDragLeave={() => setDragging(false)}
          onDrop={(e) => {
            e.preventDefault();
            setDragging(false);
            void take(e.dataTransfer.files);
          }}
          data-testid="smart-drop-area"
        >
          <FileUp
            className={cn("text-text-3", compact ? "size-4" : "size-7")}
            aria-hidden
          />
          <h3
            id={`${id}-title`}
            className={cn(
              compact
                ? "text-text-2 text-sm font-medium"
                : "text-sm font-semibold",
            )}
          >
            {t("office.smart_drop.title")}
          </h3>
          {compact ? (
            // Tek satır: ne okunduğu ipucunda, tür seçimi küçük bir kutuda.
            <>
              <InfoHint>{hint}</InfoHint>
              {options ? (
                <div className="flex items-center gap-2 text-xs">{options}</div>
              ) : null}
            </>
          ) : (
            <p className="text-text-2 max-w-xl text-sm">{hint}</p>
          )}
          <Button
            type="button"
            size="sm"
            variant={compact ? "outline" : "default"}
            className={cn("max-md:min-h-11", compact && "ml-auto h-7")}
            onClick={() => input.current?.click()}
          >
            {t("office.smart_drop.pick")}
          </Button>
          {fileInput}
        </div>
      ) : (
        <h3 id={`${id}-title`} className="sr-only">
          {t("office.smart_drop.other_ways")}
        </h3>
      )}

      {canUpload && options && !compact ? (
        <div className="flex flex-wrap items-center gap-3 text-sm">
          {options}
        </div>
      ) : null}

      {items.length ? (
        <div className="space-y-2" aria-live="polite">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <p className="text-text-2 text-xs" data-testid="smart-drop-summary">
              {busy
                ? t("office.smart_drop.summary_busy", {
                    count: items.filter((x) => x.state === "reading").length,
                  })
                : t("office.smart_drop.summary", counts)}
            </p>
            {!busy ? (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => setItems([])}
              >
                {t("office.smart_drop.clear")}
              </Button>
            ) : null}
          </div>
          <ul
            className={cn(
              "divide-line border-line divide-y rounded-lg border",
              (compact || bare) && "max-h-48 overflow-auto",
            )}
            data-testid="smart-drop-list"
          >
            {items.map((x) => (
              <li
                key={x.id}
                className="flex flex-wrap items-start gap-x-3 gap-y-1 px-3 py-2 text-sm"
                data-testid="smart-drop-item"
                data-state={x.state}
              >
                <StateIcon state={x.state} />
                <div className="min-w-0 flex-1 space-y-0.5">
                  <div className="truncate font-medium">
                    {x.names.length > 1
                      ? t("office.smart_drop.parts_names", {
                          count: x.names.length,
                          names: x.names.join(", "),
                        })
                      : x.names[0]}
                  </div>
                  {x.outcome ? (
                    <div className="text-text-2">
                      <span data-testid="smart-drop-message">
                        {x.outcome.message}
                      </span>
                      {x.outcome.detail ? (
                        <span className="text-text-3 block text-xs">
                          {x.outcome.detail}
                        </span>
                      ) : null}
                    </div>
                  ) : null}
                  {x.outcome?.href || x.outcome?.action ? (
                    <div className="flex flex-wrap gap-3 text-xs">
                      {x.outcome.href ? (
                        <Link
                          href={x.outcome.href}
                          className="text-brand-text hover:underline"
                        >
                          {x.outcome.linkLabel ??
                            t("office.smart_drop.open_record")}
                        </Link>
                      ) : null}
                      {x.outcome.action ? (
                        <Button
                          type="button"
                          variant="link"
                          className="h-auto p-0 text-xs"
                          onClick={x.outcome.action.run}
                        >
                          {x.outcome.action.label}
                        </Button>
                      ) : null}
                    </div>
                  ) : null}
                </div>
                <span
                  className={cn(
                    "rounded px-1.5 py-0.5 text-[11px] font-medium whitespace-nowrap",
                    STATE_STYLE[x.state],
                  )}
                >
                  {t(STATE_LABEL[x.state])}
                </span>
              </li>
            ))}
          </ul>
        </div>
      ) : null}

      {otherWays ? (
        <div className="space-y-2">
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="text-text-2 max-md:min-h-11"
            aria-expanded={othersOpen}
            aria-controls={`${id}-others`}
            onClick={() => setOthersOpen((o) => !o)}
            data-testid="smart-drop-other-ways"
          >
            <ChevronDown
              className={cn(
                "size-4 transition-transform",
                othersOpen && "rotate-180",
              )}
              aria-hidden
            />
            {t("office.smart_drop.other_ways")}
          </Button>
          {othersOpen ? (
            <div
              id={`${id}-others`}
              className="flex flex-wrap items-start gap-2"
              data-testid="smart-drop-other-ways-panel"
            >
              {otherWays}
            </div>
          ) : null}
        </div>
      ) : null}
    </section>
  );
}
