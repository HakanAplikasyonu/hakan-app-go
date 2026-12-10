"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Car } from "lucide-react";
import { useId } from "react";
import { toast } from "sonner";

import { SelectField } from "@/components/ui/select-field";
import { Label } from "@/components/ui/label";
import { Permission } from "@/config/permissions";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { useLocale } from "@/providers/locale-provider";
import { usePermission } from "@/providers/permission-provider";

import { passengerCarText, plateChoice } from "../lib/invoice-passenger-car";
import {
  officeInvoiceKeys,
  officeInvoiceService,
  type InvoicePassengerCarState,
} from "../services/office-invoices.service";

/**
 * Binek otomobil KKEG'si (#1167): akaryakıt / araç gideri faturasının
 * plakası faturadan okunur; okunamazsa mükellefin tek binek aracı varsa
 * gider o araca sayılır (uyarıyla), birden çok binek araçta "plaka
 * seçilmeli". Müşavir plakayı burada seçer ya da "binek değil" der; fiş
 * kesilmiş ve dokunulmamışsa yeni ayrımla yeniden kurulur.
 */
export function InvoicePassengerCar({
  engagement,
  invoice,
}: {
  engagement: string;
  invoice: string;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { can } = usePermission();
  const qc = useQueryClient();
  const id = useId();
  const key = officeInvoiceKeys.passengerCar(slug, engagement, invoice);
  const query = useQuery({
    queryKey: key,
    queryFn: () => officeInvoiceService.passengerCar(slug, engagement, invoice),
  });
  const save = useMutation({
    mutationFn: (plate: string | null) =>
      officeInvoiceService.setPassengerCar(slug, engagement, invoice, plate),
    onSuccess: (next: InvoicePassengerCarState) => {
      qc.setQueryData(key, next);
      void qc.invalidateQueries({
        queryKey: [
          "tenant",
          slug.toLowerCase(),
          "engagements",
          engagement.toLowerCase(),
        ],
      });
      const rebuild = next.rebuild;
      if (rebuild && rebuild.outcome === "skipped")
        toast.warning(t("office.passenger_car.saved_draft_kept"));
      else toast.success(t("office.passenger_car.saved"));
    },
    onError: (err) =>
      toast.error(err.message || t("office.passenger_car.error")),
  });

  const car = query.data?.passenger_car;
  if (!car || car.status === "none") return null;
  const writable = can(Permission.TenantJournalsWrite);
  const text = passengerCarText(car, t("office.passenger_car.with_vat"));
  const tone =
    car.status === "choose_plate"
      ? "border-warning/50 bg-warning/5"
      : "border-line";

  return (
    <section
      aria-labelledby={`${id}-title`}
      data-testid="invoice-passenger-car"
      data-status={car.status}
      className={`space-y-2 rounded-lg border p-3 text-sm ${tone}`}
    >
      <h3 id={`${id}-title`} className="flex items-center gap-2 font-semibold">
        <Car className="size-4" aria-hidden />
        {t("office.passenger_car.title")}
      </h3>
      <p className={car.warning ? "text-warning-foreground" : "text-text-2"}>
        {t(`office.passenger_car.status.${car.status}`, text)}
      </p>
      {car.split && car.kkeg_accounts.length > 0 ? (
        <p className="text-text-2 text-xs">
          {t("office.passenger_car.accounts", {
            accounts: car.kkeg_accounts.join(", "),
          })}
        </p>
      ) : null}
      {writable && car.candidates.length > 0 ? (
        <div className="flex flex-wrap items-end gap-2">
          <div className="space-y-1">
            <Label htmlFor={`${id}-plate`}>
              {t("office.passenger_car.plate")}
            </Label>
            <SelectField
              id={`${id}-plate`}
              value={plateChoice(car)}
              disabled={save.isPending}
              onValueChange={(v) => save.mutate(v || null)}
              data-testid="invoice-passenger-car-plate"
              options={[
                { value: "", label: t("office.passenger_car.auto") },
                ...car.candidates.map((p) => ({ value: p, label: p })),
                {
                  value: "-",
                  label: t("office.passenger_car.not_passenger_car"),
                },
              ]}
            />
          </div>
        </div>
      ) : null}
    </section>
  );
}
