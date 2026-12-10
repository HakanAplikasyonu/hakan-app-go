package usecase

import (
	"strings"
	"testing"
	"time"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
)

func groupEntry(id string, day int, docType string, lines int) ae.Entry {
	e := ae.Entry{ID: id, No: id, Date: time.Date(2026, 10, day, 0, 0, 0, 0, time.UTC), Type: ae.EntryMahsup,
		Description: "Masraf: " + id, DocumentType: docType}
	for i := 0; i < lines; i++ {
		e.Lines = append(e.Lines, ae.Line{Account: "770.01", DocNo: id})
	}
	return e
}

// Gruplama kapalı (#1167): fişler olduğu gibi.
func TestGroupLucaEntriesOff(t *testing.T) {
	in := []ae.Entry{groupEntry("a", 1, "receipt", 3), groupEntry("b", 1, "receipt", 3)}
	out, members := groupLucaEntries(in, 0, 0)
	if len(out) != 2 || members != nil || out[0].No != "a" {
		t.Fatalf("%+v %v", out, members)
	}
}

// 7 günlük gruplama: aynı blok ve belge türündeki fişler birleşir; satır
// sınırı aşılınca yeni fiş açılır; fiş no yeniden 1…n.
func TestGroupLucaEntriesDays(t *testing.T) {
	in := []ae.Entry{
		groupEntry("a", 1, "receipt", 3),
		groupEntry("b", 3, "receipt", 3),
		groupEntry("c", 5, "receipt", 3), // 9 lines > 8: new fiş
		groupEntry("d", 6, "invoice_purchase", 3),
		groupEntry("e", 8, "receipt", 3), // next block
	}
	out, members := groupLucaEntries(in, 7, 8)
	var got []string
	for _, e := range out {
		got = append(got, e.No+":"+e.ID+"="+strings.Join(members[e.ID], ","))
	}
	if strings.Join(got, " ") != "1:a=a,b 2:c=c 3:d=d 4:e=e" {
		t.Fatalf("%v", got)
	}
	if out[0].Description != "Masraf fişleri 01.10.2026 - 03.10.2026" || len(out[0].Lines) != 6 || !out[0].Date.Equal(in[1].Date) {
		t.Fatalf("%+v", out[0])
	}
	if out[1].Description != "Masraf: c" || len(in[0].Lines) != 3 {
		t.Fatalf("single fiş changed or input lines changed: %+v %+v", out[1], in[0])
	}
	// 31 gün, sınırsız satır: ayın aynı türdeki fişleri tek fişte.
	out, _ = groupLucaEntries(in, 31, 0)
	if len(out) != 3 || len(out[0].Lines) != 9 {
		t.Fatalf("%+v", out)
	}
}
