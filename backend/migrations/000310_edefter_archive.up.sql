-- e-Defter beyan takibi ve saklama (#1167, muhasebe ofisi talebi). Ofis
-- e-defteri entegratöründe imzalayıp gönderir; HAKAN imzalamaz, göndermez.
-- Gönderdikten sonra yevmiye, kebir ve GİB beratları her mükellef ve dönem
-- için HAKAN'da saklanır; ofis hangi mükellefin hangi dönemi tamam / eksik
-- tek bakışta görür.
--
--   ledger_files.berat_of: berat hangi defterin beratı (yevmiye / kebir).
--     Ocak 2025'ten beri kebirin kendisi değil yalnız beratı yüklenir; tamam
--     sayılmak için yevmiye + yevmiye beratı + kebir beratı gerekir.
--   ledger_files.tax_id: dosyadan okunan VKN / TCKN (boş: okunamadı).
--   ledger_settings.e_defter: mükellef e-defter tutuyor (ofis geneli e-Defter
--     sayfası ve berat uyarısı bunlara bakar; e-defter dosyası yüklenmiş
--     mükellef de listelenir).
--   edefter_deadline_overrides: GİB'in süre uzatması. Ofis bir dönemin berat
--     yükleme son gününü elle girer; varsayılan kural
--     periods/usecase/deadlines.go EDefterBeratDueDate.
--   EDEFTER_BERAT_MISSING: dönemin beratları son günde yüklenmemiş.
--
-- Veri silmez: yeni sütunlar boş başlar, eski berat satırlarının berat_of'u
-- dosya adından (-YB- / -KB-) doldurulur.

ALTER TABLE ledger_files
    ADD COLUMN berat_of TEXT NULL,
    ADD COLUMN tax_id   TEXT NULL,
    ADD CONSTRAINT chk_ledger_files_berat_of CHECK (berat_of IS NULL OR (kind = 'berat' AND berat_of IN ('yevmiye', 'kebir'))),
    ADD CONSTRAINT chk_ledger_files_tax_id CHECK (tax_id IS NULL OR tax_id ~ '^[0-9]{10,11}$');

-- Sahip FORCE altında: veri değiştiren adım sistem kipinde (DATABASE_RULES).
SET LOCAL app.system = 'on';
UPDATE ledger_files SET berat_of = CASE
        WHEN upper(file_name) LIKE '%-KB-%' THEN 'kebir'
        WHEN upper(file_name) LIKE '%-YB-%' THEN 'yevmiye'
    END
WHERE kind = 'berat';

-- Ofis geneli e-Defter sayfası: bir yılın e-defter dosyaları.
CREATE INDEX idx_ledger_files_edefter ON ledger_files (organization_id, period)
    WHERE kind IN ('e_defter_yevmiye', 'e_defter_kebir', 'berat');

ALTER TABLE ledger_settings ADD COLUMN e_defter BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE edefter_deadline_overrides (
    id              BIGSERIAL    PRIMARY KEY,
    organization_id BIGINT       NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    period          CHAR(7)      NOT NULL,
    due_date        DATE         NOT NULL,
    note            TEXT         NOT NULL DEFAULT '',
    updated_by      BIGINT       NULL REFERENCES users (id) ON DELETE SET NULL,
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_edefter_deadline_overrides_period UNIQUE (organization_id, period),
    CONSTRAINT chk_edefter_deadline_overrides_period CHECK (period ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
    CONSTRAINT chk_edefter_deadline_overrides_note CHECK (char_length(note) <= 300)
);

CREATE INDEX idx_edefter_deadline_overrides_updated_by ON edefter_deadline_overrides (updated_by);

SELECT rls_apply_org('edefter_deadline_overrides'::regclass);

-- EDEFTER_BERAT_MISSING: dönemin beratı (yevmiye ya da kebir) son günde
-- yüklenmemiş. catalog.go ile aynı; catalog_test.go denetler.
INSERT INTO warning_codes (code, section, default_severity, default_params) VALUES
    ('EDEFTER_BERAT_MISSING', '3.2', 'warning', '{}');
