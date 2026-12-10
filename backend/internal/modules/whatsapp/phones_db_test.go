package whatsapp

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// WhatsApp gönderen → mükellef eşlemesi telefon listesinden (#1145).
// Numbers are made up (555 000 00 xx).
func TestLookupChatUsesPhoneListAndFlagsAmbiguity(t *testing.T) {
	d := testdb.Open(t)
	ctx := context.Background()
	org, other := d.Organization(t), d.Organization(t)
	owner, member := d.User(t), d.User(t)
	d.Member(t, org, owner, "owner")
	d.Member(t, org, member, "member")
	tp1, tp2, tp3 := d.Taxpayer(t, "legal", "9300000001"), d.Taxpayer(t, "legal", "9300000002"), d.Taxpayer(t, "legal", "9300000003")
	e1 := d.Engagement(t, org, tp1)
	d.Engagement(t, org, tp2)
	e3 := d.Engagement(t, org, tp3)
	tpOther := d.Taxpayer(t, "legal", "9300000004")
	d.Engagement(t, other, tpOther)
	d.Assign(t, org, e1, member)

	add := func(orgID, tp int64, number string, primary, wa bool) {
		t.Helper()
		if _, err := d.Pool.Exec(ctx, `
			INSERT INTO taxpayer_phones (organization_id, taxpayer_id, number, is_primary, whatsapp_enabled)
			VALUES ($1, $2, $3, $4, $5)`, orgID, tp, number, primary, wa); err != nil {
			t.Fatal(err)
		}
	}
	// tp1: owner's number (primary) and the accountant's (second, WhatsApp).
	add(org, tp1, "+905550000011", true, true)
	add(org, tp1, "+905550000012", false, true)
	// The accountant also works for tp2: the shared number is ambiguous.
	add(org, tp2, "+905550000012", true, true)
	// tp3 has the number but not for WhatsApp; tp3's own one is unique.
	add(org, tp3, "+905550000011", false, false)
	add(org, tp3, "+905550000013", true, true)
	// Another office's taxpayer never counts.
	add(other, tpOther, "+905550000013", true, true)

	svc := New(d.Pool, nil, nil, nil, nil)
	lookup := func(s rls.Scope, key string) ChatLookup {
		t.Helper()
		var out ChatLookup
		err := rls.WithScope(ctx, d.Pool, s, func(ctx context.Context, _ pgx.Tx) error {
			var err error
			out, err = svc.LookupChat(ctx, org, key)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	all := rls.Scope{OrganizationID: org, UserID: owner, EngagementsReadAll: true, TaxpayerIDs: []int64{tp1, tp2, tp3}}

	// The second (non-primary) number finds the taxpayer too.
	if l := lookup(all, "905550000011@c.us"); len(l.Suggestions) != 1 || l.Ambiguous || l.Suggestions[0].Title != "Mükellef 9300000001" {
		t.Fatalf("owner number = %+v (WhatsApp-off number of tp3 must not count)", l)
	}
	if l := lookup(all, "905550000013@c.us"); len(l.Suggestions) != 1 || l.Ambiguous {
		t.Fatalf("number shared only with another office = %+v", l)
	}
	if l := lookup(all, "905550000012@c.us"); len(l.Suggestions) != 2 || !l.Ambiguous {
		t.Fatalf("shared number = %+v, want two suggestions and ambiguous", l)
	}
	// A member who sees only tp1 gets one suggestion but must still be asked.
	limited := rls.Scope{OrganizationID: org, UserID: member, TaxpayerIDs: []int64{tp1}}
	if l := lookup(limited, "905550000012@c.us"); len(l.Suggestions) != 1 || !l.Ambiguous {
		t.Fatalf("member, shared number = %+v, want one suggestion and ambiguous", l)
	}
	// National form of the same chat number.
	if l := lookup(all, "05550000011"); len(l.Suggestions) != 1 || l.Ambiguous {
		t.Fatalf("national key = %+v", l)
	}
	// An ended engagement's taxpayer does not make a number ambiguous.
	d.EndEngagement(t, e3)
	add(org, tp3, "+905550000014", false, true)
	add(org, tp1, "+905550000014", false, true)
	if l := lookup(all, "905550000014@c.us"); len(l.Suggestions) != 1 || l.Ambiguous {
		t.Fatalf("number of an ended client = %+v", l)
	}
}
