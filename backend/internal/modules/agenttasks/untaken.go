package agenttasks

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
)

// UntakenTaskAfter: an approved task the helper has not taken this long
// after it was queued becomes "Yardımcı almadı" (HELPER_DID_NOT_TAKE)
// with the last known reason; "Tekrar dene" queues it again (Luca aktarım
// akışı tasarımı, 5).
const UntakenTaskAfter = 10 * time.Minute

// CodeHelperDidNotTake is the error code of a task the helper did not take.
const CodeHelperDidNotTake = "HELPER_DID_NOT_TAKE"

// SweepUntakenTasks is the scheduled sweep across offices (rls.System): a
// queued, approved Luca task the helper did not take within
// UntakenTaskAfter fails with HELPER_DID_NOT_TAKE and the last known
// reason from the office's runner (poll time and heartbeat). A task
// waiting behind a running task of its run is left alone. It returns how
// many tasks ended.
func (s *Service) SweepUntakenTasks(ctx context.Context, now time.Time) (int, error) {
	rows, err := s.q.ListUntakenAgentTasks(ctx, pgtype.Timestamptz{Time: now.Add(-UntakenTaskAfter), Valid: true})
	if err != nil {
		return 0, err
	}
	reasons := map[int64]string{}
	ended := 0
	for _, r := range rows {
		msg, ok := reasons[r.OrganizationID]
		if !ok {
			st, err := s.q.GetHelperRunnerState(ctx, r.OrganizationID)
			var runner *db.GetHelperRunnerStateRow
			if err == nil {
				runner = &st
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return ended, err
			}
			msg = untakenReason(runner, now)
			reasons[r.OrganizationID] = msg
		}
		n, err := s.q.FailUntakenAgentTask(ctx, db.FailUntakenAgentTaskParams{
			ErrorMessage: optText(msg, 2000), OrganizationID: r.OrganizationID, EngagementID: r.EngagementID, ID: r.ID,
		})
		if err != nil {
			return ended, err
		}
		ended += int(n)
	}
	return ended, nil
}

// untakenReason is the user's reason of a task the helper did not take:
// the last known state of the office's runner, then the one step to take.
func untakenReason(r *db.GetHelperRunnerStateRow, now time.Time) string {
	const head = "Yardımcı görevi 10 dakika içinde almadı: "
	const retry = " Sonra Tekrar dene'ye basın."
	if r == nil || !r.HelperSeenAt.Valid {
		return head + "bu ofiste aktarıcı bilgisayar yok. Masaüstü uygulamasında Ayarlar → “Bu bilgisayar aktarıcı olsun”u seçin." + retry
	}
	hb := helperBeatOf(r.LastHeartbeat)
	if since := now.Sub(r.HelperSeenAt.Time); since > HelperOnlineWithin*time.Second {
		why := "yardımcı kapalı"
		switch {
		case hb.BrowserOpen != nil && !*hb.BrowserOpen:
			why = "Edge penceresi kapandı"
		case hb.Enabled != nil && !*hb.Enabled:
			why = "“Yardımcıyı aç” kapalı"
		}
		msg := fmt.Sprintf("%s (son görülme %s önce).", why, ago(since))
		if hb.LastError != "" {
			msg += " Son hata: " + hb.LastError + "."
		}
		return head + msg + " Müşavirin bilgisayarında HAKAN'ı açıp yardımcıyı başlatın." + retry
	}
	switch {
	case hb.DiscoveryActive:
		return head + "ekran tanıtma açık. Masaüstünde ekran tanıtmada “Bitir”e basın." + retry
	case hb.LoginWait:
		return head + "Luca girişi bekleniyor. Masaüstünde Luca'ya giriş yapın." + retry
	case hb.MapPlaceholder:
		return head + "bu bilgisayardaki Luca ekran haritası henüz tanıtılmadı; yardımcı Luca görevi almaz. Masaüstü uygulamasını güncelleyin." + retry
	case r.Busy > 0:
		return head + "bilgisayar başka bir görevi sürdürüyor. O görev bitince Tekrar dene'ye basın."
	}
	msg := "sebep bilinmiyor."
	if hb.LastError != "" {
		msg = "son hata: " + hb.LastError + "."
	}
	return head + msg + retry
}

// ago writes a duration as "N dk" or "N sa".
func ago(d time.Duration) string {
	if d < time.Hour {
		m := int(d / time.Minute)
		if m < 1 {
			m = 1
		}
		return fmt.Sprintf("%d dk", m)
	}
	return fmt.Sprintf("%d sa", int(d/time.Hour))
}

// HideOld hides the office's failed, cancelled and document-less finished
// tasks from the list ("Eskileri temizle"); nothing is deleted. It returns
// how many rows were hidden.
func (s *Service) HideOld(ctx context.Context, sc Scope) (int64, error) {
	return s.q.HideOldAgentTasks(ctx, db.HideOldAgentTasksParams{
		HiddenBy: optInt8(sc.UserID), OrganizationID: sc.OrganizationID, AllEngagements: sc.ReadAll, UserID: sc.UserID,
	})
}
