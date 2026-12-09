-- Kilitli döneme gelen entegratör belgesi (#1130, #1053 devamı).
--
-- UBL'i indi ama dönemi kilitli olduğu için faturası yazılmadı: içerik bir
-- değişiklik talebinde bekliyor ya da ofis bu içeriği daha önce reddetti.
-- Şimdiye kadar böyle bir belge 'ok' durumunda faturasız kalıyor, talep
-- reddedilince dönem açılsa bile bir daha indirilmiyordu. Artık ayrı bir
-- durumu var ('held'):
--   * talep onaylanınca belge faturasına bağlanır ve 'ok' olur;
--   * talep reddedildiyse (ya da hiç açılmadıysa) ve dönem açıldıysa sonraki
--     çekimde yeniden kuyruğa girer ('pending') ve fatura normal yoldan yazılır.
-- held_warnings: UBL eşlemesinin uyarıları; talep onaylanınca fatura için
-- yazılır (normal yolun yazdığı uyarılar).
ALTER TABLE entegrator_documents DROP CONSTRAINT chk_entegrator_documents_ubl_status;
ALTER TABLE entegrator_documents ADD CONSTRAINT chk_entegrator_documents_ubl_status
    CHECK (ubl_status IN ('pending', 'ok', 'failed', 'not_available', 'held'));

ALTER TABLE entegrator_documents ADD COLUMN held_warnings JSONB NULL;

-- Bugün talepte bekleyen ya da reddedilmiş belgeler: UBL'i inmiş, faturası yok.
UPDATE entegrator_documents SET ubl_status = 'held'
WHERE ubl_status = 'ok' AND invoice_id IS NULL;

CREATE INDEX idx_entegrator_documents_held ON entegrator_documents (connection_id, id)
    WHERE ubl_status = 'held';
