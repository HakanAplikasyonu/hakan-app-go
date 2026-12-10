package officedash

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
)

// Telefon listesi (#1145). Numbers are made up (555 000 00 xx).

var writePerms = []string{rbac.PermTenantEngagementsRead, rbac.PermTenantEngagementsReadAll, rbac.PermTenantEngagementsWrite}

// phoneCall runs fn as office A's owner on engagement i with a JSON body.
func (e clientsEnv) phoneCall(t *testing.T, fn http.HandlerFunc, method string, i int, phoneUUID string, body any) (int, PhoneList) {
	t.Helper()
	var engUUID, tpUUID uuid.UUID
	if err := e.d.Pool.QueryRow(context.Background(), `SELECT e.uuid, t.uuid FROM engagements e JOIN taxpayers t ON t.id = e.taxpayer_id WHERE e.id = $1`, e.engs[i]).Scan(&engUUID, &tpUUID); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	r := httptest.NewRequest(method, "/x", &buf)
	if phoneUUID != "" {
		r.SetPathValue("phoneUuid", phoneUUID)
	}
	ctx := engagementctx.WithScope(r.Context(), engagementctx.Scope{ID: e.engs[i], UUID: engUUID, OrganizationID: e.org, TaxpayerID: e.tps[i], TaxpayerUUID: tpUUID, Status: "active"})
	ctx = authctx.WithPrincipal(ctx, authctx.Principal{UserInternal: e.owner})
	ctx = orgctx.WithScope(ctx, orgctx.Scope{ID: e.org, Permissions: writePerms})
	w := httptest.NewRecorder()
	rls.Middleware(e.d.Pool, nil, nil)(fn).ServeHTTP(w, r.WithContext(ctx))
	var env struct{ Data PhoneList }
	if w.Code < 300 && w.Body.Len() > 0 {
		if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
			t.Fatalf("%s: %v (%s)", method, err, w.Body.String())
		}
	}
	return w.Code, env.Data
}

func (e clientsEnv) contactPhone(t *testing.T, i int) string {
	t.Helper()
	var p *string
	if err := e.d.Pool.QueryRow(context.Background(), `SELECT contact_phone FROM taxpayers WHERE id = $1`, e.tps[i]).Scan(&p); err != nil {
		t.Fatal(err)
	}
	if p == nil {
		return ""
	}
	return *p
}

func primaryOf(t *testing.T, l PhoneList) Phone {
	t.Helper()
	var out []Phone
	for _, p := range l.Items {
		if p.IsPrimary {
			out = append(out, p)
		}
	}
	if len(out) != 1 {
		t.Fatalf("want exactly one primary, got %d in %+v", len(out), l.Items)
	}
	return out[0]
}

func setupPhones(t *testing.T) clientsEnv {
	t.Helper()
	e := setupClients(t)
	e.h.Phones = database.QueriesFor(e.d.Pool)
	return e
}

func TestPhonesPrimaryStaysUniqueAndMirrors(t *testing.T) {
	e := setupPhones(t)
	h := e.h

	code, l := e.phoneCall(t, h.CreatePhone, http.MethodPost, 0, "", map[string]any{"number": "+90 555 000 00 01", "role": "sahip"})
	if code != http.StatusCreated || len(l.Items) != 1 {
		t.Fatalf("first add = %d %+v", code, l)
	}
	if p := primaryOf(t, l); p.Number != "+905550000001" || !p.WhatsAppEnabled {
		t.Fatalf("first number = %+v (first one becomes primary, WhatsApp on by default)", p)
	}
	if got := e.contactPhone(t, 0); got != "0555 000 00 01" {
		t.Fatalf("contact_phone = %q", got)
	}

	code, l = e.phoneCall(t, h.CreatePhone, http.MethodPost, 0, "", map[string]any{"number": "05550000002", "label": "Muhasebe", "role": "muhasebe"})
	if code != http.StatusCreated || len(l.Items) != 2 || primaryOf(t, l).Number != "+905550000001" {
		t.Fatalf("second add = %d %+v", code, l)
	}
	if code, _ := e.phoneCall(t, h.CreatePhone, http.MethodPost, 0, "", map[string]any{"number": "0555 000 00 02"}); code != http.StatusConflict {
		t.Fatalf("duplicate on the same taxpayer = %d, want 409", code)
	}
	if code, _ := e.phoneCall(t, h.CreatePhone, http.MethodPost, 0, "", map[string]any{"number": "12"}); code != http.StatusUnprocessableEntity && code != http.StatusBadRequest {
		t.Fatalf("invalid number = %d", code)
	}

	var second Phone
	for _, p := range l.Items {
		if p.Number == "+905550000002" {
			second = p
		}
	}
	code, l = e.phoneCall(t, h.UpdatePhone, http.MethodPatch, 0, second.UUID.String(), map[string]any{"is_primary": true, "whatsapp_enabled": false})
	if code != http.StatusOK {
		t.Fatalf("make primary = %d", code)
	}
	if p := primaryOf(t, l); p.UUID != second.UUID || p.WhatsAppEnabled {
		t.Fatalf("primary after switch = %+v", p)
	}
	if got := e.contactPhone(t, 0); got != "0555 000 00 02" {
		t.Fatalf("contact_phone after switch = %q", got)
	}

	// The database refuses a second primary on its own too.
	_, err := e.d.Pool.Exec(context.Background(), `UPDATE taxpayer_phones SET is_primary = true WHERE organization_id = $1 AND taxpayer_id = $2`, e.org, e.tps[0])
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		t.Fatalf("two primaries: err = %v, want unique violation", err)
	}

	// Removing the primary promotes the remaining number.
	code, l = e.phoneCall(t, h.DeletePhone, http.MethodDelete, 0, second.UUID.String(), nil)
	if code != http.StatusOK || len(l.Items) != 1 || primaryOf(t, l).Number != "+905550000001" {
		t.Fatalf("delete primary = %d %+v", code, l)
	}
	if got := e.contactPhone(t, 0); got != "0555 000 00 01" {
		t.Fatalf("contact_phone after delete = %q", got)
	}
	code, l = e.phoneCall(t, h.DeletePhone, http.MethodDelete, 0, l.Items[0].UUID.String(), nil)
	if code != http.StatusOK || len(l.Items) != 0 || e.contactPhone(t, 0) != "" {
		t.Fatalf("delete last = %d %+v contact=%q", code, l, e.contactPhone(t, 0))
	}
}

func TestPhonesSharedCountAndOwners(t *testing.T) {
	e := setupPhones(t)
	h := e.h
	for _, i := range []int{0, 2} {
		if code, _ := e.phoneCall(t, h.CreatePhone, http.MethodPost, i, "", map[string]any{"number": "0555 000 00 07"}); code != http.StatusCreated {
			t.Fatalf("add on %d = %d", i, code)
		}
	}
	_, l := e.phoneCall(t, h.ListPhones, http.MethodGet, 0, "", nil)
	if len(l.Items) != 1 || l.Items[0].SharedCount != 1 {
		t.Fatalf("shared count = %+v", l.Items)
	}

	owners := func(user int64, perms []string, query string) (int, PhoneOwners) {
		r := httptest.NewRequest(http.MethodGet, "/v1/tenant/taxpayer-phones/owners?"+query, nil)
		ctx := authctx.WithPrincipal(r.Context(), authctx.Principal{UserInternal: user})
		ctx = orgctx.WithScope(ctx, orgctx.Scope{ID: e.org, Permissions: perms})
		w := httptest.NewRecorder()
		rls.Middleware(e.d.Pool, database.VisibleTaxpayers(e.d.Pool), nil)(http.HandlerFunc(h.Owners)).ServeHTTP(w, r.WithContext(ctx))
		var env struct{ Data PhoneOwners }
		if w.Code == http.StatusOK {
			if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
				t.Fatal(err)
			}
		}
		return w.Code, env.Data
	}
	code, o := owners(e.owner, allPerms, "number=%2B905550000007")
	if code != http.StatusOK || len(o.Owners) != 2 || o.Owners[0].Title == nil {
		t.Fatalf("owners = %d %+v", code, o)
	}
	var engUUID uuid.UUID
	if err := e.d.Pool.QueryRow(context.Background(), `SELECT uuid FROM engagements WHERE id = $1`, e.engs[0]).Scan(&engUUID); err != nil {
		t.Fatal(err)
	}
	_, o = owners(e.owner, allPerms, "number=05550000007&exclude_engagement="+engUUID.String())
	if len(o.Owners) != 1 || o.Owners[0].Title == nil || *o.Owners[0].Title != "Mükellef 9000000003" {
		t.Fatalf("owners without own taxpayer = %+v", o.Owners)
	}
	// The member sees neither taxpayer 1 nor 3: counted, never named.
	_, o = owners(e.member, []string{rbac.PermTenantEngagementsRead}, "number=05550000007")
	if len(o.Owners) != 2 {
		t.Fatalf("member owners = %+v", o.Owners)
	}
	for _, x := range o.Owners {
		if x.Title != nil || x.EngagementUUID != nil {
			t.Fatalf("member sees a hidden taxpayer: %+v", x)
		}
	}
	if code, _ := owners(e.owner, allPerms, "number=12"); code < 400 || code >= 500 {
		t.Fatalf("bad number = %d", code)
	}
}

// PUT .../contacts (eski tek telefon alanı) listeyi günceller.
func TestLegacyContactPhoneSync(t *testing.T) {
	e := setupPhones(t)
	h := e.h
	put := func(phone string) {
		t.Helper()
		var engUUID, tpUUID uuid.UUID
		if err := e.d.Pool.QueryRow(context.Background(), `SELECT e.uuid, t.uuid FROM engagements e JOIN taxpayers t ON t.id = e.taxpayer_id WHERE e.id = $1`, e.engs[1]).Scan(&engUUID, &tpUUID); err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodPut, "/x", strings.NewReader(`{"phone":"`+phone+`"}`))
		ctx := engagementctx.WithScope(r.Context(), engagementctx.Scope{ID: e.engs[1], UUID: engUUID, OrganizationID: e.org, TaxpayerID: e.tps[1], TaxpayerUUID: tpUUID, Status: "active"})
		ctx = authctx.WithPrincipal(ctx, authctx.Principal{UserInternal: e.owner})
		ctx = orgctx.WithScope(ctx, orgctx.Scope{ID: e.org, Permissions: writePerms})
		w := httptest.NewRecorder()
		rls.Middleware(e.d.Pool, nil, nil)(http.HandlerFunc(h.UpdateContacts)).ServeHTTP(w, r.WithContext(ctx))
		if w.Code != http.StatusOK {
			t.Fatalf("PUT contacts %q = %d %s", phone, w.Code, w.Body.String())
		}
	}
	list := func() PhoneList {
		t.Helper()
		_, l := e.phoneCall(t, h.ListPhones, http.MethodGet, 1, "", nil)
		return l
	}

	put("0555 000 00 03")
	if l := list(); len(l.Items) != 1 || primaryOf(t, l).Number != "+905550000003" {
		t.Fatalf("legacy set on empty list = %+v", l.Items)
	}
	put("0555 000 00 04")
	if l := list(); len(l.Items) != 1 || primaryOf(t, l).Number != "+905550000004" {
		t.Fatalf("legacy change replaces the primary = %+v", l.Items)
	}
	if code, _ := e.phoneCall(t, h.CreatePhone, http.MethodPost, 1, "", map[string]any{"number": "0555 000 00 05"}); code != http.StatusCreated {
		t.Fatalf("add = %d", code)
	}
	put("+90 555 000 00 05")
	l := list()
	if len(l.Items) != 2 || primaryOf(t, l).Number != "+905550000005" {
		t.Fatalf("legacy set to a listed number = %+v", l.Items)
	}
	put("")
	l = list()
	if len(l.Items) != 1 || primaryOf(t, l).Number != "+905550000004" {
		t.Fatalf("legacy clear = %+v", l.Items)
	}
	if got := e.contactPhone(t, 1); got != "0555 000 00 04" {
		t.Fatalf("contact_phone after clear = %q (the promoted number)", got)
	}
}

// phone_to_e164 (SQL, backfill) ve NormalizePhoneE164 (Go) aynı kuralı uygular.
func TestPhoneToE164MatchesGo(t *testing.T) {
	e := setupClients(t)
	for _, in := range []string{
		"0555 000 00 01", "05550000001", "5550000001", "+90 555 000 00 01", "+90 (555) 000-0001",
		"905550000001", "0212 000 00 01", "0850 000 00 01", "+49 151 0000 0001",
		"", "12345", "0655 000 00 01", "+0 123 456 789", "1234567", "0555.000.00.01",
	} {
		var got *string
		if err := e.d.Pool.QueryRow(context.Background(), `SELECT phone_to_e164($1)`, in).Scan(&got); err != nil {
			t.Fatal(err)
		}
		want, ok := NormalizePhoneE164(in)
		if (got != nil) != ok || got != nil && *got != want {
			t.Errorf("phone_to_e164(%q) = %v, Go = %q, %v", in, got, want, ok)
		}
	}
}

// Migration 000290'ın geri doldurması: tek telefon her ofiste birincil
// numara olur; geçersiz telefon satır açmaz; ikinci koşu bir şey değiştirmez.
func TestTaxpayerPhonesBackfill(t *testing.T) {
	e := setupClients(t)
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, e.d.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = admin.Close(ctx) }()

	raw, err := os.ReadFile("../../../migrations/000290_taxpayer_phones.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	start := strings.Index(src, "INSERT INTO taxpayer_phones (organization_id, taxpayer_id, number, role, is_primary, whatsapp_enabled)\nSELECT DISTINCT")
	if start < 0 {
		t.Fatal("backfill statement not found in the migration")
	}
	backfill := src[start : start+strings.Index(src[start:], ";")]

	// Rows made before the migration: the engagement trigger is off.
	mustExec := func(sql string, args ...any) {
		t.Helper()
		if _, err := admin.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	// As the migration does: the owner (backend-owner job) is under FORCE.
	mustExec(`SELECT set_config('app.system', 'on', false)`)
	mustExec(`ALTER TABLE engagements DISABLE TRIGGER trg_engagements_seed_taxpayer_phones`)
	var good, bad int64
	if err := admin.QueryRow(ctx, `INSERT INTO taxpayers (kind, tax_id, title, contact_phone) VALUES ('legal', '9200000001', 'Geri Doldurma 1', '0555 000 00 09') RETURNING id`).Scan(&good); err != nil {
		t.Fatal(err)
	}
	if err := admin.QueryRow(ctx, `INSERT INTO taxpayers (kind, tax_id, title, contact_phone) VALUES ('legal', '9200000002', 'Geri Doldurma 2', '1234567') RETURNING id`).Scan(&bad); err != nil {
		t.Fatal(err)
	}
	// One active engagement per taxpayer: the other office's one has ended
	// (an office that followed the taxpayer before keeps its list too).
	mustExec(`INSERT INTO engagements (organization_id, taxpayer_id, status, ended_at) VALUES ($1, $2, 'ended', NOW())`, e.otherOrg, good)
	mustExec(`INSERT INTO engagements (organization_id, taxpayer_id) VALUES ($1, $2)`, e.org, good)
	mustExec(`INSERT INTO engagements (organization_id, taxpayer_id) VALUES ($1, $2)`, e.org, bad)
	mustExec(`ALTER TABLE engagements ENABLE TRIGGER trg_engagements_seed_taxpayer_phones`)

	count := func() int {
		var n int
		if err := admin.QueryRow(ctx, `SELECT count(*) FROM taxpayer_phones WHERE taxpayer_id IN ($1, $2)`, good, bad).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(); n != 0 {
		t.Fatalf("rows before backfill = %d", n)
	}
	for run := 0; run < 2; run++ {
		mustExec(backfill)
		if n := count(); n != 2 {
			t.Fatalf("run %d: rows = %d, want one per office", run, n)
		}
	}
	rows, err := admin.Query(ctx, `SELECT organization_id, number, role, is_primary, whatsapp_enabled FROM taxpayer_phones WHERE taxpayer_id = $1 ORDER BY organization_id`, good)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var org int64
		var number, role string
		var primary, wa bool
		if err := rows.Scan(&org, &number, &role, &primary, &wa); err != nil {
			t.Fatal(err)
		}
		if number != "+905550000009" || role != PhoneRoleOwner || !primary || !wa {
			t.Fatalf("office %d row = %s %s primary=%v wa=%v", org, number, role, primary, wa)
		}
	}

	// A new engagement copies the contact phone into an empty list.
	var tp int64
	if err := admin.QueryRow(ctx, `INSERT INTO taxpayers (kind, tax_id, title, contact_phone) VALUES ('legal', '9200000003', 'Yeni İlişki', '+90 555 000 00 08') RETURNING id`).Scan(&tp); err != nil {
		t.Fatal(err)
	}
	e.d.Engagement(t, e.org, tp)
	var number string
	var primary bool
	if err := admin.QueryRow(ctx, `SELECT number, is_primary FROM taxpayer_phones WHERE organization_id = $1 AND taxpayer_id = $2`, e.org, tp).Scan(&number, &primary); err != nil {
		t.Fatalf("seeded row: %v", err)
	}
	if number != "+905550000008" || !primary {
		t.Fatalf("seeded row = %s primary=%v", number, primary)
	}
}
