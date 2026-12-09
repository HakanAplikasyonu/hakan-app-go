import type {
  ApiDataWarningPage,
  WarningDecisionAction,
} from "../services/warnings.service";

export type PendingDecision = {
  uuid: string;
  action: WarningDecisionAction;
  note: string;
  /** Kararı veren (oturumdaki kullanıcı); bilinmiyorsa null. */
  by: string | null;
  at: string;
};

/**
 * Sunucu yanıtı gelmeden kararı gösterilen uyarının işareti: açık uyarı
 * listesinde durur ama panel onu kapanmış sayar ("Bu uyarı kapandı.").
 */
export const PENDING = "__decided" as const;

/** Uyarı az önce bu oturumda karara bağlandı mı (sunucu yanıtı bekleniyor)? */
export function isPendingDecision(w: object | null | undefined): boolean {
  return !!w && (w as Record<string, unknown>)[PENDING] === true;
}

const STATUS: Record<WarningDecisionAction, "acknowledged" | "resolved"> = {
  acknowledge: "acknowledged",
  resolve: "resolved",
};

/**
 * Karar sunucuya giderken satır hemen kararı gösterir (düğmeler kalkar):
 * listedeki açık uyarının durumu, gerekçesi ve kararı veren yazılır. Liste
 * yenilenince sunucunun yanıtı geçer; uyarı listede yoksa sayfa aynen döner.
 */
export function decideInPage(
  page: ApiDataWarningPage,
  d: PendingDecision,
): ApiDataWarningPage {
  let changed = false;
  const items = page.items.map((w) => {
    if (w.uuid !== d.uuid || w.status !== "open") return w;
    changed = true;
    return {
      ...w,
      status: STATUS[d.action],
      resolution_note: d.note,
      resolved_at: d.at,
      resolved_by_name: d.by ?? w.resolved_by_name,
      [PENDING]: true,
    };
  });
  return changed ? { ...page, items } : page;
}
