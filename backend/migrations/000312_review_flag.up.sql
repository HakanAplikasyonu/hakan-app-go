-- İncelemeye işaretle (#1167, ay ekranı): ofis bir kaydı (fatura, masraf,
-- Z raporu, banka hareketi) "dikkat istiyor" diye işaretler. catalog.go ile
-- aynı; catalog_test.go denetler. Üretici control:review_flag; işaret
-- kaldırılınca uyarı kendiliğinden kapanır, uyarı çözülünce işaret kalkar.
INSERT INTO warning_codes (code, section, default_severity, default_params) VALUES
    ('REVIEW_FLAGGED', '3.3', 'warning', '{}');
