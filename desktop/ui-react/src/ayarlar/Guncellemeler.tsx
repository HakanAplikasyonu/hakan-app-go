import {Badge, type BadgeVariant} from '@astryxdesign/core/Badge';
import {Button} from '@astryxdesign/core/Button';
import {ProgressBar} from '@astryxdesign/core/ProgressBar';
import {Selector} from '@astryxdesign/core/Selector';
import {Switch} from '@astryxdesign/core/Switch';
import {GitBranch, Moon, RefreshCw} from 'lucide-react';
import {useState} from 'react';
import {useDil, type Cevir} from '../i18n';
import {kabuk} from '../tauri/kabuk';
import {useKabukDegeri, useKabukOlayi} from '../tauri/kancalar';
import type {Guncelleme, GuncellemeHali, Indirme} from '../tauri/turler';
import {Grup, SayfaBasi, Satir, useIslem} from './ortak';

const ROZET: Record<GuncellemeHali, BadgeVariant> = {
  disabled: 'neutral',
  idle: 'neutral',
  checking: 'neutral',
  up_to_date: 'success',
  available: 'info',
  downloading: 'info',
  installing: 'info',
  error: 'error',
};

function aciklama(g: Guncelleme, t: Cevir, zaman: (iso?: string | null) => string): string {
  if (!g.enabled) return g.disabled_reason || t('settings.up_disabled');
  const denetim = zaman(g.checked_at);
  const son = denetim ? ` ${t('settings.up_checked_at', {time: denetim})}` : '';
  switch (g.state) {
    case 'available':
      return [t('settings.up_available', {version: g.current}), g.notes].filter(Boolean).join(' ');
    case 'error':
      return (g.error || t('settings.up_error')) + son;
    case 'up_to_date':
      return t('settings.up_up_to_date', {version: g.current}) + son;
    case 'downloading':
      return t('settings.up_downloading', {version: g.available ?? ''});
    case 'installing':
      return t('settings.up_installing');
    case 'checking':
      return t('settings.up_checking');
    default:
      return t('settings.up_idle', {version: g.current});
  }
}

const boyut = (n: number) => (n >= 1048576 ? `${(n / 1048576).toFixed(1)} MB` : `${Math.max(1, Math.round(n / 1024))} KB`);

export function Guncellemeler() {
  const {t, zaman} = useDil();
  const islem = useIslem();
  const [g, setG] = useKabukDegeri(kabuk.guncelleme);
  const [indirme, setIndirme] = useState<Indirme>();
  useKabukOlayi('updater://status', setG);
  useKabukOlayi('updater://progress', setIndirme);
  if (!g) return null;

  const kuruluyor = g.state === 'downloading' || g.state === 'installing';
  const uygula = async (is: () => Promise<Guncelleme>) => {
    const yeni = await islem(is);
    if (yeni) setG(yeni);
  };

  const yeniSurum = g.state === 'available' || kuruluyor;
  return (
    <>
      <SayfaBasi baslik={t('settings.up_title')} />
      <section className="surum">
        <div className="surum-no">
          <strong>{yeniSurum ? g.available : g.current}</strong>
          <Badge variant={ROZET[g.state]} label={t(`settings.up_badge_${g.state}`)} />
        </div>
        <p aria-live="polite">{aciklama(g, t, zaman)}</p>
        {kuruluyor ? (
          <ProgressBar
            label={t('settings.up_progress')}
            value={indirme?.downloaded ?? 0}
            max={indirme?.total || 100}
            isIndeterminate={!indirme?.total}
            hasValueLabel
            formatValueLabel={(v, m) => `${boyut(v)} / ${boyut(m)}`}
          />
        ) : null}
        <div className="dugmeler">
          {yeniSurum ? (
            <Button
              label={t('settings.up_install')}
              variant="primary"
              size="lg"
              isDisabled={kuruluyor}
              clickAction={async () => {
                await islem(kabuk.guncellemeKur);
              }}
            />
          ) : null}
          <Button
            label={t('settings.up_check')}
            size="lg"
            icon={<RefreshCw size={15} aria-hidden />}
            isDisabled={!g.enabled || kuruluyor || g.state === 'checking'}
            clickAction={() => uygula(kabuk.guncellemeDenetle)}
          />
        </div>
      </section>
      <Grup>
        <Satir
          ikon={GitBranch}
          baslik={t('settings.up_channel')}
          aciklama={t('settings.up_channel_note')}
          uc={
            <Selector
              label={t('settings.up_channel')}
              isLabelHidden
              value={g.channel}
              isDisabled={!g.enabled}
              width={190}
              options={[
                {value: 'stable', label: t('settings.up_stable')},
                {value: 'beta', label: t('settings.up_beta')},
              ]}
              changeAction={(kanal) => uygula(() => kabuk.guncellemeKanali(kanal))}
            />
          }
        />
        <Satir
          ikon={Moon}
          baslik={t('settings.up_night')}
          aciklama={t('settings.up_night_note')}
          uc={
            <Switch
              label={t('settings.up_night')}
              isLabelHidden
              value={g.night_install ?? false}
              isDisabled={!g.enabled}
              changeAction={(acik) => uygula(() => kabuk.geceKurulumu(acik))}
            />
          }
        />
      </Grup>
    </>
  );
}
