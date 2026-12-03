import {Heading} from '@astryxdesign/core/Heading';
import {useToast} from '@astryxdesign/core/Toast';
import type {LucideIcon} from 'lucide-react';
import {useCallback, type ReactNode} from 'react';
import {errorText} from './errors';
import {useLanguage, type MessageKey} from './i18n';

/** Bölüm başlığı: ne olduğu, tek cümle ve varsa asıl eylem. */
export function PageHeader({title, description, end}: {title: string; description?: string; end?: ReactNode}) {
  return (
    <header className="page-header">
      <div>
        <Heading level={1}>{title}</Heading>
        {description ? <p>{description}</p> : null}
      </div>
      {end}
    </header>
  );
}

/** Başlığı dışarıda, satırları tek yüzeyde duran ayar grubu. */
export function Group({title, description, end, children}: {title?: string; description?: string; end?: ReactNode; children: ReactNode}) {
  return (
    <section className="group">
      {title ? (
        <div className="group-header">
          <Heading level={2}>{title}</Heading>
          {end}
        </div>
      ) : null}
      <div className="group-surface">{children}</div>
      {description ? <p className="group-note">{description}</p> : null}
    </section>
  );
}

/** İkonlu ayar satırı: solda ne olduğu, sağda denetimi. */
export function Row({icon: Icon, title, description, end, sub}: {icon?: LucideIcon; title: ReactNode; description?: ReactNode; end?: ReactNode; sub?: ReactNode}) {
  return (
    <div className="row">
      {Icon ? (
        <span className="row-icon">
          <Icon size={17} strokeWidth={1.9} aria-hidden />
        </span>
      ) : null}
      <div className="row-text">
        <span className="row-title">{title}</span>
        {description ? <span className="row-description">{description}</span> : null}
        {sub}
      </div>
      {end ? <div className="row-end">{end}</div> : null}
    </div>
  );
}

/**
 * Kabuk çağrısını yürütür: hata bildirim olarak görünür, başarıda istenirse
 * ileti gösterilir. Çağrı başarısızsa `undefined` döner.
 */
export function useAction() {
  const {t, language} = useLanguage();
  const notify = useToast();
  return useCallback(
    async <T,>(run: () => Promise<T>, success?: MessageKey): Promise<T | undefined> => {
      try {
        const result = await run();
        if (success) notify({body: t(success)});
        return result;
      } catch (e) {
        notify({body: errorText(e, t, language), type: 'error'});
        return undefined;
      }
    },
    [notify, language, t],
  );
}

/** Bugünse saat, dünse "dün", eskiyse tarih. */
export function useShortTime() {
  const {t, language} = useLanguage();
  return useCallback(
    (iso?: string | null) => {
      const d = iso ? new Date(iso) : null;
      if (!d || Number.isNaN(d.getTime()) || d.getFullYear() < 2000) return '';
      const yesterday = new Date();
      if (d.toDateString() === yesterday.toDateString()) return d.toLocaleTimeString(language, {timeStyle: 'short'});
      yesterday.setDate(yesterday.getDate() - 1);
      if (d.toDateString() === yesterday.toDateString()) return t('common.yesterday');
      return d.toLocaleDateString(language, {day: 'numeric', month: 'short'});
    },
    [language, t],
  );
}
