// Tauri'ye tek kapı (#1032). Bileşenler `invoke` ve `listen` çağırmaz.
import {invoke} from '@tauri-apps/api/core';
import {listen} from '@tauri-apps/api/event';
import type {
  AjanDurumu,
  AktarimKlasoru,
  FaturaOzeti,
  Guncelleme,
  HizmetDurumu,
  Bicim,
  Hiz,
  KabukAyarlari,
  KaynakAyari,
  KaynakDenemesi,
  KaynakOnizleme,
  Klasor,
  KodSorusu,
  LucaGirisi,
  Mukellef,
  Ofis,
  OfisPaneli,
  Olaylar,
  PencereYeri,
  RehberDurumu,
  RehberListesi,
  AdimOlayi,
  SgkDurumu,
  SgkGirisi,
  SgkKaydi,
  TanitmaOnizleme,
  TanitmaOzeti,
  Yardimci,
} from './turler';

const yardimci = <T>(method: string, params: Record<string, unknown> = {}) =>
  invoke<T>('sidecar_call', {method, params});

export const kabuk = {
  ayarlar: () => invoke<KabukAyarlari>('shell_settings'),
  otomatikBaslat: (enabled: boolean) => invoke<boolean>('set_autostart_enabled', {enabled}),
  izlemeyiDuraklat: (paused: boolean) => invoke<boolean>('set_watch_paused', {paused}),

  guncelleme: () => invoke<Guncelleme>('update_status'),
  guncellemeDenetle: () => invoke<Guncelleme>('update_check'),
  guncellemeKur: () => invoke<void>('update_install'),
  guncellemeKanali: (channel: string) => invoke<Guncelleme>('update_set_channel', {channel}),
  geceKurulumu: (enabled: boolean) => invoke<Guncelleme>('update_set_night_install', {enabled}),

  klasorSec: () => invoke<string | null>('pick_folder'),
  bildir: (title: string, body: string) => invoke<void>('notify', {title, body}),

  ofisAc: () => invoke<OfisPaneli>('office_open'),
  ofisYenile: () => invoke<OfisPaneli>('office_reload'),
  ofisPaneli: () => invoke<OfisPaneli>('office_status'),
  indirmeKlasoruSec: () => invoke<OfisPaneli>('office_pick_download_dir'),
  indirmeKlasoruSil: () => invoke<OfisPaneli>('office_clear_download_dir'),

  lucaGirisi: () => invoke<LucaGirisi>('luca_login_status'),
  lucaGirisiKaydet: (customer: string, user: string, password: string) =>
    invoke<LucaGirisi>('luca_login_save', {customer, user, password}),
  lucaGirisiSil: () => invoke<LucaGirisi>('luca_login_delete'),

  sgkGirisleri: () => invoke<SgkGirisi[]>('sgk_logins_list'),
  sgkGirisiKaydet: (k: SgkKaydi) => invoke<SgkGirisi[]>('sgk_login_save', {...k}),
  sgkGirisiSil: (engagementUuid: string, sicilSuffix: string) =>
    invoke<SgkGirisi[]>('sgk_login_delete', {engagementUuid, sicilSuffix}),

  hizmet: () => invoke<HizmetDurumu>('sidecar_status'),
  hizmetiYenidenBaslat: () => invoke<void>('sidecar_restart'),

  ajan: () => yardimci<AjanDurumu>('agent.status'),
  mukellefler: () => yardimci<{items?: Mukellef[]}>('agent.engagements'),
  cikis: () => yardimci<AjanDurumu>('auth.logout'),
  yokla: () => yardimci<unknown>('ping', {echo: 'merhaba'}),
  faturaIncele: (path: string) => yardimci<FaturaOzeti>('ubl.inspect', {path}),
  sunucuyuDene: (base_url: string) => yardimci<unknown>('api.health', {base_url}),
  giris: (p: {base_url: string; email: string; password: string; totp_code: string}) => yardimci<{organizations?: Ofis[]}>('auth.login', p),
  ofisler: () => yardimci<{organizations?: Ofis[]}>('agent.organizations'),
  ofisKullan: (slug: string, agent_name: string) => yardimci<AjanDurumu>('agent.use_organization', {slug, agent_name}),

  klasorEkle: (k: {path: string; engagement_uuid: string; label: string; taxpayer_title: string}) => yardimci<Klasor>('watch.add', k),
  klasorCikar: (path: string) => yardimci<AjanDurumu>('watch.remove', {path}),
  belgeGonder: (p: {paths: string[]; engagement_uuid: string; period: string; doc_type: string}) => yardimci<{files?: string[]}>('upload.drop', p),
  aktarimKlasoruEkle: (k: AktarimKlasoru) => yardimci<AktarimKlasoru>('transfer.add_target', {...k}),
  aktarimKlasoruCikar: (engagement_uuid: string, driver: string) => yardimci<AjanDurumu>('transfer.remove_target', {engagement_uuid, driver}),
  kaynakDene: (config: KaynakAyari) => yardimci<KaynakDenemesi>('source.test', {config}),
  kaynakOnizle: (config: KaynakAyari, from: string, to: string) => yardimci<KaynakOnizleme>('source.preview', {config, from, to}),

  lucaAc: () => yardimci<Yardimci>('helper.start'),
  lucaKapat: () => yardimci<Yardimci>('helper.stop'),
  lucaPenceresi: () => yardimci<Yardimci>('helper.reopen_luca'),
  lucaGoster: (on: boolean, remember: boolean) => yardimci<Yardimci>('helper.show_luca', {on, remember}),
  /** Giriş kodunu bu arayüz sorar; Luca gizli çalışabilir. */
  codeInApp: () => yardimci<Yardimci>('helper.code_in_app'),
  lucaKodu: () => yardimci<KodSorusu>('helper.login_code'),
  lucaKoduYenile: () => yardimci<KodSorusu>('helper.login_code_new'),
  lucaKoduYaz: (id: string, code: string) => yardimci<{result: 'accepted' | 'wrong'; next?: KodSorusu}>('helper.login_code_answer', {id, code}),
  lucaCikis: () => yardimci<Yardimci>('helper.logout_luca'),
  lucaOfis: () => yardimci<Yardimci>('helper.office'),
  ofisIzniVer: () => yardimci<Yardimci>('helper.consent'),
  goreviIptalEt: () => yardimci<Yardimci>('helper.cancel_task'),
  tanitmaBaslat: (site: 'luca' | 'sgk') => yardimci<Yardimci>('helper.discovery_start', {site}),
  tanitmaBitir: () => yardimci<Yardimci>('helper.discovery_stop'),
  tanitmaOnizle: (step: string) => yardimci<TanitmaOnizleme>('helper.discovery_preview', {step}),
  tanitmaKaydet: (step: string, token: string) => yardimci<Yardimci>('helper.discovery_capture', {step, token}),
  tanitmaOzeti: () => yardimci<TanitmaOzeti>('helper.discovery_summary'),
  tanitmaGonder: () => yardimci<{uuid: string; status: Yardimci}>('helper.discovery_send'),
  tanitmaDosyaya: (site: 'luca' | 'sgk') => invoke<string | null>('luca_screens_save', {site}),
  lucaYardimcisi: () => yardimci<Yardimci>('helper.status'),
  aktariciBilgisayar: (on: boolean) => yardimci<Yardimci>('helper.set_always_on', {on}),
  ofisIzniniGeriAl: () => yardimci<Yardimci>('helper.withdraw_consent'),

  rehberListesi: (lang: string) => yardimci<RehberListesi>('guide.list', {lang}),
  rehberDurumu: () => yardimci<{status: RehberDurumu; steps: AdimOlayi[]}>('guide.status'),
  rehberBaslat: (p: {screen: string; mode: Bicim; speed: Hiz; lang: string; window: PencereYeri | null}) => yardimci<RehberDurumu>('guide.start', p),
  rehberDuraklat: (on: boolean) => yardimci<RehberDurumu>('guide.pause', {on}),
  rehberSonraki: () => yardimci<RehberDurumu>('guide.next'),
  rehberDurdur: () => yardimci<RehberDurumu>('guide.stop'),
  rehberHizi: (speed: Hiz) => yardimci<RehberDurumu>('guide.speed', {speed}),
  rehberOnayi: (yes: boolean) => yardimci<RehberDurumu>('guide.approve', {yes}),
  rehberKapat: () => yardimci<RehberDurumu>('guide.close'),
  /** Uygulamayı ekranın soluna alır; dönen yer tarayıcınındır. */
  rehberDuzeni: (on: boolean) => invoke<PencereYeri | null>('guide_layout', {on}),
  adimlar: () => yardimci<{items: AdimOlayi[]; paused: boolean}>('helper.steps'),

  sgkYardimcisi: () => yardimci<SgkDurumu>('helper.sgk_status'),
};

/** Kabuk olayını dinler; dönen işlev dinlemeyi bırakır. */
export function dinle<K extends keyof Olaylar>(ad: K, is: (veri: Olaylar[K]) => void): () => void {
  let birakildi = false;
  let birak: (() => void) | undefined;
  void listen<Olaylar[K]>(ad, (e) => is(e.payload)).then((f) => {
    if (birakildi) f();
    else birak = f;
  });
  return () => {
    birakildi = true;
    birak?.();
  };
}
