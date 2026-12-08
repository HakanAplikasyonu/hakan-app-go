// İlk açılış: giriş, bu bilgisayarın adı, ne yapmak istediğiniz. Tacın üç
// kristali bu üç adımdır; biten adım yükselir.
import {Banner} from '@astryxdesign/core/Banner';
import {Button} from '@astryxdesign/core/Button';
import {ClickableCard} from '@astryxdesign/core/ClickableCard';
import {Collapsible} from '@astryxdesign/core/Collapsible';
import {Heading} from '@astryxdesign/core/Heading';
import {RadioList, RadioListItem} from '@astryxdesign/core/RadioList';
import {Spinner} from '@astryxdesign/core/Spinner';
import {TextInput} from '@astryxdesign/core/TextInput';
import {ArrowLeftRight, Eye, FolderUp, ShieldCheck, type LucideIcon} from 'lucide-react';
import {useEffect, useState, type FormEvent, type ReactNode} from 'react';
import {writeStore} from '../storage';
import {errorText} from '../errors';
import {useLanguage, type MessageKey} from '../i18n';
import {useNavigation, type SubPage, type Page} from '../shell/navigation';
import {Crystal, CrownMark, type CrystalPlace} from '../brand/Crown';
import {useHub} from '../hub';
import {useAction} from '../common';
import {AutostartRow, NotificationRow, usePermissions} from '../settings/Permissions';
import {shell} from '../tauri/shell';
import type {Office} from '../tauri/types';

const CRYSTALS: {place: CrystalPlace; name: MessageKey}[] = [
  {place: 'left', name: 'setup.step_login'},
  {place: 'middle', name: 'setup.step_computer'},
  {place: 'right', name: 'setup.step_start'},
];

function Frame({step, title, description, children}: {step: number; title: string; description?: string; children: ReactNode}) {
  const {t} = useLanguage();
  return (
    <main className="setup">
      <section className="setup-surface">
        <div className="brand">
          <CrownMark />
          <span>hakan</span>
        </div>
        <div className="setup-crown" aria-label={t('setup.progress', {step: step, total: 3})} role="img">
          {CRYSTALS.map((k, i) => (
            <div key={k.place} className="setup-step" data-state={i + 1 < step ? 'done' : i + 1 === step ? 'now' : 'queued'}>
              <Crystal place={k.place} filled={i + 1 < step} />
              <span>{t(k.name)}</span>
            </div>
          ))}
        </div>
      </section>
      <section className="setup-form">
        <div className="setup-inner" key={step}>
          <Heading level={1}>{title}</Heading>
          {description ? <p className="setup-note">{description}</p> : null}
          {children}
        </div>
      </section>
    </main>
  );
}

function LoginForm({offices}: {offices: (o: Office[]) => void}) {
  const {t} = useLanguage();
  const {agent, refresh} = useHub();
  const [server, setServer] = useState<string>();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [code, setCode] = useState('');
  const [codeNeeded, setCodeNeeded] = useState(false);
  const [error, setError] = useState('');
  const [waiting, setWaiting] = useState(false);
  const [trial, setTrial] = useState('');
  const address = server ?? agent?.base_url ?? '';

  const signIn = async (e: FormEvent) => {
    e.preventDefault();
    if (waiting) return;
    setError('');
    if (!address.trim()) return setError(t('setup.need_server'));
    if (!email.trim() || !password) return setError(t('setup.need_credentials'));
    setWaiting(true);
    try {
      const r = await shell.login({base_url: address.trim(), email: email.trim(), password: password, totp_code: code.trim()});
      writeStore('hakan.setup.skipped', false);
      setPassword('');
      offices((r.organizations ?? []).filter((o) => o.status === 'active'));
      await refresh();
    } catch (err) {
      if ((err as {code?: string})?.code === 'MFA_REQUIRED') setCodeNeeded(true);
      else setError(errorText(err, t));
    }
    setWaiting(false);
  };

  return (
    <Frame step={1} title={t('setup.login_title')} description={t('setup.login_note')}>
      <form className="single-form" onSubmit={signIn}>
        {error ? <Banner status="error" title={error} /> : null}
        <TextInput label={t('setup.email')} type="email" value={email} onChange={setEmail} autoComplete="username" size="lg" hasAutoFocus />
        <TextInput label={t('setup.password')} type="password" value={password} onChange={setPassword} autoComplete="current-password" size="lg" />
        {codeNeeded ? (
          <TextInput label={t('setup.code')} description={t('setup.code_note')} value={code} onChange={setCode} inputMode="numeric" autoComplete="one-time-code" size="lg" hasAutoFocus />
        ) : null}
        <Button type="submit" variant="primary" size="lg" label={t('setup.login')} isLoading={waiting} />
        <Collapsible trigger={t('setup.server')} defaultIsOpen={!agent?.base_url}>
          <div className="server">
            <TextInput label={t('setup.server_address')} value={address} onChange={setServer} hasSpellCheck={false} description={trial || undefined} />
            <Button
              label={t('setup.server_try')}
              clickAction={async () => {
                try {
                  await shell.testServer(address.trim());
                  setTrial(t('setup.server_ok'));
                } catch (err) {
                  setTrial(errorText(err, t));
                }
              }}
            />
          </div>
        </Collapsible>
      </form>
    </Frame>
  );
}

const OFFICE_RETRY_MS = 5000;

function Computer({first}: {first: Office[]}) {
  const {t} = useLanguage();
  const {agent, refresh} = useHub();
  const action = useAction();
  const [offices, setOffices] = useState(first);
  const [selected, setSelected] = useState(first[0]?.slug ?? '');
  // Kayıt düşmüşse eski ad hazır gelir; kullanıcı yeniden yazmaz.
  const [name, setName] = useState(agent?.agent_name ?? '');
  const [error, setError] = useState('');
  const [loaded, setLoaded] = useState(!!first.length);
  const [waiting, setWaiting] = useState(false);
  // Liste okunamazsa ekran takılı kalmaz: sunucu dönene kadar yeniden denenir.
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    if (first.length) return;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let live = true;
    shell
      .offices()
      .then((r) => {
        if (!live) return;
        const enabled = (r.organizations ?? []).filter((o) => o.status === 'active');
        setOffices(enabled);
        setSelected(enabled[0]?.slug ?? '');
        setError('');
        setLoaded(true);
      })
      .catch((e: unknown) => {
        if (!live) return;
        setError(errorText(e, t));
        timer = setTimeout(() => setAttempt((n) => n + 1), OFFICE_RETRY_MS);
      });
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [first, t, attempt]);

  const select = async (e: FormEvent) => {
    e.preventDefault();
    setWaiting(true);
    await action(() => shell.selectOffice(selected, name.trim()));
    await refresh();
    setWaiting(false);
  };
  return (
    <Frame step={2} title={t('setup.computer_title')} description={t('setup.computer_note')}>
      <form className="single-form" onSubmit={select}>
        {error || (loaded && !offices.length) ? <Banner status="error" title={error || t('setup.no_office')} /> : null}
        <TextInput label={t('setup.computer_name')} placeholder={t('setup.computer_example')} value={name} onChange={setName} size="lg" hasAutoFocus />
        {offices.length > 1 ? (
          <RadioList label={t('setup.office')} value={selected} onChange={setSelected}>
            {offices.map((o) => (
              <RadioListItem key={o.slug} value={o.slug} label={o.name} />
            ))}
          </RadioList>
        ) : offices[0] ? (
          <p className="setup-note">{t('setup.office_one', {name: offices[0].name})}</p>
        ) : null}
        <div className="buttons">
          <Button type="submit" variant="primary" size="lg" label={t('setup.continue')} isDisabled={!selected} isLoading={waiting} />
          <Button
            variant="ghost"
            size="lg"
            label={t('setup.other_account')}
            clickAction={async () => {
              await action(shell.signOut);
              await refresh();
            }}
          />
        </div>
      </form>
    </Frame>
  );
}

const PURPOSES: {icon: LucideIcon; name: MessageKey; note: MessageKey; page: Page; sub?: SubPage}[] = [
  {icon: FolderUp, name: 'setup.goal_files', note: 'setup.goal_files_note', page: 'documents', sub: 'folder-add'},
  {icon: ArrowLeftRight, name: 'setup.goal_luca', note: 'setup.goal_luca_note', page: 'connections', sub: 'luca'},
  {icon: ShieldCheck, name: 'setup.goal_sgk', note: 'setup.goal_sgk_note', page: 'connections', sub: 'sgk'},
  {icon: Eye, name: 'setup.goal_look', note: 'setup.goal_look_note', page: 'summary'},
];

function Purpose({onDone}: {onDone: () => void}) {
  const {t} = useLanguage();
  const {go} = useNavigation();
  const finish = (page: Page, sub?: SubPage) => {
    writeStore('hakan.setup.skipped', true);
    go(page, sub);
    onDone();
  };
  return (
    <Frame step={3} title={t('setup.goal_title')} description={t('setup.goal_note')}>
      <div className="purposes">
        {PURPOSES.map((a) => (
          <ClickableCard key={a.name} className="purpose" label={t(a.name)} onClick={() => finish(a.page, a.sub)}>
            <span className="row-icon">
              <a.icon size={18} strokeWidth={1.9} aria-hidden />
            </span>
            <span className="row-text">
              <strong>{t(a.name)}</strong>
              <span className="row-description">{t(a.note)}</span>
            </span>
          </ClickableCard>
        ))}
      </div>
    </Frame>
  );
}

/** Yalnız gerçekten kullanılan iki sistem izni; istemeyen geçebilir. */
function SystemPermissions({onDone}: {onDone: () => void}) {
  const {t} = useLanguage();
  const system = usePermissions();
  return (
    <Frame step={2} title={t('permissions.setup_title')} description={t('permissions.setup_note')}>
      <div className="group-surface">
        <NotificationRow system={system} />
        <AutostartRow system={system} />
      </div>
      <div className="buttons">
        <Button variant="primary" size="lg" label={t('setup.continue')} onClick={onDone} />
      </div>
    </Frame>
  );
}

export function Setup({onDone}: {onDone: () => void}) {
  const {t} = useLanguage();
  const {agent, noAnswer, problems} = useHub();
  const action = useAction();
  const [offices, setOffices] = useState<Office[]>([]);
  const [permissionsSeen, setPermissionsSeen] = useState(false);
  if (!agent) {
    const service = problems.find((s) => s.id === 'service');
    return (
      <main className="launch">
        <CrownMark />
        {service ? (
          <Banner status="error" title={service.title} description={service.reason} endContent={<Button label={t('problems.fix_service')} clickAction={() => action(shell.restartService)} />} />
        ) : (
          <p>
            <Spinner size="sm" /> {t(noAnswer ? 'setup.starting' : 'setup.opening')}
          </p>
        )}
      </main>
    );
  }
  if (!agent.signed_in) return <LoginForm offices={setOffices} />;
  if (!agent.running) return <Computer first={offices} />;
  if (!permissionsSeen) return <SystemPermissions onDone={() => setPermissionsSeen(true)} />;
  return <Purpose onDone={onDone} />;
}
