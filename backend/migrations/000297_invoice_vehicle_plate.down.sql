DROP INDEX IF EXISTS idx_invoices_vehicle_plate_set_by;
ALTER TABLE invoices
    DROP CONSTRAINT IF EXISTS chk_invoices_vehicle_plate,
    DROP COLUMN IF EXISTS vehicle_plate_set_at,
    DROP COLUMN IF EXISTS vehicle_plate_set_by,
    DROP COLUMN IF EXISTS vehicle_plate;
