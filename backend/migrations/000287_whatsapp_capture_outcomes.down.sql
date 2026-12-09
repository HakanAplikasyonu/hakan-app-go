DROP INDEX IF EXISTS idx_whatsapp_captures_handled_by;
DROP INDEX IF EXISTS idx_whatsapp_captures_attention;
DROP TRIGGER IF EXISTS trg_whatsapp_captures_set_updated_at ON whatsapp_captures;
ALTER TABLE whatsapp_captures
    DROP CONSTRAINT IF EXISTS chk_whatsapp_captures_attempts,
    DROP CONSTRAINT IF EXISTS chk_whatsapp_captures_error_len,
    DROP CONSTRAINT IF EXISTS chk_whatsapp_captures_error,
    DROP CONSTRAINT IF EXISTS chk_whatsapp_captures_status,
    DROP COLUMN IF EXISTS updated_at,
    DROP COLUMN IF EXISTS handled_by,
    DROP COLUMN IF EXISTS handled_at,
    DROP COLUMN IF EXISTS attempts,
    DROP COLUMN IF EXISTS error_key,
    DROP COLUMN IF EXISTS error_code,
    DROP COLUMN IF EXISTS status;
