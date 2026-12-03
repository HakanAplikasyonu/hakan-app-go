import {Button} from '@astryxdesign/core/Button';
import {ArrowLeft} from 'lucide-react';
import type {ReactNode} from 'react';
import {useLanguage} from '../i18n';
import {useNavigation} from '../shell/navigation';
import {PageHeader} from '../common';

/** Tek bağlantının sayfası: Bağlantılar'a dönüş ve başlık. */
export function ConnectionHeader({title, description, end}: {title: string; description: string; end?: ReactNode}) {
  const {t} = useLanguage();
  const {go} = useNavigation();
  return (
    <div className="subpage-header">
      <Button variant="ghost" size="sm" label={t('nav.connections')} icon={<ArrowLeft size={15} aria-hidden />} onClick={() => go('connections')} />
      <PageHeader title={title} description={description} end={end} />
    </div>
  );
}
