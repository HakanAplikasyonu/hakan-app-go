"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { History, Info, Play, Square } from "lucide-react";
import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { InfoHint } from "@/components/ui/hint";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { NumberInput } from "@/components/ui/number-input";
import { SelectField } from "@/components/ui/select-field";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";

import {
  clockLabel,
  durationLabel,
  HEARTBEAT_MS,
  PRIVACY_NOTICE_STORAGE,
  shouldBeat,
} from "../lib/effort";
import {
  effortKeys,
  effortService,
  type EffortCategory,
  type EffortEntry,
} from "../services/effort.service";

const CATEGORIES: EffortCategory[] = [
  "gorusme",
  "danismanlik",
  "beyanname",
  "diger",
];

/**
 * Otomatik süre (#1167): mükellef sayfası görünürken ve çalışan son 2
 * dakikada tıkladıysa / yazdıysa ~30 sn'de bir sunucuya haber verilir.
 * Tıklama ve tuş sayısı birlikte gider; sayfanın içeriği gönderilmez.
 */
export function useEffortHeartbeat(engagement: string) {
  const { slug } = useTenant();
  const lastActive = useRef(0);
  const actions = useRef(0);

  useEffect(() => {
    lastActive.current = Date.now();
    const act = () => {
      lastActive.current = Date.now();
    };
    const count = () => {
      act();
      actions.current += 1;
    };
    window.addEventListener("pointerdown", count, { passive: true });
    window.addEventListener("keydown", count, { passive: true });
    window.addEventListener("scroll", act, { passive: true });
    window.addEventListener("pointermove", act, { passive: true });
    const id = window.setInterval(() => {
      if (
        !shouldBeat(
          document.visibilityState === "visible",
          lastActive.current,
          Date.now(),
        )
      )
        return;
      const n = actions.current;
      actions.current = 0;
      void effortService.heartbeat(slug, engagement, n).catch(() => {
        // Süre ölçümü işi durdurmaz; bir sonraki haber yeniden dener.
      });
    }, HEARTBEAT_MS);
    return () => {
      window.clearInterval(id);
      window.removeEventListener("pointerdown", count);
      window.removeEventListener("keydown", count);
      window.removeEventListener("scroll", act);
      window.removeEventListener("pointermove", act);
    };
  }, [slug, engagement]);
}

const PRIVACY_EVENT = "hakan:effort-privacy";
let privacySeenFallback = false;

function privacySeen(): boolean {
  try {
    return window.localStorage.getItem(PRIVACY_NOTICE_STORAGE) === "1";
  } catch {
    return privacySeenFallback;
  }
}

function subscribePrivacy(cb: () => void) {
  window.addEventListener("storage", cb);
  window.addEventListener(PRIVACY_EVENT, cb);
  return () => {
    window.removeEventListener("storage", cb);
    window.removeEventListener(PRIVACY_EVENT, cb);
  };
}

/** Bir kez gösterilen bilgi: süre nasıl ölçülür, kim görür. */
export function EffortPrivacyNote() {
  const { t } = useLocale();
  const show = !useSyncExternalStore(subscribePrivacy, privacySeen, () => true);
  if (!show) return null;
  return (
    <div
      role="note"
      data-testid="effort-privacy"
      className="bg-surface-2 text-text-2 flex items-center gap-2 rounded-md border px-3 py-1 text-xs"
    >
      <Info className="text-text-3 size-3.5 shrink-0" aria-hidden />
      <p className="min-w-0 flex-1 truncate">
        {t("office.effort.privacy_short")}
      </p>
      <InfoHint side="bottom">{t("office.effort.privacy")}</InfoHint>
      <Button
        size="sm"
        variant="ghost"
        className="h-6 shrink-0 px-2 text-xs max-md:min-h-11"
        onClick={() => {
          try {
            window.localStorage.setItem(PRIVACY_NOTICE_STORAGE, "1");
          } catch {
            // Tarayıcı saklamaya izin vermiyorsa yalnız bu sayfada kapanır.
            privacySeenFallback = true;
          }
          window.dispatchEvent(new Event(PRIVACY_EVENT));
        }}
      >
        {t("office.effort.privacy_ok")}
      </Button>
    </div>
  );
}

function useNow(active: boolean) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!active) return;
    const id = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(id);
  }, [active]);
  return now;
}

function toLocalInput(iso: string): string {
  const d = new Date(iso);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function EntryEditor({
  engagement,
  entry,
  onDone,
}: {
  engagement: string;
  entry: EffortEntry;
  onDone: () => void;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const qc = useQueryClient();
  const [category, setCategory] = useState<EffortCategory>(
    entry.category ?? "diger",
  );
  const [note, setNote] = useState(entry.note);
  const [start, setStart] = useState(toLocalInput(entry.started_at));
  const [minutes, setMinutes] = useState(
    String(Math.max(1, Math.round(entry.active_seconds / 60))),
  );
  const mins = Number(minutes);
  const validMinutes = Number.isInteger(mins) && mins >= 1 && mins <= 1440;
  const done = () => {
    void qc.invalidateQueries({ queryKey: effortKeys.all(slug) });
    onDone();
  };
  const save = useMutation({
    mutationFn: () =>
      effortService.updateEntry(slug, engagement, entry.uuid, {
        category,
        note,
        started_at: new Date(start).toISOString(),
        minutes: mins,
      }),
    onSuccess: () => {
      toast.success(t("office.effort.entry_saved"));
      done();
    },
    onError: () => toast.error(t("office.effort.entry_error")),
  });
  const remove = useMutation({
    mutationFn: () => effortService.deleteEntry(slug, engagement, entry.uuid),
    onSuccess: () => {
      toast.success(t("office.effort.entry_deleted"));
      done();
    },
  });
  return (
    <div
      className="space-y-3 rounded-lg border p-3"
      data-testid="effort-entry-editor"
    >
      <div className="grid gap-3 sm:grid-cols-2">
        <div className="space-y-1">
          <Label htmlFor="effort-edit-category">
            {t("office.effort.category")}
          </Label>
          <SelectField
            id="effort-edit-category"
            value={category}
            onValueChange={(v) => setCategory(v as EffortCategory)}
            options={CATEGORIES.map((c) => ({
              value: c,
              label: t(`office.effort.cat_${c}`),
            }))}
          />
        </div>
        <div className="space-y-1">
          <Label htmlFor="effort-edit-minutes">
            {t("office.effort.minutes")}
          </Label>
          <NumberInput
            id="effort-edit-minutes"
            value={minutes}
            onChange={(e) => setMinutes(e.target.value)}
          />
        </div>
        <div className="space-y-1">
          <Label htmlFor="effort-edit-start">
            {t("office.effort.start_at")}
          </Label>
          <Input
            id="effort-edit-start"
            type="datetime-local"
            value={start}
            onChange={(e) => setStart(e.target.value)}
          />
        </div>
        <div className="space-y-1">
          <Label htmlFor="effort-edit-note">{t("office.effort.note")}</Label>
          <Input
            id="effort-edit-note"
            value={note}
            maxLength={500}
            onChange={(e) => setNote(e.target.value)}
          />
        </div>
      </div>
      <div className="flex flex-wrap justify-end gap-2">
        <Button
          size="sm"
          variant="ghost"
          disabled={remove.isPending}
          onClick={() => remove.mutate()}
        >
          {t("office.effort.entry_delete")}
        </Button>
        <Button size="sm" variant="outline" onClick={onDone}>
          {t("common.cancel")}
        </Button>
        <Button
          size="sm"
          disabled={save.isPending || !validMinutes || !start}
          onClick={() => save.mutate()}
        >
          {t("office.effort.entry_save")}
        </Button>
      </div>
    </div>
  );
}

/**
 * Mükellef başlığındaki "Süre başlat / durdur" (#1167): görüşme,
 * danışmanlık gibi ekran dışı işin süresi. Kişi başına tek süre ölçer;
 * başka mükellefte çalışan durur. "Sürelerim" kendi kayıtlarını gösterir,
 * elle tutulanlar düzeltilir.
 */
export function EffortTimer({ engagement }: { engagement: string }) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const qc = useQueryClient();
  const [startOpen, setStartOpen] = useState(false);
  const [listOpen, setListOpen] = useState(false);
  const [category, setCategory] = useState<EffortCategory>("gorusme");
  const [note, setNote] = useState("");
  const [editing, setEditing] = useState<string | null>(null);

  const view = useQuery({
    queryKey: effortKeys.view(slug, engagement),
    queryFn: () => effortService.view(slug, engagement),
  });
  const timer = view.data?.timer ?? null;
  const now = useNow(Boolean(timer));
  const refresh = () =>
    void qc.invalidateQueries({ queryKey: effortKeys.all(slug) });

  const start = useMutation({
    mutationFn: () => effortService.start(slug, engagement, category, note),
    onSuccess: () => {
      setStartOpen(false);
      setNote("");
      refresh();
    },
    onError: () => toast.error(t("office.effort.timer_error")),
  });
  const stop = useMutation({
    mutationFn: () => effortService.stop(slug, engagement),
    onSuccess: (e) => {
      refresh();
      toast.success(
        t("office.effort.stopped", {
          time: durationLabel(e.active_seconds, locale),
        }),
      );
    },
    onError: () => toast.error(t("office.effort.timer_error")),
  });

  return (
    <div
      className="flex flex-wrap items-center gap-2"
      data-testid="effort-timer"
    >
      {timer ? (
        <>
          <span
            className="bg-surface-2 rounded-md px-2 py-1 font-mono text-sm tabular-nums"
            aria-live="off"
            data-testid="effort-clock"
            title={
              timer.here
                ? t(`office.effort.cat_${timer.category}`)
                : t("office.effort.running_elsewhere", {
                    title: timer.taxpayer_title,
                  })
            }
          >
            {clockLabel(timer.started_at, now)}
          </span>
          <Button
            size="sm"
            variant="outline"
            disabled={stop.isPending}
            onClick={() => stop.mutate()}
          >
            <Square className="size-4" aria-hidden />
            {t("office.effort.stop")}
          </Button>
        </>
      ) : (
        <Button
          size="sm"
          variant="outline"
          disabled={!view.data}
          onClick={() => setStartOpen(true)}
        >
          <Play className="size-4" aria-hidden />
          {t("office.effort.start")}
        </Button>
      )}
      <Button
        size="sm"
        variant="ghost"
        aria-label={t("office.effort.my_entries")}
        onClick={() => setListOpen(true)}
      >
        <History className="size-4" aria-hidden />
      </Button>

      <Dialog open={startOpen} onOpenChange={setStartOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("office.effort.start_title")}</DialogTitle>
            <DialogDescription>
              {t("office.effort.start_description")}
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-3">
            <div className="space-y-1">
              <Label htmlFor="effort-category">
                {t("office.effort.category")}
              </Label>
              <SelectField
                id="effort-category"
                value={category}
                onValueChange={(v) => setCategory(v as EffortCategory)}
                options={CATEGORIES.map((c) => ({
                  value: c,
                  label: t(`office.effort.cat_${c}`),
                }))}
              />
            </div>
            <div className="space-y-1">
              <Label htmlFor="effort-note">{t("office.effort.note")}</Label>
              <Input
                id="effort-note"
                value={note}
                maxLength={500}
                onChange={(e) => setNote(e.target.value)}
              />
            </div>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setStartOpen(false)}>
              {t("common.cancel")}
            </Button>
            <Button disabled={start.isPending} onClick={() => start.mutate()}>
              {t("office.effort.start")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={listOpen}
        onOpenChange={(o) => {
          setListOpen(o);
          if (!o) setEditing(null);
        }}
      >
        <DialogContent className="max-w-2xl">
          <DialogHeader>
            <DialogTitle>{t("office.effort.my_entries")}</DialogTitle>
            <DialogDescription>
              {t("office.effort.month_total", {
                time: durationLabel(view.data?.month_seconds ?? 0, locale),
              })}
            </DialogDescription>
          </DialogHeader>
          {view.data && view.data.entries.length > 0 ? (
            <ul className="max-h-96 space-y-2 overflow-y-auto text-sm">
              {view.data.entries.map((e) =>
                editing === e.uuid ? (
                  <li key={e.uuid}>
                    <EntryEditor
                      engagement={engagement}
                      entry={e}
                      onDone={() => setEditing(null)}
                    />
                  </li>
                ) : (
                  <li
                    key={e.uuid}
                    className="flex flex-wrap items-center gap-2 border-b pb-2"
                  >
                    <span className="tabular-nums">
                      {new Date(e.started_at).toLocaleString(
                        locale === "tr" ? "tr-TR" : "en-GB",
                        { dateStyle: "short", timeStyle: "short" },
                      )}
                    </span>
                    <span className="font-medium">
                      {durationLabel(e.active_seconds, locale)}
                    </span>
                    <span className="text-muted-foreground">
                      {e.source === "auto"
                        ? t("office.effort.source_auto")
                        : t(`office.effort.cat_${e.category ?? "diger"}`)}
                    </span>
                    {e.note ? <span className="truncate">{e.note}</span> : null}
                    {e.source === "manual" ? (
                      <Button
                        size="sm"
                        variant="ghost"
                        className="ms-auto"
                        onClick={() => setEditing(e.uuid)}
                      >
                        {t("office.effort.entry_edit")}
                      </Button>
                    ) : null}
                  </li>
                ),
              )}
            </ul>
          ) : (
            <p className="text-muted-foreground text-sm">
              {t("office.effort.no_entries")}
            </p>
          )}
        </DialogContent>
      </Dialog>
    </div>
  );
}
