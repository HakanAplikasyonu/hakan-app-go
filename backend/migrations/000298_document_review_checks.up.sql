-- Belge inceleme kontrolleri (#1167, muhasebe ofisi talebi). catalog.go ile
-- aynı; catalog_test.go denetler. Eşikler ofis uyarı ayarlarında
-- (warning_rule_configs) tutulur, mükellef (engagement) katmanında ezilebilir.
--   HIGH_AMOUNT: fatura / masraf tutarı amount_limit'in üstünde (null:
--     kapalı; ofis tutar girince çalışır). Üretici control:document_review.
--   BLACKLISTED_PARTY: karşı tarafın VKN / TCKN'si ofisin kara listesinde
--     (parties: [{tax_id, reason}]); belge toplu / otomatik adımlara girmez.
--   ROUNDING_DIFFERENCE: fiş oluşturulurken kalan kuruş farkı tolerance'ı
--     aşıyor (varsayılan 0,10 TL); fiş oluşturulmadı. Üretici control:rounding.
INSERT INTO warning_codes (code, section, default_severity, default_params) VALUES
    ('HIGH_AMOUNT',         '3.3', 'warning', '{"amount_limit": null}'),
    ('BLACKLISTED_PARTY',   '3.3', 'blocker', '{"parties": []}'),
    ('ROUNDING_DIFFERENCE', '3.3', 'warning', '{"tolerance": "0.10"}');
