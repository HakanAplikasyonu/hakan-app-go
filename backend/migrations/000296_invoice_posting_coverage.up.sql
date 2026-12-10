-- Fatura fişleştirme kapsamı (#1167, Faz 2): dövizli, tevkifatlı, istisnalı,
-- ihracat, iade ve özel vergili faturalar fişe çevrilir.
--
-- invoices.realization_date / realization_rate: ihracatın gerçekleşme
-- (intaç) tarihi ve kuru. Girildiğinde faturanın fişi o tarihe ve o kura
-- göre kesilir; fiş dönemi gerçekleşme ayıdır. Gerçekleşme ayı belge ayından
-- sonra olan fatura "sonraki aya devreden" listesinde görünür. Kur boş
-- bırakılırsa faturanın kendi kuru kullanılır. Kim ve ne zaman girdiği
-- faturada durur.
--
-- export_settings.invoice_tax_accounts: mükellef bazında fatura vergi
-- hesapları: ÖTV / ÖİV gibi özel vergilerin hesabı (ilk seferde sorulur,
-- sonra hatırlanır), alış tevkifatı (360), yurt dışı satışlar (601) ve
-- satıştan iadeler (610) için isteğe bağlı hesap. Boş alan hesap planından
-- bulunur. Değerler uygulamada doğrulanır (invoices/posting.TaxAccounts).
--
-- Bu göç veri silmez: boş sütunlar ve boş bir ayar nesnesi ekler.

ALTER TABLE invoices
    ADD COLUMN realization_date   DATE           NULL,
    ADD COLUMN realization_rate   NUMERIC(18, 6) NULL,
    ADD COLUMN realization_set_by BIGINT         NULL REFERENCES users (id) ON DELETE SET NULL,
    ADD COLUMN realization_set_at TIMESTAMPTZ    NULL,
    ADD CONSTRAINT chk_invoices_realization CHECK (
        (realization_date IS NOT NULL OR realization_rate IS NULL)
        AND (realization_rate IS NULL OR realization_rate > 0)
    );

CREATE INDEX idx_invoices_realization_set_by ON invoices (realization_set_by);
CREATE INDEX idx_invoices_taxpayer_realization ON invoices (taxpayer_id, realization_date)
    WHERE realization_date IS NOT NULL;

ALTER TABLE export_settings
    ADD COLUMN invoice_tax_accounts JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD CONSTRAINT chk_export_settings_invoice_tax_accounts
        CHECK (jsonb_typeof(invoice_tax_accounts) = 'object');
