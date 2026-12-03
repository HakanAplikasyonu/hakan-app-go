// Luca ve SGK ekranlarını tanıtma: kullanıcı ekranı kendisi açar, HAKAN
// yalnızca yapısını okur. Gönderilmeden önce içerik gösterilir.
import {AlertDialog} from '@astryxdesign/core/AlertDialog';
import {Badge} from '@astryxdesign/core/Badge';
import {Banner} from '@astryxdesign/core/Banner';
import {Button} from '@astryxdesign/core/Button';
import {Dialog, DialogHeader} from '@astryxdesign/core/Dialog';
import {useToast} from '@astryxdesign/core/Toast';
import {ScanLine} from 'lucide-react';
import {useState} from 'react';
import {useDil} from '../i18n';
import {klasorAdi, useMerkez} from '../merkez';
import {Grup, Satir, useIslem} from '../ortak';
import {kabuk} from '../tauri/kabuk';
import type {TanitmaOnizleme, TanitmaOzeti} from '../tauri/turler';

export function EkranTanitma() {
  const {t} = useDil();
  const bildir = useToast();
  const islem = useIslem();
  const {yardimci, setYardimci} = useMerkez();
  const [onizleme, setOnizleme] = useState<TanitmaOnizleme>();
  const [ozet, setOzet] = useState<TanitmaOzeti>();
  const [bitirSorusu, setBitirSorusu] = useState(false);
  const d = yardimci?.discovery;
  if (!yardimci) return null;

  const baslat = async (site: 'luca' | 'sgk') => {
    const y = await islem(() => kabuk.tanitmaBaslat(site));
    if (y) setYardimci(y);
  };
  if (!d?.active) {
    return (
      <Grup baslik={t('help.teach')} aciklama={yardimci.discovery_notice}>
        <Satir
          ikon={ScanLine}
          baslik={t('help.teach_what')}
          aciklama={t(yardimci.current ? 'help.teach_busy' : 'help.teach_note')}
          uc={
            <>
              <Button label="Luca" isDisabled={!!yardimci.current} clickAction={() => baslat('luca')} />
              <Button label="SGK" isDisabled={!!yardimci.current} clickAction={() => baslat('sgk')} />
            </>
          }
        />
      </Grup>
    );
  }

  const adimlar = d.steps ?? [];
  const kayitli = adimlar.filter((a) => a.captured).length;
  const bitir = async () => {
    const y = await islem(kabuk.tanitmaBitir);
    if (y) setYardimci(y);
    setBitirSorusu(false);
  };
  return (
    <>
      <Grup
        baslik={t('help.teach')}
        uc={<Badge variant={kayitli === adimlar.length ? 'success' : 'info'} label={t('help.teach_count', {done: kayitli, total: adimlar.length})} />}
        aciklama={t('help.teach_paused')}
      >
        {d.message ? <Banner status="info" title={d.message} /> : null}
        {adimlar.map((a) => (
          <Satir
            key={a.key}
            baslik={a.title}
            aciklama={a.warning || a.hint}
            uc={
              <>
                {a.captured ? <Badge variant="success" label={t('help.teach_saved')} /> : null}
                <Button
                  variant={a.captured ? 'ghost' : 'secondary'}
                  label={t(a.captured ? 'help.teach_again' : 'help.teach_save')}
                  clickAction={async () => setOnizleme(await islem(() => kabuk.tanitmaOnizle(a.key)))}
                />
              </>
            }
          />
        ))}
        <div className="dugmeler grup-alti">
          <Button variant="primary" label={t('help.teach_review')} isDisabled={!kayitli} clickAction={async () => setOzet(await islem(kabuk.tanitmaOzeti))} />
          <Button
            label={t('help.teach_file')}
            isDisabled={!kayitli}
            clickAction={async () => {
              const yol = await islem(() => kabuk.tanitmaDosyaya(d.site ?? 'luca'));
              if (yol) bildir({body: t('help.teach_filed', {name: klasorAdi(yol)})});
            }}
          />
          <Button variant="ghost" label={t('help.teach_finish')} clickAction={() => (kayitli && !d.sent_uuid ? setBitirSorusu(true) : bitir())} />
        </div>
      </Grup>

      <AlertDialog
        isOpen={!!onizleme}
        onOpenChange={(a) => {
          if (!a) setOnizleme(undefined);
        }}
        title={onizleme?.screen_title || onizleme?.heading || t('help.teach_untitled')}
        description={[t('help.teach_step', {step: onizleme?.step_title ?? ''}), onizleme?.menu_path?.length ? t('help.teach_menu', {path: onizleme.menu_path.join(' > ')}) : '', onizleme?.warning].filter(Boolean).join(' ')}
        cancelLabel={t('common.cancel')}
        actionLabel={t(onizleme?.duplicate_of ? 'help.teach_save_anyway' : 'help.teach_save')}
        onAction={async () => {
          if (!onizleme) return;
          const y = await islem(() => kabuk.tanitmaKaydet(onizleme.step, onizleme.token), 'help.teach_saved_ok');
          if (y) setYardimci(y);
          setOnizleme(undefined);
        }}
      />
      <AlertDialog isOpen={bitirSorusu} onOpenChange={setBitirSorusu} title={t('help.teach_finish_title')} description={t('help.teach_finish_body')} cancelLabel={t('common.cancel')} actionLabel={t('help.teach_finish')} onAction={bitir} />
      <Dialog className="form-penceresi" isOpen={!!ozet} onOpenChange={(a) => (a ? undefined : setOzet(undefined))} width={640} padding={0}>
        <DialogHeader className="form-basi" title={t('help.teach_review')} subtitle={t('help.teach_sum', {count: ozet?.screens ?? 0, kb: Math.max(1, Math.round((ozet?.bytes ?? 0) / 1024))})} onOpenChange={() => setOzet(undefined)} />
        <div className="onizleme-metni">
          <pre>{ozet?.preview}</pre>
          <div className="dugmeler saga">
            <Button variant="ghost" size="lg" label={t('common.cancel')} onClick={() => setOzet(undefined)} />
            <Button
              variant="primary"
              size="lg"
              label={t('help.teach_send')}
              clickAction={async () => {
                const r = await islem(kabuk.tanitmaGonder, 'help.teach_sent');
                if (r) setYardimci(r.status);
                setOzet(undefined);
              }}
            />
          </div>
        </div>
      </Dialog>
    </>
  );
}
