package agenttasks

// Arka planda otomatik aktarım (Luca aktarım akışı tasarımı, 7): mükellef
// başına "Onaylanan belgeleri Luca'ya kendiliğinden aktar" ayarı açıksa,
// aktarıcı yardımcı çevrimiçiyken sunucu onaylı ve aktarılmamış belgeler
// için onaylı bir aktarım görevi açar. Ön kontrol sunucuda koşar (elle
// "Luca'ya aktar" ile aynı yol: checkedExport). Kırmızı satır varsa görev
// açılmaz, ayarda "Yapılacak: <tek adım>" kalır. Durma kuralları:
// otomatik görev "Kontrol gerekli" olursa, firma / VKN tutmazsa ya da
// yükleme sonucu okunamazsa o mükellefte otomatik mod askıya alınır.
// Firmanın ilk gerçek aktarımı onaylanmadan otomatik mod başlamaz. Aynı
// belgenin ikinci kez yüklenmemesini aktarıldı işareti sağlar.

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
)

// AutoExportEvery is how often the background auto export runs.
const AutoExportEvery = 5 * time.Minute

// Texts of the auto export state (Turkish, as the panel shows them).
const (
	todoPrefix         = "Yapılacak: "
	msgAutoFirstImport = "Bu firmanın ilk aktarımını elle başlatın ve Luca'da kontrol edip onaylayın; otomatik aktarım sonra başlar."
	msgAutoPausedCheck = "Otomatik aktarım durdu: son aktarım \"Kontrol gerekli\" oldu. Luca'da fişlere bakıp onaylayın, sonra ayarı yeniden açın."
	msgAutoPausedFirm  = "Otomatik aktarım durdu: Luca'daki firma ya da VKN tutmadı. Firmayı kontrol edin, sonra ayarı yeniden açın."
	// The lock: Luca's Fiş Kes step is not known yet, so no voucher can be
	// made without the accountant (#1031).
	msgAutoLocked       = "Otomatik aktarım şimdilik kapalı: Luca'daki \"Fiş Kes\" adımı henüz doğrulanmadı. Belgeleri \"Luca'ya aktar\" ile gönderin ve Fiş Kes'i Luca'da kendiniz tamamlayın."
	msgAutoPausedUnread = "Otomatik aktarım durdu: yükleme sonucu okunamadı. Luca'da kontrol edin, sonra ayarı yeniden açın."
)

// AutoExport is a taxpayer's auto export setting and state.
type AutoExport struct {
	EngagementUUID uuid.UUID  `json:"engagement_uuid"`
	Enabled        bool       `json:"enabled"`
	ChangedAt      time.Time  `json:"changed_at"`
	Paused         bool       `json:"paused"`
	PausedAt       *time.Time `json:"paused_at"`
	PausedReason   string     `json:"paused_reason"`
	PausedTaskUUID *uuid.UUID `json:"paused_task_uuid"`
	// DisplayReason: "Yapılacak: <tek adım>" when the server's pre-check
	// had a red row; empty otherwise.
	DisplayReason string     `json:"display_reason"`
	TodoAction    string     `json:"todo_action"`
	CheckedAt     *time.Time `json:"checked_at"`
}

// AutoExportLock is why no taxpayer's auto export can run now; empty while
// it can.
func (s *Service) AutoExportLock() string {
	if s.lucaFisKesReady() {
		return ""
	}
	return msgAutoLocked
}

// AutoExportInput turns the setting on or off.
type AutoExportInput struct {
	Enabled bool `json:"enabled"`
}

func autoExportView(engUUID uuid.UUID, r db.LucaAutoExport) AutoExport {
	v := AutoExport{
		EngagementUUID: engUUID, Enabled: r.Enabled, ChangedAt: r.UpdatedAt.Time,
		Paused: r.PausedAt.Valid, PausedAt: tsPtr(r.PausedAt), PausedReason: r.PausedReason.String,
		DisplayReason: r.Todo.String, TodoAction: r.TodoAction.String, CheckedAt: tsPtr(r.CheckedAt),
	}
	if r.PausedTaskUuid.Valid {
		id := uuid.UUID(r.PausedTaskUuid.Bytes)
		v.PausedTaskUUID = &id
	}
	return v
}

// ListAutoExports lists the office's auto export settings the caller sees
// (a taxpayer without a row is off).
func (s *Service) ListAutoExports(ctx context.Context, sc Scope) ([]AutoExport, error) {
	rows, err := s.q.ListLucaAutoExports(ctx, db.ListLucaAutoExportsParams{
		OrganizationID: sc.OrganizationID, AllEngagements: sc.ReadAll, UserID: sc.UserID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]AutoExport, 0, len(rows))
	for _, r := range rows {
		out = append(out, autoExportView(r.EngagementUuid, db.LucaAutoExport{
			OrganizationID: r.OrganizationID, EngagementID: r.EngagementID, Enabled: r.Enabled, ChangedBy: r.ChangedBy,
			ResumedAt: r.ResumedAt, PausedAt: r.PausedAt, PausedReason: r.PausedReason, PausedTaskUuid: r.PausedTaskUuid,
			Todo: r.Todo, TodoAction: r.TodoAction, CheckedAt: r.CheckedAt, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		}))
	}
	return out, nil
}

// SetAutoExport turns a taxpayer's auto export on or off (the office
// administrator only: the route's permission). Turning it on clears a
// pause; the stop rules look at the tasks opened after it. While auto
// export is locked it can only be turned off (ErrAutoExportLocked).
func (s *Service) SetAutoExport(ctx context.Context, sc Scope, engUUID uuid.UUID, in AutoExportInput) (AutoExport, error) {
	if in.Enabled && s.AutoExportLock() != "" {
		return AutoExport{}, ErrAutoExportLocked
	}
	engs, err := s.q.ListHelperEngagements(ctx, db.ListHelperEngagementsParams{
		OrganizationID: sc.OrganizationID, Uuids: []uuid.UUID{engUUID}, AllEngagements: sc.ReadAll, UserID: sc.UserID,
	})
	if err != nil {
		return AutoExport{}, err
	}
	if len(engs) == 0 {
		return AutoExport{}, ErrNotFound
	}
	r, err := s.q.SetLucaAutoExport(ctx, db.SetLucaAutoExportParams{
		OrganizationID: sc.OrganizationID, EngagementID: engs[0].ID, Enabled: in.Enabled, ChangedBy: optInt8(sc.UserID),
	})
	if err != nil {
		return AutoExport{}, err
	}
	return autoExportView(engUUID, r), nil
}

// autoPeriods are the periods the auto export looks at: this month and
// the previous one.
func autoPeriods(now time.Time) []string {
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	return []string{first.Format("2006-01"), first.AddDate(0, -1, 0).Format("2006-01")}
}

// pauseReason is the stop rule's text for the task that stopped auto mode.
func pauseReason(status, code string) string {
	switch {
	case status == StatusNeedsCheck:
		return msgAutoPausedCheck
	case code == "UPLOAD_RESULT_UNREAD":
		return msgAutoPausedUnread
	default:
		return msgAutoPausedFirm
	}
}

// SweepAutoExports is the background auto export across offices
// (rls.System, every AutoExportEvery). For each taxpayer with the setting
// on and not paused: a stop rule pauses it; without a confirmed first
// import nothing opens; with the office's runner online (polled in the
// last minute), for this and the previous month, a period with new
// approved documents and no open export gets an approved bulk export
// through the pre-check (auto=true; invoices skipped while the account
// plan cannot be read). A red pre-check row opens nothing and is kept as
// "Yapılacak: …". While auto export is locked every open setting is paused
// with the reason and nothing opens. It returns how many exports it opened.
func (s *Service) SweepAutoExports(ctx context.Context, now time.Time) (int, error) {
	rows, err := s.q.ListLucaAutoExportEngagements(ctx)
	if err != nil {
		return 0, err
	}
	if lock := s.AutoExportLock(); lock != "" {
		for _, a := range rows {
			if err := s.q.PauseLucaAutoExport(ctx, db.PauseLucaAutoExportParams{
				PausedReason:   pgtype.Text{String: lock, Valid: true},
				OrganizationID: a.OrganizationID, EngagementID: a.EngagementID,
			}); err != nil {
				return 0, err
			}
		}
		return 0, nil
	}
	online := map[int64]bool{}
	opened := 0
	for _, a := range rows {
		// Durma kuralları.
		stop, err := s.q.GetLucaAutoExportStopper(ctx, db.GetLucaAutoExportStopperParams{
			OrganizationID: a.OrganizationID, EngagementID: a.EngagementID, Since: a.ResumedAt,
		})
		if err == nil {
			if err := s.q.PauseLucaAutoExport(ctx, db.PauseLucaAutoExportParams{
				PausedReason:   pgtype.Text{String: pauseReason(stop.Status, stop.ErrorCode), Valid: true},
				PausedTaskUuid: pgtype.UUID{Bytes: [16]byte(stop.Uuid), Valid: true},
				OrganizationID: a.OrganizationID, EngagementID: a.EngagementID,
			}); err != nil {
				return opened, err
			}
			continue
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return opened, err
		}
		// İlk gerçek aktarım onaylanmadan otomatik mod başlamaz.
		first, err := s.q.HasLucaImportBefore(ctx, db.HasLucaImportBeforeParams{
			OrganizationID: a.OrganizationID, EngagementID: a.EngagementID, TaskID: 0,
		})
		if err != nil {
			return opened, err
		}
		if !first {
			if err := s.setTodo(ctx, a, todoPrefix+msgAutoFirstImport, ActionFirstImport); err != nil {
				return opened, err
			}
			continue
		}
		// Aktarıcı yardımcı çevrimiçi (son 1 dakika).
		on, ok := online[a.OrganizationID]
		if !ok {
			st, err := s.q.GetHelperRunnerState(ctx, a.OrganizationID)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return opened, err
			}
			on = err == nil && st.HelperSeenAt.Valid && now.Sub(st.HelperSeenAt.Time) <= HelperOnlineWithin*time.Second
			online[a.OrganizationID] = on
		}
		if !on {
			continue
		}
		n, err := s.autoExportEngagement(ctx, a, now)
		if err != nil {
			return opened, err
		}
		opened += n
	}
	return opened, nil
}

// autoExportEngagement opens the auto exports of one taxpayer.
func (s *Service) autoExportEngagement(ctx context.Context, a db.ListLucaAutoExportEngagementsRow, now time.Time) (int, error) {
	// Görevi ayarı açan yönetici istemiş ve onaylamış sayılır.
	sc := Scope{OrganizationID: a.OrganizationID, UserID: a.ChangedBy.Int64, ReadAll: true}
	invoices := s.lucaAccountsKnown()
	opened := 0
	todo, action := "", ""
	for _, period := range autoPeriods(now) {
		open, err := s.q.HasOpenLucaExport(ctx, db.HasOpenLucaExportParams{
			OrganizationID: a.OrganizationID, EngagementID: a.EngagementID, Period: period, Kinds: FileKinds,
		})
		if err != nil {
			return opened, err
		}
		if open {
			continue
		}
		fresh, err := s.q.HasNewLucaExportDocuments(ctx, db.HasNewLucaExportDocumentsParams{
			TaxpayerID: a.TaxpayerID, Period: period, OrganizationID: a.OrganizationID, EngagementID: a.EngagementID,
			IncludeInvoices: invoices,
		})
		if err != nil {
			return opened, err
		}
		if !fresh {
			continue
		}
		_, err = s.checkedExport(ctx, sc, ExportInput{EngagementUUIDs: []uuid.UUID{a.EngagementUuid}, Period: period, Kinds: FileKinds, auto: true})
		var pre *PrecheckError
		switch {
		case errors.As(err, &pre):
			if todo == "" && len(pre.Checks) > 0 {
				todo, action = todoPrefix+pre.Checks[0].Message.TR, pre.Checks[0].Action
			}
		case errors.Is(err, ErrNothingBefore), errors.Is(err, ErrState):
			// Nothing new to send, or the period got an export meanwhile.
		case err != nil:
			return opened, err
		default:
			opened++
		}
	}
	return opened, s.setTodo(ctx, a, todo, action)
}

func (s *Service) setTodo(ctx context.Context, a db.ListLucaAutoExportEngagementsRow, todo, action string) error {
	return s.q.SetLucaAutoExportTodo(ctx, db.SetLucaAutoExportTodoParams{
		Todo: optText(todo, 2000), TodoAction: optText(action, 64),
		OrganizationID: a.OrganizationID, EngagementID: a.EngagementID,
	})
}
