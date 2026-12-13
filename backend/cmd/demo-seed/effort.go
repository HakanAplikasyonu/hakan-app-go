package main

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/demo"
	authmodel "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/auth/model"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/effort"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
)

// Efor / adam-saat (#1167): geçen ay ve bu ayın iş günlerinde Ayşe Demir,
// Can Kaya ve Mert Demir'in mükellef sayfalarında geçen süreleri (otomatik
// oturumlar ve "Süre başlat" ile tutulmuş elle kayıtlar, 15–120 dakikalık
// parçalar), çalışanların saatlik maliyeti ve mükelleflerin aylık ücreti.
// Efor raporu iki ayda da dolu: maliyet, ücret ve kâr; Çelik Robotik
// (yabancı faturalar, çok emek) zarar ediyor, diğerleri kârlı. Bu ay
// geçen günlerle orantılı. Oturumlar ofiste hiç oturum yoksa yazılır;
// tekrar çalıştırmada çoğalmaz.

// demoEffortRates: hourly cost (TL) per member e-mail.
var demoEffortRates = map[string]string{
	"sahip@" + demo.EmailDomain:   "900",
	"musavir@" + demo.EmailDomain: "450",
	"stajyer@" + demo.EmailDomain: "200",
}

// demoEffortFees: monthly fee (TL) per taxpayer tax id.
var demoEffortFees = map[string]string{
	"9000000017":  "15000", // Atlas Gıda
	"10000000146": "4500",  // Selin Yılmaz
	"20780000120": "3000",  // Kaya Kırtasiye
	"20780000298": "3000",  // Deniz Market
	"20780000366": "2500",  // Av. Elif Arslan
	"20780000434": "2000",  // Çelik Robotik
}

// demoEffortBudget: minutes a member spends on a taxpayer in a full month.
var demoEffortBudget = []struct {
	email, taxID string
	minutes      int
}{
	{"musavir@" + demo.EmailDomain, "9000000017", 840},
	{"musavir@" + demo.EmailDomain, "10000000146", 240},
	{"musavir@" + demo.EmailDomain, "20780000120", 180},
	{"musavir@" + demo.EmailDomain, "20780000298", 180},
	{"musavir@" + demo.EmailDomain, "20780000366", 120},
	{"musavir@" + demo.EmailDomain, "20780000434", 540},
	{"stajyer@" + demo.EmailDomain, "9000000017", 240},
	{"stajyer@" + demo.EmailDomain, "10000000146", 300},
	{"stajyer@" + demo.EmailDomain, "20780000120", 240},
	{"stajyer@" + demo.EmailDomain, "20780000298", 240},
	{"sahip@" + demo.EmailDomain, "9000000017", 120},
	{"sahip@" + demo.EmailDomain, "20780000434", 90},
}

// demoEffortNotes: manual entry notes per category.
var demoEffortNotes = map[string][]string{
	effort.CategoryMeeting:   {"Telefon görüşmesi: ay sonu belgeleri", "Müşteriyle toplantı: yeni yatırım planı", "Banka ekstresi eksikleri konuşuldu"},
	effort.CategoryAdvice:    {"Şirket aracı giderleri hakkında danışmanlık", "Kira stopajı sorusu", "Personel teşvikleri hakkında bilgi"},
	effort.CategoryTaxReturn: {"KDV beyannamesi hazırlığı", "Muhtasar ve prim hizmet beyannamesi", "Geçici vergi beyanı kontrolü"},
	effort.CategoryOther:     {"Belge düzenleme ve arşiv", "e-Defter berat kontrolü"},
}

// effortChunk is one session before it is placed in the day.
type effortChunk struct {
	userID, engagementID int64
	minutes              int
	manual               bool
	category, note       string
	actions              int
}

// workdays lists the weekdays of the month of first up to (and with) last.
func workdays(first, last time.Time) []time.Time {
	var out []time.Time
	for d := first; !d.After(last) && d.Month() == first.Month(); d = d.AddDate(0, 0, 1) {
		if d.Weekday() != time.Saturday && d.Weekday() != time.Sunday {
			out = append(out, d)
		}
	}
	return out
}

// seedEffort writes the rates, the fees and two months of sessions.
func seedEffort(ctx context.Context, pool *pgxpool.Pool, orgID int64, byEmail map[string]authmodel.User, now time.Time) error {
	owner := byEmail[demo.Members[0].Email]
	q := database.NewQueries(pool)
	svc := effort.New(q)
	caller := effort.Caller{OrganizationID: orgID, UserID: owner.ID, Manager: true}
	return rls.System(ctx, pool, "demo-seed: effort", func(ctx context.Context, tx pgx.Tx) error {
		for email, cost := range demoEffortRates {
			u, ok := byEmail[email]
			if !ok {
				continue
			}
			if _, err := svc.SetRate(ctx, caller, u.UUID, &cost); err != nil {
				return fmt.Errorf("effort rate %s: %w", email, err)
			}
		}
		engs := map[string]int64{}
		for taxID, fee := range demoEffortFees {
			var id int64
			err := tx.QueryRow(ctx, `SELECT e.id FROM engagements e JOIN taxpayers t ON t.id = e.taxpayer_id
				WHERE e.organization_id = $1 AND t.tax_id = $2 AND e.status = 'active' ORDER BY e.id DESC LIMIT 1`,
				orgID, taxID).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return fmt.Errorf("effort engagement: %w", err)
			}
			engs[taxID] = id
			if _, err := svc.SetFee(ctx, caller, id, &fee); err != nil {
				return fmt.Errorf("effort fee %s: %w", taxID, err)
			}
		}

		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM effort_sessions WHERE organization_id = $1)`, orgID).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return nil
		}

		local := now.In(effort.Istanbul)
		today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, effort.Istanbul)
		thisMonth := time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, effort.Istanbul)
		months := []struct {
			days     []time.Time
			fraction float64
		}{
			{workdays(thisMonth.AddDate(0, -1, 0), thisMonth.AddDate(0, 0, -1)), 1},
		}
		cur := workdays(thisMonth, today)
		if all := workdays(thisMonth, thisMonth.AddDate(0, 1, -1)); len(cur) > 0 && len(all) > 0 {
			months = append(months, struct {
				days     []time.Time
				fraction float64
			}{cur, float64(len(cur)) / float64(len(all))})
		}
		r := rand.New(rand.NewPCG(demo.BigSeed, 0xeff0)) //nolint:gosec // deterministik demo verisi
		for _, m := range months {
			// day (index in m.days) → user → chunks of the day.
			plan := make([]map[int64][]effortChunk, len(m.days))
			for _, b := range demoEffortBudget {
				u, ok := byEmail[b.email]
				engID, eok := engs[b.taxID]
				if !ok || !eok {
					continue
				}
				left := int(float64(b.minutes) * m.fraction)
				for left >= 15 {
					c := effortChunk{userID: u.ID, engagementID: engID, minutes: min(left, 15+5*r.IntN(22))}
					left -= c.minutes
					if r.IntN(10) < 4 {
						c.manual = true
						c.category = effort.Categories[r.IntN(len(effort.Categories))]
						notes := demoEffortNotes[c.category]
						c.note = notes[r.IntN(len(notes))]
					} else {
						c.actions = c.minutes*2 + r.IntN(30)
					}
					day := r.IntN(len(m.days))
					if plan[day] == nil {
						plan[day] = map[int64][]effortChunk{}
					}
					plan[day][u.ID] = append(plan[day][u.ID], c)
				}
			}
			for i, users := range plan {
				ids := make([]int64, 0, len(users))
				for id := range users {
					ids = append(ids, id)
				}
				slices.Sort(ids)
				for _, id := range ids {
					chunks := users[id]
					at := m.days[i].Add(9*time.Hour + time.Duration(15+r.IntN(30))*time.Minute)
					for _, c := range chunks {
						active := time.Duration(c.minutes) * time.Minute
						end := at.Add(active)
						if !c.manual {
							end = end.Add(time.Duration(r.IntN(6)) * time.Minute)
						}
						if !end.Before(now.Add(-5 * time.Minute)) {
							break
						}
						in := db.InsertEffortSessionParams{OrganizationID: orgID, EngagementID: c.engagementID, UserID: c.userID}
						in.StartedAt = pgtype.Timestamptz{Time: at, Valid: true}
						in.EndedAt = pgtype.Timestamptz{Time: end, Valid: true}
						in.ActiveSeconds = int32(c.minutes * 60) //nolint:gosec // ≤ 120 dakika
						in.Actions = int32(c.actions)            //nolint:gosec // küçük sayı
						in.Source = effort.SourceAuto
						if c.manual {
							in.Source = effort.SourceManual
							in.Category = pgtype.Text{String: c.category, Valid: true}
							in.Note = c.note
						}
						if _, err := q.InsertEffortSession(ctx, in); err != nil {
							return fmt.Errorf("effort session: %w", err)
						}
						at = end.Add(time.Duration(5+r.IntN(25)) * time.Minute)
					}
				}
			}
		}
		return nil
	})
}
