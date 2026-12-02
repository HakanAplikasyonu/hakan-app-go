-- 000266 geri alınır: tahakkuk kaynağı sütunu kaldırılır (bordroya bağlı
-- satırlar yeniden bordrodan sayılır).
ALTER TABLE sgk_premiums DROP CONSTRAINT IF EXISTS chk_sgk_premiums_accrual_source;
ALTER TABLE sgk_premiums DROP COLUMN IF EXISTS accrual_source;
