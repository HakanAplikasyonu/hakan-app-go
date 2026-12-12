-- Luca'ya aktarım türe göre (#1167): müşavir ayı parça parça gönderir
-- (önce faturalar, sonra banka). Önceden mükellef + dönem başına tek açık
-- aktarım vardı (uq_agent_tasks_bulk_open); şimdi tek açık aktarım kuralı
-- mükellef + dönem + TÜR içindir. Aynı türü içeren iki açık aktarım olmaz,
-- farklı türler aynı anda açık kalabilir.
--
-- Görevin türleri bir dizi (kinds) olduğu için kural bir benzersiz dizinle
-- yazılamaz; tetikleyici aynı mükellef + dönem için danışma kilidi alır ve
-- türleri kesişen açık aktarım varsa 23505 (unique_violation) verir. Kod bu
-- hatayı eskisi gibi "açık aktarım var" (ErrState) sayar.
--
-- Bu göç veri silmez.

CREATE FUNCTION agent_tasks_bulk_open_kinds_guard() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.kind <> 'luca_bulk_export'
       OR NEW.status NOT IN ('queued', 'claimed', 'waiting_user', 'running') THEN
        RETURN NEW;
    END IF;
    -- Açık görevin kendi durum geçişleri (queued → claimed → running …)
    -- yeniden denetlenmez.
    IF TG_OP = 'UPDATE'
       AND OLD.kind = 'luca_bulk_export'
       AND OLD.status IN ('queued', 'claimed', 'waiting_user', 'running')
       AND OLD.engagement_id = NEW.engagement_id
       AND OLD.period IS NOT DISTINCT FROM NEW.period
       AND OLD.kinds = NEW.kinds THEN
        RETURN NEW;
    END IF;
    PERFORM pg_advisory_xact_lock(hashtextextended(
        format('agent_tasks_bulk_open:%s:%s', NEW.engagement_id, NEW.period), 0));
    IF EXISTS (
        SELECT 1 FROM agent_tasks o
        WHERE o.engagement_id = NEW.engagement_id AND o.id <> NEW.id
          AND o.kind = 'luca_bulk_export' AND o.period = NEW.period
          AND o.status IN ('queued', 'claimed', 'waiting_user', 'running')
          AND o.kinds && NEW.kinds
    ) THEN
        RAISE EXCEPTION 'agent_tasks: the period already has an open Luca export of the same kind'
            USING ERRCODE = 'unique_violation', CONSTRAINT = 'uq_agent_tasks_bulk_kind_open';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER trg_agent_tasks_bulk_open_kinds
    BEFORE INSERT OR UPDATE OF status, kinds, period, engagement_id, kind ON agent_tasks
    FOR EACH ROW EXECUTE FUNCTION agent_tasks_bulk_open_kinds_guard();

DROP INDEX IF EXISTS uq_agent_tasks_bulk_open;
CREATE INDEX idx_agent_tasks_bulk_open ON agent_tasks (engagement_id, period)
    WHERE kind = 'luca_bulk_export' AND status IN ('queued', 'claimed', 'waiting_user', 'running');
