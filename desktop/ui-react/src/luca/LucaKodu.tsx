// Luca'nın giriş kodu: resim Luca'dan olduğu gibi gelir, kodu kullanıcı yazar,
// HAKAN Luca'ya iletir. Kod saklanmaz.
import {Button} from '@astryxdesign/core/Button';
import {Dialog, DialogHeader} from '@astryxdesign/core/Dialog';
import {Skeleton} from '@astryxdesign/core/Skeleton';
import {TextInput} from '@astryxdesign/core/TextInput';
import {useEffect, useRef, useState, type FormEvent} from 'react';
import {hataKodu, hataMetni} from '../hata';
import {useDil} from '../i18n';
import {useMerkez} from '../merkez';
import {useIslem} from '../ortak';
import {kabuk} from '../tauri/kabuk';
import type {KodSorusu} from '../tauri/turler';

export function LucaKodu() {
  const {kodAcik, setKodAcik} = useMerkez();
  const {t} = useDil();
  return (
    <Dialog className="form-penceresi" isOpen={kodAcik} onOpenChange={setKodAcik} width={420} purpose="form" padding={0}>
      <DialogHeader className="form-basi" title={t('connections.code_title')} subtitle={t('connections.code_note')} onOpenChange={setKodAcik} />
      {kodAcik ? <KodFormu kapat={() => setKodAcik(false)} /> : null}
    </Dialog>
  );
}

function KodFormu({kapat}: {kapat: () => void}) {
  const {t, dil} = useDil();
  const islem = useIslem();
  const {setYardimci} = useMerkez();
  const [soru, setSoru] = useState<KodSorusu>();
  const [kod, setKod] = useState('');
  const [hata, setHata] = useState('');
  const [yaziyor, setYaziyor] = useState(false);
  const alan = useRef<HTMLInputElement>(null);

  const goster = (s: KodSorusu, neden = '') => {
    setSoru(s);
    setKod('');
    setHata(neden);
    alan.current?.focus();
  };

  useEffect(() => {
    let birakildi = false;
    kabuk.lucaKodu().then(
      (s) => !birakildi && setSoru(s),
      (e) => {
        if (birakildi) return;
        // Kod bu arada Luca penceresinde yazılmış: soracak bir şey kalmadı.
        if (hataKodu(e) === 'NO_LOGIN_CODE') kapat();
        else setHata(hataMetni(e, t, dil));
      },
    );
    return () => {
      birakildi = true;
    };
    // Yalnız pencere açılınca sorulur.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const yeniResim = async () => {
    try {
      goster(await kabuk.lucaKoduYenile());
    } catch (e) {
      if (hataKodu(e) === 'NO_LOGIN_CODE') kapat();
      else setHata(hataMetni(e, t, dil));
    }
  };

  const onayla = async (e: FormEvent) => {
    e.preventDefault();
    if (yaziyor || !soru || !kod.trim()) return;
    setYaziyor(true);
    try {
      const {result, next} = await kabuk.lucaKoduYaz(soru.id, kod.trim());
      if (next) goster(next, result === 'wrong' ? t(next.kind === 'otp' ? 'connections.code_wrong_otp' : 'connections.code_wrong') : '');
      else {
        kapat();
        const y = await islem(kabuk.lucaYardimcisi, 'connections.code_ok');
        if (y) setYardimci(y);
      }
    } catch (x) {
      const ne = hataKodu(x);
      if (ne === 'NO_LOGIN_CODE') kapat();
      else {
        setHata(hataMetni(x, t, dil));
        if (ne === 'LOGIN_CODE_STALE') {
          const s = await kabuk.lucaKodu().catch(() => undefined);
          if (s) goster(s, hataMetni(x, t, dil));
        }
      }
    } finally {
      setYaziyor(false);
    }
  };

  const resimli = soru?.kind !== 'otp';
  return (
    <form className="tek-form kod-formu" onSubmit={onayla} autoComplete="off">
      {resimli ? (
        <div className="kod-resmi">
          {soru?.image ? <img src={soru.image} alt={t('connections.code_image')} /> : <Skeleton width="100%" height={72} />}
          <Button type="button" variant="ghost" size="sm" label={t('connections.code_new')} isDisabled={!soru || yaziyor} clickAction={yeniResim} />
        </div>
      ) : null}
      <TextInput
        ref={alan}
        label={t(resimli ? 'connections.code_label' : 'connections.code_label_otp')}
        value={kod}
        onChange={setKod}
        size="lg"
        hasAutoFocus
        autoComplete="off"
        autoCapitalize="off"
        hasAutoCorrect={false}
        hasSpellCheck={false}
        inputMode={resimli ? undefined : 'numeric'}
        status={hata ? {type: 'error', message: hata} : undefined}
      />
      <div className="dugmeler saga">
        <Button type="button" label={t('connections.code_later')} variant="ghost" size="lg" onClick={kapat} />
        <Button type="submit" variant="primary" size="lg" label={t('connections.code_submit')} isLoading={yaziyor} isDisabled={!soru || !kod.trim()} />
      </div>
    </form>
  );
}
