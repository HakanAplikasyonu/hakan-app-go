-- SGK hizmet listesi (APHB / MUHSGK hizmet bildirimi). Tablolar mükellef
-- kapsamlı (taxpayer_tables.txt). Tam TCKN yalnızca mühürlü (sealed) durur.

-- name: UpsertEmployeeNationalID :exec
INSERT INTO employee_national_ids (taxpayer_id, employee_id, national_id_digest, sealed)
VALUES (@taxpayer_id, @employee_id, @national_id_digest, @sealed)
ON CONFLICT (taxpayer_id, employee_id) DO UPDATE SET national_id_digest = EXCLUDED.national_id_digest, sealed = EXCLUDED.sealed;

-- name: DeleteEmployeeNationalID :exec
DELETE FROM employee_national_ids WHERE taxpayer_id = @taxpayer_id AND employee_id = @employee_id;

-- name: ListSgkServiceLines :many
-- Dönem bordrosunun satırları, personel, mühürlü TCKN ve elle girilen
-- bildirge alanlarıyla. sealed yalnızca dosya üretiminde açılır.
SELECT l.line_no, l.employee_name, l.national_id_masked AS line_national_id_masked, l.days_worked, l.sgk_base,
       l.sgk_incentive, e.id AS employee_id, e.uuid AS employee_uuid, e.full_name, e.national_id_masked,
       e.national_id_digest, e.hire_date, e.exit_date, n.sealed AS national_id_sealed,
       COALESCE(n.national_id_digest = e.national_id_digest, false)::boolean AS national_id_current,
       s.document_type, s.missing_day_reason, s.occupation_code, s.incentive_law, s.exit_code, s.bonus,
       s.updated_at AS entry_updated_at
FROM payroll_runs r
JOIN payroll_lines l ON l.taxpayer_id = r.taxpayer_id AND l.payroll_run_id = r.id
LEFT JOIN employees e ON e.taxpayer_id = l.taxpayer_id AND e.id = l.employee_id
LEFT JOIN employee_national_ids n ON n.taxpayer_id = l.taxpayer_id AND n.employee_id = l.employee_id
LEFT JOIN sgk_service_entries s ON s.taxpayer_id = r.taxpayer_id AND s.period = r.period AND s.employee_id = l.employee_id
WHERE r.taxpayer_id = @taxpayer_id AND r.period = @period
ORDER BY l.line_no;

-- name: GetSgkServiceEntry :one
SELECT * FROM sgk_service_entries WHERE taxpayer_id = @taxpayer_id AND period = @period AND employee_id = @employee_id;

-- name: UpsertSgkServiceEntry :one
INSERT INTO sgk_service_entries (taxpayer_id, period, employee_id, document_type, missing_day_reason, occupation_code,
                                 incentive_law, exit_code, bonus, updated_by)
VALUES (@taxpayer_id, @period, @employee_id, @document_type, sqlc.narg(missing_day_reason), sqlc.narg(occupation_code),
        @incentive_law, sqlc.narg(exit_code), @bonus, sqlc.narg(updated_by))
ON CONFLICT (taxpayer_id, period, employee_id) DO UPDATE SET
    document_type = EXCLUDED.document_type, missing_day_reason = EXCLUDED.missing_day_reason,
    occupation_code = EXCLUDED.occupation_code, incentive_law = EXCLUDED.incentive_law,
    exit_code = EXCLUDED.exit_code, bonus = EXCLUDED.bonus, updated_by = EXCLUDED.updated_by
RETURNING *;

-- name: PayrollLineOfEmployee :one
-- Personel bu dönemin bordrosunda mı (hizmet satırı düzeltmesi için).
SELECT EXISTS (
    SELECT 1 FROM payroll_runs r
    JOIN payroll_lines l ON l.taxpayer_id = r.taxpayer_id AND l.payroll_run_id = r.id
    WHERE r.taxpayer_id = @taxpayer_id AND r.period = @period AND l.employee_id = @employee_id
)::boolean AS present;
