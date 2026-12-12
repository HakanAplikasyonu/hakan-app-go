package database_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// Beyan dışı bırakılan fatura (#546) hiçbir hesaba girmez.

var (
	exclusionComment = regexp.MustCompile(`(?m)--.*$`)
	readsInvoices    = regexp.MustCompile(`(?i)\b(FROM|JOIN)\s+invoices\b`)
	updatedAt        = regexp.MustCompile(`"updated_at":"[^"]*",?`)
	activeInvoice    = regexp.MustCompile(`(\w+\.)?status_normalized\s*(=\s*'(active|draft)'|<>\s*'cancelled')`)
)

// showsExcluded: these list documents, they do not add them up; the invoice
// stays visible.
var showsExcluded = []string{"ListRelatedRecords", "ListTaxpayerInvoices", "ListTaxpayerInvoicesAfter"}

// decidesExclusion: the queries of the decision itself.
var decidesExclusion = []string{
	"ExcludeInvoice", "IncludeInvoice", "InvoiceExclusionEntry",
	"CloseInvoiceWarningsForExclusion", "ReopenInvoiceWarningsAfterExclusion",
}

func invoiceQueries(t *testing.T) map[string]string {
	t.Helper()
	files, err := filepath.Glob("queries/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("queries: %v", err)
	}
	out := map[string]string{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range strings.Split("\n"+string(raw), "\n-- name: ")[1:] {
			name, body, _ := strings.Cut(q, " ")
			if body = exclusionComment.ReplaceAllString(body, ""); readsInvoices.MatchString(body) {
				out[name] = body
			}
		}
	}
	return out
}

// Every condition that picks valid invoices also says what it does with the
// excluded ones.
func TestInvoiceQueriesRespectExclusion(t *testing.T) {
	for name, body := range invoiceQueries(t) {
		if slices.Contains(showsExcluded, name) {
			continue
		}
		for _, at := range activeInvoice.FindAllStringIndex(body, -1) {
			// The exclusion is written next to the status.
			near := body[max(0, at[0]-120):min(len(body), at[1]+120)]
			if !strings.Contains(near, "excluded_at") {
				t.Errorf("%s: %q does not filter excluded_at", name, body[at[0]:at[1]])
			}
		}
	}
}

// For each calculation: excluding the invoices gives the same answer as if
// they had never arrived, and taking them back gives the first answer.
func TestExcludedInvoicesLeaveEveryCalculation(t *testing.T) {
	d := testdb.Open(t)
	ctx := context.Background()
	org, user := d.Organization(t), d.User(t)
	tp := d.Taxpayer(t, "legal", "9100000005")
	eng := d.Engagement(t, org, tp)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := d.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE engagements SET started_at = '2025-01-01' WHERE id = $1`, eng)
	exec(`INSERT INTO period_locks (organization_id, engagement_id, taxpayer_id, period, locked_at) VALUES ($1, $2, $3, '2026-03', now() - interval '1 day')`, org, eng, tp)

	n := 0
	add := func(direction, class, date, period, party string, withheld int) (id int64, uid uuid.UUID) {
		t.Helper()
		n++
		if err := d.Pool.QueryRow(ctx, `
			INSERT INTO invoices (taxpayer_id, source_system, source_id, capture_method, invoice_number, direction, type, document_class,
				issue_date, period, currency, tax_summary_source, customer_name, customer_tax_number,
				tax_exclusive_amount, tax_amount, payable_amount, income_tax_withholding_amount, status_normalized)
			VALUES ($1, 'test', $2::text, 'manual', $2::text, $3, 'SATIS', $4, $5::date, $6, 'TRY', 'items', 'Örnek Karşı Taraf', nullif($7, ''),
				1000, 200, 1200, $8, 'active') RETURNING id, uuid`,
			tp, fmt.Sprintf("ORN%d", n), direction, class, date, period, party, withheld).Scan(&id, &uid); err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO invoice_items (taxpayer_id, invoice_id, line_no, name, tax_exclusive_amount, line_extension_amount, total_tax_amount, tax_rate)
			VALUES ($1, $2, 1, 'Kalem', 1000, 1000, 200, 20)`, tp, id)
		exec(`INSERT INTO invoice_tax_summaries (taxpayer_id, invoice_id, tax_rate, base, vat) VALUES ($1, $2, 20, 1000, 200)`, tp, id)
		return id, uid
	}
	const party = "9000000017"
	sale, saleUUID := add("outgoing", "invoice", "2026-03-20", "2026-03", party, 0)
	earlier, _ := add("outgoing", "invoice", "2026-03-05", "2026-03", party, 0)
	purchase, _ := add("incoming", "smm", "2026-03-10", "2026-03", party, 200)
	noParty, _ := add("outgoing", "invoice", "2026-03-11", "2026-03", "", 0)
	noRate, _ := add("incoming", "invoice", "2026-03-12", "2026-03", party, 0)
	exec(`UPDATE invoices SET currency = 'USD' WHERE id = $1`, noRate)
	left := []int64{sale, earlier, purchase, noParty, noRate}
	// A pending expense captured as the same purchase invoice, so the
	// re-check when the invoice arrives (FindReceiptExpensesForInvoice) has
	// something to find.
	var expenseID, attID int64
	if err := d.Pool.QueryRow(ctx, `INSERT INTO expenses (taxpayer_id, source_system, source_id, capture_method, period, receipt_type,
			vendor_tax_number, receipt_number, approval_status)
		VALUES ($1, 'test', 'x-exclusion-1', 'manual', '2026-03', 'purchase_invoice', $2, 'ORN3', 'pending') RETURNING id`, tp, party).Scan(&expenseID); err != nil {
		t.Fatal(err)
	}
	if err := d.Pool.QueryRow(ctx, `INSERT INTO attachments (taxpayer_id, kind, storage_key, sha256, size_bytes, content_type)
		VALUES ($1, 'image', 'exclusion-receipt-key', repeat('c', 64), 8, 'image/jpeg') RETURNING id`, tp).Scan(&attID); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO receipt_captures (organization_id, engagement_id, taxpayer_id, attachment_id, media_type, kind, status, expense_id)
		VALUES ($1, $2, $3, $4, 'image/jpeg', 'expense_receipt', 'draft', $5)`, org, eng, tp, attID, expenseID)
	// The one that stays: same party, date and amount, booked in another month.
	kept, _ := add("outgoing", "invoice", "2026-03-20", "2026-04", party, 0)

	date := func(s string) pgtype.Date {
		v, err := time.Parse("2006-01-02", s)
		if err != nil {
			t.Fatal(err)
		}
		return pgtype.Date{Time: v, Valid: true}
	}
	num := func(s string) pgtype.Numeric {
		var v pgtype.Numeric
		if err := v.Scan(s); err != nil {
			t.Fatal(err)
		}
		return v
	}
	text := func(s string) pgtype.Text { return pgtype.Text{String: s, Valid: true} }
	id8 := func(v int64) pgtype.Int8 { return pgtype.Int8{Int64: v, Valid: true} }
	// Values by field name; a name may have one value per type.
	values := map[string][]any{
		"TaxpayerID": {tp}, "OrganizationID": {org}, "EngagementID": {eng, id8(eng)}, "UserID": {user},
		"EngagementUuid": {pgtype.UUID{}}, "AllEngagements": {true}, "HideExcluded": {true}, "CarriedOver": {false}, "IncludeInvoices": {true},
		"Period": {"2026-03", text("2026-03")}, "FromPeriod": {"2026-03"}, "ToPeriod": {"2026-03"}, "BeforePeriod": {"2026-04"},
		"WindowFrom": {"2026-03"}, "WindowTo": {"2026-03"},
		"Direction": {"outgoing", text("outgoing")}, "Currency": {"TRY"}, "ItemType": {"invoice"},
		"Kinds":  {[]string{"incoming_invoices", "outgoing_invoices"}},
		"Amount": {num("1200")}, "AmountMin": {num("1")}, "AmountMax": {num("5000")}, "Tolerance": {num("0.01")},
		"PayableMin": {num("1199.99")}, "PayableMax": {num("1200.01")},
		"DateFrom": {date("2026-03-01")}, "DateTo": {date("2026-03-31")}, "FromDate": {date("2025-03-01")},
		"BeforeDate": {date("2026-03-20")}, "BeforeID": {kept}, "CursorDate": {date("2027-01-01")}, "CursorID": {int64(1) << 60},
		"IssueDate": {date("2026-03-20")}, "ExcludeID": {kept}, "ID": {kept}, "PartyKey": {party},
		"TaxNumber": {text(party)}, "IdentityNumber": {pgtype.Text{}}, "Iban": {pgtype.Text{}}, "InvoiceNumbers": {[]string{}},
		"AliasTaxIds": {[]string{}}, "NameTerms": {[]string{}},
		"CustomerTaxNumber": {text(party)}, "CustomerIdentityNumber": {pgtype.Text{}}, "Term": {pgtype.Text{}},
		"Uuids": {[]uuid.UUID{saleUUID}}, "BankTransactionID": {int64(0)},
		"Ettn": {""}, "SellerTaxID": {party}, "InvoiceNumber": {"ORN3"}, "InvoiceID": {purchase},
		"Lim": {int32(100)}, "Off": {int32(0)}, "Cap": {int32(100)},
		"DocumentClass": {pgtype.Text{}},
	}
	names := []string{}
	for name, body := range invoiceQueries(t) {
		if strings.Contains(body, "excluded_at") && !slices.Contains(decidesExclusion, name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	if len(names) < 35 {
		t.Fatalf("only %d queries found: %v", len(names), names)
	}
	// What says "this many were left out" is the point of the column.
	counters := map[string][]string{
		"TaxReturnInvoiceStats": {"excluded"}, "VATForecastExcluded": {"excluded"},
		"TaxReturnSectionStats": {"invoice_total", "invoice_ignored"},
	}

	call := func(q *db.Queries, name string) string {
		t.Helper()
		m := reflect.ValueOf(q).MethodByName(name)
		if !m.IsValid() || m.Type().NumIn() != 2 || m.Type().In(1).Kind() != reflect.Struct {
			t.Fatalf("%s: no generated method with parameters", name)
		}
		arg := reflect.New(m.Type().In(1)).Elem()
		for i := range arg.NumField() {
			f := arg.Type().Field(i)
			at := slices.IndexFunc(values[f.Name], func(v any) bool { return reflect.TypeOf(v) == f.Type })
			if at < 0 {
				t.Fatalf("%s: add a value for %s %s", name, f.Name, f.Type)
			}
			arg.Field(i).Set(reflect.ValueOf(values[f.Name][at]))
		}
		out := m.Call([]reflect.Value{reflect.ValueOf(ctx), arg})
		if err, _ := out[1].Interface().(error); errors.Is(err, pgx.ErrNoRows) {
			return "no rows" // a :one lookup that finds nothing is an answer too
		} else if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		raw, err := json.Marshal(out[0].Interface())
		if err != nil {
			t.Fatal(err)
		}
		if skip := counters[name]; skip != nil {
			obj := map[string]any{}
			if err := json.Unmarshal(raw, &obj); err != nil {
				t.Fatal(err)
			}
			for _, k := range skip {
				if _, ok := obj[k]; !ok {
					t.Fatalf("%s: no field %s in %s", name, k, raw)
				}
				delete(obj, k)
			}
			raw, _ = json.Marshal(obj)
		}
		return updatedAt.ReplaceAllString(string(raw), "")
	}
	// Each answer is taken inside a transaction that is rolled back.
	answers := func(change string, args ...any) map[string]string {
		t.Helper()
		tx, err := d.Pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		for _, stmt := range strings.Split(change, ";") {
			if stmt = strings.TrimSpace(stmt); stmt == "" {
				continue
			}
			if _, err := tx.Exec(ctx, stmt, args...); err != nil {
				t.Fatalf("%s: %v", stmt, err)
			}
		}
		out := map[string]string{}
		for _, name := range names {
			sp, err := tx.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			out[name] = call(db.New(pgx.Tx(sp)), name)
			_ = sp.Rollback(ctx)
		}
		return out
	}

	before := answers("")
	never := answers(`DELETE FROM invoice_tax_summaries WHERE invoice_id = ANY($1);
		DELETE FROM invoice_items WHERE invoice_id = ANY($1); DELETE FROM invoices WHERE id = ANY($1)`, left)
	const exclude = `UPDATE invoices SET excluded_at = now(), exclusion_reason = 'other', exclusion_note = 'Örnek' WHERE id = ANY($1)`
	excluded := answers(exclude, left)
	back := answers(exclude+`; UPDATE invoices SET excluded_at = NULL, exclusion_reason = NULL, exclusion_note = NULL WHERE id = ANY($1)`, left)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			if before[name] == never[name] {
				t.Fatalf("the test data does not reach this query: %s", before[name])
			}
			if excluded[name] != never[name] {
				t.Errorf("excluded: %s\nas if never arrived: %s", excluded[name], never[name])
			}
			if back[name] != before[name] {
				t.Errorf("taken back: %s\nbefore: %s", back[name], before[name])
			}
		})
	}
}
