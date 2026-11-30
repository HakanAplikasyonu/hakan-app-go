UPDATE warning_codes SET default_params = '{"tolerance": "0.01"}'::jsonb WHERE code = 'LINE_TAXABLE_MISMATCH';
UPDATE warning_codes SET default_params = '{"tolerance": "0.05"}'::jsonb
WHERE code IN ('TAX_TOTAL_MISMATCH', 'BASE_TOTAL_MISMATCH', 'PAYABLE_MISMATCH');
DELETE FROM data_warnings WHERE code IN ('LINE_VAT_MISMATCH', 'WITHHOLDING_MISMATCH');
DELETE FROM warning_codes WHERE code IN ('LINE_VAT_MISMATCH', 'WITHHOLDING_MISMATCH');
