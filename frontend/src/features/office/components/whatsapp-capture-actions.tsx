"use client";

import { MoreHorizontal, RotateCcw } from "lucide-react";
import { useId, useState } from "react";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Label } from "@/components/ui/label";
import { SelectField } from "@/components/ui/select-field";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { isApiError } from "@/lib/api";
import { useLocale } from "@/providers/locale-provider";
import { appToast } from "@/providers/toast-provider";

import { useEngagementDirectory } from "../hooks/use-engagement-directory";
import { useWhatsAppCaptureActions } from "../hooks/use-whatsapp";
import { captureErrorKey } from "../lib/whatsapp";
import type { WhatsAppCapture } from "../services/whatsapp.service";

/**
 * İşlenemeyen ya da bekleyen WhatsApp kaydının eylemleri (#780): "Yeniden
 * dene" satırda; "Başka mükellefe taşı" ve "İşlendi" menüde. Hiçbiri dosyayı
 * silmez.
 */
export function WhatsAppCaptureActions({
  capture,
}: {
  capture: WhatsAppCapture;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const { retry, handled } = useWhatsAppCaptureActions(slug);
  const [moving, setMoving] = useState(false);

  const onRetry = () =>
    retry.mutate(capture, {
      onSuccess: (c) =>
        c.status === "failed"
          ? appToast.error(
              t("office.whatsapp.retry_again_failed", {
                reason: t(captureErrorKey(c.error_key)),
              }),
            )
          : appToast.success(t("office.whatsapp.retry_done")),
      onError: (e) =>
        appToast.error(
          isApiError(e) ? e.message : t("office.whatsapp.retry_error"),
        ),
    });
  const onHandled = () =>
    handled.mutate(capture, {
      onSuccess: () => appToast.success(t("office.whatsapp.handled_done")),
      onError: (e) =>
        appToast.error(
          isApiError(e) ? e.message : t("office.whatsapp.handled_error"),
        ),
    });

  const canHandle = capture.needs_attention;
  if (!capture.can_retry && !capture.can_move && !canHandle) return null;
  return (
    <>
      {capture.can_retry ? (
        <Button
          size="sm"
          variant="outline"
          disabled={retry.isPending}
          onClick={onRetry}
        >
          <RotateCcw className="size-4" aria-hidden />
          {t("office.whatsapp.retry")}
        </Button>
      ) : null}
      {capture.can_move || canHandle ? (
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button
              size="sm"
              variant="ghost"
              aria-label={t("office.whatsapp.more_actions")}
            >
              <MoreHorizontal className="size-4" aria-hidden />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            {capture.can_move ? (
              <DropdownMenuItem onSelect={() => setMoving(true)}>
                {t("office.whatsapp.move")}
              </DropdownMenuItem>
            ) : null}
            {canHandle ? (
              <DropdownMenuItem
                disabled={handled.isPending}
                onSelect={onHandled}
              >
                {t("office.whatsapp.handled")}
              </DropdownMenuItem>
            ) : null}
          </DropdownMenuContent>
        </DropdownMenu>
      ) : null}
      {moving ? (
        <MoveDialog capture={capture} onClose={() => setMoving(false)} />
      ) : null}
    </>
  );
}

function MoveDialog({
  capture,
  onClose,
}: {
  capture: WhatsAppCapture;
  onClose: () => void;
}) {
  const { t } = useLocale();
  const { slug } = useTenant();
  const id = useId();
  const { move } = useWhatsAppCaptureActions(slug);
  const directory = useEngagementDirectory();
  const [target, setTarget] = useState("");
  const options = directory.list
    .filter((x) => x.engagementUuid !== capture.taxpayer.engagement_uuid)
    .map((x) => ({ value: x.engagementUuid, label: x.title }));

  const onMove = () =>
    move.mutate(
      { capture, engagement: target },
      {
        onSuccess: (c) => {
          appToast.success(
            t("office.whatsapp.move_done", { taxpayer: c.taxpayer.title }),
          );
          onClose();
        },
        onError: (e) =>
          appToast.error(
            isApiError(e) && e.code === "CAPTURE_EXISTS_THERE"
              ? t("office.whatsapp.move_exists")
              : isApiError(e)
                ? e.message
                : t("office.whatsapp.move_error"),
          ),
      },
    );

  return (
    <Dialog open onOpenChange={(o) => (o ? null : onClose())}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("office.whatsapp.move_title")}</DialogTitle>
          <DialogDescription>
            {t("office.whatsapp.move_description", {
              file: capture.file_name,
              taxpayer: capture.taxpayer.title,
            })}
          </DialogDescription>
        </DialogHeader>
        <div className="space-y-1.5">
          <Label htmlFor={id}>{t("office.whatsapp.move_pick")}</Label>
          <SelectField
            id={id}
            value={target}
            onValueChange={setTarget}
            options={options}
            placeholder={t("office.whatsapp.move_choose")}
          />
        </div>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            {t("common.cancel")}
          </Button>
          <Button disabled={!target || move.isPending} onClick={onMove}>
            {t("office.whatsapp.move_confirm")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
