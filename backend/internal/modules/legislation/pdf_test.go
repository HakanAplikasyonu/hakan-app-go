package legislation

import (
	"bytes"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/brandkit"
)

// pageCount counts the page objects of an uncompressed-dictionary PDF.
func pageCount(pdf []byte) int {
	return len(regexp.MustCompile(`/Type /Page\b[^s]`).FindAll(pdf, -1))
}

func TestPostPDF(t *testing.T) {
	b := brandkit.Brand{Kit: brandkit.Default(), Name: "Örnek Mali Müşavirlik",
		ContactLine: "0212 000 00 00 · ofis@ornek.test · ornek.test · Örnek Mah. Deneme Sok. No: 1, İstanbul"}
	p := Post{CreatedAt: time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC), Title: "KDV tebliğinde değişiklik: iade belgeleri sadeleşti", Note: strings.Repeat("Uzun bir not satırı, sayfayı aşar. ", 120),
		Item: PostItem{IssueDate: "2026-12-11", Kind: "TEBLİĞLER", Title: "Örnek Tebliğ (Seri No: 90) Çğıöşü",
			URL: "https://www.resmigazete.gov.tr/eskiler/2026/12/20261211-6.htm", Repeated: true}}
	long := p.Note
	for _, note := range []string{"", "KDV iade başvurularında istenen belgeler sadeleştirildi; iade alan müşterilerimizi doğrudan ilgilendiriyor.\n\nBir sonraki başvurunuzda yeni listeyi birlikte gözden geçireceğiz. Sorularınız için ofisimizi arayabilirsiniz.", long} {
		p.Note = note
		pdf, err := PostPDF(b, nil, p, "https://app.example/mevzuat/ornek/x")
		if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
			t.Fatalf("note %d chars: %v", len(note), err)
		}
		pages := pageCount(pdf)
		if note == long && pages < 2 || note != long && pages != 1 {
			t.Fatalf("note %d chars: %d pages", len(note), pages)
		}
		if out := os.Getenv("LEGISLATION_PDF_OUT"); out != "" && note != "" {
			_ = os.WriteFile(out+"-"+map[bool]string{true: "long", false: "short"}[note == long]+".pdf", pdf, 0o600)
		}
	}
	if TurkishDate("2026-12-11") != "11 Aralık 2026" || TurkishDate("bozuk") != "bozuk" {
		t.Fatal("TurkishDate")
	}
	if KindLabel("CUMHURBAŞKANI KARARLARI") != "Cumhurbaşkanı kararları" || KindLabel(" ") != "Mevzuat" {
		t.Fatal("KindLabel")
	}
}

func TestParagraphs(t *testing.T) {
	got := paragraphs("  Birinci\nsatır.\r\n\r\n\n İkinci.  \n\n  ")
	if want := []string{"Birinci\nsatır.", "İkinci."}; !reflect.DeepEqual(got, want) {
		t.Fatalf("paragraphs = %q", got)
	}
	if paragraphs("  ") != nil {
		t.Fatal("blank note")
	}
}
