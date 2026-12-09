// Tauri'ye tek kapı (#1032). Bileşenler `invoke` ve `listen` çağırmaz.
import {invoke} from '@tauri-apps/api/core';
import {listen} from '@tauri-apps/api/event';
import type {
  Access,
  GatewayClient,
  PermissionStates,
  AgentStatus,
  TransferFolder,
  InvoiceSummary,
  UpdateStatus,
  ServiceStatus,
  GuideMode,
  Speed,
  ShellSettings,
  SourceConfig,
  SourceTest,
  SourcePreview,
  WatchedFolder,
  CodeChallenge,
  LucaLogin,
  Taxpayer,
  Office,
  OfficePanel,
  ShellEvents,
  WindowPlace,
  GuideStatus,
  GuideList,
  StepEvent,
  SgkStatus,
  SgkLogin,
  SgkEntry,
  TeachPreview,
  TeachSummary,
  HelperStatus,
} from './types';

const helper = <T>(method: string, params: Record<string, unknown> = {}) =>
  invoke<T>('sidecar_call', {method, params});

export const shell = {
  settings: () => invoke<ShellSettings>('shell_settings'),
  setAutostart: (enabled: boolean) => invoke<boolean>('set_autostart_enabled', {enabled}),
  pauseWatching: (paused: boolean) => invoke<boolean>('set_watch_paused', {paused}),

  permissions: () => invoke<PermissionStates>('permission_states'),
  requestNotifications: () => invoke<Access>('permission_request_notifications'),
  openPermission: (page: 'notifications' | 'autostart' | 'folders') => invoke<void>('permission_open', {page}),
  checkFolders: () => helper<AgentStatus>('watch.check'),
  gatewayClients: () => helper<{clients: GatewayClient[]}>('gateway.status'),
  approveClient: (id: string) => helper<{clients: GatewayClient[]}>('gateway.client_approve', {id}),
  removeClient: (id: string) => helper<{clients: GatewayClient[]}>('gateway.client_remove', {id}),

  update: () => invoke<UpdateStatus>('update_status'),
  checkUpdate: () => invoke<UpdateStatus>('update_check'),
  installUpdate: () => invoke<void>('update_install'),
  setUpdateChannel: (channel: string) => invoke<UpdateStatus>('update_set_channel', {channel}),
  nightInstall: (enabled: boolean) => invoke<UpdateStatus>('update_set_night_install', {enabled}),

  setLanguage: (language: string) => invoke<void>('set_language', {language}),
  pickFolder: () => invoke<string | null>('pick_folder'),
  notify: (title: string, body: string) => invoke<void>('notify', {title, body}),

  openOffice: () => invoke<OfficePanel>('office_open'),
  reloadOffice: () => invoke<OfficePanel>('office_reload'),
  officePanel: () => invoke<OfficePanel>('office_status'),
  pickDownloadFolder: () => invoke<OfficePanel>('office_pick_download_dir'),
  clearDownloadFolder: () => invoke<OfficePanel>('office_clear_download_dir'),

  lucaLogin: () => invoke<LucaLogin>('luca_login_status'),
  saveLucaLogin: (customer: string, user: string, password: string) =>
    invoke<LucaLogin>('luca_login_save', {customer, user, password}),
  deleteLucaLogin: () => invoke<LucaLogin>('luca_login_delete'),

  sgkLogins: () => invoke<SgkLogin[]>('sgk_logins_list'),
  saveSgkLogin: (k: SgkEntry) => invoke<SgkLogin[]>('sgk_login_save', {...k}),
  deleteSgkLogin: (engagementUuid: string, sicilSuffix: string) =>
    invoke<SgkLogin[]>('sgk_login_delete', {engagementUuid, sicilSuffix}),

  service: () => invoke<ServiceStatus>('sidecar_status'),
  restartService: () => invoke<void>('sidecar_restart'),

  agent: () => helper<AgentStatus>('agent.status'),
  taxpayers: () => helper<{items?: Taxpayer[]}>('agent.engagements'),
  signOut: () => helper<AgentStatus>('auth.logout'),
  probe: () => helper<unknown>('ping', {echo: 'merhaba'}),
  inspectInvoice: (path: string) => helper<InvoiceSummary>('ubl.inspect', {path}),
  testServer: (base_url: string) => helper<unknown>('api.health', {base_url}),
  login: (p: {base_url: string; email: string; password: string; totp_code: string}) => helper<{organizations?: Office[]}>('auth.login', p),
  offices: () => helper<{organizations?: Office[]}>('agent.organizations'),
  selectOffice: (slug: string, agent_name: string) => helper<AgentStatus>('agent.use_organization', {slug, agent_name}),

  addFolder: (k: {path: string; engagement_uuid: string; label: string; taxpayer_title: string}) => helper<WatchedFolder>('watch.add', k),
  removeFolder: (path: string) => helper<AgentStatus>('watch.remove', {path}),
  sendDocuments: (p: {paths: string[]; engagement_uuid: string; period: string; doc_type: string}) => helper<{files?: string[]}>('upload.drop', p),
  addTransferFolder: (k: TransferFolder) => helper<TransferFolder>('transfer.add_target', {...k}),
  removeTransferFolder: (engagement_uuid: string, driver: string) => helper<AgentStatus>('transfer.remove_target', {engagement_uuid, driver}),
  testSource: (config: SourceConfig) => helper<SourceTest>('source.test', {config}),
  previewSource: (config: SourceConfig, from: string, to: string) => helper<SourcePreview>('source.preview', {config, from, to}),

  openLuca: () => helper<HelperStatus>('helper.start'),
  closeLuca: () => helper<HelperStatus>('helper.stop'),
  openLucaWindow: () => helper<HelperStatus>('helper.reopen_luca'),
  showLuca: (on: boolean, remember: boolean) => helper<HelperStatus>('helper.show_luca', {on, remember}),
  /** Giriş kodunu bu arayüz sorar; Luca gizli çalışabilir. */
  codeInApp: () => helper<HelperStatus>('helper.code_in_app'),
  lucaCode: () => helper<CodeChallenge>('helper.login_code'),
  renewLucaCode: () => helper<CodeChallenge>('helper.login_code_new'),
  answerLucaCode: (id: string, code: string) => helper<{result: 'accepted' | 'wrong'; next?: CodeChallenge}>('helper.login_code_answer', {id, code}),
  signOutLuca: () => helper<HelperStatus>('helper.logout_luca'),
  lucaOffice: () => helper<HelperStatus>('helper.office'),
  giveConsent: () => helper<HelperStatus>('helper.consent'),
  cancelTask: () => helper<HelperStatus>('helper.cancel_task'),
  startTeaching: (site: 'luca' | 'sgk') => helper<HelperStatus>('helper.discovery_start', {site}),
  stopTeaching: () => helper<HelperStatus>('helper.discovery_stop'),
  previewTeaching: (step: string) => helper<TeachPreview>('helper.discovery_preview', {step}),
  captureTeaching: (step: string, token: string) => helper<HelperStatus>('helper.discovery_capture', {step, token}),
  teachingSummary: () => helper<TeachSummary>('helper.discovery_summary'),
  sendTeaching: () => helper<{uuid: string; status: HelperStatus}>('helper.discovery_send'),
  saveTeachingFile: (site: 'luca' | 'sgk') => invoke<string | null>('luca_screens_save', {site}),
  lucaHelper: () => helper<HelperStatus>('helper.status'),
  transferComputer: (on: boolean) => helper<HelperStatus>('helper.set_always_on', {on}),
  withdrawConsent: () => helper<HelperStatus>('helper.withdraw_consent'),

  guideList: (lang: string) => helper<GuideList>('guide.list', {lang}),
  guideStatus: () => helper<{status: GuideStatus; steps: StepEvent[]}>('guide.status'),
  startGuide: (p: {screen: string; scenario: string; mode: GuideMode; speed: Speed; lang: string; window: WindowPlace | null}) => helper<GuideStatus>('guide.start', p),
  pauseGuide: (on: boolean) => helper<GuideStatus>('guide.pause', {on}),
  nextGuideStep: () => helper<GuideStatus>('guide.next'),
  stopGuide: () => helper<GuideStatus>('guide.stop'),
  setGuideSpeed: (speed: Speed) => helper<GuideStatus>('guide.speed', {speed}),
  approveGuide: (yes: boolean) => helper<GuideStatus>('guide.approve', {yes}),
  closeGuide: () => helper<GuideStatus>('guide.close'),
  /** Uygulamayı ekranın soluna alır; dönen yer tarayıcınındır. */
  guideLayout: (on: boolean) => invoke<WindowPlace | null>('guide_layout', {on}),
  steps: () => helper<{items: StepEvent[]; paused: boolean}>('helper.steps'),

  sgkHelper: () => helper<SgkStatus>('helper.sgk_status'),
};

/** Kabuk olayını dinler; dönen işlev dinlemeyi bırakır. */
export function subscribe<K extends keyof ShellEvents>(name: K, run: (data: ShellEvents[K]) => void): () => void {
  let released = false;
  let release: (() => void) | undefined;
  void listen<ShellEvents[K]>(name, (e) => run(e.payload)).then((f) => {
    if (released) f();
    else release = f;
  });
  return () => {
    released = true;
    release?.();
  };
}
