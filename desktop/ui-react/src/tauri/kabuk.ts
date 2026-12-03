// Tauri'ye tek kapı (#1032). Bileşenler `invoke` ve `listen` çağırmaz.
import {invoke} from '@tauri-apps/api/core';
import {listen} from '@tauri-apps/api/event';
import type {
  AjanDurumu,
  FaturaOzeti,
  Guncelleme,
  HizmetDurumu,
  KabukAyarlari,
  LucaGirisi,
  Mukellef,
  OfisPaneli,
  Olaylar,
  SgkDurumu,
  SgkGirisi,
  SgkKaydi,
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
  lucaYardimcisi: () => yardimci<Yardimci>('helper.status'),
  aktariciBilgisayar: (on: boolean) => yardimci<Yardimci>('helper.set_always_on', {on}),
  ofisIzniniGeriAl: () => yardimci<Yardimci>('helper.withdraw_consent'),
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
