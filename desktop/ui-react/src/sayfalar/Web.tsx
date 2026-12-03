import {Badge} from '@astryxdesign/core/Badge';
import {Button} from '@astryxdesign/core/Button';
import {Globe, RefreshCw} from 'lucide-react';
import {useDil} from '../i18n';
import {useGezinme} from '../kabuk/gezinme';
import {useMerkez} from '../merkez';
import {Grup, SayfaBasi, Satir, useIslem, useKisaZaman} from '../ortak';
import {kabuk} from '../tauri/kabuk';

export function Web() {
  const {t} = useDil();
  const islem = useIslem();
  const kisa = useKisaZaman();
  const {git} = useGezinme();
  const {ofis, setOfis, yeniBelge, setYeniBelge, indirilenler} = useMerkez();
  const adres = ofis?.web_url ? new URL(ofis.web_url).host : '';
  return (
    <>
      <SayfaBasi baslik={t('nav.web')} aciklama={t('web.intro')} />
      <Grup>
        <Satir
          ikon={Globe}
          baslik={adres || t('web.no_address')}
          aciklama={t(yeniBelge ? 'web.new_docs' : ofis?.open ? 'web.is_open' : 'web.is_closed', {count: yeniBelge})}
          uc={
            <>
              {ofis?.open ? (
                <Button
                  label={t('web.reload')}
                  icon={<RefreshCw size={15} aria-hidden />}
                  clickAction={async () => {
                    const o = await islem(kabuk.ofisYenile);
                    if (o) {
                      setOfis(o);
                      setYeniBelge(0);
                    }
                  }}
                />
              ) : null}
              <Button
                variant="primary"
                label={t(ofis?.open ? 'web.show' : 'web.open')}
                isDisabled={!adres}
                clickAction={async () => {
                  const o = await islem(kabuk.ofisAc);
                  if (o) setOfis(o);
                }}
              />
            </>
          }
        />
      </Grup>
      {indirilenler.length ? (
        <Grup baslik={t('web.downloads')} uc={<Button variant="ghost" size="sm" label={t('web.change_folder')} onClick={() => git('ayarlar', 'uygulama')} />}>
          {indirilenler.map((d, i) => (
            <Satir
              key={`${d.at}-${i}`}
              baslik={<span className="dosya">{d.name}</span>}
              aciklama={d.folder}
              uc={<><span className="zaman">{kisa(d.at)}</span><Badge variant={d.ok ? 'success' : 'error'} label={t(d.ok ? 'web.saved' : 'web.failed')} /></>}
            />
          ))}
        </Grup>
      ) : null}
    </>
  );
}
