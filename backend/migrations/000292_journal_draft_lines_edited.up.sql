-- Fatura fişlerini yeni düzene göre yeniden kurma (#1160): elle düzenlenmiş
-- taslak fiş yeniden kurulmaz. lines_edited_at, fişin bir satırı elle
-- değiştirildiğinde (hesap kodu, tutar, açıklama, toplu hesap değişikliği)
-- yazılır; yeniden kurma bu fişleri atlar ve nedenini söyler.
--
-- Mevcut fişler: uygulanmış toplu hesap değişikliklerinin (#1154) satırları
-- bilinir, onların fişleri işaretlenir. Daha önce tek tek yapılan
-- düzeltmelerin izi yoktur; yeniden kurma onları fişin satırlarını faturayla
-- karşılaştırarak ayrıca yakalar. Bu göç veri silmez.

ALTER TABLE journal_drafts ADD COLUMN lines_edited_at TIMESTAMPTZ NULL;

UPDATE journal_drafts d
SET lines_edited_at = c.applied_at
FROM journal_account_changes c
CROSS JOIN LATERAL jsonb_array_elements(c.lines) l
WHERE c.status IN ('applied', 'undone')
  AND c.applied_at IS NOT NULL
  AND jsonb_typeof(c.lines) = 'array'
  AND (l ->> 'applied') = 'true'
  AND d.organization_id = c.organization_id
  AND d.engagement_id = c.engagement_id
  AND d.uuid::text = (l ->> 'draft_uuid')
  AND d.lines_edited_at IS NULL;
