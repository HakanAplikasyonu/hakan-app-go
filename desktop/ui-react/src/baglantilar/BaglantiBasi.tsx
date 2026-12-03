import {Button} from '@astryxdesign/core/Button';
import {ArrowLeft} from 'lucide-react';
import type {ReactNode} from 'react';
import {useDil} from '../i18n';
import {useGezinme} from '../kabuk/gezinme';
import {SayfaBasi} from '../ortak';

/** Tek bağlantının sayfası: Bağlantılar'a dönüş ve başlık. */
export function BaglantiBasi({baslik, aciklama, uc}: {baslik: string; aciklama: string; uc?: ReactNode}) {
  const {t} = useDil();
  const {git} = useGezinme();
  return (
    <div className="alt-sayfa-basi">
      <Button variant="ghost" size="sm" label={t('nav.baglantilar')} icon={<ArrowLeft size={15} aria-hidden />} onClick={() => git('baglantilar')} />
      <SayfaBasi baslik={baslik} aciklama={aciklama} uc={uc} />
    </div>
  );
}
