"use client";

import { useId, useMemo, useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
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
import {
  NativeSelect,
  NativeSelectOptGroup,
  NativeSelectOption,
} from "@/components/ui/native-select";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";

import { useLucaCompanyMatches } from "../hooks/use-agent-tasks";
import { changedLucaMatches, initialLucaChoices } from "../lib/luca-match";
import type { LucaCompanyMatchItem } from "../services/agent-tasks.service";

/**
 * Toplu Luca firma eşleştirme (sözleşme §10.5): yardımcının Luca firma
 * listesinden okuduğu adlar, mükellef unvanına benzerliğe göre önerilir;
 * müşavir onaylayıp kaydeder. Kayıtlı ad yalnız adayı bulur: yardımcı her
 * aktarımda Luca başlığındaki Vergi No / TC Kimlik No'yu yine doğrular.
 */
export function LucaCompanyMatchDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { query, save } = useLucaCompanyMatches(slug, open);
  const rows = useMemo(() => query.data?.items ?? [], [query.data]);
  const companies = query.data?.companies ?? [];
  const [choices, setChoices] = useState<Record<string, string> | null>(null);
  const [filter, setFilter] = useState("");
  // Veri gelince öneriler bir kez doldurulur; kullanıcı değiştirdikçe korunur.
  const current = choices ?? initialLucaChoices(rows);
  const changes = changedLucaMatches(rows, current);

  const visible = useMemo(() => {
    const q = filter.trim().toLocaleLowerCase("tr");
    return q
      ? rows.filter(
          (r) =>
            r.taxpayer_title.toLocaleLowerCase("tr").includes(q) ||
            r.taxpayer_tax_id.includes(q),
        )
      : rows;
  }, [rows, filter]);

  const submit = () =>
    save.mutate(
      { items: changes },
      {
        onSuccess: () => {
          toast.success(t("office.luca_match.saved", { count: changes.length }));
          setChoices(null);
          onOpenChange(false);
        },
        onError: () => toast.error(t("office.luca_match.save_failed")),
      },
    );

  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        if (o) {
          setChoices(null);
          setFilter("");
        }
        onOpenChange(o);
      }}
    >
      <DialogContent className="max-h-[85svh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{t("office.luca_match.title")}</DialogTitle>
          <DialogDescription>{t("office.luca_match.hint")}</DialogDescription>
        </DialogHeader>
        {!query.isLoading && !companies.length ? (
          <p className="text-muted-foreground text-xs" data-testid="luca-match-no-list">
            {t("office.luca_match.no_list")}
          </p>
        ) : null}
        <Input
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
          placeholder={t("office.luca_helper.search")}
          aria-label={t("office.luca_helper.search")}
        />
        <div className="max-h-[50svh] overflow-y-auto rounded-lg border">
          {query.isLoading ? (
            <p className="text-muted-foreground p-2 text-xs">{t("common.loading")}</p>
          ) : (
            <ul className="divide-y text-sm">
              {visible.map((r) => (
                <MatchRow
                  key={r.engagement_uuid}
                  row={r}
                  companies={companies}
                  value={current[r.engagement_uuid] ?? ""}
                  onChange={(v) =>
                    setChoices({ ...current, [r.engagement_uuid]: v })
                  }
                />
              ))}
            </ul>
          )}
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            {t("office.luca_helper.cancel")}
          </Button>
          <Button
            onClick={submit}
            disabled={!changes.length || save.isPending}
            data-testid="luca-match-save"
          >
            {t("office.luca_match.save", { count: changes.length })}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function MatchRow({
  row,
  companies,
  value,
  onChange,
}: {
  row: LucaCompanyMatchItem;
  companies: string[];
  value: string;
  onChange: (v: string) => void;
}) {
  const { t } = useLocale();
  const id = useId();
  const suggested = new Set(row.suggestions.map((s) => s.label));
  const others = companies.filter((c) => !suggested.has(c));
  // Kayıtlı ad Luca listesinde artık yoksa da seçili görünsün.
  const known = suggested.has(value) || companies.includes(value);
  return (
    <li className="flex flex-col gap-1 p-2 sm:flex-row sm:items-center">
      <Label htmlFor={id} className="flex min-w-0 flex-1 flex-col items-start font-normal">
        <span className="truncate font-medium">{row.taxpayer_title}</span>
        <span className="text-muted-foreground text-xs">
          {row.taxpayer_tax_id}
          {row.luca_company_label ? ` · ${t("office.luca_match.saved_label")}` : ""}
        </span>
      </Label>
      {companies.length ? (
        // eslint-disable-next-line no-restricted-syntax -- her mükellef satırında bütün Luca şirketleri gruplu listelenir (#928)
        <NativeSelect
          id={id}
          size="sm"
          wrapperClassName="w-full sm:w-72"
          value={value}
          onChange={(e) => onChange(e.target.value)}
        >
          <NativeSelectOption value="">{t("office.luca_match.none")}</NativeSelectOption>
          {value && !known ? (
            <NativeSelectOption value={value}>{value}</NativeSelectOption>
          ) : null}
          {row.suggestions.length ? (
            <NativeSelectOptGroup label={t("office.luca_match.suggested")}>
              {row.suggestions.map((s) => (
                <NativeSelectOption key={s.label} value={s.label}>
                  {s.label} (%{Math.round(s.score * 100)})
                </NativeSelectOption>
              ))}
            </NativeSelectOptGroup>
          ) : null}
          <NativeSelectOptGroup label={t("office.luca_match.all")}>
            {others.map((c) => (
              <NativeSelectOption key={c} value={c}>
                {c}
              </NativeSelectOption>
            ))}
          </NativeSelectOptGroup>
        </NativeSelect>
      ) : (
        <Input
          id={id}
          className="h-8 w-full sm:w-72"
          value={value}
          maxLength={200}
          onChange={(e) => onChange(e.target.value)}
          placeholder={t("office.luca_match.free_text")}
        />
      )}
    </li>
  );
}

/**
 * Görev ayrıntısında "Luca'daki hangi firma?" (FIRM_CHOICE_NEEDED): yardımcı
 * firmayı adla tahmin etmez; ofis Luca listesindeki adı seçer ya da yazar.
 * Sonraki aktarımda yardımcı bu adı seçer ve başlıktaki VKN/TCKN'yi doğrular.
 */
export function LucaFirmChoice({
  engagementUuid,
  title,
  canAct,
}: {
  engagementUuid: string;
  title: string;
  canAct: boolean;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { query, save } = useLucaCompanyMatches(slug, true);
  const row = query.data?.items.find((r) => r.engagement_uuid === engagementUuid);
  const companies = query.data?.companies ?? [];
  const [value, setValue] = useState<string | null>(null);
  const listId = useId();
  const current =
    value ?? row?.luca_company_label ?? row?.suggestions[0]?.label ?? "";

  const submit = () =>
    save.mutate(
      { items: [{ engagement_uuid: engagementUuid, luca_company_label: current.trim() }] },
      {
        onSuccess: () => toast.success(t("office.luca_match.choice_saved")),
        onError: () => toast.error(t("office.luca_match.save_failed")),
      },
    );

  return (
    <section className="space-y-2 rounded-lg border p-3" data-testid="luca-firm-choice">
      <h3 className="text-xs font-semibold">{t("office.luca_match.which_firm")}</h3>
      <p className="text-muted-foreground text-xs">
        {t("office.luca_match.which_firm_hint", { title })}
      </p>
      {canAct ? (
        <div className="flex flex-col gap-2 sm:flex-row">
          <Input
            list={listId}
            className="h-8 flex-1"
            value={current}
            maxLength={200}
            onChange={(e) => setValue(e.target.value)}
            placeholder={t("office.luca_match.free_text")}
            aria-label={t("office.luca_match.which_firm")}
          />
          <datalist id={listId}>
            {[...(row?.suggestions.map((s) => s.label) ?? []), ...companies]
              .filter((c, i, all) => all.indexOf(c) === i)
              .map((c) => (
                <option key={c} value={c} />
              ))}
          </datalist>
          <Button
            size="sm"
            disabled={!current.trim() || save.isPending}
            onClick={submit}
            data-testid="luca-firm-choice-save"
          >
            {t("office.luca_match.choice_save")}
          </Button>
        </div>
      ) : null}
    </section>
  );
}
