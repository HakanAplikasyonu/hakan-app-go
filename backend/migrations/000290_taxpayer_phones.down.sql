-- Veri kaybı: mükelleflerin ek telefonları silinir. Birincil numara
-- taxpayers.contact_phone'da kalır.
DROP TRIGGER IF EXISTS trg_engagements_seed_taxpayer_phones ON engagements;
DROP FUNCTION IF EXISTS taxpayer_phones_seed_from_contact();
DROP TABLE IF EXISTS taxpayer_phones;
DROP FUNCTION IF EXISTS phone_to_e164(TEXT);
