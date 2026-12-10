"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Trash2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { isApiError } from "@/lib/api";
import { useLocale } from "@/providers/locale-provider";

import {
  receiptKeys,
  receiptsService,
  type Vehicle,
} from "../services/receipts.service";

/**
 * Mükellefin araçları (#780): plaka denetimi bu listeye bakar; binek
 * otomobil işaretli plakanın akaryakıt ve araç giderinin %30'u KKEG
 * hesabına ayrılır.
 */
export function VehiclesDialog({
  open,
  onOpenChange,
  engagement,
  canEdit,
}: {
  open: boolean;
  onOpenChange: (v: boolean) => void;
  engagement: string;
  canEdit: boolean;
}) {
  const { t } = useLocale();
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{t("office.expenses.vehicles")}</DialogTitle>
          <DialogDescription>
            {t("office.expenses.vehicles_hint")}
          </DialogDescription>
        </DialogHeader>
        {open ? (
          <VehiclesSection engagement={engagement} canEdit={canEdit} />
        ) : null}
      </DialogContent>
    </Dialog>
  );
}

/**
 * The vehicle list and the add form, embeddable (#1167, Mükellef
 * ayarları); the dialog above wraps it.
 */
export function VehiclesSection({
  engagement,
  canEdit,
}: {
  engagement: string;
  canEdit: boolean;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const qc = useQueryClient();
  const key = receiptKeys.vehicles(slug, engagement);
  const list = useQuery({
    queryKey: key,
    queryFn: () => receiptsService.vehicles(slug, engagement),
  });
  const [plate, setPlate] = useState("");
  const [description, setDescription] = useState("");
  const [passengerCar, setPassengerCar] = useState(false);
  const fail = (e: unknown) =>
    toast.error(isApiError(e) ? e.message : t("office.receipts.save_failed"));
  const changed = () => void qc.invalidateQueries({ queryKey: key });

  const add = useMutation({
    mutationFn: () =>
      receiptsService.addVehicle(slug, engagement, {
        plate: plate.trim(),
        description: description.trim(),
        passenger_car: passengerCar,
      }),
    onSuccess: () => {
      toast.success(t("office.expenses.vehicle_saved"));
      setPlate("");
      setDescription("");
      setPassengerCar(false);
      changed();
    },
    onError: fail,
  });
  const mark = useMutation({
    mutationFn: (v: { uuid: string; on: boolean }) =>
      receiptsService.setPassengerCar(slug, engagement, v.uuid, v.on),
    onSuccess: changed,
    onError: fail,
  });
  const remove = useMutation({
    mutationFn: (v: Vehicle) =>
      receiptsService.deleteVehicle(slug, engagement, v.uuid),
    onSuccess: () => {
      toast.success(t("office.expenses.vehicle_deleted"));
      changed();
    },
    onError: fail,
  });
  const items = list.data?.items ?? [];

  return (
    <div className="space-y-4" data-testid="vehicles-section">
      {items.length === 0 ? (
        <p className="text-text-2 text-sm">
          {list.isLoading
            ? t("office.expenses.vehicles_loading")
            : t("office.expenses.vehicles_empty")}
        </p>
      ) : (
        <ul className="divide-line divide-y rounded-lg border">
          {items.map((v) => (
            <li
              key={v.uuid}
              className="flex flex-wrap items-center gap-2 px-3 py-2 text-sm"
            >
              <span className="min-w-0 flex-1">
                <span className="font-mono font-medium">{v.plate}</span>
                {v.description ? (
                  <span className="text-text-2 ms-2 text-xs">
                    {v.description}
                  </span>
                ) : null}
              </span>
              <Label className="flex items-center gap-2 text-xs leading-normal font-normal">
                <Checkbox
                  checked={v.passenger_car}
                  disabled={!canEdit || mark.isPending}
                  aria-label={t("office.expenses.vehicle_passenger_car_of", {
                    plate: v.plate,
                  })}
                  onCheckedChange={(on) =>
                    mark.mutate({ uuid: v.uuid, on: on === true })
                  }
                />
                {t("office.expenses.vehicle_passenger_car")}
              </Label>
              {canEdit ? (
                <Button
                  size="sm"
                  variant="ghost"
                  className="max-md:min-h-11"
                  aria-label={t("office.expenses.vehicle_delete", {
                    plate: v.plate,
                  })}
                  disabled={remove.isPending}
                  onClick={() => remove.mutate(v)}
                >
                  <Trash2 className="size-4" aria-hidden />
                </Button>
              ) : null}
            </li>
          ))}
        </ul>
      )}
      {canEdit ? (
        <form
          className="grid gap-3 sm:grid-cols-2"
          onSubmit={(e) => {
            e.preventDefault();
            add.mutate();
          }}
        >
          <Label className="flex flex-col gap-1 text-xs leading-normal font-normal">
            <span className="text-text-2">
              {t("office.expenses.vehicle_plate")}
            </span>
            <Input
              required
              className="font-mono"
              value={plate}
              onChange={(e) => setPlate(e.target.value.toUpperCase())}
            />
          </Label>
          <Label className="flex flex-col gap-1 text-xs leading-normal font-normal">
            <span className="text-text-2">
              {t("office.expenses.vehicle_description")}
            </span>
            <Input
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
          </Label>
          <Label className="flex items-center gap-2 text-sm leading-normal font-normal">
            <Checkbox
              checked={passengerCar}
              onCheckedChange={(on) => setPassengerCar(on === true)}
            />
            {t("office.expenses.vehicle_passenger_car")}
          </Label>
          <div className="flex justify-end">
            <Button type="submit" disabled={add.isPending}>
              {t("office.expenses.vehicle_add")}
            </Button>
          </div>
        </form>
      ) : null}
    </div>
  );
}
