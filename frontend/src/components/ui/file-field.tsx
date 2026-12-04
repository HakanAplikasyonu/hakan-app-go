"use client";

import { FileText, Upload, X } from "lucide-react";
import * as React from "react";

import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { cn, fileSize } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

/** `accept` listesine (".pdf", "image/*", "text/csv") uyan dosya mı? */
export function matchesAccept(
  file: Pick<File, "name" | "type">,
  accept: string | undefined,
): boolean {
  if (!accept) return true;
  const name = file.name.toLowerCase();
  return accept
    .split(",")
    .map((a) => a.trim().toLowerCase())
    .some((a) =>
      a.startsWith(".")
        ? name.endsWith(a)
        : a.endsWith("/*")
          ? file.type.startsWith(a.slice(0, -1))
          : file.type === a,
    );
}

export type FileFieldProps = {
  /** Dışarıdaki `Label htmlFor` bu kimliğe bağlanır. */
  id: string;
  /** Seçili dosya. Seçilince hemen yüklenen alanlarda `null` verilir. */
  file?: File | null;
  /** Seçilen dosyalar; kaldırılınca boş dizi. */
  onFiles: (files: File[]) => void;
  accept?: string;
  multiple?: boolean;
  disabled?: boolean;
  className?: string;
  "aria-label"?: string;
  "aria-describedby"?: string;
  "data-testid"?: string;
};

/**
 * Dosya alanı; tarayıcının "Dosya Seç / Dosya seçilmedi" kutusu yerine
 * kullanılır. Tıklanır ya da dosya üstüne bırakılır; seçilen dosyanın adı ve
 * boyutu görünür, kaldırılabilir.
 */
export function FileField({
  id,
  file = null,
  onFiles,
  accept,
  multiple = false,
  disabled = false,
  className,
  "aria-label": ariaLabel,
  "aria-describedby": describedBy,
  "data-testid": testId,
}: FileFieldProps) {
  const { t } = useLocale();
  const [dragging, setDragging] = React.useState(false);
  const [wrongType, setWrongType] = React.useState(false);

  const take = (list: FileList | null) => {
    const files = Array.from(list ?? []);
    if (files.length === 0) return;
    const ok = files.filter((f) => matchesAccept(f, accept));
    setWrongType(ok.length === 0);
    if (ok.length > 0) onFiles(multiple ? ok : ok.slice(0, 1));
  };

  return (
    <div className={cn("w-full min-w-0", className)}>
      <div
        data-dragging={dragging || undefined}
        data-disabled={disabled || undefined}
        className="border-border bg-background has-[input:focus-visible]:ring-ring data-dragging:border-primary data-dragging:bg-muted/40 flex min-h-11 items-center rounded-md border border-dashed transition-colors has-[input:focus-visible]:ring-2 data-disabled:opacity-50"
        onDragOver={(e) => {
          e.preventDefault();
          if (!disabled) setDragging(true);
        }}
        onDragLeave={() => setDragging(false)}
        onDrop={(e) => {
          e.preventDefault();
          setDragging(false);
          if (!disabled) take(e.dataTransfer.files);
        }}
      >
        <Label
          htmlFor={id}
          className={cn(
            "flex min-h-11 min-w-0 flex-1 cursor-pointer items-center gap-2 px-3 py-2 text-sm leading-normal font-normal",
            disabled && "cursor-not-allowed",
          )}
        >
          {file ? (
            <>
              <FileText
                className="text-muted-foreground size-4 shrink-0"
                aria-hidden
              />
              <span className="min-w-0 truncate" data-testid="file-field-name">
                {file.name}
              </span>
              <span className="text-muted-foreground shrink-0 text-xs tabular-nums">
                {fileSize(file.size)}
              </span>
            </>
          ) : (
            <>
              <Upload
                className="text-muted-foreground size-4 shrink-0"
                aria-hidden
              />
              <span className="text-muted-foreground">
                {t(multiple ? "form.pick_files" : "form.pick_file")}
              </span>
            </>
          )}
        </Label>
        <input
          id={id}
          type="file"
          className="sr-only"
          accept={accept}
          multiple={multiple}
          disabled={disabled}
          aria-label={ariaLabel}
          aria-describedby={describedBy}
          data-testid={testId}
          onChange={(e) => {
            take(e.target.files);
            // Aynı dosya yeniden seçilebilsin.
            e.target.value = "";
          }}
        />
        {file ? (
          <Button
            type="button"
            size="icon-sm"
            variant="ghost"
            className="me-1.5 shrink-0"
            disabled={disabled}
            aria-label={t("form.remove_file", { name: file.name })}
            onClick={() => onFiles([])}
          >
            <X />
          </Button>
        ) : null}
      </div>
      {wrongType ? (
        <p role="alert" className="text-destructive mt-1 text-xs">
          {t("form.wrong_file_type")}
        </p>
      ) : null}
    </div>
  );
}
