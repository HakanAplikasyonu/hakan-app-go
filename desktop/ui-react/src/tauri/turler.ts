// Kabuğun ve Go yardımcısının döndürdüğü biçimler. Adlar Rust ve Go'daki
// JSON alanlarıyla aynıdır; burada değiştirilmez.

export interface AjanDurumu {
  base_url?: string;
  signed_in: boolean;
  running: boolean;
  organization?: {uuid: string; slug: string; name: string} | null;
  agent_name?: string;
  last_heartbeat?: string;
  heartbeat_error?: string;
  watches?: Klasor[] | null;
  transfer_targets?: AktarimKlasoru[] | null;
  transfer?: {recent?: KlasorAktarimi[] | null; last_error?: string} | null;
}

export interface DosyaHatasi {
  name: string;
  message?: string;
  /** Kendiliğinden yeniden denenir. */
  retry?: boolean;
  at: string;
}

export interface Klasor {
  path: string;
  engagement_uuid: string;
  label?: string;
  taxpayer_title?: string;
  activity?: {
    uploaded?: number;
    last_upload_at?: string;
    folder_error?: string;
    errors?: DosyaHatasi[] | null;
  } | null;
}

export type Program = 'luca' | 'zirve';

export interface AktarimKlasoru {
  path: string;
  engagement_uuid: string;
  driver: Program;
  taxpayer_title?: string;
}

export interface KlasorAktarimi {
  engagement_uuid: string;
  taxpayer_title?: string;
  driver: Program;
  period?: string;
  outcome: string;
  folder?: string;
  files?: string[];
  reason?: string;
  at: string;
}

export interface Ofis {
  uuid: string;
  slug: string;
  name: string;
  status: string;
}

export interface YuklemeSonucu {
  name: string;
  engagement_uuid: string;
  outcome: string;
  reason?: string;
}

export interface KaynakAyari {
  kind: string;
  host: string;
  database: string;
  user: string;
  password: string;
  port?: number;
  firm_no?: string;
  period_no?: string;
}

export interface KaynakDenemesi {
  ok: boolean;
  tables?: string[];
  missing?: string[] | null;
  invoice_query_error?: string;
}

export interface KaynakOnizleme {
  total: number;
  truncated?: boolean;
  by_direction?: Record<string, number>;
  warning_counts?: Record<string, number> | null;
  sample?: {
    doc_no?: string;
    internal_no?: string;
    date?: string;
    direction?: string;
    cancelled?: boolean;
    counterparty_title?: string;
    totals?: {net?: string; amount?: string};
  }[];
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
  problem?: string;
}

export interface EkranHaritasi {
  version?: string;
  source?: string;
  placeholder?: boolean;
  note?: string;
}

/** Luca'da şu an çalışan görev. */
export interface Gorev {
  task_uuid: string;
  kind: string;
  title?: string;
  taxpayer?: string;
  position?: number;
  total?: number;
  step?: number;
  steps?: number;
  message?: string;
  waiting?: string;
}

export interface BitenGorev {
  task_uuid: string;
  kind: string;
  taxpayer?: string;
  outcome: string;
  reason?: string;
  at: string;
}

export interface TanitmaAdimi {
  key: string;
  title: string;
  hint?: string;
  captured: boolean;
  warning?: string;
}

export interface Yardimci {
  enabled: boolean;
  always_on?: boolean;
  login?: {saved?: boolean; rejected?: boolean};
  browser?: {open?: boolean; waiting?: string; signed_in?: boolean; signing_in?: boolean; hidden?: boolean};
  /** Tercih: Luca çalışırken penceresi görünsün. */
  show_luca?: boolean;
  office?: {
    known?: boolean;
    consent?: {given_at?: string; given_by_name?: string} | null;
    runner?: {name?: string; last_seen_at?: string; online?: boolean} | null;
  };
  map?: EkranHaritasi;
  current?: Gorev | null;
  recent?: BitenGorev[] | null;
  note?: string;
  last_error?: string;
  login_required?: boolean;
  discovery?: {active: boolean; site?: 'luca' | 'sgk'; message?: string; steps?: TanitmaAdimi[]; sent_uuid?: string} | null;
  discovery_notice?: string;
}

/** Luca'nın giriş kodu sorusu; `id` gösterilen resme bağlıdır. */
export interface KodSorusu {
  kind: 'picture' | 'otp';
  id: string;
  image?: string;
}

export interface TanitmaOnizleme {
  token: string;
  step: string;
  step_title: string;
  screen_title?: string;
  heading?: string;
  url_path?: string;
  menu_path?: string[];
  recapture?: boolean;
  duplicate_of?: string;
  warning?: string;
}

export interface TanitmaOzeti {
  screens: number;
  bytes?: number;
  preview: string;
  preview_cut?: boolean;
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

// "Neler yapabiliyorum?" (#1036): desktop/sidecar/tur ve helper/show.go.
export type Bicim = 'kontrol' | 'gercek';
export type Hiz = 'normal' | 'yavas';

export interface RehberAdimi {
  key: string;
  title: string;
  explain: string;
}

export interface RehberEkrani {
  id: string;
  title: string;
  explain: string;
  /** Ekran gerçek Luca'dan tanındı. */
  known: boolean;
}

export interface RehberListesi {
  screens: RehberEkrani[];
}

export interface AdimOlayi {
  seq: number;
  key: string;
  title: string;
  explain?: string;
  state: 'started' | 'waiting' | 'paused' | 'done' | 'stopped' | 'skipped';
  expect?: string;
  saw?: string;
  target?: string;
  place?: number;
  at: string;
}

export interface RehberOgesi {
  field: string;
  kind: string;
  title: string;
  state: 'done' | 'stopped' | 'skipped';
  reason?: string;
  count: number;
}

export interface RehberDurumu {
  active: boolean;
  mode?: Bicim;
  title?: string;
  screen?: string;
  speed: Hiz;
  paused: boolean;
  plan: RehberAdimi[];
  waiting?: 'task' | 'approval' | '';
  review?: {task_uuid: string; kind: string; taxpayer: string; period?: string; files: number; entries: number; documents: number; accounts: number; writes: boolean};
  result?: {outcome: 'ok' | 'stopped' | 'cancelled' | 'closed'; message?: string; written?: '' | 'uploaded' | 'cut'; items: RehberOgesi[]; at: string};
  window_open: boolean;
}

export interface PencereYeri {
  x: number;
  y: number;
  width: number;
  height: number;
}

/** Kabuktan gelen olaylar ve taşıdıkları veri. */
export interface Olaylar {
  'shell://paused': boolean;
  'shell://navigate': string;
  'office://new-documents': {count?: number};
  'office://download': {name?: string; folder?: string; ok?: boolean};
  'sidecar://exit': unknown;
  'updater://status': Guncelleme;
  'updater://progress': Indirme;
  'sidecar://health': HizmetSorunu | null;
  'sidecar://event': {event: string; data: unknown};
  'tauri://drag-drop': {paths?: string[]};
}
