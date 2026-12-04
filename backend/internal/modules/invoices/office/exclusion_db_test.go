package office

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/ublmap"
	periodsrepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/activity"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

type exclusionEnv struct {
	env
	periods *periodsrepo.Postgres
	uid     int64
	twin    uuid.UUID
}

func setupExclusion(t *testing.T) exclusionEnv {
	t.Helper()
	e := exclusionEnv{env: setup(t)}
	e.periods = periodsrepo.New(e.d.Pool)
	e.h.WithActivity(activity.NewRecorder(e.q, nil)).WithExclusions(e.periods)
	e.uid = e.d.User(t)
	e.exec(t, `UPDATE users SET name = 'Ayşe', surname = 'Kurcu' WHERE id = $1`, e.uid)
	// The same document again under another ETTN and number.
	if err := e.d.Pool.QueryRow(context.Background(), `
		INSERT INTO invoices (taxpayer_id, source_system, source_id, capture_method, invoice_number, direction, type, issue_date, period,
			customer_tax_number, customer_identity_number, customer_name, currency, tax_exclusive_amount, tax_amount, payable_amount, tax_summary_source, status_normalized)
		SELECT taxpayer_id, 'test', 'IKIZ', 'manual', 'ORN2026000000777', direction, type, issue_date, period,
			customer_tax_number, customer_identity_number, customer_name, currency, tax_exclusive_amount, tax_amount, payable_amount, 'items', 'active'
		FROM invoices WHERE uuid = $1 RETURNING uuid`, e.inv).Scan(&e.twin); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e exclusionEnv) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := e.d.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (e exclusionEnv) as(t *testing.T, fn http.HandlerFunc, method, inv, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, "/x", strings.NewReader(body))
	r.SetPathValue("invoiceUuid", inv)
	w := httptest.NewRecorder()
	fn(w, r.WithContext(authctx.WithPrincipal(engagementctx.WithScope(r.Context(), e.scope), authctx.Principal{UserInternal: e.uid})))
	return w
}

func expectData[T any](t *testing.T, w *httptest.ResponseRecorder, code int) T {
	t.Helper()
	var env struct {
		Data T `json:"data"`
	}
	if w.Code != code || json.Unmarshal(w.Body.Bytes(), &env) != nil {
		t.Fatalf("want %d, got %d %s", code, w.Code, w.Body)
	}
	return env.Data
}

func (e exclusionEnv) warningStatus(t *testing.T) string {
	t.Helper()
	var s string
	if err := e.d.Pool.QueryRow(context.Background(), `SELECT status FROM data_warnings WHERE engagement_id = $1 AND code = 'TAX_TOTAL_MISMATCH'`, e.scope.ID).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func refused(t *testing.T, w *httptest.ResponseRecorder, code int, errCode string) {
	t.Helper()
	if w.Code != code || !strings.Contains(w.Body.String(), errCode) {
		t.Fatalf("want %d %s, got %d %s", code, errCode, w.Code, w.Body)
	}
}

// Mükerrer fatura beyan dışı bırakılır ve geri alınır: uyarı kendiliğinden
// kapanır ve açılır, kim / neden kayda geçer.
func TestExcludeInvoiceAsDuplicate(t *testing.T) {
	e := setupExclusion(t)

	type candidates struct {
		Items []DuplicateCandidate `json:"items"`
	}
	c := expectData[candidates](t, e.as(t, e.h.duplicateCandidates, http.MethodGet, e.inv, ""), http.StatusOK)
	if len(c.Items) != 1 || c.Items[0].UUID != e.twin || c.Items[0].InvoiceNumber != "ORN2026000000777" {
		t.Fatalf("candidates %+v", c.Items)
	}
	if d := expectData[Detail](t, e.as(t, e.h.get, http.MethodGet, e.inv, ""), http.StatusOK); d.Exclusion != nil || d.BankMatchCount != 0 {
		t.Fatalf("fresh invoice %+v", d.Exclusion)
	}

	for _, bad := range []string{
		`{"reason":"duplicate"}`,
		`{"reason":"other"}`,
		`{"reason":"other","note":"   "}`,
		`{"reason":"guess","note":"x"}`,
		`{"reason":"delivery_error","duplicate_of":"` + e.twin.String() + `"}`,
		`{"reason":"other","note":"` + strings.Repeat("ş", 401) + `"}`,
	} {
		refused(t, e.as(t, e.h.exclude, http.MethodPut, e.inv, bad), http.StatusBadRequest, "INVALID_EXCLUSION")
	}
	refused(t, e.as(t, e.h.exclude, http.MethodPut, e.inv, `{"reason":"duplicate","sebep":"x"}`), http.StatusBadRequest, "INVALID_BODY")
	for _, original := range []string{e.inv, uuid.NewString()} {
		refused(t, e.as(t, e.h.exclude, http.MethodPut, e.inv, `{"reason":"duplicate","duplicate_of":"`+original+`"}`),
			http.StatusUnprocessableEntity, "INVALID_ORIGINAL")
	}

	body := `{"reason":"duplicate","note":" Aynı fatura iki kez geldi. ","duplicate_of":"` + e.twin.String() + `"}`
	d := expectData[Detail](t, e.as(t, e.h.exclude, http.MethodPut, e.inv, body), http.StatusOK)
	x := d.Exclusion
	if x == nil || x.Reason != "duplicate" || x.Note == nil || *x.Note != "Aynı fatura iki kez geldi." ||
		x.SetByName != "Ayşe Kurcu" || x.SetAt.IsZero() || x.DuplicateOf == nil || x.DuplicateOf.UUID != e.twin {
		t.Fatalf("exclusion %+v", x)
	}
	if got := e.warningStatus(t); got != "resolved" {
		t.Fatalf("warning %s, want resolved", got)
	}
	// The original may not be excluded as a copy of the excluded one: both
	// would leave the return.
	refused(t, e.as(t, e.h.exclude, http.MethodPut, e.twin.String(), `{"reason":"duplicate","duplicate_of":"`+e.inv+`"}`),
		http.StatusUnprocessableEntity, "INVALID_ORIGINAL")
	// The same request again changes nothing and is not an error.
	expectData[Detail](t, e.as(t, e.h.exclude, http.MethodPut, e.inv, body), http.StatusOK)

	d = expectData[Detail](t, e.as(t, e.h.include, http.MethodDelete, e.inv, ""), http.StatusOK)
	if d.Exclusion != nil {
		t.Fatalf("after include %+v", d.Exclusion)
	}
	if got := e.warningStatus(t); got != "open" {
		t.Fatalf("warning %s, want open", got)
	}

	var log string
	if err := e.d.Pool.QueryRow(context.Background(), `SELECT string_agg(action || ':' || coalesce(payload->>'reason', ''), ',' ORDER BY id)
		FROM activity_events WHERE resource = 'invoice' AND resource_uuid = $1`, e.inv).Scan(&log); err != nil {
		t.Fatal(err)
	}
	if want := "invoice.exclusion.set:duplicate,invoice.exclusion.clear:"; log != want {
		t.Fatalf("activity %s, want %s", log, want)
	}
}

// Kilitli ayda hiçbir şey yazılmaz; karar talep olur ve kabul edilince uygulanır.
func TestExclusionInLockedPeriodWaits(t *testing.T) {
	e := setupExclusion(t)
	ctx := context.Background()
	e.exec(t, `INSERT INTO period_locks (organization_id, engagement_id, taxpayer_id, period)
		SELECT $1, $2, $3, period FROM invoices WHERE uuid = $4`, e.scope.OrganizationID, e.scope.ID, e.scope.TaxpayerID, e.inv)

	type held struct {
		ChangeRequestUUID uuid.UUID `json:"change_request_uuid"`
		Period            string    `json:"period"`
	}
	body := `{"reason":"delivery_error"}`
	first := expectData[held](t, e.as(t, e.h.exclude, http.MethodPut, e.inv, body), http.StatusAccepted)
	if first.ChangeRequestUUID == uuid.Nil || first.Period == "" {
		t.Fatalf("held %+v", first)
	}
	if again := expectData[held](t, e.as(t, e.h.exclude, http.MethodPut, e.inv, body), http.StatusAccepted); again != first {
		t.Fatalf("a second request was opened: %+v", again)
	}
	if d := expectData[Detail](t, e.as(t, e.h.get, http.MethodGet, e.inv, ""), http.StatusOK); d.Exclusion != nil {
		t.Fatal("written although the month is locked")
	}
	var open int
	if err := e.d.Pool.QueryRow(ctx, `SELECT count(*) FROM data_warnings WHERE engagement_id = $1 AND code = 'LOCKED_PERIOD_CHANGE' AND status = 'open'`, e.scope.ID).Scan(&open); err != nil || open != 1 {
		t.Fatalf("%d locked period warnings (%v)", open, err)
	}

	s := usecase.Subject{OrganizationID: e.scope.OrganizationID, EngagementID: e.scope.ID, TaxpayerID: e.scope.TaxpayerID}
	if cr, err := e.periods.GetChangeRequest(ctx, s, first.ChangeRequestUUID); err != nil || cr.Kind != "exclude" {
		t.Fatalf("request kind %q (%v), want exclude", cr.Kind, err)
	}
	if _, err := usecase.New(e.periods).Apply(ctx, s, first.ChangeRequestUUID, e.uid); err != nil {
		t.Fatal(err)
	}
	d := expectData[Detail](t, e.as(t, e.h.get, http.MethodGet, e.inv, ""), http.StatusOK)
	if d.Exclusion == nil || d.Exclusion.Reason != "delivery_error" || d.Exclusion.SetByName != "Ayşe Kurcu" {
		t.Fatalf("after the decision %+v", d.Exclusion)
	}
	if got := e.warningStatus(t); got != "resolved" {
		t.Fatalf("warning %s, want resolved", got)
	}
}

// Kaynak aynı faturayı daha iyi bir kaynaktan yeniden yazınca karar kalır.
func TestExclusionSurvivesSourceSync(t *testing.T) {
	e := setupExclusion(t)
	ctx := context.Background()
	expectData[Detail](t, e.as(t, e.h.exclude, http.MethodPut, e.inv, `{"reason":"not_this_taxpayer"}`), http.StatusOK)
	e.exec(t, `UPDATE invoices SET capture_method = 'manual', source_system = 'test' WHERE uuid = $1`, e.inv)
	mapped, err := ublmap.MapXML(e.xml, ublmap.Options{OwnTaxID: ownVKN})
	if err != nil {
		t.Fatal(err)
	}
	mapped.Invoice.SourceID = "baska-kaynak"
	tx, err := e.d.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var att int64
	if err := tx.QueryRow(ctx, `SELECT id FROM attachments WHERE taxpayer_id = $1 LIMIT 1`, e.scope.TaxpayerID).Scan(&att); err != nil {
		t.Fatal(err)
	}
	res, err := repository.SaveInvoice(ctx, tx, e.scope.TaxpayerID, mapped.Invoice, att)
	if err != nil || res.Outcome != repository.OutcomeReplaced || !res.Excluded {
		t.Fatalf("save: %+v %v", res, err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if d := expectData[Detail](t, e.as(t, e.h.get, http.MethodGet, e.inv, ""), http.StatusOK); d.Exclusion == nil || d.Exclusion.Reason != "not_this_taxpayer" {
		t.Fatalf("the sync dropped the exclusion: %+v", d.Exclusion)
	}
}

// Listede rozet için alan ve gizleme süzgeci.
func TestListHidesExcluded(t *testing.T) {
	e := setupExclusion(t)
	expectData[Detail](t, e.as(t, e.h.exclude, http.MethodPut, e.inv, `{"reason":"other","note":"Deneme"}`), http.StatusOK)
	list := func(query string) (total int64, excluded int) {
		t.Helper()
		w := e.call(t, e.h.list, "/x?"+query, nil)
		p := expectData[struct {
			Items []Row `json:"items"`
			Total int64 `json:"total"`
		}](t, w, http.StatusOK)
		for _, r := range p.Items {
			if r.Excluded {
				excluded++
			}
		}
		return p.Total, excluded
	}
	if total, n := list(""); total != 2 || n != 1 {
		t.Fatalf("all: %d, excluded %d", total, n)
	}
	if total, n := list("hide_excluded=true"); total != 1 || n != 0 {
		t.Fatalf("hidden: %d, excluded %d", total, n)
	}
}
