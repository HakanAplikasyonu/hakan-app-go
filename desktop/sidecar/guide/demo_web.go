package guide

// "Web'den gelen işi al" gösterisi: görevleri günlük işte alan çalıştırıcı
// (helper.Runner) örnek HAKAN'a bağlanır. Sunucu yanıtları bellekte verilir;
// ağa çıkılmaz.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/helper"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/sampleluca"
)

const sampleAgent = "ornek-bilgisayar"

// sampleServer görev uçlarının bellekteki karşılığı.
type sampleServer struct {
	luca *sampleluca.Luca

	mu      sync.Mutex
	hasTask bool
	status  string
	result  string
	message string
}

func (s *sampleServer) task() helper.Task {
	name, data, n := sampleluca.VoucherFile()
	sum := sha256.Sum256(data)
	period := sampleluca.Year + "-10"
	return helper.Task{UUID: "ornek-is", Kind: helper.KindBulkExport, Status: s.status, Approved: true, Period: &period,
		Taxpayer: helper.Taxpayer{Title: sampleluca.Taxpayer.Name, TaxID: sampleluca.Taxpayer.VKN, LucaLabel: sampleluca.Taxpayer.Name},
		Agent:    &helper.TaskAgent{UUID: sampleAgent},
		Files: []helper.TaskFile{{UUID: "ornek-dosya", Sequence: 1, Name: name, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:]), Entries: n,
			Status: "pending", Luca: map[string]string{"fis_tipi": "mahsup", "belge_turu": "fatura"}}}}
}

// DoJSON helper.Transport.
func (s *sampleServer) DoJSON(_ context.Context, _, path string, in, out any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var reply any
	path, _, _ = strings.Cut(path, "?")
	switch {
	case strings.HasSuffix(path, "/desktop-helper-settings"):
		reply = helper.HelperSettings{LucaEnabled: true, LucaConsent: &helper.Consent{GivenByName: "Örnek"}}
	case strings.HasSuffix(path, "/claim"):
		s.status = helper.StatusClaimed
		s.luca.SetJob("running", "")
		reply = s.task()
	case strings.HasSuffix(path, "/files/ornek-dosya/result"):
	case strings.HasSuffix(path, "/ornek-is/result"):
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		var r helper.TaskResult
		if err := json.Unmarshal(raw, &r); err != nil {
			return err
		}
		s.hasTask, s.result, s.message = false, r.Outcome, r.ErrorMessage
		if r.Outcome == helper.OutcomeDone {
			s.luca.SetJob("done", "")
		} else {
			s.luca.SetJob("failed", r.ErrorMessage)
		}
	case strings.HasSuffix(path, "/agent-tasks"):
		items := []helper.Task{}
		if s.hasTask {
			items = append(items, s.task())
		}
		reply = map[string]any{"items": items}
	}
	if out == nil || reply == nil {
		return nil
	}
	raw, err := json.Marshal(reply)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

// Download helper.Transport.
func (s *sampleServer) Download(context.Context, string) ([]byte, error) {
	_, data, _ := sampleluca.VoucherFile()
	return data, nil
}

func jobFromWeb(ctx context.Context, o *session) error {
	s := &sampleServer{luca: o.luca, status: helper.StatusQueued}
	o.luca.OnSend = func() {
		s.mu.Lock()
		s.hasTask = true
		s.mu.Unlock()
	}
	st, err := helper.LoadLocalState(filepath.Join(o.dir, "is"))
	if err != nil {
		return err
	}
	old := o.h.Notify
	defer func() { o.h.Notify = old }()
	r := helper.NewRunner(o.h, helper.TaskClient{T: s}, st, func() string { return sampleAgent }, o.dir, nil)
	if err := o.h.ShowVisit(ctx, "/office/job", "#is-durum"); err != nil {
		return err
	}
	if err := o.h.ShowPress(ctx, "#gonder"); err != nil {
		return err
	}
	if err := o.h.ShowDo(ctx, "guide.job_queued", "#is-durum", "", func(ctx context.Context) (string, error) {
		return o.h.ShowWait(ctx, "#is-durum", "Sırada")
	}); err != nil {
		return err
	}
	if err := o.h.ShowHome(ctx); err != nil {
		return err
	}
	r.RunOnce(ctx)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	s.mu.Lock()
	result, message := s.result, s.message
	s.mu.Unlock()
	if result != helper.OutcomeDone {
		return errors.New(nonEmpty(message, "iş alınmadı"))
	}
	if err := o.h.ShowVisit(ctx, "/office/job", "#is-durum"); err != nil {
		return err
	}
	return o.h.ShowDo(ctx, "guide.job_done", "#is-durum", "", func(ctx context.Context) (string, error) {
		return o.h.ShowWait(ctx, "#is-durum", "Aktarıldı")
	})
}
