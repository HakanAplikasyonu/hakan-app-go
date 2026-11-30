-- Mükellef uygulamasından kâğıt / PDF alış faturası (#780 liste maddesi 11):
-- fiş yakalamada ayrı tür; masraf satırı receipt_type = 'purchase_invoice'.
ALTER TABLE expenses DROP CONSTRAINT chk_expenses_receipt_type;
ALTER TABLE expenses ADD CONSTRAINT chk_expenses_receipt_type CHECK (receipt_type IN (
    'okc_receipt', 'fuel_receipt', 'expense_voucher', 'smm', 'bank_fee', 'salary', 'tax_payment', 'other',
    'purchase_invoice'));

ALTER TABLE receipt_captures DROP CONSTRAINT chk_receipt_captures_kind;
ALTER TABLE receipt_captures ADD CONSTRAINT chk_receipt_captures_kind CHECK (
    kind IS NULL OR kind IN ('expense_receipt', 'fuel_receipt', 'z_report', 'other', 'purchase_invoice'));
