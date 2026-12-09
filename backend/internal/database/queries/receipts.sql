-- Fiş yakalama (issue #23).

-- name: ListTaxpayerVehicles :many
SELECT * FROM taxpayer_vehicles WHERE taxpayer_id = @taxpayer_id ORDER BY plate;

-- name: InsertTaxpayerVehicle :one
INSERT INTO taxpayer_vehicles (taxpayer_id, plate, description, valid_from, valid_to, created_by, passenger_car)
VALUES (@taxpayer_id, @plate, @description, sqlc.narg(valid_from), sqlc.narg(valid_to), sqlc.narg(created_by), @passenger_car)
RETURNING *;

-- name: SetTaxpayerVehiclePassengerCar :one
-- Binek otomobil işareti (#780): müşavir koyar ya da kaldırır.
UPDATE taxpayer_vehicles SET passenger_car = @passenger_car
WHERE taxpayer_id = @taxpayer_id AND uuid = @uuid
RETURNING *;

-- name: PassengerCarOn :one
-- Plaka, fiş tarihinde geçerli binek otomobil mi (#780 KKEG %30).
SELECT EXISTS (
    SELECT 1 FROM taxpayer_vehicles
    WHERE taxpayer_id = @taxpayer_id AND plate = @plate AND passenger_car
      AND (valid_from IS NULL OR sqlc.narg(on_date)::date IS NULL OR valid_from <= sqlc.narg(on_date)::date)
      AND (valid_to IS NULL OR sqlc.narg(on_date)::date IS NULL OR valid_to >= sqlc.narg(on_date)::date)
)::bool;

-- name: DeleteTaxpayerVehicle :execrows
DELETE FROM taxpayer_vehicles WHERE taxpayer_id = @taxpayer_id AND uuid = @uuid;

-- name: VehicleRegisteredOn :one
-- Plaka mükellefin listesinde ve fiş tarihi geçerlilik aralığında mı (T8).
SELECT EXISTS (
    SELECT 1 FROM taxpayer_vehicles
    WHERE taxpayer_id = @taxpayer_id AND plate = @plate
      AND (valid_from IS NULL OR sqlc.narg(on_date)::date IS NULL OR valid_from <= sqlc.narg(on_date)::date)
      AND (valid_to IS NULL OR sqlc.narg(on_date)::date IS NULL OR valid_to >= sqlc.narg(on_date)::date)
)::bool;

-- name: FindExpenseByAttachment :one
SELECT id, uuid FROM expenses WHERE taxpayer_id = @taxpayer_id AND attachment_id = @attachment_id LIMIT 1;

-- name: FindRetailSaleByAttachment :one
SELECT id, uuid FROM retail_sales WHERE taxpayer_id = @taxpayer_id AND attachment_id = @attachment_id LIMIT 1;

-- name: FindDuplicateExpense :one
-- Aynı satıcı + tarih + tutar (+ fiş no varsa) başka görselle gelmiş mi.
SELECT id, uuid FROM expenses
WHERE taxpayer_id = @taxpayer_id AND vendor_tax_number = @vendor_tax_number
  AND expense_date = @expense_date AND amount = @amount
  AND (sqlc.narg(receipt_number)::text IS NULL OR receipt_number IS NULL OR receipt_number = sqlc.narg(receipt_number)::text)
  AND approval_status <> 'rejected'
LIMIT 1;

-- name: FindDuplicateRetailSale :one
-- Aynı gün, aynı Z no ya da aynı toplam başka görselle gelmiş mi. Z no ve
-- toplam yazarkasaya (ÖKC) göredir: iki yazarkasası olan mükellefin aynı
-- günkü Z raporları (sayaçlar aynı numarada olabilir) birbirinin mükerreri
-- sayılmaz. ÖKC'si okunamayan rapor her yazarkasayla karşılaştırılır.
SELECT id, uuid FROM retail_sales
WHERE taxpayer_id = @taxpayer_id AND sale_date = @sale_date
  AND (z_report_number = @z_report_number OR total_amount = sqlc.narg(total_amount)::numeric)
  AND (sqlc.narg(okc_serial_number)::text IS NULL OR okc_serial_number IS NULL
       OR okc_serial_number = sqlc.narg(okc_serial_number)::text)
  AND approval_status <> 'rejected'
LIMIT 1;

-- name: InsertExpenseDraft :one
INSERT INTO expenses (
    taxpayer_id, source_system, source_id, capture_method, expense_date, period, amount, currency, tax_rate,
    tax_exclusive_amount, tax_amount, receipt_type, vendor_tax_number, vendor_name, receipt_number,
    z_report_number, okc_serial_number, vehicle_plate, payment_method, ocr_confidence, ocr_fields,
    attachment_id, raw_payload, content_hash
) VALUES (
    @taxpayer_id, 'receipt_capture', @source_id, 'ocr', sqlc.narg(expense_date), sqlc.narg(period), sqlc.narg(amount), 'TRY',
    sqlc.narg(tax_rate), sqlc.narg(tax_exclusive_amount), sqlc.narg(tax_amount), @receipt_type,
    sqlc.narg(vendor_tax_number), sqlc.narg(vendor_name), sqlc.narg(receipt_number), sqlc.narg(z_report_number),
    sqlc.narg(okc_serial_number), sqlc.narg(vehicle_plate), sqlc.narg(payment_method), @ocr_confidence, @ocr_fields,
    @attachment_id, @raw_payload, @content_hash
)
RETURNING *;

-- name: InsertRetailSaleDraft :one
INSERT INTO retail_sales (
    taxpayer_id, source_system, source_id, capture_method, sale_date, period, z_report_number, okc_serial_number,
    subtotal_amount, tax_amount, total_amount, currency, ocr_confidence, ocr_fields, attachment_id, raw_payload, content_hash
) VALUES (
    @taxpayer_id, 'receipt_capture', @source_id, 'ocr', sqlc.narg(sale_date), sqlc.narg(period), sqlc.narg(z_report_number),
    sqlc.narg(okc_serial_number), sqlc.narg(subtotal_amount), sqlc.narg(tax_amount), sqlc.narg(total_amount), 'TRY',
    @ocr_confidence, @ocr_fields, @attachment_id, @raw_payload, @content_hash
)
RETURNING *;

-- name: GetExpense :one
SELECT * FROM expenses WHERE taxpayer_id = @taxpayer_id AND id = @id;

-- name: GetRetailSale :one
SELECT * FROM retail_sales WHERE taxpayer_id = @taxpayer_id AND id = @id;

-- name: UpdateExpenseField :one
-- İnceleme kuyruğu düzeltmesi: tek alan, metin olarak (dönüşüm uygulamada).
UPDATE expenses SET
    expense_date      = CASE WHEN @field::text = 'date' THEN sqlc.narg(date_value)::date ELSE expense_date END,
    period            = CASE WHEN @field::text = 'date' THEN to_char(sqlc.narg(date_value)::date, 'YYYY-MM') ELSE period END,
    amount            = CASE WHEN @field::text = 'total_amount' THEN sqlc.narg(num_value)::numeric ELSE amount END,
    tax_amount        = CASE WHEN @field::text = 'tax_amount' THEN sqlc.narg(num_value)::numeric ELSE tax_amount END,
    tax_rate          = CASE WHEN @field::text = 'tax_rate' THEN sqlc.narg(num_value)::numeric ELSE tax_rate END,
    vendor_tax_number = CASE WHEN @field::text = 'vendor_tax_number' THEN sqlc.narg(text_value)::text ELSE vendor_tax_number END,
    vendor_name       = CASE WHEN @field::text = 'vendor_name' THEN sqlc.narg(text_value)::text ELSE vendor_name END,
    receipt_number    = CASE WHEN @field::text = 'receipt_number' THEN sqlc.narg(text_value)::text ELSE receipt_number END,
    vehicle_plate     = CASE WHEN @field::text = 'vehicle_plate' THEN sqlc.narg(text_value)::text ELSE vehicle_plate END,
    z_report_number   = CASE WHEN @field::text = 'z_report_number' THEN sqlc.narg(text_value)::text ELSE z_report_number END,
    okc_serial_number = CASE WHEN @field::text = 'okc_serial_number' THEN sqlc.narg(text_value)::text ELSE okc_serial_number END,
    payment_method    = CASE WHEN @field::text = 'payment_method' THEN sqlc.narg(text_value)::text ELSE payment_method END,
    tax_exclusive_amount = CASE
        WHEN @field::text IN ('total_amount', 'tax_amount') THEN
            (CASE WHEN @field::text = 'total_amount' THEN sqlc.narg(num_value)::numeric ELSE amount END)
          - COALESCE(CASE WHEN @field::text = 'tax_amount' THEN sqlc.narg(num_value)::numeric ELSE tax_amount END, 0)
        ELSE tax_exclusive_amount END,
    ocr_fields = jsonb_set(ocr_fields, ARRAY[@field::text, 'reviewed'], 'true'::jsonb, true)
WHERE taxpayer_id = @taxpayer_id AND id = @id AND approval_status = 'pending'
RETURNING *;

-- name: SetExpenseApproval :one
UPDATE expenses SET approval_status = @approval_status, approved_by = sqlc.narg(approved_by), approved_at = NOW()
WHERE taxpayer_id = @taxpayer_id AND id = @id AND approval_status = 'pending'
RETURNING *;

-- name: SetRetailSaleApproval :one
UPDATE retail_sales SET approval_status = @approval_status, approved_by = sqlc.narg(approved_by), approved_at = NOW()
WHERE taxpayer_id = @taxpayer_id AND id = @id AND approval_status = 'pending'
RETURNING *;

-- name: InsertReceiptCapture :one
INSERT INTO receipt_captures (
    organization_id, engagement_id, taxpayer_id, uploaded_by, attachment_id, media_type, kind, status,
    fields, model, expense_id, retail_sale_id, duplicate_of, error, client_key
) VALUES (
    @organization_id, @engagement_id, @taxpayer_id, sqlc.narg(uploaded_by), @attachment_id, @media_type, sqlc.narg(kind), @status,
    @fields, sqlc.narg(model), sqlc.narg(expense_id), sqlc.narg(retail_sale_id), sqlc.narg(duplicate_of), sqlc.narg(error),
    sqlc.narg(client_key)
)
RETURNING *;

-- name: CompleteReceiptCapture :one
-- Arka planda okunan fiş (#780): okumanın sonucu 'processing' kaydına
-- yazılır. Kayıt artık okunmayı beklemiyorsa satır dönmez.
UPDATE receipt_captures SET
    status = @status, kind = sqlc.narg(kind), fields = @fields, model = sqlc.narg(model),
    expense_id = sqlc.narg(expense_id), retail_sale_id = sqlc.narg(retail_sale_id),
    duplicate_of = sqlc.narg(duplicate_of), error = sqlc.narg(error)
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id
  AND status = 'processing'
RETURNING *;

-- name: FindProcessingCaptureByAttachment :one
-- Aynı fotoğraf okunurken yeniden gelirse ikinci okuma yapılmaz (#780).
SELECT uuid FROM receipt_captures
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
  AND taxpayer_id = @taxpayer_id AND attachment_id = @attachment_id AND status = 'processing'
ORDER BY id LIMIT 1;

-- name: GetReceiptCaptureByClientKey :one
-- Mükellef yüklemesinin tekrarı (#199): aynı Idempotency-Key ilk kaydı döner.
SELECT * FROM receipt_captures
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
  AND taxpayer_id = @taxpayer_id AND client_key = @client_key;

-- name: GetReceiptCapture :one
SELECT * FROM receipt_captures
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND uuid = @uuid;

-- name: ListReceiptCaptures :many
SELECT * FROM receipt_captures
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(period)::text IS NULL OR COALESCE((SELECT x.period FROM expenses x WHERE x.taxpayer_id = receipt_captures.taxpayer_id AND x.id = receipt_captures.expense_id), (SELECT y.period FROM retail_sales y WHERE y.taxpayer_id = receipt_captures.taxpayer_id AND y.id = receipt_captures.retail_sale_id), to_char(receipt_captures.created_at AT TIME ZONE 'Europe/Istanbul', 'YYYY-MM')) = sqlc.narg(period))
ORDER BY created_at DESC, id DESC
LIMIT @lim OFFSET @off;

-- name: CountReceiptCaptures :one
SELECT count(*)::bigint FROM receipt_captures
WHERE organization_id = @organization_id AND engagement_id = @engagement_id
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(period)::text IS NULL OR COALESCE((SELECT x.period FROM expenses x WHERE x.taxpayer_id = receipt_captures.taxpayer_id AND x.id = receipt_captures.expense_id), (SELECT y.period FROM retail_sales y WHERE y.taxpayer_id = receipt_captures.taxpayer_id AND y.id = receipt_captures.retail_sale_id), to_char(receipt_captures.created_at AT TIME ZONE 'Europe/Istanbul', 'YYYY-MM')) = sqlc.narg(period));

-- name: SetReceiptCaptureStatus :one
-- Ret gerekçesi (#780, 000250) yalnız retle yazılır; onayda NULL kalır.
UPDATE receipt_captures SET status = @status,
    reject_reason_code = sqlc.narg(reject_reason_code)::text,
    reject_reason_text = sqlc.narg(reject_reason_text)::text
WHERE organization_id = @organization_id AND engagement_id = @engagement_id AND id = @id
RETURNING *;

-- name: FindCaptureByExpense :one
-- Mükerrer yakalamanın gösterdiği önceki yükleme.
SELECT c.uuid FROM receipt_captures c
JOIN expenses e ON e.taxpayer_id = c.taxpayer_id AND e.id = c.expense_id
WHERE c.organization_id = @organization_id AND c.engagement_id = @engagement_id
  AND e.taxpayer_id = @taxpayer_id AND e.id = @expense_id
ORDER BY c.id LIMIT 1;

-- name: UpdateRetailSaleField :one
UPDATE retail_sales SET
    sale_date         = CASE WHEN @field::text = 'date' THEN sqlc.narg(date_value)::date ELSE sale_date END,
    period            = CASE WHEN @field::text = 'date' THEN to_char(sqlc.narg(date_value)::date, 'YYYY-MM') ELSE period END,
    total_amount      = CASE WHEN @field::text = 'total_amount' THEN sqlc.narg(num_value)::numeric ELSE total_amount END,
    tax_amount        = CASE WHEN @field::text = 'tax_amount' THEN sqlc.narg(num_value)::numeric ELSE tax_amount END,
    z_report_number   = CASE WHEN @field::text = 'z_report_number' THEN sqlc.narg(text_value)::text ELSE z_report_number END,
    okc_serial_number = CASE WHEN @field::text = 'okc_serial_number' THEN sqlc.narg(text_value)::text ELSE okc_serial_number END,
    subtotal_amount = CASE
        WHEN @field::text IN ('total_amount', 'tax_amount') THEN
            (CASE WHEN @field::text = 'total_amount' THEN sqlc.narg(num_value)::numeric ELSE total_amount END)
          - COALESCE(CASE WHEN @field::text = 'tax_amount' THEN sqlc.narg(num_value)::numeric ELSE tax_amount END, 0)
        ELSE subtotal_amount END,
    ocr_fields = jsonb_set(ocr_fields, ARRAY[@field::text, 'reviewed'], 'true'::jsonb, true)
WHERE taxpayer_id = @taxpayer_id AND id = @id AND approval_status = 'pending'
RETURNING *;

-- name: GetCaptureDecisionNotice :one
-- Ofis kararını duyacak mükellef kullanıcısı (#780 Senaryo B): fişi
-- gönderen hâlâ şirketin üyesiyse. Yakalama kendisiyle, masrafıyla ya da
-- Z raporuyla bulunur.
SELECT c.uuid, COALESCE(c.kind, '')::text AS kind, m.user_id, tp.uuid AS taxpayer_uuid, o.name::text AS office_name
FROM receipt_captures c
JOIN taxpayer_members m ON m.taxpayer_id = c.taxpayer_id AND m.user_id = c.uploaded_by
JOIN taxpayers tp ON tp.id = c.taxpayer_id
JOIN organizations o ON o.id = c.organization_id
WHERE c.organization_id = @organization_id AND c.engagement_id = @engagement_id
  AND (c.id = sqlc.narg(capture_id)::bigint
       OR c.expense_id = sqlc.narg(expense_id)::bigint
       OR c.retail_sale_id = sqlc.narg(retail_sale_id)::bigint)
ORDER BY c.id DESC
LIMIT 1;

-- tenant-lint: cross-org zamanlanmış iş bütün ofislerin okuması takılan fişlerini okunamayan yapar (#780)
-- name: FailStaleReceiptCaptures :many
-- Arka plan okuması bitmeden kalan (sunucu yeniden başladı, okuma
-- kesildi) yakalamalar okunamayan fiş olur; ofis yenisini ister.
UPDATE receipt_captures SET status = 'failed', error = @error::text
WHERE status = 'processing' AND created_at < @before::timestamptz
RETURNING *;

-- name: LastReceiptLineAccount :one
-- Fiş ve Z raporu mizan hafızası (#780 madde 14): the account of the most
-- recent receipt journal line under main_code (108 POS, 102 / 309 / 100
-- payment) of this taxpayer, optionally of one ÖKC. Draft lines are
-- generated with the plan's default leaf; a line the office corrected in
-- the draft (SetJournalDraftLineAccount) is what the next one follows.
SELECT l.account_code
FROM journal_draft_lines l
JOIN journal_drafts d ON d.engagement_id = l.engagement_id AND d.id = l.journal_draft_id
WHERE l.organization_id = @organization_id AND l.engagement_id = @engagement_id
  AND l.source_kind = 'receipt' AND starts_with(l.source_id, @source_prefix::text)
  AND l.account_code LIKE @main_code::text || '.%'
  AND (@okc_serial::text = '' OR d.origin->>'okc_serial_number' = @okc_serial::text)
ORDER BY d.updated_at DESC, d.id DESC
LIMIT 1;

-- name: FindIncomingInvoiceForReceipt :one
-- Fatura olarak yüklenen fiş (muhasebecinin talebi): aynı e-Fatura
-- entegratörden zaten geldiyse masraf ikinci kez işlenmesin. Önce ETTN,
-- yoksa satıcı VKN/TCKN + fatura numarası. Kaynakta silinmiş ya da dışarıda
-- bırakılmış fatura sayılmaz.
SELECT i.uuid, i.invoice_number::text AS invoice_number, i.period::text AS period
FROM invoices i
WHERE i.taxpayer_id = @taxpayer_id AND i.direction = 'incoming'
  AND i.deleted_at_source IS NULL AND i.excluded_at IS NULL
  AND ((@ettn::text <> '' AND i.ettn::text = @ettn::text)
       OR (@seller_tax_id::text <> '' AND @invoice_number::text <> ''
           AND upper(i.invoice_number) = upper(@invoice_number::text)
           AND COALESCE(i.customer_tax_number, i.customer_identity_number) = @seller_tax_id::text))
ORDER BY (@ettn::text <> '' AND i.ettn::text = @ettn::text) DESC, i.id
LIMIT 1;

-- tenant-lint: cross-org fatura kaydı mükellefe göredir (ofis bilinmez); masrafın ofisi ve dosyası yüklemenin kaydından okunur, RLS kapsamı yine geçerlidir
-- name: FindReceiptExpensesForInvoice :many
-- FindIncomingInvoiceForReceipt'in tersi: entegratörden ya da UBL ile yeni
-- gelen alış faturası, daha önce masraf olarak yüklenmiş (henüz
-- onaylanmamış) e-Fatura ile aynıysa o masraf ikinci kez işlenmesin. Aynı
-- kural: önce ETTN, yoksa satıcı VKN/TCKN + fatura numarası. e-Arşiv ve fiş
-- sayılmaz; masrafın ofisi ve dosyası yüklemenin kaydından gelir.
SELECT e.id AS expense_id, COALESCE(e.period, '')::text AS expense_period,
       c.organization_id, c.engagement_id,
       i.uuid AS invoice_uuid, i.invoice_number::text AS invoice_number, i.period::text AS invoice_period
FROM invoices i
JOIN expenses e ON e.taxpayer_id = i.taxpayer_id
JOIN LATERAL (
    SELECT rc.organization_id, rc.engagement_id FROM receipt_captures rc
    WHERE rc.taxpayer_id = e.taxpayer_id AND rc.expense_id = e.id
    ORDER BY rc.id LIMIT 1
) c ON true
WHERE i.taxpayer_id = @taxpayer_id AND i.id = @invoice_id AND i.direction = 'incoming'
  AND i.deleted_at_source IS NULL AND i.excluded_at IS NULL
  AND e.approval_status = 'pending'
  AND (CASE WHEN COALESCE((e.ocr_fields->'document_kind'->>'valid')::boolean, false)
                 AND COALESCE(e.ocr_fields->'document_kind'->>'value', '') <> ''
            THEN e.ocr_fields->'document_kind'->>'value'
            WHEN e.receipt_type = 'purchase_invoice' THEN 'invoice' END) IN ('e_fatura', 'invoice')
  AND ((i.ettn IS NOT NULL AND COALESCE((e.ocr_fields->'ettn'->>'valid')::boolean, false)
        AND lower(e.ocr_fields->'ettn'->>'value') = i.ettn::text)
       OR (COALESCE(e.vendor_tax_number, '') <> '' AND COALESCE(e.receipt_number, '') <> ''
           AND upper(i.invoice_number) = upper(e.receipt_number)
           AND COALESCE(i.customer_tax_number, i.customer_identity_number) = e.vendor_tax_number))
ORDER BY e.id;
