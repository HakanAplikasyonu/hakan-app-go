import {AlertDialog} from '@astryxdesign/core/AlertDialog';
import {Button} from '@astryxdesign/core/Button';
import {CircleAlert, Hourglass, TriangleAlert} from 'lucide-react';
import {useState} from 'react';
import {useLanguage, type MessageKey} from '../i18n';
import {folderLabel, useHub} from '../hub';
import {useAction} from '../common';
import type {Fix, Problem, ProblemPlace} from '../problems';
import {shell} from '../tauri/shell';
import type {WatchedFolder} from '../tauri/types';
import {useNavigation} from './navigation';

const BUTTON: Record<Fix['kind'], MessageKey> = {
  service: 'problems.fix_service',
  refresh: 'problems.fix_retry',
  'folder-remove': 'problems.fix_folder',
  permissions: 'problems.fix_permissions',
  ignore: 'problems.fix_ignore',
  'luca-window': 'problems.fix_luca_window',
  'luca-code': 'problems.fix_luca_code',
  'luca-consent': 'problems.fix_luca_consent',
  'luca-settings': 'problems.fix_luca_login',
  'sgk-settings': 'problems.fix_sgk',
};
const ICONS = {stop: CircleAlert, look: TriangleAlert, retrying: Hourglass};

/** Bir sorunu tek tıkla çözen işlev; gerekirse ilgili ekrana götürür. */
export function useFix() {
  const m = useHub();
  const {go} = useNavigation();
  const action = useAction();
  return async (c: Fix) => {
    switch (c.kind) {
      case 'service':
        await action(shell.restartService, 'problems.fixed_service');
        return m.refresh();
      case 'refresh':
        return m.refresh();
      case 'ignore':
        return m.ignore(c.key);
      case 'luca-window': {
        const y = await action(() => shell.showLuca(true, false));
        if (y) m.setHelper(y);
        return;
      }
      case 'luca-code':
        return m.setCodeOpen(true);
      case 'luca-consent': {
        const y = await action(shell.giveConsent, 'problems.fixed_consent');
        if (y) m.setHelper(y);
        return;
      }
      case 'luca-settings':
        return go('connections', 'luca');
      case 'permissions':
        return go('settings', 'permissions');
      case 'sgk-settings':
        return go('connections', 'sgk');
      case 'folder-remove':
        await action(() => shell.removeFolder(c.folder.path));
        return m.refresh();
    }
  };
}

/** Sorunlar: ne oldu, belge etkilendi mi, tek düzeltme düğmesi. */
export function ProblemList({places}: {places?: ProblemPlace[]}) {
  const {t} = useLanguage();
  const {problems} = useHub();
  const solve = useFix();
  const [remove, setRemove] = useState<WatchedFolder>();
  const list = places ? problems.filter((s) => places.includes(s.place)) : problems;
  if (!list.length) return null;
  const apply = (s: Problem) => {
    if (s.fix?.kind === 'folder-remove') setRemove(s.fix.folder);
    else if (s.fix) return solve(s.fix);
  };
  return (
    <section className="problems" aria-label={t('problems.list')}>
      {list.map((s) => {
        const Icon = ICONS[s.severity];
        return (
          <article key={s.id} className="problem" data-severity={s.severity}>
            <Icon size={18} strokeWidth={2} aria-hidden />
            <div>
              <strong>{s.title}</strong>
              <p>{s.reason}</p>
            </div>
            {s.fix ? <Button label={t(BUTTON[s.fix.kind])} variant={s.severity === 'stop' ? 'primary' : 'secondary'} clickAction={() => apply(s)} /> : null}
          </article>
        );
      })}
      <AlertDialog
        isOpen={!!remove}
        onOpenChange={(open) => {
          if (!open) setRemove(undefined);
        }}
        title={t('documents.remove_title')}
        description={t('documents.remove_body', {name: remove ? folderLabel(remove) : ''})}
        cancelLabel={t('common.cancel')}
        actionLabel={t('documents.remove')}
        onAction={async () => {
          if (remove) await solve({kind: 'folder-remove', folder: remove});
          setRemove(undefined);
        }}
      />
    </section>
  );
}
