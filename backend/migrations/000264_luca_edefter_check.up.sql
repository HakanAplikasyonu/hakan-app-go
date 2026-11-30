-- Luca'da e-Defter uyumu kontrolü (salt okuma). Ofis bir mükellef ve ay için
-- "e-Defter uyumu kontrol et" der; görev ofisteki masaüstü Luca yardımcısına
-- gider. Yardımcı Luca'da yalnızca listeleme ekranını açar ve e-Defter'e
-- uyumsuz fiş sayısını (varsa mükerrer kayıt denetiminin sonucunu) okur;
-- Luca'da hiçbir şeyi yazmaz, kaydetmez, düzeltmez. e-Defter gönderimi
-- Nilvera ile yapılır; Luca e-Defter masaüstü uygulaması ve imza kapsam dışı.
--
-- Bu göç veri silmez: yalnızca tür listesi genişler, boş bir sütun ve
-- kısıtlar eklenir.

ALTER TABLE agent_tasks DROP CONSTRAINT chk_agent_tasks_kind;
ALTER TABLE agent_tasks ADD CONSTRAINT chk_agent_tasks_kind
    CHECK (kind IN ('luca_cari_sync', 'luca_bulk_export', 'luca_trial_balance_export', 'luca_payroll_export',
                    'sgk_debt_clearance', 'luca_edefter_check'));

-- Yardımcının okuduğu sonuç: {uncompliant_count, duplicate_count?,
-- details?[]}. Yalnızca e-Defter kontrolünde dolar; sır ya da kişisel veri yok.
ALTER TABLE agent_tasks ADD COLUMN edefter_result JSONB NULL;

ALTER TABLE agent_tasks ADD CONSTRAINT chk_agent_tasks_edefter_result
    CHECK (edefter_result IS NULL OR (kind = 'luca_edefter_check' AND jsonb_typeof(edefter_result) = 'object'));
ALTER TABLE agent_tasks ADD CONSTRAINT chk_agent_tasks_edefter_period
    CHECK (kind <> 'luca_edefter_check' OR period IS NOT NULL);

-- Aynı mükellef + ayın tek açık kontrolü (409 EDEFTER_CHECK_OPEN).
CREATE UNIQUE INDEX uq_agent_tasks_edefter_open ON agent_tasks (engagement_id, period)
    WHERE kind = 'luca_edefter_check' AND status IN ('queued', 'claimed', 'waiting_user', 'running');
