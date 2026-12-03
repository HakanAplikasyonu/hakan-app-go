import {Badge} from '@astryxdesign/core/Badge';
import {Button} from '@astryxdesign/core/Button';
import {Globe, RefreshCw} from 'lucide-react';
import {useLanguage} from '../i18n';
import {useNavigation} from '../shell/navigation';
import {useHub} from '../hub';
import {Group, PageHeader, Row, useAction, useShortTime} from '../common';
import {shell} from '../tauri/shell';

export function Web() {
  const {t} = useLanguage();
  const action = useAction();
  const short = useShortTime();
  const {go} = useNavigation();
  const {office, setOffice, newDocuments, setNewDocuments, downloads} = useHub();
  const address = office?.web_url ? new URL(office.web_url).host : '';
  return (
    <>
      <PageHeader title={t('nav.web')} description={t('web.intro')} />
      <Group>
        <Row
          icon={Globe}
          title={address || t('web.no_address')}
          description={t(newDocuments ? 'web.new_docs' : office?.open ? 'web.is_open' : 'web.is_closed', {count: newDocuments})}
          end={
            <>
              {office?.open ? (
                <Button
                  label={t('web.reload')}
                  icon={<RefreshCw size={15} aria-hidden />}
                  clickAction={async () => {
                    const o = await action(shell.reloadOffice);
                    if (o) {
                      setOffice(o);
                      setNewDocuments(0);
                    }
                  }}
                />
              ) : null}
              <Button
                variant="primary"
                label={t(office?.open ? 'web.show' : 'web.open')}
                isDisabled={!address}
                clickAction={async () => {
                  const o = await action(shell.openOffice);
                  if (o) setOffice(o);
                }}
              />
            </>
          }
        />
      </Group>
      {downloads.length ? (
        <Group title={t('web.downloads')} end={<Button variant="ghost" size="sm" label={t('web.change_folder')} onClick={() => go('settings', 'app')} />}>
          {downloads.map((d, i) => (
            <Row
              key={`${d.at}-${i}`}
              title={<span className="file">{d.name}</span>}
              description={d.folder}
              end={<><span className="time">{short(d.at)}</span><Badge variant={d.ok ? 'success' : 'error'} label={t(d.ok ? 'web.saved' : 'web.failed')} /></>}
            />
          ))}
        </Group>
      ) : null}
    </>
  );
}
