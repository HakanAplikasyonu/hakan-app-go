-- Faturada binek otomobil KKEG ayrımı (#1167): akaryakıt / araç gideri
-- faturasının plakası faturadan (not, satır açıklaması) okunamadığında ve
-- mükellefin birden fazla binek otomobili olduğunda müşavir plakayı
-- faturada seçer. invoices.vehicle_plate seçilen plakadır; '-' "binek
-- otomobil değil, ayırma" demektir. Boş: plaka faturadan bulunur.
--
-- Bu göç veri silmez: boş sütunlar ekler.

ALTER TABLE invoices
    ADD COLUMN vehicle_plate        TEXT        NULL,
    ADD COLUMN vehicle_plate_set_by BIGINT      NULL REFERENCES users (id) ON DELETE SET NULL,
    ADD COLUMN vehicle_plate_set_at TIMESTAMPTZ NULL,
    ADD CONSTRAINT chk_invoices_vehicle_plate CHECK (
        vehicle_plate IS NULL OR vehicle_plate = '-'
        OR vehicle_plate ~ '^(0[1-9]|[1-7][0-9]|8[01])[A-Z]{1,3}[0-9]{2,5}$'
    );

CREATE INDEX idx_invoices_vehicle_plate_set_by ON invoices (vehicle_plate_set_by);
