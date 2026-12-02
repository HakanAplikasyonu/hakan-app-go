-- 000269 geri alma: hizmet listesi tabloları ve izin kaldırılır.
-- Sahip FORCE altında: izin adımları sistem kipinde (DATABASE_RULES).
SET LOCAL app.system = 'on';

DROP TABLE IF EXISTS sgk_service_entries;
DROP TABLE IF EXISTS employee_national_ids;

DELETE FROM role_permissions
WHERE permission_id IN (SELECT id FROM permissions WHERE slug = 'tenant.payroll.sgk_export');
DELETE FROM permissions WHERE slug = 'tenant.payroll.sgk_export';
