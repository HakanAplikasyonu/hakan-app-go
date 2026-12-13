"use client";

import {
  AlertCircle,
  ArrowRight,
  Check,
  CircleDashed,
  Copy,
  FileText,
  Loader2,
  MinusCircle,
} from "lucide-react";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { MonthPicker } from "@/components/ui/month-picker";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useDebounce } from "@/hooks/use-debounce";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import type { PendingUpload } from "../hooks/use-asistan-chat";
import { linkHref } from "../lib/asistan";
import {
  asistanKeys,
  asistanService,
  type AsistanAction,
  type AsistanCard,
  type AsistanFileCard,
  type AsistanLink,
  type AsistanListItem,
  type ResolveBody,
} from "../services/asistan.service";

/** The one link a card leads to. */
export function CardLink({
  link,
  className,
}: {
  link: AsistanLink;
  className?: string;
}) {
  const { slug } = useTenant();
  return (
    <Link
      href={linkHref(slug, link)}
      className={cn(
        "text-brand-text inline-flex min-h-8 items-center gap-1 text-sm font-medium underline-offset-4 hover:underline max-md:min-h-11",
        className,
      )}
    >
      {link.label}
      <ArrowRight className="size-3.5" aria-hidden />
    </Link>
  );
}

const STATE_ICON = {
  imported: { icon: Check, tone: "bg-ok-tint text-ok" },
  duplicate: { icon: Copy, tone: "bg-muted text-muted-foreground" },
  needs_match: { icon: CircleDashed, tone: "bg-warn-tint text-warn" },
  failed: { icon: AlertCircle, tone: "bg-danger-tint text-danger" },
  dismissed: { icon: MinusCircle, tone: "bg-muted text-muted-foreground" },
} as const;

const STATE_KEYS = {
  imported: "office.asistan.state_imported",
  duplicate: "office.asistan.state_duplicate",
  needs_match: "office.asistan.state_needs_match",
  failed: "office.asistan.state_failed",
  dismissed: "office.asistan.state_dismissed",
} as const;

function StateIcon({ state }: { state: keyof typeof STATE_ICON | "busy" }) {
  if (state === "busy")
    return (
      <span className="bg-brand-tint text-brand-text grid size-8 shrink-0 place-items-center rounded-full">
        <Loader2 className="size-4 animate-spin" aria-hidden />
      </span>
    );
  const { icon: Icon, tone } = STATE_ICON[state];
  return (
    <span
      className={cn(
        "grid size-8 shrink-0 place-items-center rounded-full",
        tone,
      )}
    >
      <Icon className="size-4" aria-hidden />
    </span>
  );
}

/** A file on its way (yükleniyor → tanınıyor) or refused before sending. */
export function UploadRow({ upload }: { upload: PendingUpload }) {
  const { t } = useLocale();
  const failed = upload.state === "error";
  return (
    <div
      className="bg-card flex items-start gap-3 rounded-lg border px-3 py-2.5"
      data-testid="asistan-upload"
      aria-busy={!failed}
    >
      {failed ? <StateIcon state="failed" /> : <StateIcon state="busy" />}
      <div className="min-w-0 flex-1">
        <p className="truncate text-sm font-medium">{upload.name}</p>
        <p
          className={cn(
            "text-xs",
            failed ? "text-danger" : "text-muted-foreground",
          )}
        >
          {failed
            ? upload.error
            : upload.state === "uploading"
              ? t("office.asistan.file_uploading")
              : t("office.asistan.file_reading")}
        </p>
      </div>
    </div>
  );
}

/** A routed file: what it is, where it went and the one next step. */
export function FileCardView({
  card,
  onResolve,
}: {
  card: AsistanFileCard;
  onResolve: (body: ResolveBody) => Promise<void>;
}) {
  const { t } = useLocale();
  const state = card.state;
  return (
    <article
      className={cn(
        "bg-card rounded-lg border px-3 py-2.5",
        state === "needs_match" && "border-warn/50",
      )}
      data-testid="asistan-file"
      data-state={state}
      aria-label={card.file_name}
    >
      <div className="flex items-start gap-3">
        <StateIcon state={state} />
        <div className="min-w-0 flex-1">
          <p className="text-sm leading-snug font-semibold">{card.title}</p>
          <p className="text-muted-foreground flex min-w-0 items-center gap-1 text-xs">
            <FileText className="size-3 shrink-0" aria-hidden />
            <span className="truncate">{card.file_name}</span>
            <span aria-hidden>·</span>
            <span className="shrink-0">{t(STATE_KEYS[state])}</span>
          </p>
          {card.note ? <p className="mt-1 text-sm">{card.note}</p> : null}
          {card.question && state === "needs_match" ? (
            <Question card={card} onResolve={onResolve} />
          ) : card.link ? (
            <CardLink link={card.link} className="mt-1" />
          ) : null}
        </div>
      </div>
    </article>
  );
}

/** The common answers of "Bu dosya ne?"; the rest sit behind "Diğer". */
const MAIN_KINDS = new Set([
  "z_report",
  "expense_receipt",
  "bank_statement",
  "e_invoice",
]);

function Question({
  card,
  onResolve,
}: {
  card: AsistanFileCard;
  onResolve: (body: ResolveBody) => Promise<void>;
}) {
  const { t } = useLocale();
  const [busy, setBusy] = useState(false);
  const q = card.question!;
  const qid = `q-${card.message_uuid}`;
  const [allKinds, setAllKinds] = useState(false);
  const run = async (body: ResolveBody) => {
    setBusy(true);
    try {
      await onResolve(body);
    } finally {
      setBusy(false);
    }
  };
  return (
    <div
      className="mt-2 space-y-2"
      role="group"
      aria-labelledby={qid}
      aria-busy={busy}
    >
      <p id={qid} className="mb-1.5 text-sm font-medium">
        {q.text}
      </p>
      {q.code === "period" ? (
        <PeriodAnswer onPick={(period) => run({ period })} />
      ) : (
        <div className="flex flex-wrap gap-1.5">
          {(q.code === "kind" && !allKinds
            ? q.options.filter((o) => MAIN_KINDS.has(o.value))
            : q.options
          ).map((o) => (
            <Button
              key={o.value}
              size="sm"
              variant="outline"
              disabled={busy}
              onClick={() =>
                run(
                  q.code === "kind"
                    ? { kind: o.value as ResolveBody["kind"] }
                    : { engagement_uuid: o.value },
                )
              }
            >
              {o.label}
            </Button>
          ))}
          {q.code === "kind" && !allKinds ? (
            <Button
              size="sm"
              variant="ghost"
              disabled={busy}
              onClick={() => setAllKinds(true)}
            >
              {t("office.asistan.other_kinds")}
            </Button>
          ) : null}
        </div>
      )}
      {q.code === "taxpayer" ? (
        <TaxpayerSearch
          onPick={(engagement_uuid) => run({ engagement_uuid })}
        />
      ) : null}
      <Button
        size="sm"
        variant="ghost"
        className="text-muted-foreground"
        disabled={busy}
        onClick={() => run({ dismiss: true })}
      >
        {t("office.asistan.dismiss")}
      </Button>
    </div>
  );
}

function TaxpayerSearch({ onPick }: { onPick: (engagement: string) => void }) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const [q, setQ] = useState("");
  const query = useDebounce(q.trim(), 250);
  const hits = useQuery({
    queryKey: asistanKeys.taxpayers(slug, query),
    queryFn: () => asistanService.taxpayers(slug, query),
    enabled: query.length >= 2,
    staleTime: 60_000,
  });
  const items = query.length >= 2 ? (hits.data?.items ?? []).slice(0, 5) : [];
  return (
    <div className="space-y-1.5">
      <Input
        value={q}
        onChange={(e) => setQ(e.target.value)}
        placeholder={t("office.asistan.search_taxpayer")}
        aria-label={t("office.asistan.search_taxpayer")}
        className="h-8 max-w-64 text-sm"
      />
      {items.length ? (
        <div className="flex flex-wrap gap-1.5">
          {items.map((h) => (
            <Button
              key={h.engagement_uuid}
              size="sm"
              variant="outline"
              onClick={() => onPick(h.engagement_uuid)}
            >
              {h.title}
            </Button>
          ))}
        </div>
      ) : null}
    </div>
  );
}

function PeriodAnswer({ onPick }: { onPick: (period: string) => void }) {
  const { t } = useLocale();
  const [value, setValue] = useState("");
  return (
    <div className="flex items-center gap-2">
      <MonthPicker
        value={value}
        onChange={setValue}
        aria-label={t("office.asistan.period_label")}
        className="h-8 w-44 text-sm"
      />
      <Button size="sm" disabled={!value} onClick={() => onPick(value)}>
        {t("office.asistan.period_apply")}
      </Button>
    </div>
  );
}

const TONE: Record<string, string> = {
  good: "text-ok",
  warn: "text-warn",
  bad: "text-danger",
};

function ListRows({
  items,
  more,
}: {
  items: AsistanListItem[];
  more?: number;
}) {
  const { t } = useLocale();
  return (
    <ul className="divide-y">
      {items.map((it, i) => (
        <li key={i} className="flex items-baseline gap-3 py-1.5">
          <div className="min-w-0 flex-1">
            <p className="truncate text-sm">{it.title}</p>
            {it.subtitle ? (
              <p className="text-muted-foreground truncate text-xs">
                {it.subtitle}
              </p>
            ) : null}
          </div>
          {it.value ? (
            <span className="shrink-0 text-sm tabular-nums">{it.value}</span>
          ) : null}
        </li>
      ))}
      {more ? (
        <li className="text-muted-foreground py-1.5 text-xs">
          {t("office.asistan.more", { count: more })}
        </li>
      ) : null}
    </ul>
  );
}

/** A card of an answer: numbers, a short list, a confirm card or choices. */
export function AnswerCard({
  card,
  onSend,
  onDecide,
}: {
  card: AsistanCard;
  onSend: (text: string) => void;
  onDecide: (action: AsistanAction, confirm: boolean) => Promise<void>;
}) {
  if (card.type === "choices")
    return (
      <div
        className="flex flex-wrap gap-1.5"
        role="group"
        aria-label={card.title}
      >
        {(card.options ?? []).map((o) => (
          <Button
            key={o.send}
            size="sm"
            variant="outline"
            onClick={() => onSend(o.send)}
          >
            {o.label}
          </Button>
        ))}
      </div>
    );
  if (card.type === "action" && card.action)
    return <ActionCard action={card.action} onDecide={onDecide} />;
  return (
    <section
      className="bg-card rounded-lg border px-3 py-2.5"
      aria-label={card.title}
    >
      <h3 className="text-sm font-semibold">{card.title}</h3>
      {card.stats?.length ? (
        <dl className="mt-2 grid grid-cols-2 gap-x-4 gap-y-1.5">
          {card.stats.map((s) => (
            <div key={s.label} className="min-w-0">
              <dt className="text-muted-foreground truncate text-xs">
                {s.label}
              </dt>
              <dd
                className={cn("text-sm font-medium tabular-nums", TONE[s.tone])}
              >
                {s.value}
              </dd>
            </div>
          ))}
        </dl>
      ) : null}
      {card.items?.length ? (
        <div className="mt-1.5">
          <ListRows items={card.items} more={card.more} />
        </div>
      ) : null}
      {card.link ? <CardLink link={card.link} className="mt-1" /> : null}
    </section>
  );
}

const ACTION_STATE = {
  pending: "office.asistan.action_pending",
  done: "office.asistan.action_done",
  failed: "office.asistan.action_failed",
  cancelled: "office.asistan.action_cancelled",
} as const;

function ActionCard({
  action,
  onDecide,
}: {
  action: AsistanAction;
  onDecide: (action: AsistanAction, confirm: boolean) => Promise<void>;
}) {
  const { t } = useLocale();
  const [busy, setBusy] = useState<"confirm" | "cancel" | null>(null);
  const pending = action.status === "pending";
  const run = async (confirm: boolean) => {
    setBusy(confirm ? "confirm" : "cancel");
    try {
      await onDecide(action, confirm);
    } finally {
      setBusy(null);
    }
  };
  return (
    <section
      className={cn(
        "rounded-lg border px-3 py-2.5",
        pending ? "border-brand/60 bg-brand-tint/40" : "bg-card",
      )}
      aria-label={action.title}
      data-testid="asistan-action"
      data-status={action.status}
    >
      <p className="text-muted-foreground text-xs font-medium">
        {t(ACTION_STATE[action.status])}
      </p>
      <h3 className="text-sm font-semibold">{action.title}</h3>
      <p className="text-muted-foreground mt-0.5 text-sm">{action.summary}</p>
      {action.items.length ? (
        <div className="mt-1.5">
          <ListRows items={action.items} />
        </div>
      ) : null}
      {pending ? (
        <div className="mt-2 flex flex-wrap gap-2">
          <Button
            size="sm"
            className="bg-brand text-on-brand hover:bg-brand/90"
            disabled={busy !== null}
            onClick={() => run(true)}
          >
            {busy === "confirm" ? (
              <Loader2 className="size-4 animate-spin" aria-hidden />
            ) : null}
            {action.confirm_label}
          </Button>
          <Button
            size="sm"
            variant="ghost"
            disabled={busy !== null}
            onClick={() => run(false)}
          >
            {t("office.asistan.action_cancel")}
          </Button>
        </div>
      ) : (
        <>
          {action.result ? (
            <p
              className={cn(
                "mt-1.5 text-sm",
                action.status === "done" ? "text-ok" : "text-muted-foreground",
              )}
            >
              {action.result}
            </p>
          ) : null}
          {action.link && action.status === "done" ? (
            <CardLink link={action.link} className="mt-1" />
          ) : null}
        </>
      )}
    </section>
  );
}
