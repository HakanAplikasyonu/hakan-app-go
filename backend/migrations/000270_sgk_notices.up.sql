-- SGK işe giriş / işten çıkış bildirgesi takibi (denetim-sgk A2).
--
-- Müşavir personelin işe giriş ve işten çıkış bildirgesini e-Bildirge'de
-- elle verir; HAKAN yalnızca kaydı tutar ve süreyi izler (dış sisteme istek
-- yok). Bildirge personelin (employees) kaynak verisidir: taxpayer_id
-- kapsamlıdır (rls_apply_taxpayer), mükellef başka ofise geçse de kalır.
--
-- TCKN burada tutulmaz: kişi employees satırıdır (maskeli TCKN ve anahtarlı
-- özet orada).
--
--   kind        hire (işe giriş) | exit (işten çıkış)
--   event_date  işe başlama ya da işten ayrılış tarihi
--   hire_rule   işe girişte süre kuralı: standard (en geç bir gün önce),
--               same_day (inşaat / tarım / balıkçılık: en geç başladığı gün),
--               one_month (yeni işyeri vb.: başladıktan sonra bir ay içinde).
--               Çıkışta NULL.
--   exit_code   SGK işten ayrılış nedeni kodu (iki hane; katalog Go'da,
--               sgknotices/catalog.go). İşe girişte NULL.
--   due_date    bildirgenin son günü (kuraldan hesaplanır, yazarken saklanır)
--   filed_at    bildirgenin verildiği gün; NULL = verilmedi
--
-- Veri silmez: yeni tablo, yeni uyarı kodları ve data_warnings varlık türü
-- listesine iki yeni değer (sgk_notice, employee).

CREATE TABLE sgk_notices (
    id           BIGSERIAL    PRIMARY KEY,
    uuid         UUID         NOT NULL DEFAULT gen_random_uuid(),
    taxpayer_id  BIGINT       NOT NULL REFERENCES taxpayers (id) ON DELETE RESTRICT,
    employee_id  BIGINT       NOT NULL,
    kind         TEXT         NOT NULL,
    event_date   DATE         NOT NULL,
    hire_rule    TEXT         NULL,
    exit_code    CHAR(2)      NULL,
    due_date     DATE         NOT NULL,
    filed_at     DATE         NULL,
    note         TEXT         NULL,
    created_by   BIGINT       NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_sgk_notices_uuid UNIQUE (uuid),
    CONSTRAINT uq_sgk_notices_event UNIQUE (taxpayer_id, employee_id, kind, event_date),
    CONSTRAINT fk_sgk_notices_employee
        FOREIGN KEY (taxpayer_id, employee_id) REFERENCES employees (taxpayer_id, id) ON DELETE RESTRICT,
    CONSTRAINT chk_sgk_notices_kind CHECK (kind IN ('hire', 'exit')),
    CONSTRAINT chk_sgk_notices_hire_rule CHECK (
        (kind = 'hire' AND hire_rule IN ('standard', 'same_day', 'one_month'))
        OR (kind = 'exit' AND hire_rule IS NULL)),
    CONSTRAINT chk_sgk_notices_exit_code CHECK (
        (kind = 'exit' AND exit_code ~ '^[0-9]{2}$')
        OR (kind = 'hire' AND exit_code IS NULL)),
    CONSTRAINT chk_sgk_notices_note CHECK (note IS NULL OR length(note) <= 500)
);

-- Süre taraması: verilmemiş bildirgeler son güne göre.
CREATE INDEX idx_sgk_notices_open ON sgk_notices (taxpayer_id, due_date) WHERE filed_at IS NULL;
CREATE INDEX idx_sgk_notices_employee ON sgk_notices (taxpayer_id, employee_id);

CREATE TRIGGER trg_sgk_notices_set_updated_at
    BEFORE UPDATE ON sgk_notices FOR EACH ROW EXECUTE FUNCTION set_updated_at();

SELECT rls_apply_taxpayer('sgk_notices');

-- Bordrodaki çıkış tarihine göre "bildirge kaydı yok" taraması.
CREATE INDEX idx_employees_exit_date ON employees (taxpayer_id, exit_date) WHERE exit_date IS NOT NULL;

-- Uyarı varlıkları: bildirge (sgk_notice) ve personel (employee).
ALTER TABLE data_warnings DROP CONSTRAINT chk_data_warnings_entity_type;
ALTER TABLE data_warnings ADD CONSTRAINT chk_data_warnings_entity_type CHECK (entity_type IN (
    'invoice', 'invoice_item', 'customer', 'expense', 'financial_transaction', 'retail_sale',
    'bank_transaction', 'entegrator_document', 'source_connection', 'period',
    'sgk_notice', 'employee'));

-- Uyarı kodları (catalog.go ile aynı; catalog_test.go denetler). Üretici
-- control:sgk_notice; uyarı bildirgenin olay ayına yazılır.
--   SGK_NOTICE_DUE_SOON: verilmemiş bildirgenin son günü days_before gün
--     ya da daha az kaldı (bugün son gün dahil).
--   SGK_NOTICE_OVERDUE: verilmemiş bildirgenin son günü geçti.
--   SGK_EXIT_NOTICE_MISSING: personelin (bordrodan ya da elle girilen) çıkış
--     tarihi var, o tarihli işten çıkış bildirgesi kaydı yok. Son
--     lookback_days gün içindeki çıkışlara bakılır (eski personel yığını
--     uyarı üretmez).
INSERT INTO warning_codes (code, section, default_severity, default_params) VALUES
    ('SGK_NOTICE_DUE_SOON',     '05', 'warning', '{"days_before": 2}'),
    ('SGK_NOTICE_OVERDUE',      '05', 'warning', '{}'),
    ('SGK_EXIT_NOTICE_MISSING', '05', 'warning', '{"lookback_days": 90}');
