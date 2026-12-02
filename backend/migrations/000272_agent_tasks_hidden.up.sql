-- "Eskileri temizle" (Luca aktarım akışı tasarımı, 5): panel başarısız,
-- iptal edilmiş ve belgesiz eski aktarım satırlarını listeden gizler. Satır
-- silinmez; yalnız gizlendiği an ve gizleyen yazılır, liste gizlenenleri
-- göstermez.
--
-- Bu göç veri silmez: yalnız boş iki sütun ve bir dizin eklenir.

ALTER TABLE agent_tasks ADD COLUMN hidden_at TIMESTAMPTZ;
ALTER TABLE agent_tasks ADD COLUMN hidden_by BIGINT REFERENCES users(id) ON DELETE SET NULL;
CREATE INDEX idx_agent_tasks_hidden_by ON agent_tasks (hidden_by) WHERE hidden_by IS NOT NULL;
