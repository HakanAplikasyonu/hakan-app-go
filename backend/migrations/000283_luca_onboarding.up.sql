-- Luca'dan kurulum (ofis ilk kurulumu): yardımcının Luca firma listesinden
-- okuduğu VKN/TCKN'ler ve mükellef başına "hesap planını Luca'dan oku"
-- görevi.
--
-- 1. desktop_helper_settings.luca_company_tax_ids: Luca firma seçim
--    kutusundaki seçeneğin yazısında sağlama hanesi tutan bir VKN/TCKN
--    görünüyorsa {firma adı: VKN/TCKN}. Yalnız ofisin kendi Luca
--    listesidir; başka ofisle eşleştirilmez (D1b). Panel bununla Luca'da
--    olup HAKAN'da bağlı olmayan firmaları listeler. Firma seçerken asıl
--    doğrulama değişmez: yardımcı her görevde Luca başlığındaki Vergi No /
--    TC Kimlik No'yu okur.
-- 2. agent_tasks.kind 'luca_chart_read': yardımcı firmayı seçer, Luca'daki
--    "Hesap Planı Listesi" ekranını sınıf sınıf okur (yalnız sınıf süzgeci
--    ve "Sonraki Sayfa"; Luca'ya hiçbir şey yazmaz) ve listeyi gönderir.
--    Mükellef başına tek açık okuma.
-- 3. account_plan_imports.source_format 'luca_screen': mükellefin HAKAN'da
--    hiç hesap planı yoksa ve bütün sınıflar tam okunduysa okunan liste ilk
--    plan olarak yazılır. Yüklenmiş bir plan asla değiştirilmez.
--
-- Bu göç veri silmez.

ALTER TABLE desktop_helper_settings
    ADD COLUMN luca_company_tax_ids JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD CONSTRAINT chk_desktop_helper_settings_luca_company_tax_ids
        CHECK (jsonb_typeof(luca_company_tax_ids) = 'object');

ALTER TABLE agent_tasks DROP CONSTRAINT chk_agent_tasks_kind;
ALTER TABLE agent_tasks ADD CONSTRAINT chk_agent_tasks_kind
    CHECK (kind IN ('luca_cari_sync', 'luca_bulk_export', 'luca_trial_balance_export', 'luca_payroll_export',
                    'sgk_debt_clearance', 'luca_edefter_check', 'luca_chart_read'));

CREATE UNIQUE INDEX uq_agent_tasks_chart_read_open ON agent_tasks (engagement_id)
    WHERE kind = 'luca_chart_read' AND status IN ('queued', 'claimed', 'waiting_user', 'running');

ALTER TABLE account_plan_imports DROP CONSTRAINT chk_account_plan_imports_format;
ALTER TABLE account_plan_imports ADD CONSTRAINT chk_account_plan_imports_format
    CHECK (source_format IN ('xlsx', 'csv', 'luca_screen'));
