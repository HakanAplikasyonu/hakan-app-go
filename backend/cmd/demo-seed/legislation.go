package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/legislation"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
)

// Mevzuat akışı (#1167): demoda ağ yok; dün ve bugün için uydurma başlıklı
// birkaç madde yazılır (kaynak "demo"). Bağlantılar o günün Resmî Gazete
// fihristine gider. Tekrar çalıştırmada çoğalmaz.
//
// İlgili maddelerin kısa notu (AI özeti yerine elle yazılmış, summary) da
// yazılır; summarized_at boş kalır, AI günlük sınırından düşmez. Ofis üç
// maddeyi kendi başlığı ve notuyla onaylamış (yayında): Mevzuat sayfasında
// "Yayınlananlar" ve web sitesinin Mevzuat bloğu boş görünmez.

var demoLegislation = []struct {
	daysAgo     int
	kind, title string
	// summary: the short note under the title (relevant items only).
	summary string
}{
	{1, "TEBLİĞLER", "Katma Değer Vergisi Genel Uygulama Tebliğinde Değişiklik Yapılmasına Dair Tebliğ (Seri No: 90)",
		"KDV iade başvurularında istenen belgeler sadeleştirildi. İade alan mükellefler bir sonraki başvuruda yeni listeye bakmalı."},
	{1, "YÖNETMELİKLER", "Örnek Üniversitesi Önlisans ve Lisans Eğitim-Öğretim Yönetmeliği", ""},
	{1, "YÖNETMELİKLER", "Sosyal Sigorta İşlemleri Yönetmeliğinde Değişiklik Yapılmasına Dair Yönetmelik",
		"İşe giriş ve işten çıkış bildirgelerinin süreleri netleştirildi. Personel çalıştıran işverenler bildirgeleri geciktirmemeli."},
	{0, "TEBLİĞLER", "Vergi Usul Kanunu Genel Tebliği (Sıra No: 900): Elektronik Fatura Uygulamaları",
		"e-Fatura ve e-Arşiv'e geçiş sınırları güncellendi. Cirosu sınırı geçen mükellefler geçiş tarihine kadar entegratör seçmeli."},
	{0, "CUMHURBAŞKANI KARARLARI", "Örnek İlinde Bazı Taşınmazların Kamulaştırılması Hakkında Karar", ""},
	{0, "TEBLİĞLER", "Damga Vergisi Kanunu Genel Tebliği (Seri No: 90)",
		"Sözleşme ve kâğıtlarda damga vergisinin hesaplanması ve ödenmesi açıklandı. Kira ve hizmet sözleşmesi imzalayanları ilgilendirir."},
	{2, "TEBLİĞLER", "Gelir Vergisi Genel Tebliği (Seri No: 400)",
		"Gelir vergisi tarifesi ve istisna tutarları yeni yıl için güncellendi. Kira geliri ve ücret geliri olanların beyanını etkiler."},
	{2, "YÖNETMELİKLER", "Asgari Ücret Tespit Komisyonu Çalışma Usul ve Esaslarına İlişkin Yönetmelikte Değişiklik",
		"Asgari ücret komisyonunun toplanma ve karar usulü değişti. Ücret tutarı ayrıca ilan edilecek."},
	{2, "TEBLİĞLER", "Gümrük Genel Tebliği (Gümrük İşlemleri) (Seri No: 90)",
		"İthalat ve ihracatta gümrük beyannamesi işlemleri sadeleştirildi. Dış ticaret yapan mükellefleri ilgilendirir."},
	{2, "YÖNETMELİKLER", "Örnek Belediyesi Zabıta Yönetmeliği", ""},
}

// demoLegislationURL is the link of the i-th demo item on day.
func demoLegislationURL(day time.Time, i int) string {
	return legislation.DefaultBaseURL + "/" + day.Format("02.01.2006") + "#demo-" + "abcdefghijklmnopqrstuvwxyz"[i:i+1]
}

func legislationToday(now time.Time) time.Time {
	t := now.In(legislation.Istanbul)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// seedLegislation writes the demo items and their short notes.
func seedLegislation(ctx context.Context, pool *pgxpool.Pool, now time.Time) error {
	today := legislationToday(now)
	items := make([]legislation.Item, 0, len(demoLegislation))
	for i, d := range demoLegislation {
		day := today.AddDate(0, 0, -d.daysAgo)
		items = append(items, legislation.Item{
			Date: day, Position: i + 1, Section: "YÜRÜTME VE İDARE BÖLÜMÜ", Kind: d.kind, Title: d.title,
			URL:  demoLegislationURL(day, i),
			Tags: legislation.Tags(d.title),
		})
	}
	if _, err := legislation.New(pool, nil, nil, legislation.Config{}, nil).Store(ctx, items, "demo"); err != nil {
		return err
	}
	for i, d := range demoLegislation {
		if d.summary == "" {
			continue
		}
		day := today.AddDate(0, 0, -d.daysAgo)
		if _, err := pool.Exec(ctx, `UPDATE legislation_items SET summary = $3
			WHERE issue_date = $1 AND url = $2 AND relevant AND summary IS NULL`,
			day, demoLegislationURL(day, i), d.summary); err != nil {
			return fmt.Errorf("legislation summary: %w", err)
		}
	}
	return nil
}

// demoLegislationPosts: the items (index in demoLegislation) the office
// approved, with its own title and note.
var demoLegislationPosts = []struct {
	item        int
	title, note string
}{
	{6, "Gelir vergisi tarifesi yeni yıl için güncellendi",
		"Değerli mükelleflerimiz, gelir vergisi dilimleri ve istisna tutarları yeni yıl için güncellendi. " +
			"Kira ya da ücret geliri olan müşterilerimizin beyanlarını yeni tutarlarla hazırlayacağız. " +
			"Sorularınız için ofisimizi arayabilirsiniz."},
	{2, "SGK bildirgelerinde süreler netleşti",
		"Personel çalıştıran müşterilerimiz: işe giriş bildirgesi işe başlamadan önce, işten çıkış bildirgesi 10 gün içinde verilmeli. " +
			"Yeni personel ya da ayrılan çalışan olduğunda bize hemen haber verin."},
	{3, "e-Fatura geçiş sınırları değişti",
		"Cirosu yeni sınırı geçen müşterilerimiz e-Fatura ve e-Arşiv'e geçmek zorunda. " +
			"Durumunuzu kontrol edip geçiş gerekiyorsa sizi arayacağız; entegratör seçiminde yardımcı oluyoruz."},
}

// seedLegislationPosts approves the demo posts of the office (once per
// item: a second run leaves them as they are).
func seedLegislationPosts(ctx context.Context, pool *pgxpool.Pool, org orgctx.Scope, userID int64, now time.Time) error {
	today := legislationToday(now)
	svc := legislation.New(pool, nil, nil, legislation.Config{}, nil)
	return rls.System(ctx, pool, "demo-seed: legislation posts", func(ctx context.Context, tx pgx.Tx) error {
		for _, p := range demoLegislationPosts {
			d := demoLegislation[p.item]
			day := today.AddDate(0, 0, -d.daysAgo)
			var id uuid.UUID
			err := tx.QueryRow(ctx, `SELECT uuid FROM legislation_items WHERE issue_date = $1 AND url = $2`,
				day, demoLegislationURL(day, p.item)).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return fmt.Errorf("legislation item: %w", err)
			}
			_, err = svc.Approve(ctx, org, userID, id, legislation.PostInput{Title: p.title, Note: p.note})
			if err != nil && !errors.Is(err, legislation.ErrAlreadyApproved) {
				return fmt.Errorf("legislation post %q: %w", p.title, err)
			}
		}
		return nil
	})
}
