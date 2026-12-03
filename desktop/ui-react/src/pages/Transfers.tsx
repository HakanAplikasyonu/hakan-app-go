import {Button} from '@astryxdesign/core/Button';
import {EmptyState} from '@astryxdesign/core/EmptyState';
import {SegmentedControl, SegmentedControlItem} from '@astryxdesign/core/SegmentedControl';
import {Switch} from '@astryxdesign/core/Switch';
import {useState} from 'react';
import {useLanguage} from '../i18n';
import {useNavigation} from '../shell/navigation';
import {ProblemList} from '../shell/ProblemList';
import {EmptyCrown} from '../brand/Crown';
import {useHub} from '../hub';
import {Group, PageHeader, Row, useAction} from '../common';
import {shell} from '../tauri/shell';
import {TransferRow, RunningTask, useTransfers} from './transferText';

export function Transfers() {
  const {t} = useLanguage();
  const action = useAction();
  const {go} = useNavigation();
  const {helper, setHelper, lucaLogin} = useHub();
  const transfers = useTransfers();
  const [filter, setFilter] = useState('all');
  const list = filter === 'all' ? transfers : transfers.filter((a) => a.color === 'error' || a.color === 'warning');
  const consent = !!helper?.office?.consent;
  const installed = consent && (lucaLogin?.saved || helper?.enabled || !!transfers.length);
  const running = helper?.current;

  return (
    <>
      <PageHeader title={t('nav.transfers')} description={t('transfers.intro')} />
      <ProblemList places={['luca', 'sgk']} />
      <RunningTask />
      {installed ? (
        <Group>
          <Row
            title={t('transfers.accept')}
            description={helper?.map?.placeholder ? t('transfers.not_open') : helper?.enabled ? helper.note || t('transfers.accept_on') : t('transfers.accept_off')}
            end={
              <Switch
                label={t('transfers.accept')}
                isLabelHidden
                value={!!helper?.enabled}
                isDisabled={!!running}
                changeAction={async (open) => {
                  const y = await action(open ? shell.openLuca : shell.closeLuca);
                  if (y) setHelper(y);
                }}
              />
            }
          />
        </Group>
      ) : null}
      {transfers.length ? (
        <Group
          title={t('transfers.list')}
          end={
            <SegmentedControl label={t('transfers.filter')} size="sm" value={filter} onChange={setFilter}>
              <SegmentedControlItem value="all" label={t('transfers.all')} />
              <SegmentedControlItem value="problematic" label={t('transfers.unfinished')} />
            </SegmentedControl>
          }
        >
          {list.length ? list.map((a) => <TransferRow key={a.id} a={a} />) : <Row title={t('transfers.none_unfinished')} />}
        </Group>
      ) : running ? null : installed ? (
        <EmptyState className="empty" icon={<EmptyCrown />} title={t('transfers.empty')} description={t('transfers.empty_note')} actions={<Button label={t('transfers.open_web')} variant="primary" onClick={() => go('web')} />} />
      ) : (
        <EmptyState className="empty" icon={<EmptyCrown />} title={t('transfers.setup_title')} description={t('transfers.setup_note')} actions={<Button label={t('transfers.setup')} variant="primary" onClick={() => go('connections', 'luca')} />} />
      )}
    </>
  );
}
