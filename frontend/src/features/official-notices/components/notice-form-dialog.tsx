"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useId, useState, type FormEvent, type ReactNode } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { DatePicker } from "@/components/ui/date-picker";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { FileField } from "@/components/ui/file-field";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { date } from "@/lib/utils/format";
import { useLocale } from "@/providers/locale-provider";

import {
  dueFromDays,
  FILE_ACCEPT,
  MAX_FILE_BYTES,
  MAX_INSTITUTION,
  MAX_NOTE,
  MAX_SUBJECT,
  noticeBody,
  noticeFormError,
  servedOn,
  todayIstanbul,
  type NoticeForm,
} from "../lib/notice-form";
import type {
  NoticeRow,
  NoticesApi,
} from "../services/official-notices.service";
import { useNoticeError } from "./use-notice-error";

/**
 * Yeni tebligat ya da düzeltme. Ürün süre önermez: son günü giren kişi
 * yazar; isterse yazıdaki gün sayısından hesaplatır.
 */
export function NoticeFormDialog({
  api,
  notice,
  engagement,
  taxpayerField,
  onClose,
  onSaved,
}: {
  api: NoticesApi;
  /** Düzeltilen kayıt; yoksa yeni. */
  notice?: NoticeRow;
  /** Ofiste kaydın mükellefi; mükellef panelinde yok. */
  engagement?: string;
  /** Ofiste yeni kayıtta mükellef seçimi. */
  taxpayerField?: ReactNode;
  onClose: () => void;
  onSaved: (n: NoticeRow) => void;
}) {
  const { t, locale } = useLocale();
  const id = useId();
  const qc = useQueryClient();
  const errorText = useNoticeError();
  const [form, setForm] = useState<NoticeForm>({
    institution: notice?.institution ?? "",
    subject: notice?.subject ?? "",
    delivered_on: notice?.delivered_on ?? "",
    due_on: notice?.due_on ?? "",
    note: notice?.note ?? "",
  });
  const [days, setDays] = useState("");
  const [file, setFile] = useState<File | null>(null);
  const [error, setError] = useState("");
  const set = (patch: Partial<NoticeForm>) =>
    setForm((f) => ({ ...f, ...patch }));

  const save = useMutation({
    mutationFn: async () => {
      const saved = notice
        ? await api.update(notice.uuid, noticeBody(form), engagement)
        : await api.create(noticeBody(form), engagement);
      if (!file) return { saved, fileError: "" };
      // Kayıt yazıldı: belge yüklenemezse kayıt kalır, belge sonra eklenir.
      try {
        const withFile = await api.upload(saved.uuid, file, engagement);
        return { saved: withFile, fileError: "" };
      } catch (e) {
        return { saved, fileError: errorText(e) };
      }
    },
    onSuccess: ({ saved, fileError }) => {
      void qc.invalidateQueries({ queryKey: api.key });
      if (fileError)
        toast.error(t("notices.saved_without_file", { reason: fileError }));
      else toast.success(t("notices.saved"));
      onSaved(saved);
    },
    onError: (e) => setError(errorText(e)),
  });

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const bad =
      taxpayerField && !engagement
        ? "notices.error_taxpayer"
        : (noticeFormError(form, todayIstanbul()) ??
          (file && file.size > MAX_FILE_BYTES
            ? "notices.error_file_size"
            : null));
    if (bad) {
      setError(t(bad));
      return;
    }
    setError("");
    save.mutate();
  };

  const served = servedOn(form.delivered_on);
  const fromDays = dueFromDays(form.delivered_on, days);
  const day = (v: string) => date(v, undefined, locale);
  const field = (key: string, label: string, control: ReactNode) => (
    <div className="flex flex-col gap-1 text-sm">
      <Label htmlFor={`${id}-${key}`}>{label}</Label>
      {control}
    </div>
  );

  return (
    <Dialog open onOpenChange={(v) => (!v ? onClose() : undefined)}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>
            {t(notice ? "notices.edit_title" : "notices.new_title")}
          </DialogTitle>
          <DialogDescription>{t("notices.form_hint")}</DialogDescription>
        </DialogHeader>
        <form className="space-y-4" onSubmit={submit} noValidate>
          {taxpayerField}
          {field(
            "institution",
            t("notices.institution"),
            <Input
              id={`${id}-institution`}
              value={form.institution}
              maxLength={MAX_INSTITUTION}
              placeholder={t("notices.institution_example")}
              onChange={(e) => set({ institution: e.target.value })}
            />,
          )}
          {field(
            "subject",
            t("notices.subject"),
            <Input
              id={`${id}-subject`}
              value={form.subject}
              maxLength={MAX_SUBJECT}
              placeholder={t("notices.subject_example")}
              onChange={(e) => set({ subject: e.target.value })}
            />,
          )}
          {field(
            "delivered",
            t("notices.delivered_on"),
            <>
              <DatePicker
                id={`${id}-delivered`}
                value={form.delivered_on}
                onChange={(v) => set({ delivered_on: v })}
              />
              <p className="text-text-2 text-xs" data-testid="notice-served">
                {served
                  ? t("notices.served_hint", { date: day(served) })
                  : t("notices.served_rule")}
              </p>
            </>,
          )}
          {field(
            "due",
            t("notices.due_on"),
            <>
              <DatePicker
                id={`${id}-due`}
                value={form.due_on}
                onChange={(v) => set({ due_on: v })}
              />
              <div className="mt-1 flex flex-wrap items-center gap-2">
                <Label htmlFor={`${id}-days`} className="font-normal">
                  {t("notices.days_label")}
                </Label>
                <Input
                  id={`${id}-days`}
                  inputMode="numeric"
                  className="w-20"
                  value={days}
                  onChange={(e) => setDays(e.target.value)}
                />
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  className="max-md:min-h-11"
                  disabled={!fromDays}
                  onClick={() => set({ due_on: fromDays })}
                >
                  {t("notices.days_apply")}
                </Button>
                {form.due_on ? (
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    className="max-md:min-h-11"
                    onClick={() => set({ due_on: "" })}
                  >
                    {t("notices.due_clear")}
                  </Button>
                ) : null}
              </div>
              <p className="text-text-2 text-xs">{t("notices.due_hint")}</p>
            </>,
          )}
          {field(
            "note",
            t("notices.note"),
            <Textarea
              id={`${id}-note`}
              rows={3}
              maxLength={MAX_NOTE}
              value={form.note}
              onChange={(e) => set({ note: e.target.value })}
            />,
          )}
          {field(
            "file",
            t(notice?.document ? "notices.file_replace" : "notices.file"),
            <>
              <FileField
                id={`${id}-file`}
                file={file}
                accept={FILE_ACCEPT}
                onFiles={(files) => setFile(files[0] ?? null)}
              />
              <p className="text-text-2 text-xs">{t("notices.file_hint")}</p>
            </>,
          )}
          {error ? (
            <p className="text-danger text-sm" role="alert">
              {error}
            </p>
          ) : null}
          <DialogFooter className="gap-2">
            <Button type="button" variant="outline" onClick={onClose}>
              {t("common.cancel")}
            </Button>
            <Button type="submit" disabled={save.isPending}>
              {t(save.isPending ? "notices.saving" : "notices.save")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
