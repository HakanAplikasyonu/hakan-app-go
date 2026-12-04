package helper

// SGK görev çalıştırıcı (sözleşme 1.7). Luca çalıştırıcısı açıkken
// (yardımcı açık ya da bu bilgisayar aktarıcı) sunucudaki SGK görevlerini
// yoklar ve tek tek yapar. Kendi tarayıcı profili vardır (helper-profile-sgk);
// Luca oturumuna dokunmaz. Ekran haritası placeholder iken görev almaz.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/notes"
)

// SGKAuthTextVersion "Bu mükellefin SGK işlemleri için yetkiliyim" metninin
// sürümü (sunucuya onayla birlikte yazılır).
const SGKAuthTextVersion = "1"

const sgkWorkplacesPath = "/v1/tenant/sgk-workplaces"

// sgkTask sunucudaki SGK görevi (AgentTask + sgk).
type sgkTask struct {
	Task
	SGK *struct {
		WorkplaceUUID  string `json:"workplace_uuid"`
		RegistrySuffix string `json:"sicil_suffix"`
		Label          string `json:"label"`
	} `json:"sgk"`
}

// SGKStatus arayüz için özet (helper.sgk_status).
type SGKStatus struct {
	Active        bool           `json:"active"`
	Map           MapInfo        `json:"map"`
	Browser       State          `json:"browser"`
	Logins        []SGKLoginInfo `json:"logins"`
	Current       *CurrentTask   `json:"current,omitempty"`
	Recent        []TaskEvent    `json:"recent"`
	Note          string         `json:"note,omitempty"`
	LastError     string         `json:"last_error,omitempty"`
	LastErrorNote *notes.Note    `json:"last_error_note,omitempty"`
}

// SGKWorkplace sunucudaki işyeri kaydı (şifre yok).
type SGKWorkplace struct {
	UUID           string `json:"uuid"`
	EngagementUUID string `json:"engagement_uuid"`
	TaxpayerTitle  string `json:"taxpayer_title"`
	RegistrySuffix string `json:"sicil_suffix"`
	Label          string `json:"label"`
}

// SGKRunner SGK görev çalıştırıcı.
type SGKRunner struct {
	Helper    *Helper
	Map       *SGKMap
	API       TaskClient
	Logins    *SGKLogins
	AgentUUID func() string
	// Active Luca çalıştırıcısı açık mı (yoklama ancak o zaman yapılır).
	Active   func() bool
	Emit     func(SGKStatus)
	Interval time.Duration
	// Live anlık bağlantı kurulu mu (#1034); kuruluysa yoklama seyrekleşir.
	Live        func() bool
	CaptchaPoll time.Duration
	// CaptchaWait sunucudaki 5 dakikalık sürenin biraz üstü.
	CaptchaWait time.Duration
	// OnReject SGK şifreyi reddetti: kabuk işareti saklar (tek deneme kuralı
	// uygulama yeniden açılınca da geçerli).
	OnReject func(engagementUUID, suffix string)
	// State yerel kuyruk (Luca ile aynı, denetim O6): sunucuya
	// gönderilemeyen sonuç ve belge kaybolmaz, SGK akışı (telefona güvenlik
	// kodu bildirimi dahil) baştan çalışmaz. nil ise kuyruk yok.
	State *LocalState

	mu        sync.Mutex
	current   *CurrentTask
	recent    []TaskEvent
	note      string
	lastError string
	kick      chan struct{}
}

// NewSGKRunner çalıştırıcıyı kurar.
func NewSGKRunner(h *Helper, m *SGKMap, api TaskClient, agentUUID func() string, active func() bool, emit func(SGKStatus)) *SGKRunner {
	if emit == nil {
		emit = func(SGKStatus) {}
	}
	return &SGKRunner{
		Helper: h, Map: m, API: api, Logins: NewSGKLogins(), AgentUUID: agentUUID, Active: active, Emit: emit,
		Interval: DefaultPollInterval, CaptchaPoll: 2 * time.Second, CaptchaWait: 5*time.Minute + 30*time.Second,
		kick: make(chan struct{}, 1),
	}
}

// Status özet.
func (r *SGKRunner) Status() SGKStatus {
	r.mu.Lock()
	st := SGKStatus{
		Map: r.Helper.MapInfo(), Browser: r.Helper.State(), Logins: r.Logins.Info(), Recent: append([]TaskEvent{}, r.recent...),
		Note: r.note, LastError: r.lastError, LastErrorNote: notes.Find(r.lastError),
	}
	noteReasons(st.Recent)
	if r.current != nil {
		c := *r.current
		c.MessageNote = notes.Find(c.Message)
		st.Current = &c
	}
	r.mu.Unlock()
	st.Active = r.Active != nil && r.Active()
	sort.Slice(st.Logins, func(i, j int) bool {
		return st.Logins[i].EngagementUUID+st.Logins[i].RegistrySuffix < st.Logins[j].EngagementUUID+st.Logins[j].RegistrySuffix
	})
	return st
}

func (r *SGKRunner) emit() { r.Emit(r.Status()) }

// Kick bir sonraki yoklamayı beklemeden çalıştırır.
func (r *SGKRunner) Kick() {
	select {
	case r.kick <- struct{}{}:
	default:
	}
}

// Loop bağlam bitene kadar yoklar.
func (r *SGKRunner) Loop(ctx context.Context) {
	for {
		if r.Active == nil || r.Active() {
			r.RunOnce(ctx)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pollWait(r.Interval, r.Live)):
		case <-r.kick:
		}
	}
}

func (r *SGKRunner) setNote(note, lastErr string) {
	r.mu.Lock()
	changed := r.note != note || r.lastError != lastErr
	r.note, r.lastError = note, lastErr
	r.mu.Unlock()
	if changed {
		r.emit()
	}
}

func (r *SGKRunner) setCurrent(c *CurrentTask) {
	r.mu.Lock()
	r.current = c
	r.mu.Unlock()
	r.emit()
}

func (r *SGKRunner) message(msg string) {
	r.mu.Lock()
	if r.current != nil {
		r.current.Message = msg
	}
	r.mu.Unlock()
	r.emit()
}

func (r *SGKRunner) record(t Task, outcome, reason string) {
	ev := TaskEvent{TaskUUID: t.UUID, Kind: t.Kind, Taxpayer: t.Taxpayer.Title, Outcome: outcome, Reason: reason, At: time.Now().UTC()}
	r.mu.Lock()
	r.recent = append([]TaskEvent{ev}, r.recent...)
	if len(r.recent) > maxRecentTasks {
		r.recent = r.recent[:maxRecentTasks]
	}
	r.mu.Unlock()
	r.emit()
}

// RunOnce bir yoklama turu.
func (r *SGKRunner) RunOnce(ctx context.Context) {
	defer r.Helper.PinMap()() // görev sürerken harita değişmez
	agent := r.AgentUUID()
	if agent == "" {
		return
	}
	if r.Map.Placeholder {
		r.setNote(notes.Say("sgk_map_empty"), "")
		return
	}
	if err := flushOutbox(ctx, r.State, r.API); err != nil {
		r.setNote("", notes.Say("sgk_results_unsent"))
		return
	}
	var page struct {
		Items []sgkTask `json:"items"`
	}
	if err := r.API.T.DoJSON(ctx, http.MethodGet, openQuery(agent), nil, &page); err != nil {
		r.setNote("", notes.Say("sgk_tasks_unread"))
		return
	}
	todo := sgkEligible(page.Items, agent)
	if len(todo) == 0 {
		r.setNote(notes.Say("sgk_no_tasks"), "")
		return
	}
	r.setNote("", "")
	for i, t := range todo {
		if ctx.Err() != nil {
			return
		}
		if stop := r.process(ctx, agent, t, i+1, len(todo)); stop {
			return
		}
	}
}

// sgkEligible ajanın alabileceği SGK görevleri: kendi açık görevleri önce,
// sonra onaylı ve sırada olanlar (run_uuid + sequence).
func sgkEligible(tasks []sgkTask, agent string) []sgkTask {
	runOrder := map[string]int{}
	var out []sgkTask
	for _, t := range tasks {
		if t.Kind != KindSGKDebt || t.SGK == nil {
			continue
		}
		mine := t.Agent != nil && t.Agent.UUID == agent &&
			(t.Status == StatusClaimed || t.Status == StatusWaitingUser || t.Status == StatusRunning)
		if !mine && (t.Status != StatusQueued || !t.Approved) {
			continue
		}
		if _, ok := runOrder[t.run()]; !ok {
			runOrder[t.run()] = len(runOrder)
		}
		out = append(out, t)
	}
	isMine := func(t sgkTask) bool { return t.Status != StatusQueued }
	sort.SliceStable(out, func(i, j int) bool {
		if isMine(out[i]) != isMine(out[j]) {
			return isMine(out[i])
		}
		if ri, rj := runOrder[out[i].run()], runOrder[out[j].run()]; ri != rj {
			return ri < rj
		}
		return out[i].Sequence < out[j].Sequence
	})
	return out
}

// process bir SGK görevini yapar. stop=true ise bu turda başka görev
// denenmez (tarayıcı açılamadı, sunucuya ulaşılamadı).
func (r *SGKRunner) process(ctx context.Context, agent string, t sgkTask, pos, total int) (stop bool) {
	if r.State != nil && r.State.HasOutbox(t.UUID) {
		return false // sonucu kuyrukta: görev yeniden çalıştırılmaz
	}
	login, ok, rejected := r.Logins.Get(t.EngagementUUID, t.SGK.RegistrySuffix)
	if ok && !rejected {
		if err := r.Helper.Open(); err != nil {
			r.setNote("", notes.Say("sgk_browser_failed", "detail", err))
			return true
		}
	}
	claimed, err := r.API.Claim(ctx, t.UUID, agent)
	if err != nil {
		status, code := apiStatus(err)
		if note, lastErr, ok := claimProblem(status, code); ok {
			r.setNote(note, lastErr)
			return true
		}
		if status == 409 || status == 404 {
			return false // başka görev sürüyor, sıra gelmedi ya da kapandı
		}
		r.setNote("", notes.Say("sgk_claim_failed"))
		return true
	}
	switch claimed.Status {
	case StatusClaimed, StatusWaitingUser, StatusRunning:
	default:
		// ör. SGK_LOGIN_REMOVED: sunucu görevi bitirdi.
		r.record(claimed, claimed.Status, claimed.ErrorCode)
		return false
	}
	t.Task = claimed
	switch {
	case !ok:
		r.finish(ctx, agent, t.Task, TaskResult{Outcome: OutcomeFailed, ErrorCode: CodeSGKNoLogin,
			ErrorMessage: notes.Say("sgk_no_login")})
		return false
	case rejected:
		// Tek deneme: SGK şifreyi bir kez reddetti; yeniden kaydedilene kadar
		// giriş denenmez (hesap kilitlenmesin).
		r.finish(ctx, agent, t.Task, TaskResult{Outcome: OutcomeFailed, ErrorCode: CodeSGKWrongPassword})
		return false
	}
	label := fmt.Sprintf("%s · sicil …%s", t.Taxpayer.Title, t.SGK.RegistrySuffix)
	r.setCurrent(&CurrentTask{TaskUUID: t.UUID, Kind: t.Kind, Taxpayer: t.Taxpayer.Title, Position: pos, Total: total,
		Message: notes.Say("sgk_signing_in", "label", label)})
	defer r.setCurrent(nil)
	r.progress(ctx, agent, notes.Say("sgk_opening"))

	r.Helper.ResetGuard()
	pdf, err := r.Helper.SGKDebtClearance(ctx, r.Map, login, r.captcha(agent, t.UUID))
	if err != nil {
		var se *SGKError
		switch {
		case errors.Is(err, ErrCaptchaExpired):
			// Sunucu görevi CAPTCHA_EXPIRED ile bitirdi; sonuç gönderilmez.
			r.record(t.Task, OutcomeFailed, CodeSGKCaptchaExpired)
			return false
		case errors.As(err, &se):
			if se.Code == CodeSGKWrongPassword {
				r.Logins.Reject(t.EngagementUUID, t.SGK.RegistrySuffix)
				if r.OnReject != nil {
					r.OnReject(t.EngagementUUID, t.SGK.RegistrySuffix)
				}
			}
			r.finish(ctx, agent, t.Task, TaskResult{Outcome: OutcomeFailed, ErrorCode: se.Code, ErrorMessage: se.Reason})
			return false
		}
		res := r.failure(err)
		r.finish(ctx, agent, t.Task, res)
		return res.ErrorCode == CodeBrowser
	}
	r.progress(ctx, agent, notes.Say("sgk_archiving"))
	body := map[string]string{"agent_uuid": agent, "content_base64": base64.StdEncoding.EncodeToString(pdf)}
	switch err := r.send(ctx, t.UUID, taskPath(t.UUID)+"/sgk-document", body); {
	case err == nil:
		r.record(t.Task, OutcomeDone, "")
	case errors.Is(err, errQueued):
		// Belge alındı; bağlantı gelince gönderilir, SGK'ya yeniden girilmez.
		r.record(t.Task, OutcomeDone, notes.Say("sgk_queued"))
		return true
	default:
		r.record(t.Task, OutcomeFailed, notes.Say("sgk_unsent"))
	}
	return false
}

// errQueued sonuç gönderilemedi, yerel kuyruğa yazıldı.
var errQueued = errors.New("sonuç kuyrukta")

// send sonucu gönderir; ağ ya da geçici sunucu hatasında kuyruğa yazar
// (errQueued). Kuyruk yoksa üç kez dener. Kesin ret hatası döner.
func (r *SGKRunner) send(ctx context.Context, taskUUID, path string, body any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	tries := 1
	switch {
	case r.State == nil:
		tries = 3
	case r.State.HasOutbox(taskUUID):
		tries = 0 // önceki sonucu kuyrukta: sıra bozulmasın
	}
	err = errQueued
	for i := 0; i < tries; i++ {
		if i > 0 && sleep(ctx, 5*time.Second) != nil {
			break
		}
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 60*time.Second)
		err = r.API.Post(sctx, path, json.RawMessage(raw))
		cancel()
		if err == nil || isFinal(err) {
			return err
		}
	}
	if r.State == nil {
		return err
	}
	if qerr := r.State.Enqueue(OutboxCall{TaskUUID: taskUUID, Path: path, Body: raw}); qerr != nil {
		return err
	}
	return errQueued
}

func (r *SGKRunner) failure(err error) TaskResult {
	switch {
	case errors.Is(err, ErrOutsideHost):
		return TaskResult{Outcome: OutcomeFailed, ErrorCode: CodeDomain, ErrorMessage: notes.Say("outside_sgk")}
	case errors.Is(err, ErrScreenChanged), errors.Is(err, errSGKForm):
		return TaskResult{Outcome: OutcomeFailed, ErrorCode: CodeScreen, ErrorMessage: notes.Say("sgk_screen_changed")}
	}
	if !r.Helper.State().Open || errors.Is(err, ErrNotOpen) || errors.Is(err, context.Canceled) {
		return TaskResult{Outcome: OutcomeFailed, ErrorCode: CodeBrowser, ErrorMessage: notes.Say("window_closed")}
	}
	return TaskResult{Outcome: OutcomeFailed, ErrorCode: CodeScreen, ErrorMessage: notes.Say("sgk_unexpected")}
}

func (r *SGKRunner) progress(ctx context.Context, agent, msg string) {
	r.message(msg)
	r.mu.Lock()
	c := r.current
	r.mu.Unlock()
	if c == nil {
		return
	}
	pctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	_ = r.API.Progress(pctx, c.TaskUUID, ProgressReport{AgentUUID: agent, Status: StatusRunning, Message: clip(msg, 200)})
}

func (r *SGKRunner) finish(ctx context.Context, agent string, t Task, res TaskResult) {
	res.AgentUUID = agent
	res.ErrorMessage = clip(res.ErrorMessage, 500)
	_ = r.send(ctx, t.UUID, ResultPath(t.UUID), res)
	r.record(t, res.Outcome, res.ErrorCode)
}

// captcha kod resmini sunucuya yükler ve telefonda yazılan kodu bekler.
// Kod yalnızca bellekte, yalnızca forma yazılana kadar tutulur.
func (r *SGKRunner) captcha(agent, task string) CaptchaFunc {
	return func(ctx context.Context, image []byte, attempt int) (string, error) {
		var info struct {
			UUID string `json:"uuid"`
		}
		in := map[string]string{"agent_uuid": agent, "image_base64": base64.StdEncoding.EncodeToString(image)}
		if err := r.API.T.DoJSON(ctx, http.MethodPost, taskPath(task)+"/captcha", in, &info); err != nil || info.UUID == "" {
			if status, _ := apiStatus(err); status == 404 || status == 409 {
				return "", ErrCaptchaExpired
			}
			return "", fmt.Errorf("%w: güvenlik kodu resmi gönderilemedi", ErrScreenChanged)
		}
		if attempt > 1 {
			r.message(notes.Say("sgk_code_again"))
		} else {
			r.message(notes.Say("sgk_code_waiting"))
		}
		take := taskPath(task) + "/captcha/" + url.PathEscape(info.UUID) + "/take"
		deadline := time.Now().Add(r.CaptchaWait)
		for {
			var out struct {
				Status string `json:"status"`
				Code   string `json:"code"`
			}
			err := r.API.T.DoJSON(ctx, http.MethodPost, take, map[string]string{"agent_uuid": agent}, &out)
			switch {
			case err == nil && out.Status == "answered" && strings.TrimSpace(out.Code) != "":
				r.message(notes.Say("sgk_code_typed"))
				return strings.TrimSpace(out.Code), nil
			case err == nil && out.Status == "expired":
				return "", ErrCaptchaExpired
			case err != nil:
				if status, _ := apiStatus(err); status == 404 || status == 409 {
					return "", ErrCaptchaExpired
				}
			}
			if time.Now().After(deadline) {
				return "", ErrCaptchaExpired
			}
			if err := sleep(ctx, r.CaptchaPoll); err != nil {
				return "", err
			}
		}
	}
}

// RegisterWorkplace "SGK girişleri"nden eklenen işyerini ve "yetkiliyim"
// onayını sunucuya yazar. Şifre gönderilmez.
func (r *SGKRunner) RegisterWorkplace(ctx context.Context, engagementUUID, suffix, label string, authorized bool) (SGKWorkplace, error) {
	var w SGKWorkplace
	if !authorized {
		return w, errors.New("“Bu mükellefin SGK işlemleri için yetkiliyim” onayı gerekli")
	}
	agent := r.AgentUUID()
	if agent == "" {
		return w, ErrNoAgent
	}
	body := map[string]any{
		"engagement_uuid": engagementUUID, "sicil_suffix": strings.TrimSpace(suffix), "label": strings.TrimSpace(label),
		"agent_uuid": agent, "text_version": SGKAuthTextVersion, "authorized": true,
	}
	err := r.API.T.DoJSON(ctx, http.MethodPost, sgkWorkplacesPath, body, &w)
	return w, err
}

// UnregisterWorkplace "SGK girişini sil": işyeri sunucudaki listeden çıkar.
func (r *SGKRunner) UnregisterWorkplace(ctx context.Context, workplaceUUID string) error {
	err := r.API.T.DoJSON(ctx, http.MethodDelete, sgkWorkplacesPath+"/"+url.PathEscape(workplaceUUID), nil, nil)
	if status, _ := apiStatus(err); status == 404 {
		return nil
	}
	return err
}
