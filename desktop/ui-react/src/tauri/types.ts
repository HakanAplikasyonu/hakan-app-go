// Kabuğun ve Go yardımcısının döndürdüğü biçimler. Adlar Rust ve Go'daki
// JSON alanlarıyla aynıdır; burada değiştirilmez.

/** Yardımcının metninin kodu ve değerleri (desktop/sidecar/notes). */
export interface Note {
  code: string;
  args?: Record<string, string>;
}

export interface AgentStatus {
  base_url?: string;
  signed_in: boolean;
  running: boolean;
  organization?: {uuid: string; slug: string; name: string} | null;
  agent_name?: string;
  last_heartbeat?: string;
  heartbeat_error?: string;
  heartbeat_code?: 'session' | 'timeout' | 'server' | 'offline';
  watches?: WatchedFolder[] | null;
  transfer_targets?: TransferFolder[] | null;
  transfer?: {recent?: FolderTransfer[] | null; last_error?: string; last_error_note?: Note} | null;
}

export interface FileError {
  name: string;
  message?: string;
  message_note?: Note;
  /** Kendiliğinden yeniden denenir. */
  retry?: boolean;
  at: string;
}

export interface WatchedFolder {
  path: string;
  engagement_uuid: string;
  label?: string;
  taxpayer_title?: string;
  activity?: {
    uploaded?: number;
    last_upload_at?: string;
    folder_error?: string;
    folder_error_note?: Note;
    errors?: FileError[] | null;
  } | null;
}

export type Program = 'luca' | 'zirve';

export interface TransferFolder {
  path: string;
  engagement_uuid: string;
  driver: Program;
  taxpayer_title?: string;
}

export interface FolderTransfer {
  engagement_uuid: string;
  taxpayer_title?: string;
  driver: Program;
  period?: string;
  outcome: string;
  folder?: string;
  files?: string[];
  reason?: string;
  reason_note?: Note;
  at: string;
}

export interface Office {
  uuid: string;
  slug: string;
  name: string;
  status: string;
}

export interface UploadResult {
  name: string;
  engagement_uuid: string;
  outcome: string;
  reason?: string;
  reason_note?: Note;
}

export interface SourceConfig {
  kind: string;
  host: string;
  database: string;
  user: string;
  password: string;
  port?: number;
  firm_no?: string;
  period_no?: string;
}

export interface SourceTest {
  ok: boolean;
  tables?: string[];
  missing?: string[] | null;
  invoice_query_error?: string;
}

export interface SourcePreview {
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

export interface ShellSettings {
  autostart: boolean;
  paused: boolean;
}

export type Access = 'granted' | 'denied' | 'not_asked' | 'off' | 'unknown';

export interface PermissionStates {
  notifications: Access;
  autostart: Access;
  /** Sistemde klasör erişimi ayarının sayfası var (macOS). */
  folder_page: boolean;
}

/** Luca ara katmanına bağlanan program. */
export interface GatewayClient {
  id: string;
  name: string;
  fingerprint: string;
  approved: boolean;
  created_at: string;
}

export type UpdateState =
  | 'idle'
  | 'checking'
  | 'up_to_date'
  | 'available'
  | 'downloading'
  | 'installing'
  | 'error'
  | 'disabled';

export interface UpdateStatus {
  enabled: boolean;
  current: string;
  channel: 'stable' | 'beta';
  state: UpdateState;
  available: string | null;
  notes: string | null;
  checked_at: string | null;
  error_code?: string | null;
  night_install?: boolean;
}

export interface DownloadProgress {
  downloaded: number;
  total: number | null;
}

export interface OfficePanel {
  web_url?: string | null;
  open: boolean;
  download_dir: string | null;
}

export interface LucaLogin {
  saved: boolean;
  customer?: string;
  user?: string;
  problem?: string;
}

export interface ScreenMap {
  version?: string;
  source?: string;
  placeholder?: boolean;
  note?: string;
}

/** Luca'da şu an çalışan görev. */
export interface Task {
  task_uuid: string;
  kind: string;
  title?: string;
  taxpayer?: string;
  position?: number;
  total?: number;
  step?: number;
  steps?: number;
  message?: string;
  message_note?: Note;
  waiting?: string;
}

export interface FinishedTask {
  task_uuid: string;
  kind: string;
  taxpayer?: string;
  outcome: string;
  reason?: string;
  reason_note?: Note;
  at: string;
}

export interface TeachStep {
  key: string;
  title: string;
  title_note?: Note;
  hint?: string;
  hint_note?: Note;
  captured: boolean;
  warning?: string;
  warning_note?: Note;
}

export interface HelperStatus {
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
  map?: ScreenMap;
  current?: Task | null;
  recent?: FinishedTask[] | null;
  note?: string;
  last_error?: string;
  last_error_note?: Note;
  login_required?: boolean;
  discovery?: {active: boolean; site?: 'luca' | 'sgk'; message?: string; message_note?: Note; steps?: TeachStep[]; sent_uuid?: string} | null;
  discovery_notice?: string;
  discovery_notice_note?: Note;
}

/** Luca'nın giriş kodu sorusu; `id` gösterilen resme bağlıdır. */
export interface CodeChallenge {
  kind: 'picture' | 'otp';
  id: string;
  image?: string;
}

export interface TeachPreview {
  token: string;
  step: string;
  step_title: string;
  step_title_note?: Note;
  screen_title?: string;
  heading?: string;
  url_path?: string;
  menu_path?: string[];
  recapture?: boolean;
  duplicate_of?: string;
  warning?: string;
  warning_note?: Note;
}

export interface TeachSummary {
  screens: number;
  bytes?: number;
  preview: string;
  preview_cut?: boolean;
}

export interface SgkLogin {
  engagement_uuid: string;
  taxpayer_title?: string;
  sicil_suffix: string;
  label?: string;
  rejected?: boolean;
}

export interface SgkStatus {
  map?: ScreenMap;
  logins?: SgkLogin[];
  note?: string;
  last_error?: string;
  last_error_note?: Note;
  current?: {taxpayer?: string; message?: string; message_note?: Note} | null;
  recent?: {taxpayer?: string; outcome: string; reason?: string; reason_note?: Note; at?: string}[];
}

export interface SgkEntry {
  engagementUuid: string;
  taxpayerTitle: string;
  sicilSuffix: string;
  label: string;
  user: string;
  systemPassword: string;
  workplacePassword: string;
  authorized: boolean;
}

export interface ServiceProblem {
  kind: string;
  count: number;
  detail?: string;
}

export interface ServiceInfo {
  version?: string;
  os?: string;
  arch?: string;
  pid?: number;
}

export interface ServiceStatus {
  alive: boolean;
  ready?: ServiceInfo | null;
  problem?: ServiceProblem | null;
}

export interface InvoiceSummary {
  id?: string;
  profile?: string;
  type?: string;
  supplier?: string;
  customer?: string;
  payable?: string;
  currency?: string;
}

export interface Taxpayer {
  uuid: string;
  taxpayer_title?: string;
}

// "Neler yapabiliyorum?" (#1036): desktop/sidecar/guide ve helper/show.go.
export type GuideMode = 'demo' | 'check' | 'real';
export type Speed = 'normal' | 'slow';

export interface GuideStep {
  key: string;
  title: string;
  explain: string;
}

export interface GuideScreen {
  id: string;
  title: string;
  explain: string;
  /** Ekran gerçek Luca'dan tanındı. */
  known: boolean;
}

export interface GuideDemo {
  id: string;
  title: string;
  explain: string;
  seconds: number;
  /** Doğru sonuç durmaktır: hiçbir şey yazılmaz (yanlış firma). */
  must_stop: boolean;
}

export interface GuideList {
  screens: GuideScreen[];
  /** Örnek Luca kartları; yalnız bu bilgisayardaki örnek Luca'da çalışır. */
  demos: GuideDemo[];
}

export interface StepEvent {
  seq: number;
  key: string;
  title: string;
  title_note?: Note;
  explain?: string;
  state: 'started' | 'waiting' | 'paused' | 'done' | 'stopped' | 'skipped';
  expect?: string;
  expect_note?: Note;
  saw?: string;
  saw_note?: Note;
  target?: string;
  place?: number;
  at: string;
}

export interface GuideItem {
  field: string;
  kind: string;
  title: string;
  state: 'done' | 'stopped' | 'skipped';
  reason?: string;
  count: number;
}

export interface GuideStatus {
  active: boolean;
  mode?: GuideMode;
  scenario?: string;
  must_stop?: boolean;
  title?: string;
  screen?: string;
  speed: Speed;
  paused: boolean;
  plan: GuideStep[];
  waiting?: 'task' | 'approval' | '';
  review?: {task_uuid: string; kind: string; taxpayer: string; period?: string; files: number; entries: number; documents: number; accounts: number; writes: boolean};
  result?: {outcome: 'ok' | 'stopped' | 'cancelled' | 'closed'; message?: string; written?: '' | 'uploaded' | 'cut'; items: GuideItem[]; at: string};
  window_open: boolean;
}

export interface WindowPlace {
  x: number;
  y: number;
  width: number;
  height: number;
}

/** Kabuktan gelen olaylar ve taşıdıkları veri. */
export interface ShellEvents {
  'shell://paused': boolean;
  'shell://navigate': string;
  'office://new-documents': {count?: number};
  'office://download': {name?: string; folder?: string; ok?: boolean};
  'sidecar://exit': unknown;
  'updater://status': UpdateStatus;
  'updater://progress': DownloadProgress;
  'sidecar://health': ServiceProblem | null;
  'sidecar://event': {event: string; data: unknown};
  'tauri://focus': unknown;
  'tauri://drag-drop': {paths?: string[]};
}
