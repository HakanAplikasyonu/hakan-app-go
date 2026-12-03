package tur

// "Web'den gelen işi al": görevleri günlük işte alan çalıştırıcı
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
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/ornek"
)

const ornekAjan = "ornek-bilgisayar"

// ornekSunucu görev uçlarının bellekteki karşılığı.
type ornekSunucu struct {
	luca *ornek.Luca

	mu    sync.Mutex
	varMi bool
	durum string
	sonuc string
	mesaj string
}

func (s *ornekSunucu) gorev() helper.Task {
	ad, veri, n := ornek.FisDosyasi()
	sum := sha256.Sum256(veri)
	donem := ornek.Yil + "-10"
	return helper.Task{UUID: "ornek-is", Kind: helper.KindBulkExport, Status: s.durum, Approved: true, Period: &donem,
		Taxpayer: helper.Taxpayer{Title: ornek.Mukellef.Ad, TaxID: ornek.Mukellef.VKN, LucaLabel: ornek.Mukellef.Ad},
		Agent:    &helper.TaskAgent{UUID: ornekAjan},
		Files: []helper.TaskFile{{UUID: "ornek-dosya", Sequence: 1, Name: ad, Size: int64(len(veri)), SHA256: hex.EncodeToString(sum[:]), Entries: n,
			Status: "pending", Luca: map[string]string{"fis_tipi": "mahsup", "belge_turu": "fatura"}}}}
}

// DoJSON helper.Transport.
func (s *ornekSunucu) DoJSON(_ context.Context, _, path string, in, out any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var yanit any
	path, _, _ = strings.Cut(path, "?")
	switch {
	case strings.HasSuffix(path, "/desktop-helper-settings"):
		yanit = helper.HelperSettings{LucaEnabled: true, LucaConsent: &helper.Consent{GivenByName: "Örnek"}}
	case strings.HasSuffix(path, "/claim"):
		s.durum = helper.StatusClaimed
		s.luca.IsDurumu("calisiyor", "")
		yanit = s.gorev()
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
		s.varMi, s.sonuc, s.mesaj = false, r.Outcome, r.ErrorMessage
		if r.Outcome == helper.OutcomeDone {
			s.luca.IsDurumu("bitti", "")
		} else {
			s.luca.IsDurumu("hata", r.ErrorMessage)
		}
	case strings.HasSuffix(path, "/agent-tasks"):
		items := []helper.Task{}
		if s.varMi {
			items = append(items, s.gorev())
		}
		yanit = map[string]any{"items": items}
	}
	if out == nil || yanit == nil {
		return nil
	}
	raw, err := json.Marshal(yanit)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

// Download helper.Transport.
func (s *ornekSunucu) Download(context.Context, string) ([]byte, error) {
	_, veri, _ := ornek.FisDosyasi()
	return veri, nil
}

func webdenIs(ctx context.Context, o *oyun) error {
	s := &ornekSunucu{luca: o.luca, durum: helper.StatusQueued}
	o.luca.GorevBasla = func() {
		s.mu.Lock()
		s.varMi = true
		s.mu.Unlock()
	}
	st, err := helper.LoadLocalState(filepath.Join(o.dir, "is"))
	if err != nil {
		return err
	}
	eski := o.h.Notify
	defer func() { o.h.Notify = eski }()
	r := helper.NewRunner(o.h, helper.TaskClient{T: s}, st, func() string { return ornekAjan }, o.dir, nil)
	if err := o.h.ShowVisit(ctx, "/hakan/is", "#is-durum"); err != nil {
		return err
	}
	if err := o.h.ShowPress(ctx, "#gonder"); err != nil {
		return err
	}
	if err := o.h.ShowDo(ctx, "tur.is_sirada", "#is-durum", "", func(ctx context.Context) (string, error) {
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
	sonuc, mesaj := s.sonuc, s.mesaj
	s.mu.Unlock()
	if sonuc != helper.OutcomeDone {
		return errors.New(nonEmpty(mesaj, "iş alınmadı"))
	}
	if err := o.h.ShowVisit(ctx, "/hakan/is", "#is-durum"); err != nil {
		return err
	}
	return o.h.ShowDo(ctx, "tur.is_bitti", "#is-durum", "", func(ctx context.Context) (string, error) {
		return o.h.ShowWait(ctx, "#is-durum", "Aktarıldı")
	})
}

func nonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
