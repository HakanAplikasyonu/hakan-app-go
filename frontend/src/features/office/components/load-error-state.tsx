"use client";

import { RotateCcw } from "lucide-react";

import { EmptyState } from "@/components/common/empty-state";
import { Button } from "@/components/ui/button";
import { useLocale } from "@/providers/locale-provider";

import { loadErrorText } from "../lib/action-errors";

/**
 * Yüklenemeyen ekranın durumu: neden, ne yapılacağı ve "Tekrar dene"
 * (#1167). Boş "Yüklenemedi" yerine.
 */
export function LoadErrorState({
  error,
  onRetry,
  testId,
}: {
  error: unknown;
  onRetry: () => void;
  testId?: string;
}) {
  const { t } = useLocale();
  return (
    <div data-testid={testId} role="alert">
      <EmptyState
        title={t("office.api.load_error")}
        description={loadErrorText(t, error)}
        action={
          <Button
            type="button"
            variant="outline"
            onClick={onRetry}
            data-testid={testId ? `${testId}-retry` : undefined}
          >
            <RotateCcw className="size-4" aria-hidden />
            {t("office.invoice_stack.retry")}
          </Button>
        }
      />
    </div>
  );
}
