-- Mükellefin birden çok telefonu (#1145): sahibi, muhasebecisi, çalışanı.
-- WhatsApp'tan gelen belge gönderenin numarasıyla mükellefe bağlanır
-- (Senaryo A, #879); bugüne kadar yalnız taxpayers.contact_phone eşleşiyordu.
--
-- Satır ofise ve mükellefe aittir: aynı mükellefi iki ofis izliyorsa her
-- ofisin kendi listesi olur. number E.164 biçimindedir (+905550000001).
-- is_primary: listede en çok bir birincil numara (kısmi tekil dizin); liste
-- boş değilse uygulama birini birincil tutar. Birincil numara geriye dönük
-- uyumluluk için taxpayers.contact_phone'a yansıtılır (mobil uygulamalar,
-- ileti gönderimi, mükellef bağlamı bu sütunu okur).
-- whatsapp_enabled: WhatsApp gönderen → mükellef eşlemesinde kullanılır.
-- Aynı numara ofiste birden çok mükellefte kayıtlıysa eşleme tahmin etmez;
-- uzantı seçici açar.
--
-- Veri silmez; var olan telefonu yeni tabloya kopyalar (FORCE'lu tabloları
-- sahip rolüyle okuyup yazmak için app.system).
SET LOCAL app.system = 'on';

CREATE TABLE taxpayer_phones (
    id               BIGSERIAL    PRIMARY KEY,
    uuid             UUID         NOT NULL DEFAULT gen_random_uuid(),
    organization_id  BIGINT       NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    taxpayer_id      BIGINT       NOT NULL REFERENCES taxpayers (id) ON DELETE RESTRICT,
    number           TEXT         NOT NULL,
    label            TEXT         NOT NULL DEFAULT '',
    role             TEXT         NOT NULL DEFAULT 'diger',
    is_primary       BOOLEAN      NOT NULL DEFAULT false,
    whatsapp_enabled BOOLEAN      NOT NULL DEFAULT true,
    created_by       BIGINT       NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_taxpayer_phones_uuid UNIQUE (uuid),
    CONSTRAINT uq_taxpayer_phones_number UNIQUE (organization_id, taxpayer_id, number),
    CONSTRAINT chk_taxpayer_phones_number CHECK (number ~ '^\+[1-9][0-9]{6,14}$'),
    CONSTRAINT chk_taxpayer_phones_role CHECK (role IN ('sahip', 'muhasebe', 'calisan', 'diger')),
    CONSTRAINT chk_taxpayer_phones_label CHECK (char_length(label) <= 60)
);

-- En çok bir birincil numara (ofis × mükellef).
CREATE UNIQUE INDEX uq_taxpayer_phones_primary
    ON taxpayer_phones (organization_id, taxpayer_id) WHERE is_primary;
-- WhatsApp eşlemesi ve "bu numara başka mükellefte de var" uyarısı.
CREATE INDEX idx_taxpayer_phones_number ON taxpayer_phones (organization_id, number);

CREATE TRIGGER trg_taxpayer_phones_set_updated_at
    BEFORE UPDATE ON taxpayer_phones FOR EACH ROW EXECUTE FUNCTION set_updated_at();

SELECT rls_apply_org('taxpayer_phones'::regclass);

-- Serbest yazılmış telefonu E.164'e çevirir; çevrilemezse NULL. Go'daki
-- officedash.NormalizePhoneE164 ile aynı kural: Türkiye numarası (+90, 0 ya
-- da 10 hane; alan kodu 2xx-5xx ya da 850) "+90" + 10 hane olur; "+" ile
-- yazılmış yabancı numara rakamlarını korur.
CREATE OR REPLACE FUNCTION phone_to_e164(raw TEXT) RETURNS TEXT
    LANGUAGE sql IMMUTABLE AS
$$
    WITH s AS (
        SELECT btrim(COALESCE(raw, '')) AS txt,
               regexp_replace(COALESCE(raw, ''), '[^0-9]', '', 'g') AS d
    ), tr AS (
        SELECT txt, d,
               CASE
                   WHEN txt LIKE '+%' AND d NOT LIKE '90%' THEN NULL
                   WHEN length(d) = 12 AND d LIKE '90%' THEN substr(d, 3)
                   WHEN length(d) = 11 AND d LIKE '0%' THEN substr(d, 2)
                   WHEN length(d) = 10 THEN d
               END AS national
        FROM s
    )
    SELECT CASE
        WHEN txt !~ '^\+?[0-9 ().-]+$' THEN NULL
        WHEN txt LIKE '+%' AND d NOT LIKE '90%' THEN
            CASE WHEN length(d) BETWEEN 7 AND 15 AND d !~ '^0' THEN '+' || d END
        WHEN national IS NOT NULL AND (national ~ '^[2-5]' OR national LIKE '850%') THEN '+90' || national
    END
    FROM tr
$$;

-- Var olan tek telefon: mükellefi izleyen her ofiste birincil numara olur.
INSERT INTO taxpayer_phones (organization_id, taxpayer_id, number, role, is_primary, whatsapp_enabled)
SELECT DISTINCT e.organization_id, t.id, phone_to_e164(t.contact_phone), 'sahip', true, true
FROM engagements e
JOIN taxpayers t ON t.id = e.taxpayer_id
WHERE t.contact_phone IS NOT NULL
  AND phone_to_e164(t.contact_phone) IS NOT NULL
ON CONFLICT DO NOTHING;

-- Yeni ilişki (engagement): ofisin listesi boşsa mükellefin iletişim
-- telefonu birincil numara olarak eklenir. Mükellef satırı kapsamda
-- görünmüyorsa (RLS) ya da kapsam ofis dışıysa hiçbir şey eklenmez ve
-- ilişkinin kaydı yine yapılır; liste elle doldurulur.
CREATE OR REPLACE FUNCTION taxpayer_phones_seed_from_contact() RETURNS TRIGGER
    LANGUAGE plpgsql AS
$$
BEGIN
    BEGIN
        INSERT INTO taxpayer_phones (organization_id, taxpayer_id, number, role, is_primary, whatsapp_enabled)
        SELECT NEW.organization_id, t.id, phone_to_e164(t.contact_phone), 'sahip', true, true
        FROM taxpayers t
        WHERE t.id = NEW.taxpayer_id
          AND phone_to_e164(t.contact_phone) IS NOT NULL
          AND NOT EXISTS (SELECT 1 FROM taxpayer_phones p
                          WHERE p.organization_id = NEW.organization_id AND p.taxpayer_id = NEW.taxpayer_id)
        ON CONFLICT DO NOTHING;
    EXCEPTION WHEN insufficient_privilege THEN
        NULL;
    END;
    RETURN NEW;
END
$$;

CREATE TRIGGER trg_engagements_seed_taxpayer_phones
    AFTER INSERT ON engagements FOR EACH ROW EXECUTE FUNCTION taxpayer_phones_seed_from_contact();
