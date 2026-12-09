-- 000281 geri alınır: kaldırılmış bağlantılar yeniden listelerde görünür
-- (durumları 'disabled', kimlik bilgileri silinmiş kalır).
ALTER TABLE source_connections DROP COLUMN IF EXISTS removed_at;
