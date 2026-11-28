package agenttasks

// SGK "e-Borcu Yoktur" yazısı (luca-ajan-sozlesme.md 1.7). Mali müşavir
// mobilden ya da webden ister; sunucu ofisteki masaüstü yardımcısına işyeri
// başına bir sgk_debt_clearance görevi açar. Yardımcı
// uyg.sgk.gov.tr/IsverenSistemi'ni açar ve o bilgisayarın şifre kasasındaki
// e-Bildirge bilgileriyle formu doldurur; bilgiler sunucuya hiç gelmez.
//
// Güvenlik kodu otomatik ÇÖZÜLMEZ (OCR yok, dış çözücü yok): yardımcı
// yalnızca kod resmini yükler, sunucu isteyen kişinin telefonuna bildirim
// gönderir, kişi kodu telefonda yazar, kod sunucu üzerinden yardımcıya döner.
// Resim ve kod yardımcı kodu aldığında, görev bitince ya da 5 dakika dolunca
// silinir; günlüğe ve denetim kaydına yazılmaz. Kod zamanında yazılmazsa görev
// CAPTCHA_EXPIRED ile biter. Belge PDF'i mükellef arşivine
// "SGK e-Borcu Yoktur – gg.aa.yyyy" adıyla kaydedilir.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/archive"
	notifmodel "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/notifications/model"
)

// KindSGKDebt is the SGK e-Borcu Yoktur task (one per workplace).
const KindSGKDebt = "sgk_debt_clearance"

// SGK limits.
const (
	// CaptchaTTL: a security code image waits this long for the code.
	captchaTTLSeconds = 300
	CaptchaTTL        = captchaTTLSeconds * time.Second
	// MaxCaptchaBytes bounds the code image (an img element screenshot).
	MaxCaptchaBytes = 200 << 10
	// MaxSGKDocumentBytes bounds the e-Borcu Yoktur PDF.
	MaxSGKDocumentBytes = 5 << 20
	// SGKDocumentTitle is the archive title, followed by the date.
	SGKDocumentTitle = "SGK e-Borcu Yoktur"
)

// SGK agent error codes (error_code of POST …/result).
const (
	CodeSGKWrongPassword  = "SGK_WRONG_PASSWORD"
	CodeSGKNotActivated   = "SGK_NOT_ACTIVATED"
	CodeSGKDebtFound      = "SGK_DEBT_FOUND"
	CodeSGKRefused        = "SGK_DOCUMENT_REFUSED"
	CodeSGKNoLogin        = "SGK_LOGIN_MISSING"
	CodeSGKLoginRemoved   = "SGK_LOGIN_REMOVED"
	CodeSGKCaptchaExpired = "CAPTCHA_EXPIRED"
)

// Turkish texts shown on the phone and in the panel.
const (
	msgCaptchaWaiting = "Güvenlik kodu bekleniyor. Telefondaki resimdeki kodu yazın."
	msgCaptchaTyped   = "Güvenlik kodu yazıldı; SGK'ya giriş yapılıyor."
	msgCaptchaExpired = "Güvenlik kodu 5 dakika içinde yazılmadı; görevin süresi doldu. Yeniden isteyin."
	msgLoginRemoved   = "Bu işyerinin SGK girişi silinmiş. Yardımcıda SGK girişini yeniden ekleyin."
)

var (
	// ErrSGKTaskOpen: the workplaces already have an open task.
	ErrSGKTaskOpen = errors.New("agenttasks: the workplace already has an open SGK task")
	// ErrSGKNoWorkplace: none of the taxpayers has an SGK login on the
	// office computer.
	ErrSGKNoWorkplace = errors.New("agenttasks: no SGK workplace is registered for the chosen taxpayers")
	// ErrCaptchaExpired: the code came too late.
	ErrCaptchaExpired = errors.New("agenttasks: the security code expired")
	// ErrCaptchaAnswered: the code was already typed.
	ErrCaptchaAnswered = errors.New("agenttasks: the security code was already typed")
)

var (
	sicilSuffixRe = regexp.MustCompile(`^[0-9]{4,8}$`)
	captchaCodeRe = regexp.MustCompile(`^[0-9A-Za-z]{3,12}$`)
)

// Notifier enqueues notifications (notifications usecase.Service).
type Notifier interface {
	Enqueue(ctx context.Context, in notifmodel.EnqueueInput) ([]notifmodel.Notification, error)
}

// Archiver stores a document in the taxpayer archive (archive.Service).
type Archiver interface {
	Upload(ctx context.Context, taxpayerID, actorID int64, fileName string, data []byte, in archive.Input) (archive.Document, error)
}

// sgkDeps are the SGK task's collaborators (nil: no notification / archive).
type sgkDeps struct {
	notify      Notifier
	archive     Archiver
	frontendURL string
	log         *slog.Logger
	now         func() time.Time
}

// WithSGK wires the notifications (code image, result) and the archive
// (the PDF) of the SGK task.
func (s *Service) WithSGK(n Notifier, a Archiver, frontendURL string, log *slog.Logger) *Service {
	s.sgk = sgkDeps{notify: n, archive: a, frontendURL: frontendURL, log: log}
	return s
}

func (s *Service) sgkNow() time.Time {
	if s.sgk.now != nil {
		return s.sgk.now()
	}
	return time.Now()
}

func (s *Service) sgkLog() *slog.Logger {
	if s.sgk.log != nil {
		return s.sgk.log
	}
	return slog.Default()
}

func (s *Service) sgkEnabled(ctx context.Context, sc Scope) error {
	st, err := s.GetSettings(ctx, sc)
	if err != nil {
		return err
	}
	if !st.SGKEnabled {
		return ErrDisabled
	}
	return nil
}

// SGKWorkplace is an SGK workplace of a taxpayer whose e-Bildirge login is in
// the office computer's credential store (the login itself never is here).
type SGKWorkplace struct {
	UUID             uuid.UUID  `json:"uuid"`
	EngagementUUID   uuid.UUID  `json:"engagement_uuid"`
	TaxpayerTitle    string     `json:"taxpayer_title"`
	SicilSuffix      string     `json:"sicil_suffix"`
	Label            string     `json:"label"`
	AuthorizedByName string     `json:"authorized_by_name"`
	AgentName        string     `json:"agent_name,omitempty"`
	AuthorizedAt     *time.Time `json:"authorized_at"`
	TextVersion      string     `json:"text_version"`
}

// SGKWorkplaceInput is POST /v1/tenant/sgk-workplaces: the helper's "SGK
// girişleri" screen after the login was saved in the credential store.
type SGKWorkplaceInput struct {
	EngagementUUID uuid.UUID `json:"engagement_uuid"`
	SicilSuffix    string    `json:"sicil_suffix"`
	Label          string    `json:"label"`
	AgentUUID      uuid.UUID `json:"agent_uuid"`
	TextVersion    string    `json:"text_version"`
	// Authorized is "Bu mükellefin SGK işlemleri için yetkiliyim"; required.
	Authorized bool `json:"authorized"`
}

// engagementOf resolves one visible active engagement.
func (s *Service) engagementOf(ctx context.Context, sc Scope, id uuid.UUID) (db.ListHelperEngagementsRow, error) {
	engs, err := s.q.ListHelperEngagements(ctx, db.ListHelperEngagementsParams{
		OrganizationID: sc.OrganizationID, Uuids: []uuid.UUID{id}, AllEngagements: sc.ReadAll, UserID: sc.UserID,
	})
	if err != nil {
		return db.ListHelperEngagementsRow{}, err
	}
	if len(engs) == 0 {
		return db.ListHelperEngagementsRow{}, ErrNotFound
	}
	return engs[0], nil
}

// SaveSGKWorkplace records a workplace and the caller's authorization (who,
// when, which computer, text version). Saving it again renews them.
func (s *Service) SaveSGKWorkplace(ctx context.Context, sc Scope, in SGKWorkplaceInput) (SGKWorkplace, error) {
	in.SicilSuffix = strings.TrimSpace(in.SicilSuffix)
	in.Label = strings.TrimSpace(in.Label)
	switch {
	case !in.Authorized:
		return SGKWorkplace{}, fmt.Errorf("%w: the authorization confirmation is required", ErrInvalid)
	case !sicilSuffixRe.MatchString(in.SicilSuffix):
		return SGKWorkplace{}, fmt.Errorf("%w: sicil_suffix must be the last 4–8 digits", ErrInvalid)
	case !consentVersionRe.MatchString(in.TextVersion):
		return SGKWorkplace{}, fmt.Errorf("%w: text_version is required", ErrInvalid)
	case len([]rune(in.Label)) > 80:
		return SGKWorkplace{}, fmt.Errorf("%w: label is longer than 80 characters", ErrInvalid)
	}
	e, err := s.engagementOf(ctx, sc, in.EngagementUUID)
	if err != nil {
		return SGKWorkplace{}, err
	}
	var agentID int64
	if in.AgentUUID != uuid.Nil {
		if agentID, err = s.agentID(ctx, sc, in.AgentUUID); err != nil {
			return SGKWorkplace{}, err
		}
	}
	w, err := s.q.UpsertSGKWorkplace(ctx, db.UpsertSGKWorkplaceParams{
		OrganizationID: sc.OrganizationID, EngagementID: e.ID, SicilSuffix: in.SicilSuffix, Label: in.Label,
		AuthorizedBy: optInt8(sc.UserID), AuthorizedAgentID: optInt8(agentID), TextVersion: in.TextVersion,
	})
	if err != nil {
		return SGKWorkplace{}, err
	}
	items, err := s.ListSGKWorkplaces(ctx, sc, &in.EngagementUUID)
	if err != nil {
		return SGKWorkplace{}, err
	}
	for _, it := range items {
		if it.UUID == w.Uuid {
			return it, nil
		}
	}
	return SGKWorkplace{}, ErrNotFound
}

// ListSGKWorkplaces lists the office's workplaces the caller can see.
func (s *Service) ListSGKWorkplaces(ctx context.Context, sc Scope, engagement *uuid.UUID) ([]SGKWorkplace, error) {
	p := db.ListSGKWorkplacesParams{OrganizationID: sc.OrganizationID, AllEngagements: sc.ReadAll, UserID: sc.UserID}
	if engagement != nil {
		p.EngagementUuid = pgtype.UUID{Bytes: *engagement, Valid: true}
	}
	rows, err := s.q.ListSGKWorkplaces(ctx, p)
	if err != nil {
		return nil, err
	}
	out := make([]SGKWorkplace, 0, len(rows))
	for _, r := range rows {
		out = append(out, SGKWorkplace{
			UUID: r.Uuid, EngagementUUID: r.EngagementUuid, TaxpayerTitle: r.TaxpayerTitle, SicilSuffix: r.SicilSuffix,
			Label: r.Label, AuthorizedByName: r.AuthorizedByName, AgentName: r.AgentName,
			AuthorizedAt: tsPtr(r.AuthorizedAt), TextVersion: r.TextVersion,
		})
	}
	return out, nil
}

// RevokeSGKWorkplace removes a workplace ("SGK girişini sil"); the
// authorization record stays. A queued task of it fails when claimed.
func (s *Service) RevokeSGKWorkplace(ctx context.Context, sc Scope, id uuid.UUID) error {
	w, err := s.q.GetSGKWorkplace(ctx, db.GetSGKWorkplaceParams{OrganizationID: sc.OrganizationID, Uuid: id, AllEngagements: sc.ReadAll, UserID: sc.UserID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	_, err = s.q.RevokeSGKWorkplace(ctx, db.RevokeSGKWorkplaceParams{
		RevokedBy: optInt8(sc.UserID), OrganizationID: sc.OrganizationID, EngagementID: w.EngagementID, ID: w.ID,
	})
	return err
}

// SGKRequestInput is POST /v1/tenant/agent-tasks/sgk-debt-clearance: the
// chosen taxpayers (all their workplaces) or the chosen workplaces.
type SGKRequestInput struct {
	EngagementUUIDs []uuid.UUID `json:"engagement_uuids"`
	WorkplaceUUIDs  []uuid.UUID `json:"workplace_uuids"`
}

// SGKSkip is a taxpayer or workplace that got no new task.
type SGKSkip struct {
	EngagementUUID uuid.UUID  `json:"engagement_uuid"`
	TaxpayerTitle  string     `json:"taxpayer_title"`
	WorkplaceUUID  *uuid.UUID `json:"workplace_uuid,omitempty"`
	SicilSuffix    string     `json:"sicil_suffix,omitempty"`
	// Reason: open_task (the workplace already has one) | no_workplace.
	Reason string `json:"reason"`
}

// SGKRun is the answer to an SGK request.
type SGKRun struct {
	RunUUID uuid.UUID `json:"run_uuid"`
	Items   []Task    `json:"items"`
	Skipped []SGKSkip `json:"skipped"`
	// RunnerOnline: the office computer polled lately; when false the tasks
	// wait until it comes back (the requester is told).
	RunnerOnline bool `json:"runner_online"`
}

// Skip reasons.
const (
	SkipOpenTask    = "open_task"
	SkipNoWorkplace = "no_workplace"
)

// RequestSGK opens one task per workplace of the chosen taxpayers, in one
// run (the helper takes them one by one; the codes reach the phone in turn).
// A workplace with an open task gets no new one; when nothing can be opened
// the answer is ErrSGKTaskOpen or ErrSGKNoWorkplace.
func (s *Service) RequestSGK(ctx context.Context, sc Scope, in SGKRequestInput) (SGKRun, error) {
	if err := s.sgkEnabled(ctx, sc); err != nil {
		return SGKRun{}, err
	}
	if len(in.EngagementUUIDs) == 0 || len(in.EngagementUUIDs) > maxRunEngagements || len(in.WorkplaceUUIDs) > 1000 {
		return SGKRun{}, fmt.Errorf("%w: choose 1–%d taxpayers", ErrInvalid, maxRunEngagements)
	}
	engs, err := s.q.ListHelperEngagements(ctx, db.ListHelperEngagementsParams{
		OrganizationID: sc.OrganizationID, Uuids: in.EngagementUUIDs, AllEngagements: sc.ReadAll, UserID: sc.UserID,
	})
	if err != nil {
		return SGKRun{}, err
	}
	if len(engs) == 0 {
		return SGKRun{}, ErrNotFound
	}
	ids := make([]int64, 0, len(engs))
	for _, e := range engs {
		ids = append(ids, e.ID)
	}
	wps, err := s.q.ListActiveSGKWorkplacesOfEngagements(ctx, db.ListActiveSGKWorkplacesOfEngagementsParams{OrganizationID: sc.OrganizationID, EngagementIds: ids})
	if err != nil {
		return SGKRun{}, err
	}
	only := map[uuid.UUID]bool{}
	for _, w := range in.WorkplaceUUIDs {
		only[w] = true
	}
	byEng := map[int64][]db.SgkWorkplace{}
	for _, w := range wps {
		if len(only) > 0 && !only[w.Uuid] {
			continue
		}
		byEng[w.EngagementID] = append(byEng[w.EngagementID], w)
	}
	run := uuid.New()
	out := SGKRun{RunUUID: run, Items: []Task{}, Skipped: []SGKSkip{}}
	var opened []uuid.UUID
	var firstEng int64
	err = database.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		seq := int32(0)
		for _, e := range engs {
			if len(byEng[e.ID]) == 0 {
				out.Skipped = append(out.Skipped, SGKSkip{EngagementUUID: e.Uuid, TaxpayerTitle: e.TaxpayerTitle, Reason: SkipNoWorkplace})
				continue
			}
			for _, w := range byEng[e.ID] {
				if _, err := q.LockSGKWorkplace(ctx, db.LockSGKWorkplaceParams{OrganizationID: sc.OrganizationID, EngagementID: e.ID, ID: w.ID}); err != nil {
					return err
				}
				n, err := q.CountOpenSGKTasksOfWorkplace(ctx, db.CountOpenSGKTasksOfWorkplaceParams{OrganizationID: sc.OrganizationID, EngagementID: e.ID, WorkplaceID: w.ID})
				if err != nil {
					return err
				}
				if n > 0 {
					wu := w.Uuid
					out.Skipped = append(out.Skipped, SGKSkip{EngagementUUID: e.Uuid, TaxpayerTitle: e.TaxpayerTitle, WorkplaceUUID: &wu, SicilSuffix: w.SicilSuffix, Reason: SkipOpenTask})
					continue
				}
				seq++
				t, err := q.InsertSGKAgentTask(ctx, db.InsertSGKAgentTaskParams{
					OrganizationID: sc.OrganizationID, EngagementID: e.ID, RunUuid: pgtype.UUID{Bytes: run, Valid: true},
					Sequence: seq, RequestedBy: optInt8(sc.UserID),
				})
				if err != nil {
					return err
				}
				if err := q.InsertSGKDebtTask(ctx, db.InsertSGKDebtTaskParams{
					TaskID: t.ID, OrganizationID: sc.OrganizationID, EngagementID: e.ID, WorkplaceID: w.ID,
				}); err != nil {
					return err
				}
				opened = append(opened, t.Uuid)
				if firstEng == 0 {
					firstEng = e.ID
				}
			}
		}
		return nil
	})
	if err != nil {
		return SGKRun{}, err
	}
	if len(opened) == 0 {
		for _, sk := range out.Skipped {
			if sk.Reason == SkipOpenTask {
				return out, ErrSGKTaskOpen
			}
		}
		return out, ErrSGKNoWorkplace
	}
	page, err := s.List(ctx, sc, Filter{RunUUID: &run, Limit: 500})
	if err != nil {
		return SGKRun{}, err
	}
	out.Items = page.Items
	runner, err := s.lucaRunner(ctx, sc)
	if err != nil {
		return SGKRun{}, err
	}
	out.RunnerOnline = runner != nil && runner.Online
	if !out.RunnerOnline && len(out.Items) > 0 {
		s.notifySGK(ctx, sc.OrganizationID, firstEng, sc.UserID, out.Items[0].UUID, "sgk_offline", "Ofis bilgisayarı çevrimdışı",
			fmt.Sprintf("SGK borcu yoktur yazısı isteği (%d işyeri) sırada. Ofis bilgisayarı açılınca alınacak; güvenlik kodu için bildirim gelecek.", len(out.Items)))
	}
	return out, nil
}

// SGKDocument is the archived e-Borcu Yoktur PDF of a task.
type SGKDocument struct {
	UUID     uuid.UUID `json:"uuid"`
	Title    string    `json:"title"`
	FileName string    `json:"file_name"`
}

// SGKCaptchaInfo is the waiting security code of a task (no image, no code).
type SGKCaptchaInfo struct {
	UUID      uuid.UUID  `json:"uuid"`
	Attempt   int32      `json:"attempt"`
	ExpiresAt *time.Time `json:"expires_at"`
	Answered  bool       `json:"answered"`
}

// SGKTaskInfo is the SGK part of a task.
type SGKTaskInfo struct {
	WorkplaceUUID uuid.UUID       `json:"workplace_uuid"`
	SicilSuffix   string          `json:"sicil_suffix"`
	Label         string          `json:"label"`
	Document      *SGKDocument    `json:"document"`
	Captcha       *SGKCaptchaInfo `json:"captcha"`
}

// decorateSGK fills the SGK part of the SGK tasks in items.
func (s *Service) decorateSGK(ctx context.Context, sc Scope, items []Task, ids map[uuid.UUID]int64) error {
	var want []int64
	for _, t := range items {
		if t.Kind == KindSGKDebt {
			want = append(want, ids[t.UUID])
		}
	}
	if len(want) == 0 {
		return nil
	}
	rows, err := s.q.ListSGKDebtTasks(ctx, db.ListSGKDebtTasksParams{OrganizationID: sc.OrganizationID, TaskIds: want})
	if err != nil {
		return err
	}
	byID := make(map[int64]db.ListSGKDebtTasksRow, len(rows))
	for _, r := range rows {
		byID[r.TaskID] = r
	}
	for i := range items {
		r, ok := byID[ids[items[i].UUID]]
		if !ok || items[i].Kind != KindSGKDebt {
			continue
		}
		info := &SGKTaskInfo{WorkplaceUUID: r.WorkplaceUuid, SicilSuffix: r.SicilSuffix, Label: r.Label}
		if r.DocumentUuid.Valid {
			info.Document = &SGKDocument{UUID: uuid.UUID(r.DocumentUuid.Bytes), Title: r.DocumentTitle.String, FileName: r.DocumentFileName.String}
		}
		if r.CaptchaUuid.Valid {
			info.Captcha = &SGKCaptchaInfo{
				UUID: uuid.UUID(r.CaptchaUuid.Bytes), Attempt: r.CaptchaAttempt.Int32,
				ExpiresAt: tsPtr(r.CaptchaExpiresAt), Answered: r.CaptchaAnsweredAt.Valid,
			}
		}
		items[i].SGK = info
	}
	return nil
}

// sgkRow loads an SGK task the caller can see.
func (s *Service) sgkRow(ctx context.Context, sc Scope, id uuid.UUID) (db.GetAgentTaskRow, error) {
	r, err := s.row(ctx, sc, id)
	if err != nil {
		return r, err
	}
	if r.Kind != KindSGKDebt {
		return r, ErrNotFound
	}
	return r, nil
}

// ownOpen: the task is the agent's and not finished.
func ownOpen(r db.GetAgentTaskRow, agentID int64) bool {
	return r.AgentID.Valid && r.AgentID.Int64 == agentID && !Terminal(r.Status) && r.Status != StatusQueued
}

// claimSGK is Claim for an SGK task: the SGK switch instead of the Luca one
// and consent (the workplace carries its own authorization).
func (s *Service) claimSGK(ctx context.Context, sc Scope, r db.GetAgentTaskRow, agent uuid.UUID) (Task, error) {
	if err := s.sgkEnabled(ctx, sc); err != nil {
		return Task{}, err
	}
	agentID, err := s.agentID(ctx, sc, agent)
	if err != nil {
		return Task{}, err
	}
	if !r.ApprovedAt.Valid {
		return Task{}, ErrNotApproved
	}
	mine := r.AgentID.Valid && r.AgentID.Int64 == agentID && !Terminal(r.Status)
	if r.Status != StatusQueued && !mine {
		return Task{}, ErrState
	}
	busy, err := s.q.CountAgentBusyTasks(ctx, db.CountAgentBusyTasksParams{OrganizationID: sc.OrganizationID, AgentID: optInt8(agentID), ID: r.ID})
	if err != nil {
		return Task{}, err
	}
	if busy > 0 {
		return Task{}, ErrAgentBusy
	}
	if r.RunUuid.Valid {
		n, err := s.q.CountRunBlockers(ctx, db.CountRunBlockersParams{OrganizationID: sc.OrganizationID, RunUuid: r.RunUuid, Sequence: r.Sequence})
		if err != nil {
			return Task{}, err
		}
		if n > 0 {
			return Task{}, ErrNotReady
		}
	}
	removed := false
	err = database.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.ClaimAgentTask(ctx, db.ClaimAgentTaskParams{
			AgentID: optInt8(agentID), OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: r.ID,
		}); errors.Is(err, pgx.ErrNoRows) {
			return ErrState
		} else if err != nil {
			return err
		}
		d, err := q.GetSGKDebtTask(ctx, db.GetSGKDebtTaskParams{OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID})
		if err != nil {
			return err
		}
		if !d.WorkplaceRevokedAt.Valid {
			return nil
		}
		removed = true
		_, err = q.FinishAgentTaskBySystem(ctx, db.FinishAgentTaskBySystemParams{
			Status: StatusFailed, ErrorCode: optCode(CodeSGKLoginRemoved), ErrorMessage: optText(msgLoginRemoved, 2000),
			OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: r.ID,
		})
		return err
	})
	if err != nil {
		return Task{}, err
	}
	t, err := s.Get(ctx, sc, r.Uuid)
	if err == nil && removed {
		s.notifyFinished(ctx, sc.OrganizationID, r, t)
	}
	return t, err
}

// CaptchaInput is POST …/{agentTaskUuid}/captcha: the code image only (a
// screenshot of the img element).
type CaptchaInput struct {
	AgentUUID   uuid.UUID `json:"agent_uuid"`
	ImageBase64 string    `json:"image_base64"`
}

// SubmitCaptcha stores the code image, puts the task in waiting_user and
// tells the requester's phone. A new image (wrong code) replaces the old one.
func (s *Service) SubmitCaptcha(ctx context.Context, sc Scope, id uuid.UUID, in CaptchaInput) (SGKCaptchaInfo, error) {
	img, err := base64.StdEncoding.DecodeString(strings.TrimSpace(in.ImageBase64))
	if err != nil || len(img) == 0 {
		return SGKCaptchaInfo{}, fmt.Errorf("%w: image_base64 is not a base64 image", ErrInvalid)
	}
	if len(img) > MaxCaptchaBytes {
		return SGKCaptchaInfo{}, fmt.Errorf("%w: the image is larger than 200 KB", ErrInvalid)
	}
	ct := http.DetectContentType(img)
	if ct != "image/png" && ct != "image/jpeg" && ct != "image/gif" {
		return SGKCaptchaInfo{}, fmt.Errorf("%w: the image must be PNG, JPEG or GIF", ErrInvalid)
	}
	agentID, err := s.agentID(ctx, sc, in.AgentUUID)
	if err != nil {
		return SGKCaptchaInfo{}, err
	}
	r, err := s.sgkRow(ctx, sc, id)
	if err != nil {
		return SGKCaptchaInfo{}, err
	}
	if !ownOpen(r, agentID) {
		return SGKCaptchaInfo{}, ErrState
	}
	var c db.UpsertSGKCaptchaRow
	err = database.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		attempt, err := q.BumpSGKCaptchaAttempt(ctx, db.BumpSGKCaptchaAttemptParams{OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID})
		if err != nil {
			return err
		}
		if c, err = q.UpsertSGKCaptcha(ctx, db.UpsertSGKCaptchaParams{
			OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID, Attempt: attempt, Image: img, ContentType: ct,
			NotifyUserID: r.RequestedBy, TtlSeconds: captchaTTLSeconds,
		}); err != nil {
			return err
		}
		raw, _ := jsonProgress(Progress{Message: msgCaptchaWaiting})
		_, err = q.SetAgentTaskProgress(ctx, db.SetAgentTaskProgressParams{
			Status: StatusWaitingUser, Progress: raw, OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID,
			ID: r.ID, AgentID: optInt8(agentID),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrState
		}
		return err
	})
	if err != nil {
		return SGKCaptchaInfo{}, err
	}
	if r.RequestedBy.Valid {
		t, err := s.Get(ctx, sc, id)
		if err == nil {
			body := "SGK girişi için güvenlik kodunu yazın: " + sgkName(t) + "."
			if c.Attempt > 1 {
				body = "Güvenlik kodu kabul edilmedi; yeni kodu yazın: " + sgkName(t) + "."
			}
			s.notifySGK(ctx, sc.OrganizationID, r.EngagementID, r.RequestedBy.Int64, r.Uuid, "sgk_captcha", "SGK güvenlik kodu", body)
		}
	}
	return SGKCaptchaInfo{UUID: c.Uuid, Attempt: c.Attempt, ExpiresAt: tsPtr(c.ExpiresAt)}, nil
}

// CaptchaImage is the code image for the phone.
type CaptchaImage struct {
	UUID        uuid.UUID  `json:"uuid"`
	Attempt     int32      `json:"attempt"`
	ContentType string     `json:"content_type"`
	ImageBase64 string     `json:"image_base64"`
	ExpiresAt   *time.Time `json:"expires_at"`
	Answered    bool       `json:"answered"`
}

// Captcha returns the waiting code image of a task. An expired one ends the
// task (CAPTCHA_EXPIRED) and answers ErrCaptchaExpired.
func (s *Service) Captcha(ctx context.Context, sc Scope, id uuid.UUID) (CaptchaImage, error) {
	r, err := s.sgkRow(ctx, sc, id)
	if err != nil {
		return CaptchaImage{}, err
	}
	c, err := s.q.GetSGKCaptchaOfTask(ctx, db.GetSGKCaptchaOfTaskParams{OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return CaptchaImage{}, ErrNotFound
	}
	if err != nil {
		return CaptchaImage{}, err
	}
	if c.Expired {
		if err := s.expireSGK(ctx, sc.OrganizationID, r); err != nil {
			return CaptchaImage{}, err
		}
		return CaptchaImage{}, ErrCaptchaExpired
	}
	return CaptchaImage{
		UUID: c.Uuid, Attempt: c.Attempt, ContentType: c.ContentType, ImageBase64: base64.StdEncoding.EncodeToString(c.Image),
		ExpiresAt: tsPtr(c.ExpiresAt), Answered: c.AnsweredAt.Valid,
	}, nil
}

// NormalizeCaptchaCode drops spaces; the code is 3–12 letters or digits.
func NormalizeCaptchaCode(code string) (string, bool) {
	code = strings.Join(strings.Fields(code), "")
	return code, captchaCodeRe.MatchString(code)
}

// AnswerCaptcha stores the code the user typed on the phone (once, before
// it expires). The code is never logged or audited.
func (s *Service) AnswerCaptcha(ctx context.Context, sc Scope, id, captcha uuid.UUID, code string) error {
	code, ok := NormalizeCaptchaCode(code)
	if !ok {
		return fmt.Errorf("%w: the code must be 3–12 letters or digits", ErrInvalid)
	}
	r, err := s.sgkRow(ctx, sc, id)
	if err != nil {
		return err
	}
	n, err := s.q.AnswerSGKCaptcha(ctx, db.AnswerSGKCaptchaParams{
		Code: pgtype.Text{String: code, Valid: true}, OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID,
		TaskID: r.ID, Uuid: captcha,
	})
	if err != nil {
		return err
	}
	if n == 1 {
		return nil
	}
	c, err := s.q.GetSGKCaptchaOfTask(ctx, db.GetSGKCaptchaOfTaskParams{OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return ErrNotFound
	case err != nil:
		return err
	case c.Uuid != captcha:
		// A new image replaced this one: the phone shows the new one.
		return ErrNotFound
	case c.Expired:
		if err := s.expireSGK(ctx, sc.OrganizationID, r); err != nil {
			return err
		}
		return ErrCaptchaExpired
	default:
		return ErrCaptchaAnswered
	}
}

// Captcha take states.
const (
	CaptchaWaiting  = "waiting"
	CaptchaAnswered = "answered"
	CaptchaExpired  = "expired"
)

// CaptchaTake is the helper's poll for the code.
type CaptchaTake struct {
	Status string `json:"status"`
	Code   string `json:"code,omitempty"`
}

// TakeCaptcha gives the typed code to the helper once and deletes the image
// and the code at the same moment. Not typed yet → waiting; expired → the
// task ends (CAPTCHA_EXPIRED).
func (s *Service) TakeCaptcha(ctx context.Context, sc Scope, id, captcha, agent uuid.UUID) (CaptchaTake, error) {
	agentID, err := s.agentID(ctx, sc, agent)
	if err != nil {
		return CaptchaTake{}, err
	}
	r, err := s.sgkRow(ctx, sc, id)
	if err != nil {
		return CaptchaTake{}, err
	}
	if r.Status == StatusFailed && r.ErrorCode.String == CodeSGKCaptchaExpired {
		return CaptchaTake{Status: CaptchaExpired}, nil
	}
	if !ownOpen(r, agentID) {
		return CaptchaTake{}, ErrState
	}
	code, err := s.q.TakeSGKCaptchaCode(ctx, db.TakeSGKCaptchaCodeParams{OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID, Uuid: captcha})
	if err == nil {
		raw, _ := jsonProgress(Progress{Message: msgCaptchaTyped})
		_, _ = s.q.SetAgentTaskProgress(ctx, db.SetAgentTaskProgressParams{
			Status: StatusRunning, Progress: raw, OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID,
			ID: r.ID, AgentID: optInt8(agentID),
		})
		return CaptchaTake{Status: CaptchaAnswered, Code: code}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return CaptchaTake{}, err
	}
	c, err := s.q.GetSGKCaptchaOfTask(ctx, db.GetSGKCaptchaOfTaskParams{OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return CaptchaTake{}, ErrNotFound
	case err != nil:
		return CaptchaTake{}, err
	case c.Uuid != captcha:
		return CaptchaTake{}, ErrNotFound
	case c.Expired:
		if err := s.expireSGK(ctx, sc.OrganizationID, r); err != nil {
			return CaptchaTake{}, err
		}
		return CaptchaTake{Status: CaptchaExpired}, nil
	}
	return CaptchaTake{Status: CaptchaWaiting}, nil
}

// expireSGK deletes the code image and ends the task: the code came too late.
func (s *Service) expireSGK(ctx context.Context, orgID int64, r db.GetAgentTaskRow) error {
	err := database.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.DeleteSGKCaptchasOfTask(ctx, db.DeleteSGKCaptchasOfTaskParams{OrganizationID: orgID, EngagementID: r.EngagementID, TaskID: r.ID}); err != nil {
			return err
		}
		_, err := q.FinishAgentTaskBySystem(ctx, db.FinishAgentTaskBySystemParams{
			Status: StatusFailed, ErrorCode: optCode(CodeSGKCaptchaExpired), ErrorMessage: optText(msgCaptchaExpired, 2000),
			OrganizationID: orgID, EngagementID: r.EngagementID, ID: r.ID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // already finished
		}
		return err
	})
	if err != nil {
		return err
	}
	if r.RequestedBy.Valid {
		s.notifySGK(ctx, orgID, r.EngagementID, r.RequestedBy.Int64, r.Uuid, "sgk_failed", "SGK borcu yoktur yazısı alınamadı",
			r.TaxpayerTitle+": "+msgCaptchaExpired)
	}
	return nil
}

// SGKDocumentInput is POST …/{agentTaskUuid}/sgk-document: the PDF the
// helper downloaded from SGK.
type SGKDocumentInput struct {
	AgentUUID     uuid.UUID `json:"agent_uuid"`
	ContentBase64 string    `json:"content_base64"`
}

// SGKDocumentName is the archive title and file name of a document taken on
// day (Türkiye date) for the workplace's sicil suffix.
func SGKDocumentName(day time.Time, suffix string) (title, file string) {
	d := day.In(istanbulTZ)
	title = SGKDocumentTitle + " – " + d.Format("02.01.2006")
	file = "sgk-e-borcu-yoktur-" + d.Format("2006-01-02")
	if suffix != "" {
		file += "-" + suffix
	}
	return title, file + ".pdf"
}

var istanbulTZ = func() *time.Location {
	if l, err := time.LoadLocation("Europe/Istanbul"); err == nil {
		return l
	}
	return time.FixedZone("TRT", 3*3600)
}()

// SaveSGKDocument archives the PDF in the taxpayer archive (category sgk,
// "SGK e-Borcu Yoktur – gg.aa.yyyy"), ends the task as done, deletes the
// code image and tells the requester.
func (s *Service) SaveSGKDocument(ctx context.Context, sc Scope, id uuid.UUID, in SGKDocumentInput) (Task, error) {
	pdf, err := base64.StdEncoding.DecodeString(strings.TrimSpace(in.ContentBase64))
	if err != nil || len(pdf) == 0 {
		return Task{}, fmt.Errorf("%w: content_base64 is not a base64 PDF", ErrInvalid)
	}
	if len(pdf) > MaxSGKDocumentBytes {
		return Task{}, fmt.Errorf("%w: the PDF is larger than 5 MB", ErrInvalid)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		return Task{}, fmt.Errorf("%w: the document must be a PDF", ErrInvalid)
	}
	agentID, err := s.agentID(ctx, sc, in.AgentUUID)
	if err != nil {
		return Task{}, err
	}
	r, err := s.sgkRow(ctx, sc, id)
	if err != nil {
		return Task{}, err
	}
	if !ownOpen(r, agentID) {
		return Task{}, ErrState
	}
	if s.sgk.archive == nil {
		return Task{}, fmt.Errorf("agenttasks: no archive")
	}
	d, err := s.q.GetSGKDebtTask(ctx, db.GetSGKDebtTaskParams{OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID})
	if err != nil {
		return Task{}, err
	}
	now := s.sgkNow()
	title, file := SGKDocumentName(now, d.SicilSuffix)
	note := "İşyeri sicil no …" + d.SicilSuffix
	if d.Label != "" {
		note += " (" + d.Label + ")"
	}
	note += ". Masaüstü yardımcısı SGK İşveren Sistemi'nden aldı."
	doc, err := s.sgk.archive.Upload(ctx, r.TaxpayerID, r.RequestedBy.Int64, file, pdf, archive.Input{
		Category: "sgk", Title: title, Note: note, DocumentDate: now.In(istanbulTZ).Format(time.DateOnly),
	})
	if err != nil {
		return Task{}, fmt.Errorf("agenttasks: archive the SGK document: %w", err)
	}
	err = database.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.SetSGKDebtDocument(ctx, db.SetSGKDebtDocumentParams{
			DocumentUuid: pgtype.UUID{Bytes: doc.UUID, Valid: true}, DocumentTitle: pgtype.Text{String: doc.Title, Valid: true},
			DocumentFileName: pgtype.Text{String: doc.FileName, Valid: true},
			OrganizationID:   sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID,
		}); err != nil {
			return err
		}
		if err := q.DeleteSGKCaptchasOfTask(ctx, db.DeleteSGKCaptchasOfTaskParams{OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID}); err != nil {
			return err
		}
		_, err := q.FinishAgentTask(ctx, db.FinishAgentTaskParams{
			Status: StatusDone, OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: r.ID, AgentID: optInt8(agentID),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrState
		}
		return err
	})
	if err != nil {
		return Task{}, err
	}
	t, err := s.Get(ctx, sc, id)
	if err != nil {
		return Task{}, err
	}
	s.notifyFinished(ctx, sc.OrganizationID, r, t)
	return t, nil
}

// finishSGK is Finish for an SGK task: only failed / needs_check (a done
// task comes with its PDF through SaveSGKDocument). The code image goes.
func (s *Service) finishSGK(ctx context.Context, sc Scope, r db.GetAgentTaskRow, in ResultInput) (Task, error) {
	if in.Outcome != StatusFailed && in.Outcome != StatusNeedsCheck {
		return Task{}, fmt.Errorf("%w: an SGK task ends as done with its document (sgk-document)", ErrInvalid)
	}
	code := strings.TrimSpace(in.ErrorCode)
	if code != "" && !errorCodeRe.MatchString(code) {
		return Task{}, fmt.Errorf("%w: error_code", ErrInvalid)
	}
	agentID, err := s.agentID(ctx, sc, in.AgentUUID)
	if err != nil {
		return Task{}, err
	}
	if !r.AgentID.Valid || r.AgentID.Int64 != agentID || Terminal(r.Status) {
		return Task{}, ErrState
	}
	err = database.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.DeleteSGKCaptchasOfTask(ctx, db.DeleteSGKCaptchasOfTaskParams{OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID}); err != nil {
			return err
		}
		_, err := q.FinishAgentTask(ctx, db.FinishAgentTaskParams{
			Status: in.Outcome, ErrorCode: optCode(code), ErrorMessage: optText(SGKErrorText(code, in.ErrorMessage), 2000),
			OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: r.ID, AgentID: optInt8(agentID),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrState
		}
		return err
	})
	if err != nil {
		return Task{}, err
	}
	t, err := s.Get(ctx, sc, r.Uuid)
	if err != nil {
		return Task{}, err
	}
	s.notifyFinished(ctx, sc.OrganizationID, r, t)
	return t, nil
}

// SGKErrorText is the Turkish message of an SGK error. SGK's own reason
// (debt, refusal, no activation) is kept as the helper read it.
func SGKErrorText(code, reason string) string {
	reason = strings.TrimSpace(reason)
	with := func(head string) string {
		if reason == "" {
			return head
		}
		return head + " SGK'nın gerekçesi: " + reason
	}
	switch code {
	case CodeSGKWrongPassword:
		return "SGK şifresi hatalı; yardımcı ikinci kez denemedi (hesap kilitlenmesin). Yardımcıda \"SGK girişleri\" ekranından SGK şifresini güncelleyin."
	case CodeSGKNotActivated:
		return with("Bu işyerinde e-Borcu Yoktur aktivasyonu yok. Aktivasyon e-Devlet'ten yapılır.")
	case CodeSGKDebtFound:
		return with("SGK borç görünüyor; belge verilmedi.")
	case CodeSGKRefused:
		return with("SGK belgeyi vermedi.")
	case CodeSGKNoLogin:
		return "Bu işyerinin SGK girişi ofis bilgisayarında kayıtlı değil. Yardımcıda \"SGK girişleri\" ekranından ekleyin."
	}
	return reason
}

func jsonProgress(p Progress) ([]byte, error) { return json.Marshal(p) }

// cancelSGK drops the code image of a cancelled task.
func cancelSGK(ctx context.Context, q *db.Queries, r db.GetAgentTaskRow) error {
	if r.Kind != KindSGKDebt {
		return nil
	}
	return q.DeleteSGKCaptchasOfTask(ctx, db.DeleteSGKCaptchasOfTaskParams{OrganizationID: r.OrganizationID, EngagementID: r.EngagementID, TaskID: r.ID})
}

// SweepSGKCaptchas is the scheduled sweep across offices (rls.System): code
// images older than 5 minutes are deleted and their tasks end as
// CAPTCHA_EXPIRED. It returns how many tasks expired.
func (s *Service) SweepSGKCaptchas(ctx context.Context) (int, error) {
	gone, err := s.q.DeleteExpiredSGKCaptchas(ctx)
	if err != nil || len(gone) == 0 {
		return 0, err
	}
	ids := make([]int64, 0, len(gone))
	for _, g := range gone {
		ids = append(ids, g.TaskID)
	}
	rows, err := s.q.ExpireSGKTasks(ctx, db.ExpireSGKTasksParams{ErrorMessage: optText(msgCaptchaExpired, 2000), Ids: ids})
	if err != nil {
		return 0, err
	}
	for _, r := range rows {
		if r.RequestedBy.Valid {
			s.notifySGK(ctx, r.OrganizationID, r.EngagementID, r.RequestedBy.Int64, r.Uuid, "sgk_failed",
				"SGK borcu yoktur yazısı alınamadı", msgCaptchaExpired)
		}
	}
	return len(rows), nil
}

// notifyFinished tells the requester the task's end.
func (s *Service) notifyFinished(ctx context.Context, orgID int64, r db.GetAgentTaskRow, t Task) {
	if !r.RequestedBy.Valid {
		return
	}
	if t.Status == StatusDone {
		s.notifySGK(ctx, orgID, r.EngagementID, r.RequestedBy.Int64, r.Uuid, "sgk_done", "SGK borcu yoktur yazısı hazır",
			sgkName(t)+": belge mükellef arşivine kaydedildi.")
		return
	}
	msg := t.ErrorMessage
	if msg == "" {
		msg = "Görev tamamlanamadı."
	}
	s.notifySGK(ctx, orgID, r.EngagementID, r.RequestedBy.Int64, r.Uuid, "sgk_failed", "SGK borcu yoktur yazısı alınamadı", sgkName(t)+": "+msg)
}

// sgkName is "Mükellef (işyeri …1234)".
func sgkName(t Task) string {
	name := t.Taxpayer.Title
	if t.SGK != nil && t.SGK.SicilSuffix != "" {
		name += " (işyeri …" + t.SGK.SicilSuffix + ")"
	}
	return name
}

// notifySGK sends one in-app notification (mirrored to the phone; the lock
// screen shows the fixed pushtext of kind, never the taxpayer's name).
func (s *Service) notifySGK(ctx context.Context, orgID, engagementID, userID int64, task uuid.UUID, kind, title, body string) {
	if s.sgk.notify == nil || userID <= 0 {
		return
	}
	names, err := s.q.GetEngagementAlertNames(ctx, db.GetEngagementAlertNamesParams{OrganizationID: orgID, EngagementID: engagementID})
	if err != nil {
		s.sgkLog().Warn("sgk_notify_names_failed", "error", err)
		return
	}
	link := SGKTaskLink(s.sgk.frontendURL, names.OrganizationSlug, task, names.EngagementUuid)
	org, user := orgID, userID
	if _, err := s.sgk.notify.Enqueue(ctx, notifmodel.EnqueueInput{
		OrganizationID: &org, UserID: &user, Channels: []string{notifmodel.ChannelInapp},
		Priority: notifmodel.PriorityHigh, Title: title, Body: body, SourceEvent: "agent_task." + kind, ActionURL: &link,
		Payload: map[string]any{"kind": kind, "task_uuid": task.String(), "engagement_uuid": names.EngagementUuid.String()},
	}); err != nil {
		s.sgkLog().Warn("sgk_notify_failed", "error", err, "kind", kind)
	}
}

// SGKTaskLink is the notification's address; the office mobile app maps
// /t/{slug}/sgk-borcu-yoktur/{task}?engagement={eng} to its task screen.
func SGKTaskLink(frontendURL, slug string, task, engagement uuid.UUID) string {
	return strings.TrimRight(frontendURL, "/") + "/t/" + slug + "/sgk-borcu-yoktur/" + task.String() + "?engagement=" + engagement.String()
}
