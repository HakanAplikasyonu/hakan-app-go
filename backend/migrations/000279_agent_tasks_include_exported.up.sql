-- "Yine de aktar": müşavir ön kontrolde "daha önce aktarılanları yeniden
-- aktar"ı seçerse aktarım görevi bunu taşır; dosyalar görev alınınca
-- kurulduğu için seçim görev satırında durur. Varsayılan kapalı: çift
-- aktarım koruması eskisi gibi çalışır.
--
-- Bu göç veri silmez: yalnız varsayılanı false olan bir sütun eklenir.

ALTER TABLE agent_tasks ADD COLUMN include_exported BOOLEAN NOT NULL DEFAULT FALSE;
