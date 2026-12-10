-- Veri kaybı: fişlerin "elle düzenlendi" işareti silinir; yeniden kurma
-- elle düzenlenen fişleri yalnız faturayla karşılaştırarak ayırt eder.
ALTER TABLE journal_drafts DROP COLUMN IF EXISTS lines_edited_at;
