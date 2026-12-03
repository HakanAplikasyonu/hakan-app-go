import {AlertDialog} from '@astryxdesign/core/AlertDialog';
import {Button} from '@astryxdesign/core/Button';
import {FileCheck} from 'lucide-react';
import {useState} from 'react';
import {useLanguage} from '../i18n';
import {useHub} from '../hub';
import {Row, useAction} from '../common';
import {shell} from '../tauri/shell';

/** Ofis adına Luca'ya yazma izni: kim, ne zaman verdi; vermek ve geri almak. */
export function ConsentRow({why}: {why?: string}) {
  const {t, time} = useLanguage();
  const action = useAction();
  const {helper: y, setHelper: setY} = useHub();
  const [withdrawAsked, setWithdrawAsked] = useState(false);
  const consent = y?.office?.consent;
  return (
    <>
      <Row
        icon={FileCheck}
        title={t('settings.consent_title')}
        description={
          [
            consent
              ? t('settings.consent_given', {who: [consent.given_by_name, time(consent.given_at)].filter(Boolean).join(', ')})
              : t(y?.office?.known ? 'settings.consent_missing' : 'settings.consent_unknown'),
            why,
          ]
            .filter(Boolean)
            .join(consent ? '. ' : ' ')
        }
        end={
          consent ? (
            <Button label={t('settings.consent_withdraw')} variant="ghost" onClick={() => setWithdrawAsked(true)} />
          ) : y?.office?.known ? (
            <Button
              label={t('connections.consent_give')}
              variant="primary"
              clickAction={async () => {
                const next = await action(shell.giveConsent, 'problems.fixed_consent');
                if (next) setY(next);
              }}
            />
          ) : null
        }
      />
      <AlertDialog
        isOpen={withdrawAsked}
        onOpenChange={setWithdrawAsked}
        title={t('settings.consent_withdraw')}
        description={t('settings.consent_withdraw_body')}
        cancelLabel={t('common.cancel')}
        actionLabel={t('settings.consent_withdraw')}
        onAction={async () => {
          const next = await action(shell.withdrawConsent, 'settings.consent_withdrawn_ok');
          if (next) setY(next);
          setWithdrawAsked(false);
        }}
      />
    </>
  );
}
