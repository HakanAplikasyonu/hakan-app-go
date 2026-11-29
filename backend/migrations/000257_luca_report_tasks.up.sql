-- Luca'dan mizan ve bordro çekme (luca-ajan-sozlesme.md 1.6). Mali müşavir
-- mobil uygulamadan bir mükellef için "Luca'dan mizan çek" / "Luca'dan
-- bordro çek" der; görev ofisteki masaüstü Luca yardımcısına gider. Yardımcı
-- Luca'da yalnızca raporu listeler ve Excel'e aktarır (kayıt değiştirmez),
-- dosyayı HAKAN'a yükler; sunucu mevcut içe aktarmayla (ajan belgeleri →
-- mizan / bordro) okur.
--
--   luca_trial_balance_export: mizan, dönem başlangıç (period_start) – bitiş
--                              (period) ayı.
--   luca_payroll_export:       bordro, tek ay (period).
ALTER TABLE agent_tasks DROP CONSTRAINT chk_agent_tasks_kind;
ALTER TABLE agent_tasks ADD CONSTRAINT chk_agent_tasks_kind
    CHECK (kind IN ('luca_cari_sync', 'luca_bulk_export', 'luca_trial_balance_export', 'luca_payroll_export'));

-- Mizanın başlangıç ayı; diğer görevlerde boş.
ALTER TABLE agent_tasks ADD COLUMN period_start TEXT NOT NULL DEFAULT '';
-- Yardımcının yüklediği dosya (agent_documents) ve içe aktarmanın sonucu
-- (mizan içe aktarımı ya da bordro dönemi uuid'i).
ALTER TABLE agent_tasks ADD COLUMN agent_document_id BIGINT NULL REFERENCES agent_documents (id) ON DELETE SET NULL;
ALTER TABLE agent_tasks ADD COLUMN result_uuid UUID NULL;

ALTER TABLE agent_tasks ADD CONSTRAINT chk_agent_tasks_period_start
    CHECK (period_start = '' OR (period_start ~ '^[0-9]{4}-(0[1-9]|1[0-2])$' AND period IS NOT NULL
                                 AND left(period_start, 4) = left(period, 4) AND period_start <= period));
ALTER TABLE agent_tasks ADD CONSTRAINT chk_agent_tasks_report_period
    CHECK (kind NOT IN ('luca_trial_balance_export', 'luca_payroll_export') OR period IS NOT NULL);
ALTER TABLE agent_tasks ADD CONSTRAINT chk_agent_tasks_report_start
    CHECK (kind = 'luca_trial_balance_export' OR period_start = '');

-- Aynı mükellef + tür + dönemin tek açık rapor görevi (409 REPORT_OPEN).
CREATE UNIQUE INDEX uq_agent_tasks_report_open ON agent_tasks (engagement_id, kind, period, period_start)
    WHERE kind IN ('luca_trial_balance_export', 'luca_payroll_export')
      AND status IN ('queued', 'claimed', 'waiting_user', 'running');
CREATE INDEX idx_agent_tasks_agent_document ON agent_tasks (agent_document_id) WHERE agent_document_id IS NOT NULL;
