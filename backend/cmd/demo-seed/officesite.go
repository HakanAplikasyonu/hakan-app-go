package main

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/demo"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/legislation"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/officesite"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
)

// Ofis web sitesi (O1, #1167): demo ofisin sitesi yayında, /site/<alt alan>
// (alt alan: ofisin kısa adı, demo-smmm) oturumsuz açılır. Varsayılan
// bloklar; Hakkımızda ve iletişim doldurulmuş, Yazılar bloğu iki yazıyla
// görünür, Mevzuat bloğu ofisin onayladığı maddeleri (legislation.go)
// gösterir. Ekip ve Duyurular varsayılandaki gibi gizli. Tekrar
// çalıştırmada taslak aynı içerikle yeniden kaydedilir.

// demoSite is the demo office's site; dates are relative to now.
func demoSite(now time.Time) officesite.Site {
	day := func(back int) string {
		return now.In(legislation.Istanbul).AddDate(0, 0, -back).Format(time.DateOnly)
	}
	s := officesite.Default(demo.OrgName)
	s.Description = "Kadıköy'de mali müşavirlik: defter, beyanname, bordro ve şirket kuruluşu."
	for i := range s.Blocks {
		b := &s.Blocks[i]
		switch b.Kind {
		case officesite.KindAbout:
			b.Text = "2008'den beri küçük ve orta ölçekli işletmelere mali müşavirlik hizmeti veriyoruz.\n\n" +
				"Her müşterimizin bir sorumlu müşaviri var; belgelerinizi telefondan gönderir, beyanname ve " +
				"ödeme günlerini zamanında öğrenirsiniz."
		case officesite.KindArticles:
			b.Hidden = false
			b.Items = []officesite.Item{
				{Title: "Yıl sonu kapanışından önce kontrol listesi", Date: day(6),
					Text: "Kasa ve banka bakiyelerini, stok sayımını ve açık faturaları yıl bitmeden gözden geçirin. " +
						"Eksik belgeleri şimdi tamamlamak Ocak ayındaki beyanları kolaylaştırır."},
				{Title: "Masraf fişlerini telefondan nasıl gönderirsiniz?", Date: day(25),
					Text: "Mükellef panelinden fişin fotoğrafını çekip gönderin; tutar ve tarih otomatik okunur. " +
						"Ay sonunu beklemeden gönderdiğiniz fişler beyannameye eksiksiz girer."},
			}
		case officesite.KindContact:
			b.Contact = &officesite.Contact{
				Address: "Örnek Mahallesi Demo Sokak No: 1, Kadıköy / İstanbul",
				Phone:   "0216 555 01 23",
				Email:   "iletisim@" + demo.EmailDomain,
			}
		}
	}
	return s
}

// seedOfficeSite saves and publishes the demo office's site.
func seedOfficeSite(ctx context.Context, pool *pgxpool.Pool, org orgctx.Scope, userID int64, now time.Time) error {
	svc := officesite.New(pool, "", "")
	return rls.System(ctx, pool, "demo-seed: office site", func(ctx context.Context, _ pgx.Tx) error {
		if _, err := svc.Save(ctx, org, userID, officesite.SaveInput{
			Subdomain: officesite.SubdomainFor(org.Slug), Draft: demoSite(now),
		}); err != nil {
			return fmt.Errorf("save: %w", err)
		}
		if _, err := svc.Publish(ctx, org, userID); err != nil {
			return fmt.Errorf("publish: %w", err)
		}
		return nil
	})
}
