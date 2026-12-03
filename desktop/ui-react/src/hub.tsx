// Bütün ekranların okuduğu canlı durum. Kabuk olayları yalnızca burada
// dinlenir; ekranlar aynı bilgiyi ayrı ayrı sormaz.
import {createContext, use, useCallback, useEffect, useMemo, useRef, useState, type ReactNode} from 'react';
import {readStore, writeStore} from './storage';
import {errorText} from './errors';
import {useLanguage} from './i18n';
import {collectProblems, waitText, wantsCode, type Problem} from './problems';
import {shell} from './tauri/shell';
import {useShellEvent} from './tauri/hooks';
import type {AgentStatus, UpdateStatus, ServiceProblem, WatchedFolder, LucaLogin, OfficePanel, SgkStatus, SgkLogin, UploadResult, HelperStatus, Note} from './tauri/types';

const REFRESH_MS = 15000;
const HISTORY_LIMIT = 200;

export interface Taxpayer {
  id: string;
  name: string;
}
export interface HistoryEntry {
  at: string;
  name: string;
  taxpayer: string;
  outcome: string;
  reason: string;
  reasonNote?: Note;
}
export interface DownloadedFile {
  at: string;
  name: string;
  folder: string;
  ok: boolean;
}
export interface NotificationChoice {
  problem: boolean;
  luca: boolean;
}

interface Hub {
  agent?: AgentStatus;
  /** Arka plan hizmeti yanıt vermiyor; nedeni biliniyorsa `service`. */
  noAnswer: boolean;
  service: ServiceProblem | null;
  paused: boolean;
  setPaused: (p: boolean) => void;
  helper?: HelperStatus;
  setHelper: (y: HelperStatus) => void;
  /** Luca'nın kodunu soran pencere; Luca kod isteyince kendiliğinden açılır. */
  codeOpen: boolean;
  setCodeOpen: (a: boolean) => void;
  sgk?: SgkStatus;
  sgkLogins: SgkLogin[];
  setSgkLogins: (g: SgkLogin[]) => void;
  lucaLogin?: LucaLogin;
  setLucaLogin: (g: LucaLogin) => void;
  update?: UpdateStatus;
  setUpdate: (g: UpdateStatus) => void;
  office?: OfficePanel;
  setOffice: (o: OfficePanel) => void;
  newDocuments: number;
  setNewDocuments: (n: number) => void;
  downloads: DownloadedFile[];
  history: HistoryEntry[];
  taxpayers: Taxpayer[];
  /** Liste yüklenemediyse nedeni; boş liste ile karışmaz. */
  taxpayerError: string;
  loadTaxpayers: () => Promise<void>;
  taxpayerName: (k: {engagement_uuid: string; taxpayer_title?: string}) => string;
  problems: Problem[];
  ignore: (key: string) => void;
  notifications: NotificationChoice;
  setNotifications: (b: NotificationChoice) => void;
  refresh: () => Promise<void>;
}

const Context = createContext<Hub | null>(null);

export function HubProvider({children}: {children: ReactNode}) {
  const {t, language} = useLanguage();
  const [agent, setAgent] = useState<AgentStatus>();
  const [noAnswer, setNoAnswer] = useState(false);
  const [service, setService] = useState<ServiceProblem | null>(null);
  const [paused, setPaused] = useState(false);
  const [helper, setHelper] = useState<HelperStatus>();
  const [codeOpen, setCodeOpen] = useState(false);
  const [codeState, setCodeState] = useState(false);
  const awaitingCode = wantsCode(helper);
  if (awaitingCode !== codeState) {
    setCodeState(awaitingCode);
    setCodeOpen(awaitingCode);
  }
  const [sgk, setSgk] = useState<SgkStatus>();
  const [sgkLogins, setSgkLogins] = useState<SgkLogin[]>([]);
  const [lucaLogin, setLucaLogin] = useState<LucaLogin>();
  const [update, setUpdate] = useState<UpdateStatus>();
  const [office, setOffice] = useState<OfficePanel>();
  const [newDocuments, setNewDocuments] = useState(0);
  const [downloads, setDownloads] = useState(() => readStore<DownloadedFile[]>('hakan.downloads', []));
  const [history, setHistory] = useState(() => readStore<HistoryEntry[]>('hakan.history', []));
  const [ignored, setIgnored] = useState(() => readStore<string[]>('hakan.ignored', []));
  const [taxpayers, setTaxpayers] = useState<Taxpayer[]>([]);
  const [taxpayerError, setTaxpayerError] = useState('');
  const [notifications, setNotificationChoice] = useState(() => readStore<NotificationChoice>('hakan.notifications', {problem: true, luca: true}));

  const names = useMemo(() => new Map(taxpayers.map((m) => [m.id, m.name])), [taxpayers]);
  const taxpayerName = useCallback((k: {engagement_uuid: string; taxpayer_title?: string}) => k.taxpayer_title?.trim() || names.get(k.engagement_uuid) || t('common.taxpayer'), [names, t]);

  const refresh = useCallback(async () => {
    try {
      setAgent(await shell.agent());
      setNoAnswer(false);
    } catch {
      setNoAnswer(true);
      try {
        setService((await shell.service()).problem ?? null);
      } catch {
        // Kabuk da yanıt vermedi.
      }
    }
  }, []);

  const loadTaxpayers = useCallback(async () => {
    try {
      const {items} = await shell.taxpayers();
      setTaxpayers((items ?? []).map((m) => ({id: m.uuid, name: m.taxpayer_title?.trim() || t('common.taxpayer_unnamed')})).sort((a, b) => a.name.localeCompare(b.name, language)));
      setTaxpayerError('');
    } catch (e) {
      // Eski liste korunur.
      setTaxpayerError(errorText(e, t));
    }
  }, [language, t]);

  const working = !!agent?.signed_in && agent.running;

  useEffect(() => {
    const attempt = async <T,>(run: () => Promise<T>, write: (v: T) => void) => {
      try {
        write(await run());
      } catch {
        // O bölüm boş kalır; hata kullanıcının istediği bir işten gelmedi.
      }
    };
    void refresh();
    void attempt(shell.settings, (a) => setPaused(a.paused));
    void attempt(shell.update, setUpdate);
    void attempt(shell.service, (h) => setService(h.problem ?? null));
    const z = setInterval(() => void refresh(), REFRESH_MS);
    return () => clearInterval(z);
  }, [refresh]);

  // Ofise bağlanınca mükellefler ve bağlantılar okunur.
  useEffect(() => {
    if (!working) {
      setTaxpayers([]);
      return;
    }
    const attempt = async <T,>(run: () => Promise<T>, write: (v: T) => void) => {
      try {
        write(await run());
      } catch {
        // Bu bilgisayarda o bağlantı yok.
      }
    };
    void loadTaxpayers();
    void attempt(shell.officePanel, setOffice);
    void attempt(shell.lucaLogin, setLucaLogin);
    void attempt(shell.sgkLogins, setSgkLogins);
    void attempt(shell.sgkHelper, setSgk);
    void (async () => {
      await attempt(shell.codeInApp, setHelper);
      await attempt(shell.lucaOffice, setHelper);
    })();
  }, [working, loadTaxpayers]);

  useShellEvent('shell://paused', setPaused);
  useShellEvent('updater://status', setUpdate);
  useShellEvent('sidecar://health', (p) => {
    setService(p);
    void refresh();
  });
  useShellEvent('sidecar://exit', () => setNoAnswer(true));
  useShellEvent('office://new-documents', (o) => setNewDocuments((n) => n + (Number(o?.count) || 0)));
  useShellEvent('office://download', (o) => {
    if (!o?.name) return;
    const next = [{at: new Date().toISOString(), name: o.name, folder: o.folder ?? '', ok: !!o.ok}, ...downloads].slice(0, 10);
    setDownloads(next);
    writeStore('hakan.downloads', next);
  });
  useShellEvent('sidecar://event', ({event, data}) => {
    if (event === 'helper') setHelper(data as HelperStatus);
    if (event === 'ready') void shell.codeInApp().then(setHelper, () => undefined);
    if (event === 'helper_sgk') setSgk(data as SgkStatus);
    if (event === 'helper.sgk_rejected') {
      void shell.sgkLogins().then(setSgkLogins, () => undefined);
    }
    if (event === 'upload') {
      const y = data as UploadResult;
      const delivered = y.outcome === 'uploaded' || y.outcome === 'duplicate';
      setHistory((previous) => {
        const next = [{at: new Date().toISOString(), name: y.name, taxpayer: names.get(y.engagement_uuid) ?? '', outcome: y.outcome, reason: delivered ? '' : (y.reason ?? ''), reasonNote: delivered ? undefined : y.reason_note}, ...previous].slice(0, HISTORY_LIMIT);
        writeStore('hakan.history', next);
        return next;
      });
    }
    if (['ready', 'agent.heartbeat', 'auth.signed_out', 'agent.revoked', 'upload', 'transfer'].includes(event)) void refresh();
  });

  const problems = useMemo(
    () => (working || noAnswer ? collectProblems({agent, service, helper, sgkLogins, sgk, lucaLogin, ignored: new Set(ignored), taxpayerName, t}) : []),
    [agent, working, service, lucaLogin, taxpayerName, sgk, sgkLogins, t, noAnswer, helper, ignored],
  );

  const ignore = useCallback((key: string) => {
    setIgnored((previous) => {
      const next = [...previous, key].slice(-500);
      writeStore('hakan.ignored', next);
      return next;
    });
  }, []);
  const setNotifications = useCallback((b: NotificationChoice) => {
    setNotificationChoice(b);
    writeStore('hakan.notifications', b);
  }, []);

  useSystemNotifications({problems, helper, notifications});

  const value: Hub = {
    agent,
    noAnswer,
    service,
    paused,
    setPaused,
    helper,
    setHelper,
    codeOpen,
    setCodeOpen,
    sgk,
    sgkLogins,
    setSgkLogins,
    lucaLogin,
    setLucaLogin,
    update,
    setUpdate,
    office,
    setOffice,
    newDocuments,
    setNewDocuments,
    downloads,
    history,
    taxpayers,
    taxpayerError,
    loadTaxpayers,
    taxpayerName,
    problems,
    ignore,
    notifications,
    setNotifications,
    refresh,
  };
  return <Context value={value}>{children}</Context>;
}

/**
 * Sistem bildirimi: yeni çıkan bir sorun ya da Luca'nın sizi beklemesi bir
 * kez söylenir. Sorun giderilip yeniden çıkarsa yine söylenir.
 */
function useSystemNotifications({problems, helper, notifications}: {problems: Problem[]; helper?: HelperStatus; notifications: NotificationChoice}) {
  const {t} = useLanguage();
  const announced = useRef(new Set(readStore<string[]>('hakan.notified', [])));
  useEffect(() => {
    const currentKeys = new Set<string>();
    const announce = (key: string, open: boolean, title: string, text: string) => {
      currentKeys.add(key);
      if (!announced.current.has(key) && open) void shell.notify(title, text).catch(() => undefined);
    };
    for (const s of problems) if (s.notify) announce(s.id, s.place === 'luca' ? notifications.luca : notifications.problem, s.title, s.reason);
    const waiting = helper?.current?.waiting;
    if (waiting) announce(`luca-waiting-${waiting}`, notifications.luca, t('transfers.waiting_notice'), waitText(waiting, t));
    announced.current = currentKeys;
    writeStore('hakan.notified', [...currentKeys]);
  }, [notifications, problems, t, helper]);
}

export function useHub(): Hub {
  const b = use(Context);
  if (!b) throw new Error('HubProvider is missing');
  return b;
}

export const folderName = (path: string) => path.split(/[\\/]/).filter(Boolean).pop() ?? path;
export const folderLabel = (k: WatchedFolder) => k.label?.trim() || folderName(k.path);
