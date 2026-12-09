-- Fatura olarak yüklenen fiş (muhasebecinin talebi). Fiş okunurken
-- (receipts usecase) masrafın üzerinde rozet olarak gösterilir; ofis uyarı
-- ayarlarından kapatılabilir. catalog.go ile aynı; catalog_test.go denetler.
--   RECEIPT_NO_BUYER: belge fatura (e-Fatura, e-Arşiv ya da kâğıt) ama
--     alıcısı yok / okunamadı. Üretici control:receipt_buyer.
--   RECEIPT_ALREADY_IN_INVOICES: masraf olarak yüklenen e-Fatura gelen
--     faturalarda zaten var (aynı ETTN ya da satıcı VKN + fatura no); masraf
--     ikinci kez işlenmesin. Üretici control:receipt_invoiced.
-- Belgenin türü (e-Fatura / e-Arşiv / fatura / fiş) masrafın okuma
-- alanlarında (expenses.ocr_fields document_kind) tutulur; sütun eklenmez.
INSERT INTO warning_codes (code, section, default_severity, default_params) VALUES
    ('RECEIPT_NO_BUYER',            '3.3', 'warning', '{}'),
    ('RECEIPT_ALREADY_IN_INVOICES', '3.3', 'warning', '{}');
