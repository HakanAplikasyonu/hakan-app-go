-- Masaüstü ile anlık haberleşme (#1034). Görev, aktarım, yardımcı ayarı ya da
-- bilgisayar kaydı değişince veritabanı `desktop_changes` kanalına haber
-- verir; arka plan çalışanı dinler ve Centrifugo'ya "değişti" olayı yayınlar.
--
-- Tetikleyici seçildi, çünkü bu tablolara onlarca sorgu yazıyor (istek, toplu
-- tarama, otomatik aktarım); haber yalnız işlem tamamlanınca (commit) gider ve
-- aynı işlemdeki aynı haberler tek sayılır. İçerik yalnız tür ve ofis
-- numarasıdır: ad, vergi no, tutar ya da görev içeriği taşınmaz.
CREATE FUNCTION notify_desktop_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM pg_notify('desktop_changes', TG_ARGV[0] || ':' ||
        CASE WHEN TG_OP = 'DELETE' THEN OLD.organization_id ELSE NEW.organization_id END);
    RETURN NULL;
END;
$$;

CREATE TRIGGER trg_agent_tasks_notify
    AFTER INSERT OR DELETE ON agent_tasks
    FOR EACH ROW EXECUTE FUNCTION notify_desktop_change('tasks');
-- Ajan 20 saniyede bir aynı adımı yeniden bildirir; görünen bir şey
-- değişmediyse haber verilmez.
CREATE TRIGGER trg_agent_tasks_notify_update
    AFTER UPDATE ON agent_tasks FOR EACH ROW
    WHEN ((to_jsonb(OLD) - 'updated_at') IS DISTINCT FROM (to_jsonb(NEW) - 'updated_at'))
    EXECUTE FUNCTION notify_desktop_change('tasks');

CREATE TRIGGER trg_accounting_transfers_notify
    AFTER INSERT OR DELETE ON accounting_transfers
    FOR EACH ROW EXECUTE FUNCTION notify_desktop_change('transfers');
CREATE TRIGGER trg_accounting_transfers_notify_update
    AFTER UPDATE ON accounting_transfers FOR EACH ROW
    WHEN ((to_jsonb(OLD) - 'updated_at') IS DISTINCT FROM (to_jsonb(NEW) - 'updated_at'))
    EXECUTE FUNCTION notify_desktop_change('transfers');

CREATE TRIGGER trg_desktop_helper_settings_notify
    AFTER INSERT OR UPDATE OR DELETE ON desktop_helper_settings
    FOR EACH ROW EXECUTE FUNCTION notify_desktop_change('settings');

-- 5 dakikalık sağlık bildirimi (last_seen_at, last_heartbeat) haber değildir.
CREATE TRIGGER trg_desktop_agents_notify
    AFTER INSERT ON desktop_agents
    FOR EACH ROW EXECUTE FUNCTION notify_desktop_change('agents');
CREATE TRIGGER trg_desktop_agents_notify_update
    AFTER UPDATE ON desktop_agents FOR EACH ROW
    WHEN (OLD.status IS DISTINCT FROM NEW.status
        OR OLD.revoked_at IS DISTINCT FROM NEW.revoked_at
        OR OLD.name IS DISTINCT FROM NEW.name
        OR OLD.version IS DISTINCT FROM NEW.version)
    EXECUTE FUNCTION notify_desktop_change('agents');
