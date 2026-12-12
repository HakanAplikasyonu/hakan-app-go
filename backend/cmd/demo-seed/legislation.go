package main

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/legislation"
)

// Mevzuat akışı (#1167): demoda ağ yok; dün ve bugün için uydurma başlıklı
// birkaç madde yazılır (kaynak "demo"). Bağlantılar o günün Resmî Gazete
// fihristine gider. Tekrar çalıştırmada çoğalmaz.

var demoLegislation = []struct {
	daysAgo     int
	kind, title string
}{
	{1, "TEBLİĞLER", "Katma Değer Vergisi Genel Uygulama Tebliğinde Değişiklik Yapılmasına Dair Tebliğ (Seri No: 90)"},
	{1, "YÖNETMELİKLER", "Örnek Üniversitesi Önlisans ve Lisans Eğitim-Öğretim Yönetmeliği"},
	{1, "YÖNETMELİKLER", "Sosyal Sigorta İşlemleri Yönetmeliğinde Değişiklik Yapılmasına Dair Yönetmelik"},
	{0, "TEBLİĞLER", "Vergi Usul Kanunu Genel Tebliği (Sıra No: 900): Elektronik Fatura Uygulamaları"},
	{0, "CUMHURBAŞKANI KARARLARI", "Örnek İlinde Bazı Taşınmazların Kamulaştırılması Hakkında Karar"},
	{0, "TEBLİĞLER", "Damga Vergisi Kanunu Genel Tebliği (Seri No: 90)"},
	{2, "TEBLİĞLER", "Gelir Vergisi Genel Tebliği (Seri No: 400)"},
	{2, "YÖNETMELİKLER", "Asgari Ücret Tespit Komisyonu Çalışma Usul ve Esaslarına İlişkin Yönetmelikte Değişiklik"},
	{2, "TEBLİĞLER", "Gümrük Genel Tebliği (Gümrük İşlemleri) (Seri No: 90)"},
	{2, "YÖNETMELİKLER", "Örnek Belediyesi Zabıta Yönetmeliği"},
}

// seedLegislation writes the demo items.
func seedLegislation(ctx context.Context, pool *pgxpool.Pool, now time.Time) error {
	t := now.In(legislation.Istanbul)
	today := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	items := make([]legislation.Item, 0, len(demoLegislation))
	for i, d := range demoLegislation {
		day := today.AddDate(0, 0, -d.daysAgo)
		items = append(items, legislation.Item{
			Date: day, Position: i + 1, Section: "YÜRÜTME VE İDARE BÖLÜMÜ", Kind: d.kind, Title: d.title,
			URL:  legislation.DefaultBaseURL + "/" + day.Format("02.01.2006") + "#demo-" + string(rune('a'+i)),
			Tags: legislation.Tags(d.title),
		})
	}
	_, err := legislation.New(pool, nil, nil, legislation.Config{}, nil).Store(ctx, items, "demo")
	return err
}
