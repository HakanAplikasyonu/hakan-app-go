-- SGK tahakkukunun kaynağı (denetim-sgk K1).
--
-- Bugüne kadar bordro yüklenince dönemin SGK tahakkuku bordrodan hesaplanıp
-- yazılıyordu ve müşavir bu tutarı düzeltemiyordu. MUHSGK önizlemesindeki
-- "SGK tahakkuku bordrodan farklı" denetimi böylece bordroyu kendisiyle
-- karşılaştırıyordu.
--
-- accrual_source:
--   payroll : tutarlar bordrodan hesaplandı (tahmin). Bordro yeniden
--             yüklenince güncellenir.
--   manual  : tutarlar SGK tahakkuk fişinden elle girildi. Bordro yeniden
--             yüklense de değişmez; MUHSGK bordroyu bu tutarla karşılaştırır.
--
-- Mevcut satırlar: bordroya bağlı olanlar payroll, diğerleri (elle girilen
-- ya da bordrosu silinmiş) manual. Veri silen adım yoktur.
-- Sahip FORCE altında: satır değiştiren adım sistem kipinde (DATABASE_RULES).
SET LOCAL app.system = 'on';

ALTER TABLE sgk_premiums ADD COLUMN accrual_source TEXT NOT NULL DEFAULT 'manual';
UPDATE sgk_premiums SET accrual_source = 'payroll' WHERE payroll_run_id IS NOT NULL;
ALTER TABLE sgk_premiums ADD CONSTRAINT chk_sgk_premiums_accrual_source
    CHECK (accrual_source IN ('payroll', 'manual'));
