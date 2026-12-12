"use client";

import { ArrowDown, ArrowUp } from "lucide-react";
import { useState } from "react";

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
import { Table, TableBody, TableCell, TableRow } from "@/components/ui/table";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import {
  columnCount,
  movePage,
  setCell,
  trAmount,
  trDate,
} from "../lib/bank-photo";
import type { BankStatementPhotoReview as Review } from "../services/bank-posting.service";
import { formatIban } from "./iban";

/**
 * Fotoğraf / taranmış ekstrenin kontrol penceresi (#1167). Okunan sayfalar
 * tablo olarak gösterilir; bakiyenin tutmadığı satır işaretlenir. Müşavir
 * yanlış okunan hücreyi düzeltir ya da sayfaların sırasını değiştirir,
 * "Yeniden denetle" ile bakiyeler yeniden hesaplanır. Bakiyeler tutmadan
 * kaydedilemez: yanlış bir ekstre sessizce aktarılmaz.
 */
export function BankStatementPhotoReview({
  review: first,
  busy,
  onRecheck,
  onConfirm,
  onCancel,
}: {
  review: Review;
  busy: boolean;
  /** Düzeltilen sayfaları denetler (fotoğraflar yeniden okunmaz). */
  onRecheck: (pages: string[][][]) => Promise<Review | null>;
  /** Bakiyeleri tutan sayfalar: olağan ekstre yüklemesine gider. */
  onConfirm: (pages: string[][][]) => void;
  onCancel: () => void;
}) {
  const { t } = useLocale();
  const [review, setReview] = useState(first);
  const [pages, setPages] = useState<string[][][]>(first.pages);
  const [dirty, setDirty] = useState(false);
  const [checking, setChecking] = useState(false);
  const issue = review.issue;

  const edit = (next: string[][][]) => {
    setPages(next);
    setDirty(true);
  };

  const recheck = async () => {
    setChecking(true);
    try {
      const r = await onRecheck(pages);
      if (r) {
        setReview(r);
        setDirty(false);
      }
    } finally {
      setChecking(false);
    }
  };

  const canSave = review.balanced && !dirty && !busy && !checking;

  return (
    <Dialog open onOpenChange={(o) => (o ? null : onCancel())}>
      <DialogContent
        className="max-h-[90vh] max-w-5xl overflow-y-auto"
        data-testid="bank-photo-review"
      >
        <DialogHeader>
          <DialogTitle>{t("office.bank.photo.title")}</DialogTitle>
          <DialogDescription>
            {t("office.bank.photo.description", { pages: pages.length })}
          </DialogDescription>
        </DialogHeader>

        <dl className="grid gap-x-6 gap-y-1 text-sm sm:grid-cols-2">
          <div className="flex gap-2">
            <dt className="text-text-2">{t("office.bank.photo.lines")}</dt>
            <dd data-testid="bank-photo-lines">{review.lines}</dd>
          </div>
          <div className="flex gap-2">
            <dt className="text-text-2">{t("office.bank.photo.period")}</dt>
            <dd>
              {review.from ? trDate(review.from) : "—"} –{" "}
              {review.to ? trDate(review.to) : "—"}
            </dd>
          </div>
          <div className="flex gap-2">
            <dt className="text-text-2">{t("office.bank.photo.total_in")}</dt>
            <dd className="tabular-nums">{trAmount(review.total_in)}</dd>
          </div>
          <div className="flex gap-2">
            <dt className="text-text-2">{t("office.bank.photo.total_out")}</dt>
            <dd className="tabular-nums">{trAmount(review.total_out)}</dd>
          </div>
          <div className="flex gap-2">
            <dt className="text-text-2">{t("office.bank.photo.opening")}</dt>
            <dd className="tabular-nums">
              {review.opening_balance ? trAmount(review.opening_balance) : "—"}
            </dd>
          </div>
          <div className="flex gap-2">
            <dt className="text-text-2">{t("office.bank.photo.closing")}</dt>
            <dd className="tabular-nums">
              {review.closing_balance ? trAmount(review.closing_balance) : "—"}
            </dd>
          </div>
          <div className="flex gap-2 sm:col-span-2">
            <dt className="text-text-2">{t("office.bank.photo.account")}</dt>
            <dd>
              {review.iban
                ? formatIban(review.iban)
                : t("office.bank.photo.account_unknown")}
            </dd>
          </div>
        </dl>

        <div
          role="status"
          data-testid="bank-photo-status"
          className={cn(
            "rounded-md px-3 py-2 text-sm",
            dirty
              ? "bg-warn-tint"
              : review.balanced
                ? "bg-ok-tint text-ok"
                : "bg-danger-tint text-danger",
          )}
        >
          {dirty
            ? t("office.bank.photo.dirty")
            : review.balanced
              ? t("office.bank.photo.balanced")
              : issue?.code === "NO_BALANCE"
                ? t("office.bank.photo.no_balance")
                : issue?.code === "CLOSING_MISMATCH"
                  ? t("office.bank.photo.closing_break", {
                      page: issue.page,
                      row: issue.row,
                      expected: trAmount(issue.expected ?? ""),
                      actual: trAmount(issue.actual ?? ""),
                    })
                  : t("office.bank.photo.running_break", {
                      page: issue?.page ?? 0,
                      row: issue?.row ?? 0,
                      date: trDate(issue?.date ?? ""),
                      amount: trAmount(issue?.amount ?? ""),
                      expected: trAmount(issue?.expected ?? ""),
                      actual: trAmount(issue?.actual ?? ""),
                    })}
        </div>

        {(review.row_errors ?? []).length > 0 ? (
          <ul className="text-warn list-disc ps-5 text-sm">
            {(review.row_errors ?? []).map((e) => (
              <li key={`${e.page}-${e.row}`}>
                {t("office.bank.photo.row_error", {
                  page: e.page,
                  row: e.row,
                  reason: e.reason,
                })}
              </li>
            ))}
          </ul>
        ) : null}

        {pages.map((page, p) => {
          const cols = columnCount(page);
          return (
            <section
              key={p}
              className="grid gap-2"
              data-testid={`bank-photo-page-${p + 1}`}
            >
              <div className="flex items-center gap-2">
                <h3 className="text-sm font-medium">
                  {t("office.bank.photo.page", { page: p + 1 })}
                </h3>
                {pages.length > 1 ? (
                  <>
                    <Button
                      variant="ghost"
                      size="sm"
                      disabled={p === 0 || busy}
                      aria-label={t("office.bank.photo.move_up", {
                        page: p + 1,
                      })}
                      onClick={() => edit(movePage(pages, p, -1))}
                    >
                      <ArrowUp className="size-4" aria-hidden />
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      disabled={p === pages.length - 1 || busy}
                      aria-label={t("office.bank.photo.move_down", {
                        page: p + 1,
                      })}
                      onClick={() => edit(movePage(pages, p, 1))}
                    >
                      <ArrowDown className="size-4" aria-hidden />
                    </Button>
                  </>
                ) : null}
              </div>
              <Table className="text-xs">
                <TableBody>
                  {page.map((row, r) => {
                    const broken =
                      !dirty &&
                      issue !== undefined &&
                      issue !== null &&
                      issue.page === p + 1 &&
                      issue.row === r + 1;
                    return (
                      <TableRow
                        key={r}
                        className={cn(broken && "bg-danger-tint")}
                        data-broken={broken ? "true" : undefined}
                      >
                        <TableCell className="text-text-2 pe-2 text-end tabular-nums">
                          {r + 1}
                        </TableCell>
                        {Array.from({ length: cols }, (_, c) => (
                          <TableCell key={c} className="p-0.5">
                            <Input
                              className="h-7 min-w-20 px-1 text-xs"
                              value={row[c] ?? ""}
                              disabled={busy}
                              aria-label={t("office.bank.photo.cell", {
                                page: p + 1,
                                row: r + 1,
                                col: c + 1,
                              })}
                              onChange={(e) =>
                                edit(setCell(pages, p, r, c, e.target.value))
                              }
                            />
                          </TableCell>
                        ))}
                      </TableRow>
                    );
                  })}
                </TableBody>
              </Table>
            </section>
          );
        })}

        <DialogFooter>
          <Button variant="outline" onClick={onCancel}>
            {t("common.cancel")}
          </Button>
          <Button
            variant="outline"
            disabled={!dirty || busy || checking}
            onClick={() => void recheck()}
          >
            {t("office.bank.photo.recheck")}
          </Button>
          <Button
            disabled={!canSave}
            onClick={() => onConfirm(pages)}
            data-testid="bank-photo-save"
          >
            {t("office.bank.photo.save", { count: review.lines })}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
