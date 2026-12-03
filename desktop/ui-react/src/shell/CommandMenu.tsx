import {CommandPalette, CommandPaletteInput} from '@astryxdesign/core/CommandPalette';
import {createStaticSource} from '@astryxdesign/core/Typeahead';
import {useEffect, useMemo} from 'react';
import {useLanguage} from '../i18n';
import {useHub} from '../hub';
import {useAction} from '../common';
import {shell} from '../tauri/shell';
import {useNavigation, type SubPage, type Page} from './navigation';

interface Command {
  id: string;
  label: string;
  perform: () => unknown;
}

/** Ctrl/Cmd+K: her ekrana ve sık işlere yazarak gidilir. */
export function CommandMenu({open, setOpen}: {open: boolean; setOpen: (a: boolean) => void}) {
  const {t} = useLanguage();
  const {go} = useNavigation();
  const m = useHub();
  const action = useAction();
  useEffect(() => {
    const press = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setOpen(!open);
      }
    };
    window.addEventListener('keydown', press);
    return () => window.removeEventListener('keydown', press);
  }, [open, setOpen]);

  const commands = useMemo<Command[]>(() => {
    const screen = (id: string, label: string, page: Page, sub?: SubPage): Command => ({id, label, perform: () => go(page, sub)});
    return [
      screen('summary', t('nav.summary'), 'summary'),
      screen('transfers', t('nav.transfers'), 'transfers'),
      screen('documents', t('nav.documents'), 'documents'),
      screen('folder', t('documents.add'), 'documents', 'folder-add'),
      screen('web', t('nav.web'), 'web'),
      screen('connections', t('nav.connections'), 'connections'),
      screen('luca', t('palette.luca'), 'connections', 'luca'),
      screen('sgk', t('palette.sgk'), 'connections', 'sgk'),
      screen('guide', t('nav.guide'), 'guide'),
      screen('settings', t('nav.settings'), 'settings'),
      screen('appearance', t('settings.nav_look'), 'settings', 'appearance'),
      screen('update', t('settings.nav_update'), 'settings', 'update'),
      screen('help', t('nav.help'), 'help'),
      {
        id: 'pause',
        label: t(m.paused ? 'settings.resume' : 'settings.pause'),
        perform: async () => {
          const p = await action(() => shell.pauseWatching(!m.paused));
          if (p !== undefined) m.setPaused(p);
        },
      },
    ];
  }, [go, action, m, t]);

  return (
    <CommandPalette
      isOpen={open}
      onOpenChange={setOpen}
      label={t('palette.title')}
      searchSource={createStaticSource(commands)}
      input={<CommandPaletteInput placeholder={t('palette.placeholder')} />}
      emptySearchText={t('palette.empty')}
      onValueChange={(id) => {
        setOpen(false);
        void commands.find((k) => k.id === id)?.perform();
      }}
    />
  );
}
