import {AlertDialog} from '@astryxdesign/core/AlertDialog';
import {Badge} from '@astryxdesign/core/Badge';
import {Button} from '@astryxdesign/core/Button';
import {RadioList, RadioListItem} from '@astryxdesign/core/RadioList';
import {Switch} from '@astryxdesign/core/Switch';
import {TextInput} from '@astryxdesign/core/TextInput';
import {AppWindow, Eye, FileCheck, KeyRound, MonitorUp, Server} from 'lucide-react';
import {useState, type FormEvent} from 'react';
import {useLanguage} from '../i18n';
import {shell} from '../tauri/shell';
import {Group, Row, useAction} from '../common';
import {useHub} from '../hub';
import {ProblemList} from '../shell/ProblemList';
import {LucaState, lucaState} from '../luca/LucaState';
import {ConnectionHeader} from './ConnectionHeader';
import {TransferFolders} from './TransferFolders';

type GuideMode = 'saved' | 'manual';

/** Luca'ya kayıtlı hesapla girer; Luca kod istiyorsa onu sorar. */
function SignInToLuca() {
  const {t} = useLanguage();
  const action = useAction();
  const {helper: y, lucaLogin: g, setHelper, setCodeOpen} = useHub();
  const state = lucaState(y, g);
  if (state === 'code') return <Button variant="primary" label={t('connections.code_enter')} onClick={() => setCodeOpen(true)} />;
  // Girilmiş oturumda yapılacak bir şey kalmaz; pencere aşağıdan gösterilir.
  if (state === 'open') return null;
  return (
    <Button
      variant="primary"
      label={t('connections.luca_enter')}
      isLoading={state === 'signing_in'}
      isDisabled={!!y?.current}
      clickAction={async () => {
        const next = await action(shell.openLucaWindow);
        if (next) setHelper(next);
      }}
    />
  );
}

function LucaLogin() {
  const {t} = useLanguage();
  const action = useAction();
  const {lucaLogin: login, setLucaLogin: setLogin, setHelper} = useHub();
  const [mode, setMode] = useState<GuideMode>('saved');
  const [change, setChange] = useState(false);
  const [deleteAsked, setDeleteAsked] = useState(false);
  const [customer, setCustomer] = useState('');
  const [user, setUser] = useState('');
  const [password, setPassword] = useState('');
  const [writing, setWriting] = useState(false);

  const save = async (e: FormEvent) => {
    e.preventDefault();
    if (writing) return;
    setWriting(true);
    const g = await action(() => shell.saveLucaLogin(customer.trim(), user.trim(), password), 'settings.luca_saved_ok');
    // Şifre, sonuç ne olursa olsun ekranda kalmaz.
    setPassword('');
    setWriting(false);
    if (g) {
      setLogin(g);
      setCustomer('');
      setUser('');
      setChange(false);
      // Kaydedilen hesapla hemen girilir: doğru olup olmadığı burada görülür.
      const y = await action(shell.openLucaWindow);
      if (y) setHelper(y);
    }
  };

  return (
    <>
      <RadioList
        containerClassName="options described"
        label={t('settings.luca_mode')}
        orientation="horizontal"
        value={mode}
        onChange={(v) => {
          // Kayıtlı giriş varken elle girişe geçmek onu siler: önce sorulur.
          if (v === 'manual' && login?.saved) setDeleteAsked(true);
          else setMode(v as GuideMode);
        }}
      >
        <RadioListItem value="saved" label={t('settings.luca_saved_mode')} description={t('settings.luca_saved_mode_note')} />
        <RadioListItem value="manual" label={t('settings.luca_manual_mode')} description={t('settings.luca_manual_note')} />
      </RadioList>

      {mode === 'saved' && login ? (
        <Group description={t('settings.luca_note')}>
          {login.saved ? (
            <Row
              icon={KeyRound}
              title={login.user}
              description={login.customer ? t('settings.luca_customer_is', {no: login.customer}) : t('settings.luca_saved_here')}
              sub={<LucaState />}
              end={
                <>
                  <Button label={t('settings.luca_delete')} variant="ghost" onClick={() => setDeleteAsked(true)} />
                  {change ? null : <Button label={t('settings.luca_change')} variant="ghost" onClick={() => setChange(true)} />}
                  {change ? null : <SignInToLuca />}
                </>
              }
            />
          ) : null}
          {!login.saved || change ? (
            <form className="form" onSubmit={save} autoComplete="off">
              <TextInput label={t('settings.luca_customer')} value={customer} onChange={setCustomer} autoComplete="off" hasSpellCheck={false} size="lg" />
              <TextInput label={t('settings.luca_user')} value={user} onChange={setUser} autoComplete="off" hasSpellCheck={false} size="lg" />
              <div className="form-full">
                <TextInput label={t('settings.luca_password')} type="password" value={password} onChange={setPassword} autoComplete="new-password" size="lg" />
              </div>
              <div className="form-full buttons">
                <Button type="submit" variant="primary" size="lg" label={t('settings.luca_save')} isLoading={writing} isDisabled={!user.trim() || !password} />
                {change ? <Button label={t('common.cancel')} variant="ghost" size="lg" onClick={() => setChange(false)} /> : null}
              </div>
            </form>
          ) : null}
        </Group>
      ) : null}

      <AlertDialog
        isOpen={deleteAsked}
        onOpenChange={setDeleteAsked}
        title={t('settings.luca_delete')}
        description={t('settings.luca_delete_body')}
        cancelLabel={t('common.cancel')}
        actionLabel={t('common.delete')}
        onAction={async () => {
          const g = await action(shell.deleteLucaLogin, 'settings.luca_deleted_ok');
          if (g) {
            setLogin(g);
            setChange(false);
            setMode('manual');
          }
          setDeleteAsked(false);
        }}
      />
    </>
  );
}

function TransferView() {
  const {t, time} = useLanguage();
  const action = useAction();
  const {helper: y, setHelper: setY} = useHub();
  const [withdrawAsked, setWithdrawAsked] = useState(false);
  const consent = y?.office?.consent;
  const runnerName = y?.office?.runner;
  const map = y?.map?.version ? [t('settings.map_line', {version: y.map.version}), y.map.note].filter(Boolean).join('. ') : undefined;
  return (
    <>
      <Group title={t('settings.transfer_title')} description={map}>
        <Row
          icon={MonitorUp}
          title={t('settings.runner')}
          description={t('settings.runner_note')}
          end={
            <Switch
              label={t('settings.runner')}
              isLabelHidden
              value={y?.always_on ?? false}
              isDisabled={!y}
              changeAction={async (open) => {
                const next = await action(() => shell.transferComputer(open));
                if (!next) return;
                setY(next);
                // Aktarıcı bilgisayar, açılışta kendiliğinden başlamalı.
                if (open) await action(() => shell.setAutostart(true));
              }}
            />
          }
        />
        <Row
          icon={FileCheck}
          title={t('settings.consent_title')}
          description={
            consent
              ? t('settings.consent_given', {who: [consent.given_by_name, time(consent.given_at)].filter(Boolean).join(', ')})
              : t(y?.office?.known ? 'settings.consent_missing' : 'settings.consent_unknown')
          }
          end={
            consent ? (
              <Button label={t('settings.consent_withdraw')} variant="ghost" onClick={() => setWithdrawAsked(true)} />
            ) : y?.office?.known ? (
              <Button
                label={t('connections.consent_give')}
                variant="primary"
                clickAction={async () => {
                  const next = await action(shell.giveConsent, 'problems.fixed_consent');
                  if (next) setY(next);
                }}
              />
            ) : null
          }
        />
        {runnerName ? (
          <Row
            icon={Server}
            title={t('connections.runner_is', {name: runnerName.name || t('connections.runner_unnamed')})}
            description={runnerName.last_seen_at ? t('connections.runner_seen', {time: time(runnerName.last_seen_at)}) : undefined}
            end={<Badge variant={runnerName.online ? 'success' : 'neutral'} label={t(runnerName.online ? 'connections.online' : 'connections.offline')} />}
          />
        ) : null}
      </Group>
      <AlertDialog
        isOpen={withdrawAsked}
        onOpenChange={setWithdrawAsked}
        title={t('settings.consent_withdraw')}
        description={t('settings.consent_withdraw_body')}
        cancelLabel={t('common.cancel')}
        actionLabel={t('settings.consent_withdraw')}
        onAction={async () => {
          const next = await action(shell.withdrawConsent, 'settings.consent_withdrawn_ok');
          if (next) setY(next);
          setWithdrawAsked(false);
        }}
      />
    </>
  );
}

/** Luca'nın açıldığı tarayıcı penceresi. */
function TeachDialog() {
  const {t} = useLanguage();
  const action = useAction();
  const {helper: y, setHelper} = useHub();
  if (!y) return null;
  const visible = !!y.browser?.open && !y.browser.hidden;
  return (
    <Group title={t('connections.luca_window')}>
      <Row
        icon={AppWindow}
        title={t(visible ? 'connections.luca_visible' : 'connections.luca_hidden')}
        description={t(y.current ? 'transfers.show_window_busy' : 'connections.luca_window_note')}
        end={
          <>
            {y.enabled ? (
              <Button
                label={t('connections.luca_sign_out')}
                variant="ghost"
                isDisabled={!!y.current}
                clickAction={async () => {
                  const next = await action(shell.signOutLuca, 'connections.luca_signed_out');
                  if (next) setHelper(next);
                }}
              />
            ) : null}
            <Button
              label={t(visible ? 'connections.luca_hide' : 'connections.luca_show')}
              clickAction={async () => {
                const next = await action(() => shell.showLuca(!visible, false));
                if (next) setHelper(next);
              }}
            />
          </>
        }
      />
      <Row
        icon={Eye}
        title={t('connections.luca_always')}
        description={t('connections.luca_always_note')}
        end={
          <Switch
            label={t('connections.luca_always')}
            isLabelHidden
            value={!!y.show_luca}
            changeAction={async (open) => {
              const next = await action(() => shell.showLuca(open, true));
              if (next) setHelper(next);
            }}
          />
        }
      />
    </Group>
  );
}

export function Luca() {
  const {t} = useLanguage();
  return (
    <>
      <ConnectionHeader title={t('settings.nav_luca')} description={t('settings.luca_intro')} />
      <ProblemList places={['luca']} />
      <LucaLogin />
      <TransferView />
      <TeachDialog />
      <TransferFolders program="luca" />
    </>
  );
}
