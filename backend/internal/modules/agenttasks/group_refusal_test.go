package agenttasks

import (
	"reflect"
	"testing"
)

func TestRefusedGroupAccounts(t *testing.T) {
	got := RefusedGroupAccounts("780.01 alt hesap değildir.", []EntryResult{
		{Row: 2, Status: "failed", Reason: "[2/5] 770.03 Alt Hesap Degildir"},
		{Row: 3, Status: "failed", Reason: "780.01 alt hesap değildir"},
		{Row: 4, Status: "failed", Reason: "Borç alacak eşit değil"},
	})
	if want := []string{"770.03", "780.01"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := RefusedGroupAccounts("3 fiş aktarıldı", nil); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}
