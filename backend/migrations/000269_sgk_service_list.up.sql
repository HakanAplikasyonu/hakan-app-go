-- SGK hizmet listesi (APHB / MUHSGK hizmet bildirimi) verisi.
--
-- 1. employee_national_ids: bildirge için tam TCKN, alan şifrelemesiyle
--    (secrets.SealField, amaç "employee.national_id", docs/alan-sifreleme.md)
--    mühürlü JSONB. employees.national_id_masked / national_id_digest
--    değişmez; düz metin TCKN hiçbir tabloda yoktur. Değer, personelin
--    özetiyle (digest) açılışta karşılaştırılır: TCKN değişmiş ya da
--    silinmişse eski mühür kullanılmaz.
-- 2. sgk_service_entries: dönem × personel için bordroda olmayan bildirge
--    alanları (belge türü, eksik gün nedeni, meslek kodu, kanun no, çıkış
--    kodu, ikramiye). Satır yoksa varsayılanlar geçerlidir (belge türü 01,
--    kanun 00000). Bordro yeniden yüklenince bu alanlar korunur.
-- 3. tenant.payroll.sgk_export: hizmet listesi dosyasını (tam TCKN) indirme.
--    Sahip kendiliğinden alır (000044); yönetici ve muhasebeci burada.
--
-- Veri silmez, yalnızca ekler.
SET LOCAL app.system = 'on';

INSERT INTO permissions (name, slug) VALUES
    ('Download the SGK service list file (full national id)', 'tenant.payroll.sgk_export')
ON CONFLICT (slug) DO NOTHING;

SELECT grant_tenant_role_permission(r, 'tenant.payroll.sgk_export')
FROM unnest(ARRAY['admin', 'accountant']) AS r;

CREATE TABLE employee_national_ids (
    id           BIGSERIAL    PRIMARY KEY,
    taxpayer_id  BIGINT       NOT NULL,
    employee_id  BIGINT       NOT NULL,
    -- Mühürlendiği TCKN'nin özeti: personelin özetiyle aynı değilse (TCKN
    -- değişti) mühür kullanılmaz; liste bunu şifre çözmeden bilir.
    national_id_digest  CHAR(64)  NOT NULL,
    sealed       JSONB        NOT NULL,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_employee_national_ids_employee UNIQUE (taxpayer_id, employee_id),
    CONSTRAINT fk_employee_national_ids_employee
        FOREIGN KEY (taxpayer_id, employee_id) REFERENCES employees (taxpayer_id, id) ON DELETE CASCADE,
    CONSTRAINT chk_employee_national_ids_digest CHECK (national_id_digest ~ '^[0-9a-f]{64}$'),
    CONSTRAINT chk_employee_national_ids_sealed CHECK (jsonb_typeof(sealed) = 'object' AND sealed <> '{}'::jsonb)
);

CREATE TRIGGER trg_employee_national_ids_set_updated_at
    BEFORE UPDATE ON employee_national_ids FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE sgk_service_entries (
    id                  BIGSERIAL      PRIMARY KEY,
    taxpayer_id         BIGINT         NOT NULL,
    period              CHAR(7)        NOT NULL,
    employee_id         BIGINT         NOT NULL,
    document_type       CHAR(2)        NOT NULL DEFAULT '01',
    missing_day_reason  CHAR(2)        NULL,
    occupation_code     VARCHAR(10)    NULL,
    incentive_law       CHAR(5)        NOT NULL DEFAULT '00000',
    exit_code           CHAR(2)        NULL,
    bonus               NUMERIC(18,2)  NOT NULL DEFAULT 0,
    updated_by          BIGINT         NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at          TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_sgk_service_entries_employee UNIQUE (taxpayer_id, period, employee_id),
    CONSTRAINT fk_sgk_service_entries_employee
        FOREIGN KEY (taxpayer_id, employee_id) REFERENCES employees (taxpayer_id, id) ON DELETE CASCADE,
    CONSTRAINT chk_sgk_service_entries_period CHECK (period ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
    CONSTRAINT chk_sgk_service_entries_document_type CHECK (document_type ~ '^[0-9]{2}$'),
    CONSTRAINT chk_sgk_service_entries_reason CHECK (missing_day_reason IS NULL OR missing_day_reason ~ '^[0-9]{2}$'),
    CONSTRAINT chk_sgk_service_entries_occupation CHECK (occupation_code IS NULL OR occupation_code ~ '^[0-9]{4}\.[0-9]{2,3}$'),
    CONSTRAINT chk_sgk_service_entries_law CHECK (incentive_law ~ '^[0-9]{5}$'),
    CONSTRAINT chk_sgk_service_entries_exit_code CHECK (exit_code IS NULL OR exit_code ~ '^[0-9]{2}$'),
    CONSTRAINT chk_sgk_service_entries_bonus CHECK (bonus >= 0)
);

CREATE INDEX idx_sgk_service_entries_employee ON sgk_service_entries (taxpayer_id, employee_id);
CREATE INDEX idx_sgk_service_entries_updated_by ON sgk_service_entries (updated_by);

CREATE TRIGGER trg_sgk_service_entries_set_updated_at
    BEFORE UPDATE ON sgk_service_entries FOR EACH ROW EXECUTE FUNCTION set_updated_at();

SELECT rls_apply_taxpayer('employee_national_ids');
SELECT rls_apply_taxpayer('sgk_service_entries');
