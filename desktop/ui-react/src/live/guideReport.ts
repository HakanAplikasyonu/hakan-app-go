// "Raporu kopyala" (#1036): biten gösterinin panoya giden metni. Rapor yalnız
// yapıyı taşır: gösterinin adı, biçimi, zamanı, sonucu ve düğme düğme adım
// adları ile sonuçları. Ekrandan okunan hiçbir yazı (firma adı, vergi no,
// tutar, hesap adı, adımda "görülen", hata iletisi) rapora girmez.
// Denetim: tests/ui-react/guide-report.test.mjs (bu işlev) ve Go'da
// TestScenariosFollowPlan / TestReportFieldsHaveNoScreenData (adım adları).
import type {Translate} from '../i18n';
import type {GuideStatus} from '../tauri/types';

export function guideReport(status: GuideStatus, t: Translate, time: (iso: string) => string): string {
  const {result, mode} = status;
  if (!result || !mode) return '';
  // Yanlış firma gösterisinde doğru sonuç durmaktır.
  const ok = mode === 'demo' && status.must_stop ? ('ok_demo_stop' as const) : (`ok_${mode}` as const);
  return [
    `HAKAN, ${status.title || t(`guide.mode_${mode}`)}`,
    `${t(`guide.mode_${mode}`)}: ${t(`guide.mode_${mode}_short`)}`,
    `${time(result.at)}, ${t(result.outcome === 'ok' ? `guide.${ok}` : `guide.end_${result.outcome}`)}`,
    '',
    ...result.items.map((o) => `${t(`guide.item_${o.state}`)}: ${o.title}`),
  ].join('\n');
}
