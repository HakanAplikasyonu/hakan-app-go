-- Bağlantıyı kaldırma: ofis bir entegratör ya da banka web servisi
-- bağlantısını kaldırabilir. Kayıt silinmez (çekilmiş faturalar, hareketler
-- ve çalışma geçmişi ona bağlı kalır); removed_at yazılır, kimlik bilgisi
-- kasadan silinir, durum 'disabled' olur, zamanlama kapanır. Kaldırılmış
-- bağlantı listelerde görünmez, zamanlayıcı seçmez, senkron edilmez; aynı
-- entegratör/banka yeniden eklenebilir (yeni satır).
ALTER TABLE source_connections
    ADD COLUMN removed_at TIMESTAMPTZ NULL;
