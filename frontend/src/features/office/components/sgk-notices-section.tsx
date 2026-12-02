"use client";

import { useQuery } from "@tanstack/react-query";
import { TriangleAlert } from "lucide-react";
import { useId, useState, type FormEvent, type ReactNode } from "react";
import { toast } from "sonner";

import { ErrorState } from "@/components/common/error-state";
import { StatusPill } from "@/components/tables";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { DatePicker } from "@/components/ui/date-picker";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";
import {
  NativeSelect,
  NativeSelectOption,
} from "@/components/ui/native-select";
import { Skeleton } from "@/components/ui/skeleton";
import { Textarea } from "@/components/ui/textarea";
import { Permission } from "@/config/permissions";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { isApiError } from "@/lib/api";
import { date } from "@/lib/utils/format";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import {
  useSaveSgkNotice,
  useSgkExitCodes,
  useSgkNotices,
} from "../hooks/use-sgk-notices";
import {
  daysLeftLabel,
  exitCodeLabel,
  MAX_NOTE,
  noticeApiErrorKey,
  noticeBody,
  noticeFormError,
  noticeStatusKey,
  noticeTone,
  SGK_HIRE_RULES,
  todayIstanbul,
  type NoticeForm,
  type SgkHireRule,
  type SgkNoticeKind,
} from "../lib/sgk-notices";
import { payrollKeys, payrollService } from "../services/payroll.service";
import type {
  SgkMissingExit,
  SgkNotice,
} from "../services/sgk-notices.service";

type Translate = (
  key: string,
  vars?: Record<string, string | number>,
) => string;

function errorText(t: Translate, err: unknown): string {
  if (!isApiError(err)) return t("office.sgk_notices.save_failed");
  const key = noticeApiErrorKey(err.code);
  return key ? t(key) : err.message || t("office.sgk_notices.save_failed");
}

/**
 * Mükellef → SGK: işe giriş / işten çıkış bildirgeleri (denetim-sgk A2).
 * Bildirge e-Bildirge'de elle verilir; burada kayıt tutulur, son gün
 * izlenir ve "bildirge verildi" işaretlenir. Bordroda çıkışı olup bildirge
 * kaydı olmayan personel üstte uyarı olarak çıkar. TC kimlik no maskeli.
 */
export function SgkNoticesSection({ engagement }: { engagement: string }) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const canRead = can(Permission.TenantPayrollRead);
  const canWrite = can(Permission.TenantPayrollWrite);
  const notices = useSgkNotices(slug, engagement, canRead);
  const [creating, setCreating] = useState<Partial<NoticeForm> | null>(null);
  const [filing, setFiling] = useState<SgkNotice | null>(null);

  if (!canRead) return null;
  const items = notices.data?.items ?? [];
  const missing = notices.data?.missing_exits ?? [];
  const day = (v: string) => date(v, undefined, locale);

  return (
    <section
      id="sgk-notices"
      aria-labelledby="sgk-notices-title"
      className="bg-card space-y-3 rounded-xl border p-4"
      data-testid="sgk-notices"
    >
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0">
          <h3 id="sgk-notices-title" className="text-sm font-semibold">
            {t("office.sgk_notices.title")}
          </h3>
          <p className="text-text-2 text-sm">
            {t("office.sgk_notices.description")}
          </p>
        </div>
        {canWrite ? (
          <Button
            size="sm"
            onClick={() => setCreating({})}
            data-testid="sgk-notice-new"
          >
            {t("office.sgk_notices.new")}
          </Button>
        ) : null}
      </div>

      {missing.length > 0 ? (
        <Alert data-testid="sgk-notices-missing">
          <TriangleAlert aria-hidden />
          <AlertDescription className="text-foreground">
            <p>{t("office.sgk_notices.missing_title")}</p>
            <ul className="mt-2 space-y-1">
              {missing.map((m) => (
                <MissingRow
                  key={`${m.employee_uuid}-${m.exit_date}`}
                  m={m}
                  day={day}
                  canWrite={canWrite}
                  onRecord={() =>
                    setCreating({
                      employee_uuid: m.employee_uuid,
                      kind: "exit",
                      event_date: m.exit_date,
                    })
                  }
                />
              ))}
            </ul>
          </AlertDescription>
        </Alert>
      ) : null}

      {notices.isLoading ? (
        <Skeleton className="h-24 w-full" />
      ) : notices.isError ? (
        <ErrorState
          title={t("office.sgk_notices.load_failed")}
          description={errorText(t, notices.error)}
          onRetry={() => void notices.refetch()}
          retryLabel={t("common.retry")}
        />
      ) : items.length === 0 ? (
        <p className="text-text-2 text-sm">{t("office.sgk_notices.empty")}</p>
      ) : (
        <ul className="divide-y" data-testid="sgk-notices-list">
          {items.map((n) => (
            <NoticeRow
              key={n.uuid}
              n={n}
              day={day}
              canWrite={canWrite}
              onFile={() => setFiling(n)}
            />
          ))}
        </ul>
      )}

      {creating ? (
        <NoticeDialog
          engagement={engagement}
          initial={creating}
          onClose={() => setCreating(null)}
        />
      ) : null}
      {filing ? (
        <FiledDialog
          engagement={engagement}
          notice={filing}
          onClose={() => setFiling(null)}
        />
      ) : null}
    </section>
  );
}

function MissingRow({
  m,
  day,
  canWrite,
  onRecord,
}: {
  m: SgkMissingExit;
  day: (v: string) => string;
  canWrite: boolean;
  onRecord: () => void;
}) {
  const { t } = useLocale();
  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
      <span className="font-medium">{m.employee_name}</span>
      {m.national_id_masked ? (
        <span className="text-text-2 font-mono text-xs">
          {m.national_id_masked}
        </span>
      ) : null}
      <span className="text-text-2">
        {t("office.sgk_notices.missing_line", {
          exit: day(m.exit_date),
          due: day(m.due_date),
        })}
      </span>
      {canWrite ? (
        <Button size="sm" variant="outline" onClick={onRecord}>
          {t("office.sgk_notices.record_exit")}
        </Button>
      ) : null}
    </li>
  );
}

function NoticeRow({
  n,
  day,
  canWrite,
  onFile,
}: {
  n: SgkNotice;
  day: (v: string) => string;
  canWrite: boolean;
  onFile: () => void;
}) {
  const { t } = useLocale();
  const left = daysLeftLabel(n.days_left);
  const meta = [
    t(`office.sgk_notices.kind_${n.kind}`),
    t(`office.sgk_notices.event_${n.kind}`, { date: day(n.event_date) }),
    t("office.sgk_notices.due", { date: day(n.due_date) }),
    n.hire_rule && n.hire_rule !== "standard"
      ? t(`office.sgk_notices.rule_${n.hire_rule}`)
      : "",
  ]
    .filter(Boolean)
    .join(" · ");
  return (
    <li
      className="flex flex-wrap items-start justify-between gap-3 py-3"
      data-testid="sgk-notice"
    >
      <div className="min-w-0 flex-1 space-y-1">
        <p className="text-sm">
          <span className="font-medium">{n.employee_name}</span>
          {n.national_id_masked ? (
            <span className="text-text-2 ml-2 font-mono text-xs">
              {n.national_id_masked}
            </span>
          ) : null}
        </p>
        <p className="text-text-2 text-xs">{meta}</p>
        {n.exit_code ? (
          <p className="text-text-2 text-xs break-words">
            {t("office.sgk_notices.exit_code_line", {
              code: exitCodeLabel(n.exit_code, n.exit_code_name),
            })}
          </p>
        ) : null}
        {n.filed_at ? (
          <p className="text-text-2 text-xs">
            {t("office.sgk_notices.filed_on", { date: day(n.filed_at) })}
          </p>
        ) : null}
        {n.note ? (
          <p className="text-text-2 text-xs break-words">{n.note}</p>
        ) : null}
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <StatusPill tone={noticeTone(n.status)}>
          {t(noticeStatusKey(n.status))}
          {left ? ` · ${t(left.key, { count: left.count })}` : ""}
        </StatusPill>
        {canWrite ? (
          <Button
            size="sm"
            variant={n.filed_at ? "outline" : "default"}
            onClick={onFile}
            data-testid="sgk-notice-file"
          >
            {n.filed_at
              ? t("office.sgk_notices.edit_filed")
              : t("office.sgk_notices.mark_filed")}
          </Button>
        ) : null}
      </div>
    </li>
  );
}

/** "Bildirge verildi": tarih (bugün varsayılan) ya da işaretin kaldırılması. */
function FiledDialog({
  engagement,
  notice,
  onClose,
}: {
  engagement: string;
  notice: SgkNotice;
  onClose: () => void;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const id = useId();
  const save = useSaveSgkNotice(slug, engagement);
  const today = todayIstanbul();
  const [filedAt, setFiledAt] = useState(notice.filed_at ?? today);
  const [error, setError] = useState("");
  const submit = (value: string) => {
    if (value && value > today) {
      setError(t("office.sgk_notices.error_future"));
      return;
    }
    save.mutate(
      { uuid: notice.uuid, body: { filed_at: value } },
      {
        onSuccess: () => {
          toast.success(
            value
              ? t("office.sgk_notices.filed_saved")
              : t("office.sgk_notices.unfiled_saved"),
          );
          onClose();
        },
        onError: (e) => setError(errorText(t, e)),
      },
    );
  };
  return (
    <Dialog open onOpenChange={(v) => (!v ? onClose() : undefined)}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{t("office.sgk_notices.filed_title")}</DialogTitle>
          <DialogDescription>
            {t("office.sgk_notices.filed_hint", {
              name: notice.employee_name,
            })}
          </DialogDescription>
        </DialogHeader>
        <div className="flex flex-col gap-1 text-sm">
          <Label htmlFor={`${id}-filed`} className="font-normal">
            {t("office.sgk_notices.filed_at")}
          </Label>
          <DatePicker
            id={`${id}-filed`}
            value={filedAt}
            onChange={setFiledAt}
          />
        </div>
        {error ? (
          <p className="text-danger text-sm" role="alert">
            {error}
          </p>
        ) : null}
        <DialogFooter className="gap-2">
          {notice.filed_at ? (
            <Button
              variant="outline"
              disabled={save.isPending}
              onClick={() => submit("")}
            >
              {t("office.sgk_notices.unfile")}
            </Button>
          ) : null}
          <Button variant="outline" onClick={onClose}>
            {t("office.sgk_notices.cancel")}
          </Button>
          <Button
            disabled={save.isPending || !filedAt}
            onClick={() => submit(filedAt)}
            data-testid="sgk-notice-file-save"
          >
            {t("office.sgk_notices.save")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function NoticeDialog({
  engagement,
  initial,
  onClose,
}: {
  engagement: string;
  initial: Partial<NoticeForm>;
  onClose: () => void;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const id = useId();
  const save = useSaveSgkNotice(slug, engagement);
  const codes = useSgkExitCodes(slug, engagement, true);
  const employees = useQuery({
    queryKey: [...payrollKeys.all(slug, engagement), "employees", "sgk"],
    queryFn: () =>
      payrollService.employees(slug, engagement, { limit: 200, offset: 0 }),
  });
  const today = todayIstanbul();
  const [form, setForm] = useState<NoticeForm>({
    employee_uuid: "",
    kind: "hire",
    event_date: "",
    hire_rule: "standard",
    exit_code: "",
    filed: false,
    filed_at: today,
    note: "",
    ...initial,
  });
  const [error, setError] = useState("");
  const set = <K extends keyof NoticeForm>(k: K, v: NoticeForm[K]) =>
    setForm((f) => ({ ...f, [k]: v }));

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const bad = noticeFormError(form, today);
    if (bad) {
      setError(t(bad));
      return;
    }
    save.mutate(
      { body: noticeBody(form) },
      {
        onSuccess: () => {
          toast.success(t("office.sgk_notices.saved"));
          onClose();
        },
        onError: (err) => setError(errorText(t, err)),
      },
    );
  };

  const field = (key: string, label: string, control: ReactNode) => (
    <div className="flex flex-col gap-1 text-sm">
      <Label htmlFor={`${id}-${key}`} className="leading-normal font-normal">
        {label}
      </Label>
      {control}
    </div>
  );

  return (
    <Dialog open onOpenChange={(v) => (!v ? onClose() : undefined)}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t("office.sgk_notices.new_title")}</DialogTitle>
          <DialogDescription>
            {t("office.sgk_notices.new_hint")}
          </DialogDescription>
        </DialogHeader>
        <form className="space-y-3" onSubmit={submit} noValidate>
          {field(
            "employee",
            t("office.sgk_notices.employee"),
            <NativeSelect
              id={`${id}-employee`}
              value={form.employee_uuid}
              onChange={(e) => set("employee_uuid", e.target.value)}
              disabled={employees.isLoading}
            >
              <NativeSelectOption value="">
                {t("office.sgk_notices.employee_pick")}
              </NativeSelectOption>
              {(employees.data?.items ?? []).map((emp) => (
                <NativeSelectOption key={emp.uuid} value={emp.uuid}>
                  {emp.national_id_masked
                    ? `${emp.full_name} (${emp.national_id_masked})`
                    : emp.full_name}
                </NativeSelectOption>
              ))}
            </NativeSelect>,
          )}
          {field(
            "kind",
            t("office.sgk_notices.kind"),
            <NativeSelect
              id={`${id}-kind`}
              value={form.kind}
              onChange={(e) => set("kind", e.target.value as SgkNoticeKind)}
            >
              <NativeSelectOption value="hire">
                {t("office.sgk_notices.kind_hire")}
              </NativeSelectOption>
              <NativeSelectOption value="exit">
                {t("office.sgk_notices.kind_exit")}
              </NativeSelectOption>
            </NativeSelect>,
          )}
          {field(
            "date",
            t(`office.sgk_notices.date_${form.kind}`),
            <>
              <DatePicker
                id={`${id}-date`}
                value={form.event_date}
                onChange={(v) => set("event_date", v)}
              />
              <span className="text-text-2 text-xs">
                {t("office.sgk_notices.date_hint")}
              </span>
            </>,
          )}
          {form.kind === "hire"
            ? field(
                "rule",
                t("office.sgk_notices.rule"),
                <NativeSelect
                  id={`${id}-rule`}
                  value={form.hire_rule}
                  onChange={(e) =>
                    set("hire_rule", e.target.value as SgkHireRule)
                  }
                >
                  {SGK_HIRE_RULES.map((r) => (
                    <NativeSelectOption key={r} value={r}>
                      {t(`office.sgk_notices.rule_${r}`)}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>,
              )
            : field(
                "code",
                t("office.sgk_notices.exit_code"),
                <NativeSelect
                  id={`${id}-code`}
                  value={form.exit_code}
                  onChange={(e) => set("exit_code", e.target.value)}
                  wrapperClassName="w-full"
                >
                  <NativeSelectOption value="">
                    {t("office.sgk_notices.exit_code_pick")}
                  </NativeSelectOption>
                  {(codes.data ?? []).map((c) => (
                    <NativeSelectOption key={c.code} value={c.code}>
                      {exitCodeLabel(c.code, c.name)}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>,
              )}
          <div className="flex items-center gap-2 text-sm">
            <Checkbox
              id={`${id}-already-filed`}
              checked={form.filed}
              onCheckedChange={(v) => set("filed", v === true)}
            />
            <Label htmlFor={`${id}-already-filed`}>
              {t("office.sgk_notices.already_filed")}
            </Label>
          </div>
          {form.filed
            ? field(
                "filed",
                t("office.sgk_notices.filed_at"),
                <DatePicker
                  id={`${id}-filed`}
                  value={form.filed_at}
                  onChange={(v) => set("filed_at", v)}
                />,
              )
            : null}
          {field(
            "note",
            t("office.sgk_notices.note"),
            <Textarea
              id={`${id}-note`}
              rows={2}
              maxLength={MAX_NOTE}
              value={form.note}
              onChange={(e) => set("note", e.target.value)}
            />,
          )}
          {error ? (
            <p className="text-danger text-sm" role="alert">
              {error}
            </p>
          ) : null}
          <DialogFooter className="gap-2">
            <Button type="button" variant="outline" onClick={onClose}>
              {t("office.sgk_notices.cancel")}
            </Button>
            <Button
              type="submit"
              disabled={save.isPending}
              data-testid="sgk-notice-save"
            >
              {t("office.sgk_notices.save")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
