import {AlertDialog} from '@astryxdesign/core/AlertDialog';
import {Button} from '@astryxdesign/core/Button';
import {IconButton} from '@astryxdesign/core/IconButton';
import {RadioList, RadioListItem} from '@astryxdesign/core/RadioList';
import {Selector} from '@astryxdesign/core/Selector';
import {Switch} from '@astryxdesign/core/Switch';
import {ArrowDown, ArrowUp} from 'lucide-react';
import {useState} from 'react';
import {CARDS, MENU_ORDER, DEFAULT_LAYOUT, useLayout, type Layout as LayoutRecord} from '../layout';
import {useLanguage} from '../i18n';
import type {Page} from '../shell/navigation';
import {Group, Row} from '../common';

/** Hazır düzenler: işe göre menüde kalanlar ve açılış ekranı. */
const READY: Record<'full' | 'document' | 'transfer', Partial<LayoutRecord>> = {
  full: DEFAULT_LAYOUT,
  document: {order: ['documents', 'web', 'transfers', 'connections', 'guide'], hidden: ['transfers', 'guide'], cards: ['status', 'numbers', 'recent'], landing: 'documents'},
  transfer: {order: ['transfers', 'web', 'connections', 'documents', 'guide'], hidden: [], cards: ['status', 'task', 'numbers', 'recent'], landing: 'transfers'},
};
const same = (d: LayoutRecord, h: Partial<LayoutRecord>) => (Object.keys(h) as (keyof LayoutRecord)[]).every((k) => k === 'narrow' || JSON.stringify(d[k]) === JSON.stringify(h[k]));

export function Layout() {
  const {t} = useLanguage();
  const {layout, change} = useLayout();
  const [ask, setAsk] = useState(false);
  const move = (s: Page, direction: -1 | 1) => {
    const order = [...layout.order];
    const i = order.indexOf(s);
    const j = i + direction;
    if (j < 0 || j >= order.length) return;
    [order[i], order[j]] = [order[j]!, order[i]!];
    change({order});
  };
  const visible = ['summary', ...layout.order.filter((s) => !layout.hidden.includes(s))] as Page[];
  const selected = (Object.keys(READY) as (keyof typeof READY)[]).find((h) => same(layout, READY[h])) ?? '';
  return (
    <>
      <RadioList containerClassName="options described" label={t('layout.ready')} orientation="horizontal" value={selected} onChange={(v) => change(READY[v as keyof typeof READY])}>
        {(['full', 'document', 'transfer'] as const).map((h) => (
          <RadioListItem key={h} value={h} label={t(`layout.ready_${h}`)} description={t(`layout.ready_${h}_note`)} />
        ))}
      </RadioList>
      <Group title={t('layout.menu')} description={t('layout.menu_note')}>
        {layout.order.map((s, i) => (
          <Row
            key={s}
            title={t(`nav.${s}`)}
            end={
              <>
                <IconButton variant="ghost" label={t('layout.up', {name: t(`nav.${s}`)})} icon={<ArrowUp size={16} aria-hidden />} isDisabled={i === 0} onClick={() => move(s, -1)} />
                <IconButton variant="ghost" label={t('layout.down', {name: t(`nav.${s}`)})} icon={<ArrowDown size={16} aria-hidden />} isDisabled={i === MENU_ORDER.length - 1} onClick={() => move(s, 1)} />
                <Switch
                  label={t('layout.show', {name: t(`nav.${s}`)})}
                  isLabelHidden
                  value={!layout.hidden.includes(s)}
                  onChange={(open) =>
                    change({
                      hidden: open ? layout.hidden.filter((g) => g !== s) : [...layout.hidden, s],
                      // Gizlenen ekran açılış ekranı olarak kalmaz.
                      ...(!open && layout.landing === s ? {landing: 'summary' as const} : {}),
                    })
                  }
                />
              </>
            }
          />
        ))}
      </Group>
      <Group title={t('layout.summary')}>
        {CARDS.map((k) => (
          <Row
            key={k}
            title={t(`layout.card_${k}`)}
            end={<Switch label={t(`layout.card_${k}`)} isLabelHidden value={layout.cards.includes(k)} onChange={(open) => change({cards: CARDS.filter((x) => (x === k ? open : layout.cards.includes(x)))})} />}
          />
        ))}
      </Group>
      <Group>
        <Row
          title={t('layout.start')}
          description={t('layout.start_note')}
          end={<Selector label={t('layout.start')} isLabelHidden width={190} value={layout.landing} options={visible.map((s) => ({value: s, label: t(`nav.${s}`)}))} onChange={(v) => change({landing: v as Page})} />}
        />
        <Row title={t('layout.reset')} description={t('layout.reset_note')} end={<Button label={t('layout.reset_do')} onClick={() => setAsk(true)} />} />
      </Group>
      <AlertDialog
        isOpen={ask}
        onOpenChange={setAsk}
        title={t('layout.reset')}
        description={t('layout.reset_body')}
        cancelLabel={t('common.cancel')}
        actionLabel={t('layout.reset_do')}
        actionVariant="primary"
        onAction={() => {
          change(DEFAULT_LAYOUT);
          setAsk(false);
        }}
      />
    </>
  );
}
