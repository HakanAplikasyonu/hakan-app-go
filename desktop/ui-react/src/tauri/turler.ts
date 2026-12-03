// Kabuğun ve Go yardımcısının döndürdüğü biçimler. Adlar Rust ve Go'daki
// JSON alanlarıyla aynıdır; burada değiştirilmez.

export interface AjanDurumu {
  base_url?: string;
  signed_in: boolean;
  running: boolean;
  organization?: {uuid: string; slug: string; name: string} | null;
  agent_name?: string;
  last_heartbeat?: string;
  watches?: unknown[] | null;
}

export interface KabukAyarlari {
  autostart: boolean;
  paused: boolean;
}

export type GuncellemeHali =
  | 'idle'
  | 'checking'
  | 'up_to_date'
  | 'available'
  | 'downloading'
  | 'installing'
  | 'error'
  | 'disabled';

export interface Guncelleme {
  enabled: boolean;
  disabled_reason: string | null;
  current: string;
  channel: 'stable' | 'beta';
  state: GuncellemeHali;
  available: string | null;
  notes: string | null;
  checked_at: string | null;
  error: string | null;
  night_install?: boolean;
}

export interface Indirme {
  downloaded: number;
  total: number | null;
}

export interface OfisPaneli {
  web_url?: string | null;
  open: boolean;
  download_dir: string | null;
}

export interface LucaGirisi {
  saved: boolean;
  customer?: string;
  user?: string;
}

export interface EkranHaritasi {
  version?: string;
  source?: string;
  placeholder?: boolean;
  note?: string;
}

export interface Yardimci {
  enabled: boolean;
  always_on?: boolean;
  office?: {
    known?: boolean;
    consent?: {given_at?: string; given_by_name?: string} | null;
  };
  map?: EkranHaritasi;
}

export interface SgkGirisi {
  engagement_uuid: string;
  taxpayer_title?: string;
  sicil_suffix: string;
  label?: string;
  rejected?: boolean;
}

export interface SgkDurumu {
  map?: EkranHaritasi;
  logins?: SgkGirisi[];
  note?: string;
  last_error?: string;
  current?: {taxpayer?: string; message?: string} | null;
  recent?: {taxpayer?: string; outcome: string; reason?: string; at?: string}[];
}

export interface SgkKaydi {
  engagementUuid: string;
  taxpayerTitle: string;
  sicilSuffix: string;
  label: string;
  user: string;
  systemPassword: string;
  workplacePassword: string;
  authorized: boolean;
}

export interface HizmetSorunu {
  kind: string;
  count: number;
  detail?: string;
}

export interface HizmetBilgisi {
  version?: string;
  os?: string;
  arch?: string;
  pid?: number;
}

export interface HizmetDurumu {
  alive: boolean;
  ready?: HizmetBilgisi | null;
  problem?: HizmetSorunu | null;
}

export interface FaturaOzeti {
  id?: string;
  profile?: string;
  type?: string;
  supplier?: string;
  customer?: string;
  payable?: string;
  currency?: string;
}

export interface Mukellef {
  uuid: string;
  taxpayer_title?: string;
}

/** Kabuktan gelen olaylar ve taşıdıkları veri. */
export interface Olaylar {
  'shell://paused': boolean;
  'updater://status': Guncelleme;
  'updater://progress': Indirme;
  'sidecar://health': HizmetSorunu | null;
  'sidecar://event': {event: string; data: unknown};
  'tauri://drag-drop': {paths?: string[]};
}
