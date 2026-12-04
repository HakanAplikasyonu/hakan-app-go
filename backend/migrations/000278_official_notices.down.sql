DELETE FROM notification_templates WHERE code IN ('official_notices.recorded', 'official_notices.due');
DROP TABLE IF EXISTS official_notice_reminders;
DROP TABLE IF EXISTS official_notices;
