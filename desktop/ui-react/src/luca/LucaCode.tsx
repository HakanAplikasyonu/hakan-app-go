// Luca'nın giriş kodu: resim Luca'dan olduğu gibi gelir, kodu kullanıcı yazar,
// HAKAN Luca'ya iletir. Kod saklanmaz.
import {Button} from '@astryxdesign/core/Button';
import {Dialog, DialogHeader} from '@astryxdesign/core/Dialog';
import {Skeleton} from '@astryxdesign/core/Skeleton';
import {TextInput} from '@astryxdesign/core/TextInput';
import {useEffect, useRef, useState, type FormEvent} from 'react';
import {errorCode, errorText} from '../errors';
import {useLanguage} from '../i18n';
import {useHub} from '../hub';
import {useAction} from '../common';
import {shell} from '../tauri/shell';
import type {CodeChallenge} from '../tauri/types';

export function LucaCode() {
  const {codeOpen, setCodeOpen} = useHub();
  const {t} = useLanguage();
  return (
    <Dialog className="form-dialog" isOpen={codeOpen} onOpenChange={setCodeOpen} width={420} purpose="form" padding={0}>
      <DialogHeader className="form-header" title={t('connections.code_title')} subtitle={t('connections.code_note')} onOpenChange={setCodeOpen} />
      {codeOpen ? <CodeForm close={() => setCodeOpen(false)} /> : null}
    </Dialog>
  );
}

function CodeForm({close}: {close: () => void}) {
  const {t, language} = useLanguage();
  const action = useAction();
  const {setHelper} = useHub();
  const [challenge, setChallenge] = useState<CodeChallenge>();
  const [code, setCode] = useState('');
  const [error, setError] = useState('');
  const [writing, setWriting] = useState(false);
  const field = useRef<HTMLInputElement>(null);

  const show = (s: CodeChallenge, reason = '') => {
    setChallenge(s);
    setCode('');
    setError(reason);
    field.current?.focus();
  };

  useEffect(() => {
    let released = false;
    shell.lucaCode().then(
      (s) => !released && setChallenge(s),
      (e) => {
        if (released) return;
        // Kod bu arada Luca penceresinde yazılmış: soracak bir şey kalmadı.
        if (errorCode(e) === 'NO_LOGIN_CODE') close();
        else setError(errorText(e, t, language));
      },
    );
    return () => {
      released = true;
    };
    // Yalnız pencere açılınca sorulur.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const newPicture = async () => {
    try {
      show(await shell.renewLucaCode());
    } catch (e) {
      if (errorCode(e) === 'NO_LOGIN_CODE') close();
      else setError(errorText(e, t, language));
    }
  };

  const approve = async (e: FormEvent) => {
    e.preventDefault();
    if (writing || !challenge || !code.trim()) return;
    setWriting(true);
    try {
      const {result, next} = await shell.answerLucaCode(challenge.id, code.trim());
      if (next) show(next, result === 'wrong' ? t(next.kind === 'otp' ? 'connections.code_wrong_otp' : 'connections.code_wrong') : '');
      else {
        close();
        const y = await action(shell.lucaHelper, 'connections.code_ok');
        if (y) setHelper(y);
      }
    } catch (x) {
      const what = errorCode(x);
      if (what === 'NO_LOGIN_CODE') close();
      else {
        setError(errorText(x, t, language));
        if (what === 'LOGIN_CODE_STALE') {
          const s = await shell.lucaCode().catch(() => undefined);
          if (s) show(s, errorText(x, t, language));
        }
      }
    } finally {
      setWriting(false);
    }
  };

  const withPicture = challenge?.kind !== 'otp';
  return (
    <form className="single-form code-form" onSubmit={approve} autoComplete="off">
      {withPicture ? (
        <div className="code-picture">
          {challenge?.image ? <img src={challenge.image} alt={t('connections.code_image')} /> : <Skeleton width="100%" height={72} />}
          <Button type="button" variant="ghost" size="sm" label={t('connections.code_new')} isDisabled={!challenge || writing} clickAction={newPicture} />
        </div>
      ) : null}
      <TextInput
        ref={field}
        label={t(withPicture ? 'connections.code_label' : 'connections.code_label_otp')}
        value={code}
        onChange={setCode}
        size="lg"
        hasAutoFocus
        autoComplete="off"
        autoCapitalize="off"
        hasAutoCorrect={false}
        hasSpellCheck={false}
        inputMode={withPicture ? undefined : 'numeric'}
        status={error ? {type: 'error', message: error} : undefined}
      />
      <div className="buttons to-end">
        <Button type="button" label={t('connections.code_later')} variant="ghost" size="lg" onClick={close} />
        <Button type="submit" variant="primary" size="lg" label={t('connections.code_submit')} isLoading={writing} isDisabled={!challenge || !code.trim()} />
      </div>
    </form>
  );
}
