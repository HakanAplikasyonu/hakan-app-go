"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useEffect } from "react";

import { ErrorState } from "@/components/common/error-state";
import { Skeleton } from "@/components/ui/skeleton";
import { DOC_TASK_PARAM, DOC_TASKS_ANCHOR, routes } from "@/config/routes";
import { useTenant } from "@/features/tenant/providers/tenant-provider";
import { cn } from "@/lib/utils";
import { useLocale } from "@/providers/locale-provider";

import { useEngagementMatrix } from "../hooks/use-office-data";
import {
  usePendingDocTasks,
  type PendingDocTask,
} from "../hooks/use-pending-doc-tasks";
import { useOfficePeriod } from "../period";
import { BankAccountsSection } from "./bank-accounts-section";
import { DocRequestForm, DocTaskChannels } from "./doc-request-channels";
import { DocTaskSubmission } from "./doc-task-submission";
import { EngagementMissingDocuments } from "./document-collection";
import { ENGAGEMENT_MONTHS } from "./engagement-layout";
import {
  EngagementMonthCards,
  EngagementOtherSections,
} from "./engagement-month-cards";
import { EngagementNextStrip } from "./engagement-next-strip";
import { ImportantDocumentsSection } from "./important-documents-section";
import { LedgerTypeCard } from "./ledger-type";
import { TaxpayerContactSection } from "./taxpayer-contact-section";
import { TaxpayerPhonesSection } from "./taxpayer-phones-section";
import { TaxpayerInvitationsSection } from "./taxpayer-invitations-section";

type DocTask = PendingDocTask;

/**
 * `/t/{slug}/engagements/{uuid}` (arayüz 6/9, #329; tuval OfisMukellefler;
 * #1167 UX): başlık, sekmeler ve dönem çipleri düzende. Özet'te sırasıyla:
 * "Sıradaki iş" ve ayın durumu (tek şerit), dönemin dört kartı (Fatura, Z
 * raporu, Masraf, Banka) ve "Excel indir (elle yükleme)", dönemin eksik
 * belgeleri ve açık belge istekleri, diğer bölümler, en altta mükellef
 * bilgileri (defter türü, iletişim, banka hesapları, önemli belgeler,
 * uygulama daveti).
 */
export function EngagementOverviewPage({ engagement }: { engagement: string }) {
  const { t, locale } = useLocale();
  const { slug } = useTenant();
  const { focus } = useOfficePeriod();
  // Başlık, sekmeler ve dönem şeridi düzende (#468); aynı sorgu önbellekten.
  const matrix = useEngagementMatrix(engagement, ENGAGEMENT_MONTHS);
  const row = matrix.data?.items.find((r) => r.engagement_uuid === engagement);
  // Matris yeniden eskiye gelir; şerit soldan sağa eskiden yeniye.
  const cells = [...(row?.cells ?? [])].sort((a, b) =>
    a.period.localeCompare(b.period),
  );
  const cell = cells.find((c) => c.period === focus) ?? cells.at(-1);
  const period = cell?.period ?? focus;

  // Seçili dönemin bekleyen istekleri: açık olanlar ve mükellefin gönderip
  // kontrol bekleyenleri. "Sıradaki iş" kartı da aynı ikisini sayar (#563).
  // Kartla aynı ay (focus): seçili ay şeritte yoksa liste başka ayı
  // gösterip kartla çelişmesin; açılan istek de listede bulunsun.
  const tasks = usePendingDocTasks(engagement, focus);
  // `?istek=<uuid>`: Sıradaki iş ya da belge toplamadan gelinen istek
  // vurgulanır ve görünür olur.
  const params = useSearchParams();
  const selectedTask = params.get(DOC_TASK_PARAM);
  const taskRows = tasks.data;
  // Liste kimlikleri değişince bir kez kaydırılır (select her çizimde yeni
  // dizi verir).
  const taskIds = taskRows?.map((x) => x.uuid).join(",");
  useEffect(() => {
    if (!selectedTask || !taskIds) return;
    document
      .getElementById(`istek-${selectedTask}`)
      ?.scrollIntoView({ behavior: "smooth", block: "center" });
  }, [selectedTask, taskIds]);
  const selectedMissing =
    !!selectedTask &&
    !!taskRows &&
    !taskRows.some((x) => x.uuid === selectedTask);

  if (matrix.isLoading) {
    return (
      <div className="space-y-4">
        <Skeleton className="h-16 w-80" />
        <Skeleton className="h-40 w-full" />
      </div>
    );
  }
  // Yükleme hatası ve "mükellef bulunamadı" düzenin başlığında söylenir
  // (aynı sorgu, #710); burada ikinci kez yazılmaz.
  if (matrix.isError || !row) return null;

  const taskTitle = (x: DocTask) =>
    x.kind === "undocumented_payment" || x.kind === "uninvoiced_collection"
      ? t(`office.engagement.task_${x.kind}`)
      : x.title || t("office.engagement.task_generic");
  // "Mesajı kopyala": mükellefin açık istekleri (gönderilmiş olanlar değil).
  const copyRequests = (tasks.data ?? [])
    .filter((x) => x.status === "open")
    .map((x) => ({ title: taskTitle(x), due_at: x.due_at }));

  return (
    <div className="space-y-5">
      {/* Sıradaki iş ve ayın durumu: Özet'te sayıların tek yeri. */}
      <EngagementNextStrip
        engagement={engagement}
        row={row}
        cell={cell}
        period={period}
        overdueRequests={
          tasks.data
            ? tasks.data.filter((x) => x.status === "open" && x.overdue).length
            : null
        }
      />

      {/* Dönemin dört ana işi ve "Excel indir (elle yükleme)" (demo
          geri bildirimi). */}
      <EngagementMonthCards
        engagement={engagement}
        period={period}
        cell={cell}
      />

      {/* Ay başı belge toplama (#780): dönemin eksik belgeleri. */}
      <EngagementMissingDocuments engagement={engagement} cell={cell} />

      <div>
        <section
          id={DOC_TASKS_ANCHOR}
          tabIndex={-1}
          aria-labelledby="tasks-title"
          className="bg-surface border-line scroll-mt-20 rounded-xl border p-4 outline-none md:p-5"
        >
          <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
            <h2 id="tasks-title" className="font-display text-base font-bold">
              {t("office.engagement.tasks_title")}
            </h2>
            {/* Belge iste: kanal, son tarih ve hatırlatma seçilir. */}
            <DocRequestForm engagement={engagement} period={focus} />
          </div>
          {selectedMissing ? (
            <p
              className="text-text-2 mb-3 text-sm"
              data-testid="doc-task-not-open"
            >
              {t("office.engagement.task_not_open")}
            </p>
          ) : null}
          {tasks.isLoading ? (
            <Skeleton className="h-24 w-full" />
          ) : tasks.isError ? (
            <ErrorState
              title={t("office.engagement.tasks_error")}
              onRetry={() => void tasks.refetch()}
              retryLabel={t("common.retry")}
            />
          ) : (tasks.data ?? []).length === 0 ? (
            // Boş durum kısa (#1167 UX): resimsiz, tek paragraf.
            <div className="text-sm">
              <p className="font-medium">
                {t("office.engagement.tasks_empty")}
              </p>
              <p className="text-text-2 mt-0.5">
                {t("office.engagement.tasks_empty_hint")}{" "}
                <Link
                  href={routes.tenant.engagementWarnings(slug, engagement)}
                  className="text-brand-text font-semibold underline-offset-2 hover:underline max-md:inline-flex max-md:min-h-11 max-md:items-center"
                >
                  {t("office.engagement.tasks_empty_action")}
                </Link>
              </p>
            </div>
          ) : (
            <ul className="divide-line divide-y">
              {tasks.data!.map((x) => (
                <li
                  key={x.uuid}
                  id={`istek-${x.uuid}`}
                  data-testid="doc-task-row"
                  data-selected={x.uuid === selectedTask ? "true" : undefined}
                  aria-current={x.uuid === selectedTask ? "true" : undefined}
                  className={cn(
                    "flex scroll-mt-24 items-center gap-3 py-2.5",
                    x.uuid === selectedTask &&
                      "bg-brand-tint ring-brand -mx-2 rounded-md px-2 ring-2",
                  )}
                >
                  <span
                    className={cn(
                      "rounded-md px-2 py-0.5 text-xs font-semibold whitespace-nowrap",
                      x.status === "submitted"
                        ? "bg-brand-tint text-brand-text"
                        : x.overdue
                          ? "bg-danger-tint text-danger"
                          : "bg-warn-tint text-warn",
                    )}
                  >
                    {x.status === "submitted"
                      ? t("office.engagement.task_submitted")
                      : x.overdue
                        ? t("office.engagement.task_overdue")
                        : t("office.engagement.task_waiting")}
                  </span>
                  <span className="min-w-0 flex-1 space-y-1 text-sm">
                    <span className="block truncate">{taskTitle(x)}</span>
                    {/* Kanal durumu, hatırlatma ve "Hatırlat". */}
                    <DocTaskChannels
                      engagement={engagement}
                      task={x}
                      copyRequests={copyRequests}
                    />
                    {/* Gelen belge burada açılır ve istek tamamlanır (#571). */}
                    {x.status === "submitted" ? (
                      <DocTaskSubmission
                        engagement={engagement}
                        task={x.uuid}
                      />
                    ) : null}
                  </span>
                  {x.due_at ? (
                    <time
                      dateTime={x.due_at}
                      className="text-text-3 text-xs whitespace-nowrap"
                    >
                      {new Date(x.due_at).toLocaleDateString(
                        locale === "tr" ? "tr-TR" : "en-GB",
                      )}
                    </time>
                  ) : null}
                </li>
              ))}
            </ul>
          )}
        </section>
      </div>

      <EngagementOtherSections engagement={engagement} />

      {/* Mükellef ayarı: defter türü (#780). */}
      <LedgerTypeCard engagement={engagement} />

      {/* İletişim bilgileri (#780): telefon, e-posta, yetkili kişi; yazma
          yetkisi olan düzenler. */}
      <TaxpayerContactSection engagement={engagement} />

      {/* Telefon numaraları (#1145): birden çok numara, birincil, WhatsApp. */}
      <TaxpayerPhonesSection engagement={engagement} />

      {/* Mükellefin banka hesapları (#780): ekle, düzenle, pasife al. */}
      <BankAccountsSection engagement={engagement} />

      {/* Önemli belgeler (#780 B): ofis ayarından kapatılabilir. */}
      <ImportantDocumentsSection engagement={engagement} />

      {/* Mükellef uygulaması daveti: davet linki kopyala / WhatsApp ile
          paylaş; e-posta gitmezse açık uyarı (Oğuz'un geri bildirimi). */}
      <TaxpayerInvitationsSection engagement={engagement} />
    </div>
  );
}
