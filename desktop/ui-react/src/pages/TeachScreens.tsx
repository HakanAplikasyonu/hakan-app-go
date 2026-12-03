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
import {noteText, useLanguage} from '../i18n';
import {folderName, useHub} from '../hub';
import {Group, Row, useAction} from '../common';
import {shell} from '../tauri/shell';
import type {TeachPreview, TeachSummary} from '../tauri/types';

export function TeachScreens() {
  const {t} = useLanguage();
  const notify = useToast();
  const action = useAction();
  const {helper, setHelper} = useHub();
  const [preview, setPreview] = useState<TeachPreview>();
  const [summary, setSummary] = useState<TeachSummary>();
  const [finishAsked, setFinishAsked] = useState(false);
  const d = helper?.discovery;
  if (!helper) return null;

  const start = async (site: 'luca' | 'sgk') => {
    const y = await action(() => shell.startTeaching(site));
    if (y) setHelper(y);
  };
  if (!d?.active) {
    return (
      <Group title={t('help.teach')} description={noteText(t, helper.discovery_notice_note, helper.discovery_notice)}>
        <Row
          icon={ScanLine}
          title={t('help.teach_what')}
          description={t(helper.current ? 'help.teach_busy' : 'help.teach_note')}
          end={
            <>
              <Button label="Luca" isDisabled={!!helper.current} clickAction={() => start('luca')} />
              <Button label="SGK" isDisabled={!!helper.current} clickAction={() => start('sgk')} />
            </>
          }
        />
      </Group>
    );
  }

  const steps = d.steps ?? [];
  const saved = steps.filter((a) => a.captured).length;
  const finish = async () => {
    const y = await action(shell.stopTeaching);
    if (y) setHelper(y);
    setFinishAsked(false);
  };
  return (
    <>
      <Group
        title={t('help.teach')}
        end={<Badge variant={saved === steps.length ? 'success' : 'info'} label={t('help.teach_count', {done: saved, total: steps.length})} />}
        description={t('help.teach_paused')}
      >
        {d.message ? <Banner status="info" title={noteText(t, d.message_note, d.message)} /> : null}
        {steps.map((a) => (
          <Row
            key={a.key}
            title={a.title_note ? noteText(t, a.title_note, a.title) : a.title}
            description={noteText(t, a.warning_note, a.warning) || (a.hint_note ? noteText(t, a.hint_note, a.hint) : a.hint)}
            end={
              <>
                {a.captured ? <Badge variant="success" label={t('help.teach_saved')} /> : null}
                <Button
                  variant={a.captured ? 'ghost' : 'secondary'}
                  label={t(a.captured ? 'help.teach_again' : 'help.teach_save')}
                  clickAction={async () => setPreview(await action(() => shell.previewTeaching(a.key)))}
                />
              </>
            }
          />
        ))}
        <div className="buttons group-footer">
          <Button variant="primary" label={t('help.teach_review')} isDisabled={!saved} clickAction={async () => setSummary(await action(shell.teachingSummary))} />
          <Button
            label={t('help.teach_file')}
            isDisabled={!saved}
            clickAction={async () => {
              const path = await action(() => shell.saveTeachingFile(d.site ?? 'luca'));
              if (path) notify({body: t('help.teach_filed', {name: folderName(path)})});
            }}
          />
          <Button variant="ghost" label={t('help.teach_finish')} clickAction={() => (saved && !d.sent_uuid ? setFinishAsked(true) : finish())} />
        </div>
      </Group>

      <AlertDialog
        isOpen={!!preview}
        onOpenChange={(a) => {
          if (!a) setPreview(undefined);
        }}
        title={preview?.screen_title || preview?.heading || t('help.teach_untitled')}
        description={[t('help.teach_step', {step: preview?.step_title_note ? noteText(t, preview.step_title_note, preview.step_title) : (preview?.step_title ?? '')}), preview?.menu_path?.length ? t('help.teach_menu', {path: preview.menu_path.join(' > ')}) : '', noteText(t, preview?.warning_note, preview?.warning)].filter(Boolean).join(' ')}
        cancelLabel={t('common.cancel')}
        actionLabel={t(preview?.duplicate_of ? 'help.teach_save_anyway' : 'help.teach_save')}
        onAction={async () => {
          if (!preview) return;
          const y = await action(() => shell.captureTeaching(preview.step, preview.token), 'help.teach_saved_ok');
          if (y) setHelper(y);
          setPreview(undefined);
        }}
      />
      <AlertDialog isOpen={finishAsked} onOpenChange={setFinishAsked} title={t('help.teach_finish_title')} description={t('help.teach_finish_body')} cancelLabel={t('common.cancel')} actionLabel={t('help.teach_finish')} onAction={finish} />
      <Dialog className="form-dialog" isOpen={!!summary} onOpenChange={(a) => (a ? undefined : setSummary(undefined))} width={640} padding={0}>
        <DialogHeader className="form-header" title={t('help.teach_review')} subtitle={t('help.teach_sum', {count: summary?.screens ?? 0, kb: Math.max(1, Math.round((summary?.bytes ?? 0) / 1024))})} onOpenChange={() => setSummary(undefined)} />
        <div className="preview-text">
          <pre>{summary?.preview}</pre>
          <div className="buttons to-end">
            <Button variant="ghost" size="lg" label={t('common.cancel')} onClick={() => setSummary(undefined)} />
            <Button
              variant="primary"
              size="lg"
              label={t('help.teach_send')}
              clickAction={async () => {
                const r = await action(shell.sendTeaching, 'help.teach_sent');
                if (r) setHelper(r.status);
                setSummary(undefined);
              }}
            />
          </div>
        </div>
      </Dialog>
    </>
  );
}
