package posting

import (
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/engine"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
)

// #1167: money coming in is never a bank fee, rent, salary or tax payment,
// whatever the movement was once classified as; the defaults follow the
// direction.
func TestDefaultsFollowDirection(t *testing.T) {
	for _, c := range []struct {
		detail banking.Detail
		dir    banking.Direction
		want   string // "" none
	}{
		{banking.DetailBankFee, banking.DirOut, "780"},
		{banking.DetailBankFee, banking.DirIn, ""},
		{banking.DetailRentPayment, banking.DirOut, "770"},
		{banking.DetailRentPayment, banking.DirIn, ""},
		{banking.DetailSalaryPayment, banking.DirIn, ""},
		{banking.DetailTaxPayment, banking.DirIn, ""},
		{banking.DetailInsurancePayment, banking.DirIn, ""},
		{banking.DetailUtilityPayment, banking.DirIn, ""},
		{banking.DetailInterestIncome, banking.DirIn, "642"},
		{banking.DetailInterestIncome, banking.DirOut, ""},
		{banking.DetailPOSSettlement, banking.DirOut, ""},
		{banking.DetailCustomerCollection, banking.DirIn, "120"},
		{banking.DetailSupplierPayment, banking.DirOut, "320"},
	} {
		d, ok := defaultFor(c.detail, c.dir)
		got := ""
		if ok {
			got = d.code
		}
		if got != c.want {
			t.Errorf("%s/%s: %q, want %q", c.detail, c.dir, got, c.want)
		}
	}
	// The Luca list export falls back to the cari main account by direction.
	if got := DefaultCounterAccount(banking.DetailRentPayment, banking.DirIn); got != "120" {
		t.Errorf("incoming rent export default %s, want 120", got)
	}
	if got := DefaultCounterAccount(banking.DetailRentPayment, banking.DirOut); got != "770" {
		t.Errorf("outgoing rent export default %s, want 770", got)
	}
}

// #1167: a bare 120 / 320 (or any plan account with sub accounts) is a
// group account: it is shown with its own name and cannot be approved.
func TestNeedsSubAccount(t *testing.T) {
	plan := []engine.PlanAccount{
		{Code: "120", Name: "ALICILAR"},
		{Code: "120.01", Name: "YURT İÇİ ALICILAR"},
		{Code: "120.01.001", Name: "DENEME TİCARET", IsLeaf: true},
		{Code: "770", Name: "GENEL YÖNETİM GİDERLERİ", IsLeaf: true},
	}
	for _, c := range []struct {
		code string
		plan []engine.PlanAccount
		want bool
		name string
	}{
		{"120", nil, true, "Alıcılar"},
		{"320", nil, true, "Satıcılar"},
		{"780", nil, false, ""},
		{"120.01.001", nil, false, ""},
		{"120", plan, true, "ALICILAR"},
		{"120.01", plan, true, "YURT İÇİ ALICILAR"},
		{"120.01.001", plan, false, ""},
		{"120.01.999", plan, false, ""}, // a new sub account the plan does not list yet
		{"770", plan, false, ""},
	} {
		got, name := needsSubAccount(c.code, c.plan)
		if got != c.want || name != c.name {
			t.Errorf("%s: %v %q, want %v %q", c.code, got, name, c.want, c.name)
		}
	}
}
