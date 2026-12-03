// Sorunlar tek yerde toplanır (#1035): her sorun ne olduğunu, belgenin
// etkilenip etkilenmediğini söyler ve tek bir düzeltme önerir. Özet hepsini,
// menü sayısını, ilgili ekran da kendininkini gösterir.
import type {Anahtar, Cevir} from './i18n';
import type {AjanDurumu, DosyaHatasi, HizmetSorunu, Klasor, LucaGirisi, SgkDurumu, SgkGirisi, Yardimci} from './tauri/turler';

export type SorunYeri = 'hizmet' | 'belgeler' | 'luca' | 'sgk';
export type Cozum =
  | {tur: 'hizmet'}
  | {tur: 'yenile'}
  | {tur: 'klasor-cikar'; klasor: Klasor}
  | {tur: 'yoksay'; anahtar: string}
  | {tur: 'luca-penceresi'}
  | {tur: 'luca-kodu'}
  | {tur: 'luca-izni'}
  | {tur: 'luca-ayari'}
  | {tur: 'sgk-ayari'};

export interface Sorun {
  id: string;
  yer: SorunYeri;
  /** `bekler`: kendiliğinden düzelir, sayıya girmez. */
  onem: 'dur' | 'bak' | 'bekler';
  baslik: string;
  neden: string;
  cozum?: Cozum;
  bildir: boolean;
}

interface Girdi {
  ajan?: AjanDurumu;
  hizmet: HizmetSorunu | null;
  yardimci?: Yardimci;
  sgk?: SgkDurumu;
  sgkGirisleri: SgkGirisi[];
  lucaGirisi?: LucaGirisi;
  yoksayilan: Set<string>;
  mukellefAdi: (k: Klasor) => string;
  t: Cevir;
}

/** Luca giriş kodunu bekliyor: resimdeki ya da telefondaki kod. */
export const kodIstiyor = (y?: Yardimci) => ['login_code', 'login_otp'].includes(y?.browser?.waiting ?? '');

const dosyaAnahtari = (k: Klasor, e: DosyaHatasi) => `${k.path}|${e.name}|${e.at}`;

/** Bağlantı hatasının ham metni gösterilmez; dört anlaşılır nedenden biri. */
export function baglantiNedeni(ham: string): Anahtar {
  const s = ham.toLowerCase();
  if (/\b401\b|oturum|unauthori|signed.?out/.test(s)) return 'problems.net_session';
  if (/timeout|deadline|zaman aşımı|zamanında/.test(s)) return 'problems.net_timeout';
  if (/\b5\d\d\b|sunucu hatası/.test(s)) return 'problems.net_server';
  return 'problems.net_offline';
}

export function sorunlariTopla({ajan, hizmet, yardimci, sgk, sgkGirisleri, lucaGirisi, yoksayilan, mukellefAdi, t}: Girdi): Sorun[] {
  const s: Sorun[] = [];
  if (hizmet) {
    s.push({
      id: 'hizmet',
      yer: 'hizmet',
      onem: 'dur',
      baslik: t('problems.service_title'),
      neden: t(hizmet.kind === 'start_failed' ? 'problems.service_start' : 'problems.service_crash', {count: hizmet.count}),
      cozum: {tur: 'hizmet'},
      bildir: true,
    });
    return s;
  }
  if (ajan?.heartbeat_error) {
    s.push({id: 'baglanti', yer: 'hizmet', onem: 'dur', baslik: t('problems.net_title'), neden: t(baglantiNedeni(ajan.heartbeat_error)), cozum: {tur: 'yenile'}, bildir: true});
  }

  // Luca: yalnızca kullanılan bağlantının sorunu gösterilir.
  if (yardimci?.login?.rejected || lucaGirisi?.problem) {
    const anahtar: Anahtar = lucaGirisi?.problem === 'missing' ? 'problems.luca_login_missing' : lucaGirisi?.problem ? 'problems.luca_login_denied' : 'problems.luca_login_rejected';
    s.push({id: 'luca-giris', yer: 'luca', onem: 'bak', baslik: t('problems.luca_login_title'), neden: t(anahtar), cozum: {tur: 'luca-ayari'}, bildir: true});
  } else if (kodIstiyor(yardimci)) {
    s.push({id: 'luca-kodu', yer: 'luca', onem: 'bak', baslik: t('problems.luca_code_title'), neden: t('problems.luca_code'), cozum: {tur: 'luca-kodu'}, bildir: !yardimci?.current?.waiting});
  } else if (yardimci?.enabled && yardimci.login_required) {
    s.push({id: 'luca-oturum', yer: 'luca', onem: 'bak', baslik: t('problems.luca_session_title'), neden: t('problems.luca_session'), cozum: {tur: 'luca-penceresi'}, bildir: !yardimci.current?.waiting});
  }
  if (lucaGirisi?.saved && yardimci?.office?.known && !yardimci.office.consent) {
    s.push({id: 'luca-izin', yer: 'luca', onem: 'bak', baslik: t('problems.luca_consent_title'), neden: t('problems.luca_consent'), cozum: {tur: 'luca-izni'}, bildir: false});
  }
  if (yardimci?.enabled && yardimci.last_error && !yardimci.login_required) {
    s.push({id: 'luca-hata', yer: 'luca', onem: 'bak', baslik: t('problems.luca_error_title'), neden: yardimci.last_error, cozum: {tur: 'luca-penceresi'}, bildir: true});
  }
  const reddedilen = sgkGirisleri.filter((g) => g.rejected || sgk?.logins?.some((l) => l.rejected && l.engagement_uuid === g.engagement_uuid && l.sicil_suffix === g.sicil_suffix));
  if (reddedilen.length) {
    s.push({
      id: 'sgk-giris',
      yer: 'sgk',
      onem: 'bak',
      baslik: t('problems.sgk_title'),
      neden: t('problems.sgk_rejected', {names: reddedilen.map((g) => g.taxpayer_title).filter(Boolean).join(', ')}),
      cozum: {tur: 'sgk-ayari'},
      bildir: true,
    });
  }

  const bekleyen: string[] = [];
  for (const k of ajan?.watches ?? []) {
    const ad = mukellefAdi(k);
    if (k.activity?.folder_error) {
      s.push({id: `klasor-${k.path}`, yer: 'belgeler', onem: 'bak', baslik: t('problems.folder_title', {name: ad}), neden: t('problems.folder_missing', {path: k.path}), cozum: {tur: 'klasor-cikar', klasor: k}, bildir: true});
    }
    for (const e of k.activity?.errors ?? []) {
      const anahtar = dosyaAnahtari(k, e);
      if (yoksayilan.has(anahtar)) continue;
      if (e.retry) bekleyen.push(e.name);
      else s.push({id: anahtar, yer: 'belgeler', onem: 'bak', baslik: t('problems.file_title', {file: e.name}), neden: `${ad}. ${e.message || t('problems.file_unsent')}`, cozum: {tur: 'yoksay', anahtar}, bildir: true});
    }
  }
  if (bekleyen.length) {
    s.push({id: 'bekleyen', yer: 'belgeler', onem: 'bekler', baslik: t('problems.retry_title', {count: bekleyen.length}), neden: t('problems.retry', {files: bekleyen.slice(0, 3).join(', ') + (bekleyen.length > 3 ? '…' : '')}), bildir: false});
  }
  return s;
}

/** Kullanıcının bakması gereken sorun sayısı. */
export const sorunSayisi = (s: Sorun[], ...yerler: SorunYeri[]) => s.filter((x) => x.onem !== 'bekler' && (!yerler.length || yerler.includes(x.yer))).length;
