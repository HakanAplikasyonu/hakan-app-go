package legislation

import (
	"bytes"
	"strings"
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/brandkit"
)

func TestPostPDF(t *testing.T) {
	b := brandkit.Brand{Kit: brandkit.Default(), Name: "Örnek Mali Müşavirlik"}
	p := Post{Title: "KDV tebliğinde değişiklik", Note: strings.Repeat("Uzun bir not satırı, sayfayı aşar. ", 120),
		Item: PostItem{IssueDate: "2026-12-11", Kind: "TEBLİĞLER", Title: "Örnek Tebliğ",
			URL: "https://www.resmigazete.gov.tr/eskiler/2026/12/20261211-6.htm"}}
	for _, note := range []string{"", "Kısa not.", p.Note} {
		p.Note = note
		pdf, err := PostPDF(b, nil, p, "https://app.example/mevzuat/ornek/x")
		if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
			t.Fatalf("note %d chars: %v", len(note), err)
		}
	}
	if TurkishDate("2026-12-11") != "11 Aralık 2026" || TurkishDate("bozuk") != "bozuk" {
		t.Fatal("TurkishDate")
	}
	if KindLabel("CUMHURBAŞKANI KARARLARI") != "Cumhurbaşkanı kararları" || KindLabel(" ") != "Mevzuat" {
		t.Fatal("KindLabel")
	}
}
