package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/foreigninvoices"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ledgers"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
)

// e-Defter beyan takibi (#1167): üç mükellefin entegratörden alınmış
// e-defter dosyaları (yevmiye, yevmiye beratı, kebir beratı) gerçek içe
// aktarma akışından geçer (VKN ve dönem dosyadan okunur). Ofis e-Defter
// sayfasında yılın dönemleri karışık görünür:
//   - Atlas Gıda: aylar tamam; geçen ay yalnız yevmiye (ledgers.go) ve üç
//     ay önce kebir beratı eksik → berat bekleniyor;
//   - Selin Yılmaz: son iki ay hiç dosya yok → eksik; beş ay önce yalnız
//     yevmiye, son gün geçti → gecikti; diğer aylar tamam;
//   - Çelik Robotik: yedi ay önce başladı; dört ay önce kebir beratı eksik
//     (son gün bu ay), son üç ay eksik, öncesi beklenmiyor.
// Aynı dosya ikinci kez yüklenince yeni kayıt oluşmaz (sha256).

// demoEDefterPlan: per taxpayer, months back (1 = last month) → parts
// (Y yevmiye, YB yevmiye beratı, KB kebir beratı).
var demoEDefterPlan = []struct {
	taxID  string
	months map[int]string
}{
	{"9000000017", map[int]string{2: "Y YB KB", 3: "Y YB", 4: "Y YB KB", 5: "Y YB KB", 6: "Y YB KB", 7: "Y YB KB",
		8: "Y YB KB", 9: "Y YB KB", 10: "Y YB KB", 11: "Y YB KB"}},
	{"10000000146", map[int]string{3: "Y YB KB", 4: "Y YB KB", 5: "Y", 6: "Y YB KB", 7: "Y YB KB", 8: "Y YB KB",
		9: "Y YB KB", 10: "Y YB KB", 11: "Y YB KB"}},
	{"20780000434", map[int]string{4: "Y YB", 5: "Y YB KB", 6: "Y YB KB", 7: "Y YB KB"}},
}

const edefterNS = `xmlns:edefter="http://www.edefter.gov.tr" xmlns:xbrli="http://www.xbrl.org/2003/instance" ` +
	`xmlns:gl-cor="http://www.xbrl.org/int/gl/cor/2006-10-25" xmlns:gl-bus="http://www.xbrl.org/int/gl/bus/2006-10-25" ` +
	`xmlns:xades="http://uri.etsi.org/01903/v1.3.2#"`

// demoEDefterFile is one GİB-named e-defter file: part Y (yevmiye), YB or
// KB (berat of the yevmiye / kebir) of taxID's period. signed is the
// berat's signing day.
func demoEDefterFile(taxID, period, part string, signed time.Time) ledgers.NamedFile {
	start, _ := time.Parse("2006-01", period)
	end := start.AddDate(0, 1, -1)
	entries := "journal"
	if part == "KB" {
		entries = "ledger"
	}
	head := `<gl-cor:documentInfo><gl-cor:entriesType>` + entries + `</gl-cor:entriesType>` +
		`<gl-cor:uniqueID>` + part + strings.ReplaceAll(period, "-", "") + taxID + `</gl-cor:uniqueID>` +
		`<gl-cor:periodCoveredStart>` + start.Format(time.DateOnly) + `</gl-cor:periodCoveredStart>` +
		`<gl-cor:periodCoveredEnd>` + end.Format(time.DateOnly) + `</gl-cor:periodCoveredEnd></gl-cor:documentInfo>` +
		`<gl-cor:entityInformation><gl-bus:organizationIdentifiers><gl-bus:organizationIdentifier>` + taxID +
		`</gl-bus:organizationIdentifier></gl-bus:organizationIdentifiers></gl-cor:entityInformation>`
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	if part == "Y" {
		line := func(code, name, amount, dc string) string {
			return `<gl-cor:entryDetail><gl-cor:account><gl-cor:accountMainID>` + code +
				`</gl-cor:accountMainID><gl-cor:accountMainDescription>` + name +
				`</gl-cor:accountMainDescription></gl-cor:account><gl-cor:amount>` + amount +
				`</gl-cor:amount><gl-cor:debitCreditCode>` + dc + `</gl-cor:debitCreditCode></gl-cor:entryDetail>`
		}
		b.WriteString(`<edefter:defter ` + edefterNS + `><xbrli:xbrl><gl-cor:accountingEntries>` + head)
		b.WriteString(`<gl-cor:entryHeader>` + line("120", "ALICILAR", "120000.00", "D") +
			line("600", "YURTİÇİ SATIŞLAR", "100000.00", "C") + line("391", "HESAPLANAN KDV", "20000.00", "C") + `</gl-cor:entryHeader>`)
		b.WriteString(`<gl-cor:entryHeader>` + line("102", "BANKALAR", "95000.00", "D") +
			line("120", "ALICILAR", "95000.00", "C") + `</gl-cor:entryHeader>`)
		b.WriteString(`<gl-cor:entryHeader>` + line("770", "GENEL YÖNETİM GİDERLERİ", "18000.00", "D") +
			line("102", "BANKALAR", "18000.00", "C") + `</gl-cor:entryHeader>`)
		b.WriteString("</gl-cor:accountingEntries></xbrli:xbrl></edefter:defter>\n")
	} else {
		b.WriteString(`<edefter:berat ` + edefterNS + `><xbrli:xbrl><gl-cor:accountingEntries>` + head +
			`</gl-cor:accountingEntries></xbrli:xbrl>` +
			`<xades:SigningTime>` + signed.Format("2006-01-02") + `T10:00:00</xades:SigningTime></edefter:berat>` + "\n")
	}
	return ledgers.NamedFile{
		Name: fmt.Sprintf("%s-%s-%s-000001.xml", taxID, strings.ReplaceAll(period, "-", ""), part),
		Data: []byte(b.String()),
	}
}

// seedEDefter imports the demo e-defter files and marks the taxpayers as
// e-defter keepers.
func seedEDefter(ctx context.Context, pool *pgxpool.Pool, orgID, userID int64, now time.Time) error {
	t := now.In(foreigninvoices.Istanbul)
	thisMonth := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	yesterday := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -1)
	return rls.System(ctx, pool, "demo-seed: e-defter", func(ctx context.Context, tx pgx.Tx) error {
		svc := ledgers.New(db.New(database.Ambient{Pool: pool}), payrollStore{up: seedStore}, nil)
		yes := true
		for _, p := range demoEDefterPlan {
			var engID, taxpayerID int64
			err := tx.QueryRow(ctx, `SELECT e.id, e.taxpayer_id FROM engagements e JOIN taxpayers t ON t.id = e.taxpayer_id
				WHERE e.organization_id = $1 AND t.tax_id = $2 AND e.status = 'active' ORDER BY e.id DESC LIMIT 1`,
				orgID, p.taxID).Scan(&engID, &taxpayerID)
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return fmt.Errorf("e-defter engagement: %w", err)
			}
			sub := ledgers.Subject{OrganizationID: orgID, EngagementID: engID, TaxpayerID: taxpayerID}
			if _, err := svc.SaveSettings(ctx, sub, ledgers.Settings{PeriodKind: ledgers.PeriodMonthly, EDefter: &yes}, userID); err != nil {
				return fmt.Errorf("e-defter settings %s: %w", p.taxID, err)
			}
			var files []ledgers.NamedFile
			for back, parts := range p.months {
				start := thisMonth.AddDate(0, -back, 0)
				signed := start.AddDate(0, 2, 4)
				if signed.After(yesterday) {
					signed = yesterday
				}
				for _, part := range strings.Fields(parts) {
					files = append(files, demoEDefterFile(p.taxID, start.Format("2006-01"), part, signed))
				}
			}
			res, err := svc.Import(ctx, sub, ledgers.ImportInput{Files: files, UserID: userID})
			if err != nil {
				return fmt.Errorf("e-defter import %s: %w", p.taxID, err)
			}
			if res.Rejected > 0 {
				for _, f := range res.Files {
					if f.Status == ledgers.ImportRejected {
						return fmt.Errorf("e-defter import %s: %s rejected (%s)", p.taxID, f.FileName, f.Reason)
					}
				}
			}
		}
		return nil
	})
}
