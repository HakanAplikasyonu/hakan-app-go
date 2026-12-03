import {AlertDialog} from '@astryxdesign/core/AlertDialog';
import {Badge} from '@astryxdesign/core/Badge';
import {Banner} from '@astryxdesign/core/Banner';
import {Button} from '@astryxdesign/core/Button';
import {CheckboxInput} from '@astryxdesign/core/CheckboxInput';
import {Dialog, DialogHeader} from '@astryxdesign/core/Dialog';
import {EmptyState} from '@astryxdesign/core/EmptyState';
import {Selector} from '@astryxdesign/core/Selector';
import {TextInput} from '@astryxdesign/core/TextInput';
import {Factory, Plus} from 'lucide-react';
import {useState, type FormEvent} from 'react';
import {noteText, useLanguage, type MessageKey, type Translate} from '../i18n';
import trText from '../locales/tr/settings.json';
import {EmptyCrown} from '../brand/Crown';
import {useHub} from '../hub';
import {shell} from '../tauri/shell';
import type {Note, SgkLogin} from '../tauri/types';
import {Group, Row, useAction} from '../common';
import {ConnectionHeader} from './ConnectionHeader';

const OUTCOMES: Record<string, ['success' | 'error' | 'neutral', MessageKey]> = {
  done: ['success', 'settings.sgk_done'],
  failed: ['error', 'settings.sgk_failed'],
  cancelled: ['neutral', 'settings.sgk_cancelled'],
};

/** Görev gerekçesi: iç kod çevrilir, bilinmeyen kod gösterilmez. */
export function sgkReason({reason, reason_note}: {reason?: string; reason_note?: Note}, t: Translate): string {
  if (!reason) return '';
  const key = `reason_${reason}`;
  if (key in trText) return t(`settings.${key}` as MessageKey);
  return /^[A-Z][A-Z0-9_]+$/.test(reason) ? t('settings.reason_other') : noteText(t, reason_note, reason);
}

const EMPTY = {taxpayer: '', registryNo: '', workplace: '', user: '', system: '', workplacePassword: '', authorized: false};

export function Sgk() {
  const {t, time} = useLanguage();
  const action = useAction();
  const {sgk: status, sgkLogins: logins, setSgkLogins: setLogins, taxpayers} = useHub();
  const [form, setForm] = useState(EMPTY);
  const [writing, setWriting] = useState(false);
  const [formOpen, setFormOpen] = useState(false);
  const [toDelete, setToDelete] = useState<SgkLogin>();

  if (!status) {
    return (
      <>
        <ConnectionHeader title={t('settings.nav_sgk')} description={t('settings.sgk_intro')} />
        <EmptyState className="empty" icon={<EmptyCrown />} title={t('settings.sgk_unavailable')} />
      </>
    );
  }

  const nameOf = (name?: string) => name?.trim() || t('settings.sgk_no_title');
  const options = taxpayers.map((m) => ({value: m.id, label: m.name}));
  const rejected = new Set((status.logins ?? []).filter((l) => l.rejected).map((l) => `${l.engagement_uuid}.${l.sicil_suffix}`));
  const registryValid = /^[0-9]{4,8}$/.test(form.registryNo);
  const ready = form.taxpayer && registryValid && form.user.trim() && form.system && form.workplacePassword && form.authorized;
  const write = <K extends keyof typeof EMPTY>(field: K) => (value: (typeof EMPTY)[K]) => setForm((f) => ({...f, [field]: value}));

  const save = async (e: FormEvent) => {
    e.preventDefault();
    if (!ready || writing) return;
    setWriting(true);
    const next = await action(
      () =>
        shell.saveSgkLogin({
          engagementUuid: form.taxpayer,
          taxpayerTitle: options.find((s) => s.value === form.taxpayer)?.label ?? '',
          sicilSuffix: form.registryNo,
          label: form.workplace.trim(),
          user: form.user.trim(),
          systemPassword: form.system,
          workplacePassword: form.workplacePassword,
          authorized: form.authorized,
        }),
      'settings.sgk_saved_ok',
    );
    setWriting(false);
    // Şifreler, sonuç ne olursa olsun ekranda kalmaz.
    setForm((f) => (next ? EMPTY : {...f, system: '', workplacePassword: ''}));
    if (next) {
      setLogins(next);
      setFormOpen(false);
    }
  };
  // Kapanan formda yazılan şifre kalmaz.
  const closeForm = (open: boolean) => {
    setFormOpen(open);
    if (!open) setForm(EMPTY);
  };


  const add = <Button label={t('settings.sgk_add')} variant="primary" icon={<Plus size={16} aria-hidden />} onClick={() => setFormOpen(true)} />;
  return (
    <>
      <ConnectionHeader title={t('settings.nav_sgk')} description={t('settings.sgk_intro')} end={logins.length ? add : null} />
      {status.last_error ? <Banner status="error" title={noteText(t, status.last_error_note, status.last_error)} /> : null}
      {status.map?.placeholder ? <Banner status="warning" title={t('settings.sgk_placeholder')} /> : null}
      {status.current ? <Banner status="info" title={status.current.taxpayer ?? ''} description={noteText(t, status.current.message_note, status.current.message)} /> : null}

      {logins.length ? (
        <Group description={t('settings.sgk_note')}>
          {logins.map((g) => {
            const key = `${g.engagement_uuid}.${g.sicil_suffix}`;
            return (
              <Row
                key={key}
                icon={Factory}
                title={nameOf(g.taxpayer_title)}
                description={[g.label, t('settings.sgk_row', {suffix: g.sicil_suffix})].filter(Boolean).join(', ')}
                end={
                  <>
                    {g.rejected || rejected.has(key) ? <Badge variant="error" label={t('settings.sgk_rejected')} /> : null}
                    <Button label={t('common.delete')} variant="ghost" onClick={() => setToDelete(g)} />
                  </>
                }
              />
            );
          })}
        </Group>
      ) : (
        <EmptyState className="empty" icon={<EmptyCrown />} title={t('settings.sgk_empty')} description={t('settings.sgk_empty_note')} actions={add} />
      )}

      {status.recent?.length ? (
        <Group title={t('settings.sgk_recent')}>
          {status.recent.map((g, i) => {
            const [color, name] = OUTCOMES[g.outcome] ?? (['neutral', 'settings.sgk_finished'] as const);
            return (
              <Row key={`${g.at}-${i}`} title={nameOf(g.taxpayer)} description={[time(g.at), sgkReason(g, t)].filter(Boolean).join(', ')} end={<Badge variant={color} label={t(name)} />} />
            );
          })}
        </Group>
      ) : null}

      <Dialog className="form-dialog" isOpen={formOpen} onOpenChange={closeForm} width={560} purpose="form" padding={0}>
        <DialogHeader className="form-header" title={t('settings.sgk_add')} subtitle={t('settings.sgk_form_note')} onOpenChange={closeForm} />
        <form className="form" onSubmit={save} autoComplete="off">
          <div className="form-full">
            <Selector
              label={t('settings.sgk_taxpayer')}
              placeholder={t('settings.sgk_taxpayer_pick')}
              searchPlaceholder={t('settings.sgk_taxpayer_search')}
              hasSearch
              size="lg"
              options={options}
              value={form.taxpayer || undefined}
              onChange={write('taxpayer')}
            />
          </div>
          <TextInput
            label={t('settings.sgk_suffix')}
            value={form.registryNo}
            onChange={(v) => write('registryNo')(v.trim())}
            inputMode="numeric"
            size="lg"
            status={form.registryNo && !registryValid ? {type: 'error', message: t('settings.sgk_suffix_bad')} : undefined}
          />
          <TextInput label={t('settings.sgk_label')} value={form.workplace} onChange={write('workplace')} isOptional size="lg" />
          <div className="form-full">
            <TextInput label={t('settings.sgk_user')} value={form.user} onChange={write('user')} autoComplete="off" hasSpellCheck={false} size="lg" />
          </div>
          <TextInput label={t('settings.sgk_system_password')} type="password" value={form.system} onChange={write('system')} autoComplete="new-password" size="lg" />
          <TextInput label={t('settings.sgk_workplace_password')} type="password" value={form.workplacePassword} onChange={write('workplacePassword')} autoComplete="new-password" size="lg" />
          <div className="form-full">
            <CheckboxInput label={t('settings.sgk_authorized')} value={form.authorized} onChange={write('authorized')} />
          </div>
          <div className="form-full buttons to-end">
            <Button label={t('common.cancel')} variant="ghost" size="lg" onClick={() => closeForm(false)} />
            <Button type="submit" variant="primary" size="lg" label={t('settings.sgk_save')} isLoading={writing} isDisabled={!ready} />
          </div>
        </form>
      </Dialog>

      <AlertDialog
        isOpen={!!toDelete}
        onOpenChange={(open) => {
          if (!open) setToDelete(undefined);
        }}
        title={t('settings.sgk_delete_title')}
        description={t('settings.sgk_delete_body', {name: nameOf(toDelete?.taxpayer_title)})}
        cancelLabel={t('common.cancel')}
        actionLabel={t('common.delete')}
        onAction={async () => {
          if (!toDelete) return;
          const next = await action(() => shell.deleteSgkLogin(toDelete.engagement_uuid, toDelete.sicil_suffix), 'settings.sgk_deleted_ok');
          if (next) setLogins(next);
          setToDelete(undefined);
        }}
      />
    </>
  );
}
