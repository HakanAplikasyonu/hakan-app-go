"use client";

import { Unlink } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { ConfirmDialog } from "@/components/dialogs/confirm-dialog";
import { Button } from "@/components/ui/button";
import { isApiError } from "@/lib/api";
import { useLocale } from "@/providers/locale-provider";

type RemoveMutation = {
  isPending: boolean;
  mutate: (
    uuid: string,
    opts: { onSuccess: () => void; onError: (err: unknown) => void },
  ) => void;
};

/**
 * "Bağlantıyı kaldır": onaydan sonra bağlantı kaldırılır. Çekilmiş kayıtlar
 * (fatura, banka hareketi) kalır; description bunu ofise söyler.
 */
export function RemoveConnectionButton({
  uuid,
  name,
  description,
  remove,
}: {
  uuid: string;
  name: string;
  description: string;
  remove: RemoveMutation;
}) {
  const { t } = useLocale();
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button
        variant="ghost"
        size="sm"
        className="text-danger ml-auto"
        onClick={() => setOpen(true)}
      >
        <Unlink aria-hidden className="size-4" />
        {t("sources.remove.action")}
      </Button>
      <ConfirmDialog
        open={open}
        title={t("sources.remove.title", { name })}
        description={description}
        confirmLabel={t("sources.remove.confirm")}
        variant="destructive"
        isPending={remove.isPending}
        onCancel={() => setOpen(false)}
        onConfirm={() =>
          remove.mutate(uuid, {
            onSuccess: () => {
              setOpen(false);
              toast.success(t("sources.remove.done"));
            },
            onError: (err) =>
              toast.error(
                isApiError(err) ? err.message : t("sources.remove.failed"),
              ),
          })
        }
      />
    </>
  );
}
