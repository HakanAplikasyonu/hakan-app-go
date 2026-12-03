-- Beyan dışı bırakılan fatura (#546): mükerrer, reddedilmiş ya da bu
-- mükellefe ait olmayan fatura silinmez, işaretlenir; hiçbir beyan, fiş,
-- mutabakat ve rapor hesabına girmez. Kaynak senkronu bu sütunlara dokunmaz.
ALTER TABLE invoices
    ADD COLUMN excluded_at             TIMESTAMPTZ NULL,
    ADD COLUMN excluded_by             BIGINT      NULL REFERENCES users (id) ON DELETE SET NULL,
    ADD COLUMN exclusion_reason        TEXT        NULL,
    ADD COLUMN exclusion_note          TEXT        NULL,
    ADD COLUMN duplicate_of_invoice_id BIGINT      NULL,
    ADD CONSTRAINT fk_invoices_duplicate_of
        FOREIGN KEY (taxpayer_id, duplicate_of_invoice_id) REFERENCES invoices (taxpayer_id, id)
        ON DELETE SET NULL (duplicate_of_invoice_id),
    ADD CONSTRAINT chk_invoices_exclusion CHECK (
        (excluded_at IS NULL AND excluded_by IS NULL AND exclusion_reason IS NULL
            AND exclusion_note IS NULL AND duplicate_of_invoice_id IS NULL)
        OR (excluded_at IS NOT NULL AND exclusion_reason IN
            ('duplicate', 'cancelled_rejected_returned', 'not_this_taxpayer', 'delivery_error', 'other'))
    ),
    ADD CONSTRAINT chk_invoices_duplicate_of CHECK (
        duplicate_of_invoice_id IS NULL OR (exclusion_reason = 'duplicate' AND duplicate_of_invoice_id <> id)
    );

-- Yabancı anahtarın silme denetimi bütün faturaları taramasın.
CREATE INDEX idx_invoices_duplicate_of ON invoices (taxpayer_id, duplicate_of_invoice_id)
    WHERE duplicate_of_invoice_id IS NOT NULL;
