import {useDil} from '../i18n';
import {SayfaBasi} from '../ortak';

export function Rehber() {
  const {t} = useDil();
  return <SayfaBasi baslik={t('nav.rehber')} />;
}
