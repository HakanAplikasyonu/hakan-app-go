-- Binek otomobil (#780): plaka binek otomobil olarak işaretliyse o aracın
-- fiş giderinin %30'u kanunen kabul edilmeyen gider (KKEG) olarak ayrı
-- satıra yazılır (GVK 40/5, KVK 11/1-b). Varsayılan hayır: işareti müşavir
-- koyar.
ALTER TABLE taxpayer_vehicles ADD COLUMN passenger_car BOOLEAN NOT NULL DEFAULT false;
