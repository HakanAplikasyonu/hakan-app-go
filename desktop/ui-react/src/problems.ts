// Sorunlar tek yerde toplanır (#1035): her sorun ne olduğunu, belgenin
// etkilenip etkilenmediğini söyler ve tek bir düzeltme önerir. Özet hepsini,
// menü sayısını, ilgili ekran da kendininkini gösterir.
import {noteText, type MessageKey, type Translate} from './i18n';
import trTransfers from './locales/tr/transfers.json';
import type {AgentStatus, FileError, ServiceProblem, WatchedFolder, LucaLogin, SgkStatus, SgkLogin, HelperStatus} from './tauri/types';

export type ProblemPlace = 'service' | 'documents' | 'luca' | 'sgk';
export type Fix =
  | {kind: 'service'}
  | {kind: 'refresh'}
  | {kind: 'folder-remove'; folder: WatchedFolder}
  | {kind: 'permissions'}
  | {kind: 'ignore'; key: string}
  | {kind: 'luca-window'}
  | {kind: 'luca-code'}
  | {kind: 'luca-consent'}
  | {kind: 'luca-settings'}
  | {kind: 'sgk-settings'};

export interface Problem {
  id: string;
  place: ProblemPlace;
  /** `retrying`: kendiliğinden düzelir, sayıya girmez. */
  severity: 'stop' | 'look' | 'retrying';
  title: string;
  reason: string;
  fix?: Fix;
  notify: boolean;
}

interface ProblemInput {
  agent?: AgentStatus;
  service: ServiceProblem | null;
  helper?: HelperStatus;
  sgk?: SgkStatus;
  sgkLogins: SgkLogin[];
  lucaLogin?: LucaLogin;
  ignored: Set<string>;
  taxpayerName: (k: WatchedFolder) => string;
  t: Translate;
}

/** Luca'nın kullanıcıdan beklediği iş. */
export const waitText = (waiting: string, t: Translate) => t(`wait_${waiting}` in trTransfers ? (`transfers.wait_${waiting}` as MessageKey) : 'transfers.wait_other');

/** Luca giriş kodunu bekliyor: resimdeki ya da telefondaki kod. */
export const wantsCode = (y?: HelperStatus) => ['login_code', 'login_otp'].includes(y?.browser?.waiting ?? '');

/** Klasör yerinde mi değil, yoksa yerinde ama açılamıyor mu? */
export const folderCause = (k: WatchedFolder) => {
  if (!k.activity?.folder_error) return undefined;
  const code = k.activity.folder_error_note?.code;
  return code === 'folder_denied' || code === 'folder_unreadable' ? 'denied' : 'missing';
};

const fileKey = (k: WatchedFolder, e: FileError) => `${k.path}|${e.name}|${e.at}`;

export function collectProblems({agent, service, helper, sgk, sgkLogins, lucaLogin, ignored, taxpayerName, t}: ProblemInput): Problem[] {
  const s: Problem[] = [];
  if (service) {
    s.push({
      id: 'service',
      place: 'service',
      severity: 'stop',
      title: t('problems.service_title'),
      reason: t(service.kind === 'start_failed' ? 'problems.service_start' : 'problems.service_crash', {count: service.count}),
      fix: {kind: 'service'},
      notify: true,
    });
    return s;
  }
  if (agent?.heartbeat_error) {
    s.push({id: 'connection', place: 'service', severity: 'stop', title: t('problems.net_title'), reason: t(`problems.net_${agent.heartbeat_code ?? 'offline'}`), fix: {kind: 'refresh'}, notify: true});
  }

  // Luca: yalnızca kullanılan bağlantının sorunu gösterilir.
  if (helper?.login?.rejected || lucaLogin?.problem) {
    const key: MessageKey = lucaLogin?.problem === 'missing' ? 'problems.luca_login_missing' : lucaLogin?.problem ? 'problems.luca_login_denied' : 'problems.luca_login_rejected';
    s.push({id: 'luca-login', place: 'luca', severity: 'look', title: t('problems.luca_login_title'), reason: t(key), fix: {kind: 'luca-settings'}, notify: true});
  } else if (wantsCode(helper)) {
    s.push({id: 'luca-code', place: 'luca', severity: 'look', title: t('problems.luca_code_title'), reason: t('problems.luca_code'), fix: {kind: 'luca-code'}, notify: !helper?.current?.waiting});
  } else if (helper?.enabled && helper.login_required) {
    s.push({id: 'luca-session', place: 'luca', severity: 'look', title: t('problems.luca_session_title'), reason: t('problems.luca_session'), fix: {kind: 'luca-window'}, notify: !helper.current?.waiting});
  }
  if (lucaLogin?.saved && helper?.office?.known && !helper.office.consent) {
    s.push({id: 'luca-consent', place: 'luca', severity: 'look', title: t('problems.luca_consent_title'), reason: t('problems.luca_consent'), fix: {kind: 'luca-consent'}, notify: false});
  }
  if (helper?.enabled && helper.last_error && !helper.login_required) {
    s.push({id: 'luca-error', place: 'luca', severity: 'look', title: t('problems.luca_error_title'), reason: noteText(t, helper.last_error_note, helper.last_error), fix: {kind: 'luca-window'}, notify: true});
  }
  const rejected = sgkLogins.filter((g) => g.rejected || sgk?.logins?.some((l) => l.rejected && l.engagement_uuid === g.engagement_uuid && l.sicil_suffix === g.sicil_suffix));
  if (rejected.length) {
    s.push({
      id: 'sgk-login',
      place: 'sgk',
      severity: 'look',
      title: t('problems.sgk_title'),
      reason: t('problems.sgk_rejected', {names: rejected.map((g) => g.taxpayer_title).filter(Boolean).join(', ')}),
      fix: {kind: 'sgk-settings'},
      notify: true,
    });
  }

  const pending: string[] = [];
  for (const k of agent?.watches ?? []) {
    const name = taxpayerName(k);
    if (k.activity?.folder_error) {
      const problem = {id: `folder-${k.path}`, place: 'documents', severity: 'look', notify: true} as const;
      if (folderCause(k) === 'missing') s.push({...problem, title: t('problems.folder_title', {name}), reason: t('problems.folder_missing', {path: k.path}), fix: {kind: 'folder-remove', folder: k}});
      else s.push({...problem, title: t('problems.folder_denied_title', {name}), reason: t('problems.folder_denied', {path: k.path}), fix: {kind: 'permissions'}});
    }
    for (const e of k.activity?.errors ?? []) {
      const key = fileKey(k, e);
      if (ignored.has(key)) continue;
      if (e.retry) pending.push(e.name);
      else s.push({id: key, place: 'documents', severity: 'look', title: t('problems.file_title', {file: e.name}), reason: `${name}. ${noteText(t, e.message_note, e.message) || t('problems.file_unsent')}`, fix: {kind: 'ignore', key}, notify: true});
    }
  }
  if (pending.length) {
    s.push({id: 'retrying', place: 'documents', severity: 'retrying', title: t('problems.retry_title', {count: pending.length}), reason: t('problems.retry', {files: pending.slice(0, 3).join(', ') + (pending.length > 3 ? '…' : '')}), notify: false});
  }
  return s;
}

/** Kullanıcının bakması gereken sorun sayısı. */
export const problemCount = (s: Problem[], ...places: ProblemPlace[]) => s.filter((x) => x.severity !== 'retrying' && (!places.length || places.includes(x.place))).length;
