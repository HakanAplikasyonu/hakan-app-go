-- Yapay zekâ iş parçacıkları, dilim 2 (#1154): Co-pilot cümlesinden gelen
-- hesap kodu değişiklik önerisinin kaynağı. Denetimde "kim neyi istedi"
-- görünsün diye öneri satırında saklanır: kaynak (copilot), kullanıcının
-- yazdığı cümle, aracın adı ve modelin verdiği argümanlar. Elle doldurulan
-- panelden gelen önerilerde boştur (NULL). Öneriyi kimin oluşturduğu
-- created_by sütunundadır.
ALTER TABLE journal_account_changes ADD COLUMN request JSONB NULL;
