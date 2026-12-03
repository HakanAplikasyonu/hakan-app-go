package methods

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/helper"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/rpc"
)

// RegisterHelper Luca yardımcısının yöntemlerini bağlar (tasarım notu
// masaustu-luca-sgk, iş planı adım 2). Yardımcı Luca şifresini, çerezini ya
// da sayfa içeriğini ön yüze ve sunucuya taşımaz; bu yöntemler yalnızca
// durum ve sonuç döner.
func RegisterHelper(s *rpc.Server, r *helper.Runner) {
	// Luca kayıtlı bilgiyi reddetti (denetim O7): kabuk işareti şifre
	// kasasında saklar; uygulama yeniden açılınca da giriş denenmez. Olay
	// hiçbir giriş değeri taşımaz.
	r.Helper.OnCredsRejected = func() { _ = s.Emit("helper.luca_rejected", map[string]bool{"rejected": true}) }
	// Adım motoru (#1031): her adımın olayı (başladı, ne bekliyor, ne gördü,
	// bitti) anında ön yüze gider; kaçırılan olaylar helper.steps ile alınır.
	r.Helper.OnStep = func(ev helper.StepEvent) { _ = s.Emit("helper.step", ev) }
	s.Handle("helper.steps", func(_ context.Context, params json.RawMessage) (any, error) {
		var p struct {
			After int `json:"after"`
		}
		if err := rpc.Decode(params, &p); err != nil {
			return nil, err
		}
		return map[string]any{"items": r.Helper.Steps(p.After), "paused": r.Helper.StepsPaused()}, nil
	})
	s.Handle("helper.steps_pause", func(_ context.Context, params json.RawMessage) (any, error) {
		var p struct {
			On bool `json:"on"`
		}
		if err := rpc.Decode(params, &p); err != nil {
			return nil, err
		}
		r.Helper.PauseSteps(p.On)
		return map[string]any{"paused": r.Helper.StepsPaused()}, nil
	})
	// Kontrol modu: açık Luca ekranındaki öğeleri arar, hiçbir şeye basmaz.
	s.Handle("helper.check_screens", func(ctx context.Context, _ json.RawMessage) (any, error) {
		items, err := r.Helper.CheckScreens(ctx)
		if err != nil {
			return nil, helperErr(err)
		}
		return map[string]any{"screens": items}, nil
	})
	s.Handle("helper.status", func(context.Context, json.RawMessage) (any, error) {
		return r.Status(), nil
	})
	// helper.start: yardımcı tarayıcıyı (Luca giriş penceresi) açar ve görev
	// yoklamasını başlatır.
	s.Handle("helper.start", func(context.Context, json.RawMessage) (any, error) {
		if err := r.Enable(); err != nil {
			return nil, helperErr(err)
		}
		// Sidecar çöküp yeniden başlarsa yoklama kendiliğinden sürer.
		if r.State != nil {
			_ = r.State.SetHelperOn(true)
		}
		return r.Status(), nil
	})
	s.Handle("helper.stop", func(context.Context, json.RawMessage) (any, error) {
		r.Disable()
		if r.State != nil {
			_ = r.State.SetHelperOn(false)
		}
		return r.Status(), nil
	})
	s.Handle("helper.run_now", func(context.Context, json.RawMessage) (any, error) {
		r.Kick()
		return r.Status(), nil
	})
	s.Handle("helper.check_session", func(ctx context.Context, _ json.RawMessage) (any, error) {
		ok, err := r.Helper.SessionOpen(ctx)
		switch {
		case errors.Is(err, helper.ErrNotOpen):
			return map[string]any{"open": false, "logged_in": false}, nil
		case err != nil:
			return nil, helperErr(err)
		}
		return map[string]any{"open": true, "logged_in": ok}, nil
	})
	s.Handle("helper.verify_company", func(ctx context.Context, params json.RawMessage) (any, error) {
		var p struct {
			TaxID string `json:"tax_id"`
		}
		if err := rpc.Decode(params, &p); err != nil {
			return nil, err
		}
		info, err := r.Helper.VerifyCompany(ctx, p.TaxID)
		if err != nil {
			return nil, helperErr(err)
		}
		return info, nil
	})
	// Kayıtlı Luca girişi: yalnızca kabuk çağırır (ALLOWED_METHODS'ta yok).
	// Kabuk değeri OS şifre kasasından okuyup buraya verir; sidecar yalnızca
	// bellekte tutar, yanıt değer içermez.
	s.Handle("helper.set_login", func(_ context.Context, params json.RawMessage) (any, error) {
		// rejected: kabukta saklanan ret işareti (denetim O7); işaretli
		// bilgiyle yeniden kaydedilene kadar giriş denenmez.
		var p struct {
			helper.Credentials
			Rejected bool `json:"rejected"`
		}
		if err := rpc.Decode(params, &p); err != nil {
			return nil, rpc.Errorf(rpc.CodeInvalidParams, "giriş bilgisi okunamadı")
		}
		if err := r.Helper.SetCredentials(p.Credentials); err != nil {
			return nil, rpc.Errorf(rpc.CodeInvalidParams, "%v", err)
		}
		if p.Rejected {
			r.Helper.MarkCredentialsRejected()
		}
		r.Kick()
		return r.Helper.LoginInfo(), nil
	})
	s.Handle("helper.clear_login", func(context.Context, json.RawMessage) (any, error) {
		r.Helper.ClearCredentials()
		return r.Helper.LoginInfo(), nil
	})
	// Ofis ayarı ve izni (sözleşme 1.3 §1).
	s.Handle("helper.office", func(ctx context.Context, _ json.RawMessage) (any, error) {
		r.RefreshOffice(ctx)
		return r.Status(), nil
	})
	s.Handle("helper.consent", func(ctx context.Context, _ json.RawMessage) (any, error) {
		if _, err := r.GiveConsent(ctx); err != nil {
			return nil, rpc.Errorf(rpc.CodeUnavailable, "Ofis izni kaydedilemedi: %v", err)
		}
		return r.Status(), nil
	})
	s.Handle("helper.withdraw_consent", func(ctx context.Context, _ json.RawMessage) (any, error) {
		if _, err := r.WithdrawConsent(ctx); err != nil {
			return nil, rpc.Errorf(rpc.CodeUnavailable, "Ofis izni geri alınamadı: %v", err)
		}
		return r.Status(), nil
	})
	// Aktarıcı bilgisayar: uygulama açılınca (pencere kapalıyken de)
	// yoklama kendiliğinden başlar.
	s.Handle("helper.set_always_on", func(_ context.Context, params json.RawMessage) (any, error) {
		var p struct {
			On bool `json:"on"`
		}
		if err := rpc.Decode(params, &p); err != nil {
			return nil, err
		}
		if err := r.SetAlwaysOn(p.On); err != nil {
			return nil, rpc.Errorf(rpc.CodeInternal, "ayar kaydedilemedi: %v", err)
		}
		return r.Status(), nil
	})
	// "Luca / SGK ekranlarını tanıt" (keşif, sözleşme 1.5): yalnızca okur;
	// sitede tıklama, yazma ve yükleme yok. site: "luca" (boş) ya da "sgk".
	s.Handle("helper.discovery_start", func(_ context.Context, params json.RawMessage) (any, error) {
		var p struct {
			Site string `json:"site"`
		}
		if err := rpc.Decode(params, &p); err != nil {
			return nil, err
		}
		if err := r.StartDiscovery(p.Site); err != nil {
			return nil, discErr(err)
		}
		return r.Status(), nil
	})
	// helper.discovery_preview: "Bu ekranı kaydet" önce önizler (salt okur,
	// kaydetmez): başlık, adres yolu, kontrol listesi maddesi, aynı ekran
	// uyarısı. Dönen token helper.discovery_capture'a verilince aynı okuma
	// saklanır.
	s.Handle("helper.discovery_preview", func(ctx context.Context, params json.RawMessage) (any, error) {
		var p struct {
			Step string `json:"step"`
		}
		if err := rpc.Decode(params, &p); err != nil {
			return nil, err
		}
		prev, err := r.PreviewDiscovery(ctx, p.Step)
		if err != nil {
			return nil, discErr(err)
		}
		return prev, nil
	})
	s.Handle("helper.discovery_capture", func(ctx context.Context, params json.RawMessage) (any, error) {
		var p struct {
			Step  string `json:"step"`
			Token string `json:"token"`
		}
		if err := rpc.Decode(params, &p); err != nil {
			return nil, err
		}
		if _, err := r.CaptureDiscovery(ctx, p.Step, p.Token); err != nil {
			return nil, discErr(err)
		}
		return r.Status(), nil
	})
	s.Handle("helper.discovery_summary", func(context.Context, json.RawMessage) (any, error) {
		sum, err := r.SummarizeDiscovery()
		if err != nil {
			return nil, discErr(err)
		}
		return sum, nil
	})
	s.Handle("helper.discovery_send", func(ctx context.Context, _ json.RawMessage) (any, error) {
		id, err := r.SendDiscovery(ctx)
		if err != nil {
			return nil, discErr(err)
		}
		return map[string]any{"uuid": id, "status": r.Status()}, nil
	})
	s.Handle("helper.discovery_stop", func(context.Context, json.RawMessage) (any, error) {
		r.StopDiscovery()
		return r.Status(), nil
	})
	// Dosyaya kaydet: yalnızca kabuk çağırır (ALLOWED_METHODS'ta yok); kabuk
	// kullanıcının seçtiği yere yazar.
	s.Handle("helper.discovery_export", func(context.Context, json.RawMessage) (any, error) {
		raw, err := r.ExportDiscovery()
		if err != nil {
			return nil, helperErr(err)
		}
		return map[string]any{"json": string(raw)}, nil
	})
	// helper.cancel_task: çalışan Luca görevini bu bilgisayardan iptal eder
	// ("Görevi iptal et", onaydan sonra). Görev sunucuya USER_CANCELLED ile
	// bildirilir; tarayıcı açık kalır.
	s.Handle("helper.cancel_task", func(context.Context, json.RawMessage) (any, error) {
		if err := r.CancelCurrent(); err != nil {
			return nil, helperErr(err)
		}
		return r.Status(), nil
	})
	// "Luca penceresini yeniden aç": canlı pencerede Luca'ya gider ve öne
	// getirir; tarayıcı ölüyse yeniden başlatır. Görev çalışırken HELPER_BUSY.
	s.Handle("helper.reopen_luca", func(ctx context.Context, _ json.RawMessage) (any, error) {
		if err := r.ReopenLuca(ctx); err != nil {
			return nil, helperErr(err)
		}
		return r.Status(), nil
	})
	// Luca'nın giriş kodu HAKAN'da sorulur (code.go): resim, insanın yazdığı
	// yanıt, yeni resim. Kod saklanmaz ve günlüğe yazılmaz.
	code := func(name string, fn func(context.Context, json.RawMessage) (any, error)) {
		s.Handle(name, func(ctx context.Context, params json.RawMessage) (any, error) {
			ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
			defer cancel()
			res, err := fn(ctx, params)
			if err != nil {
				return nil, helperErr(err)
			}
			return res, nil
		})
	}
	code("helper.login_code", func(ctx context.Context, _ json.RawMessage) (any, error) { return r.Helper.LoginCode(ctx) })
	code("helper.login_code_new", func(ctx context.Context, _ json.RawMessage) (any, error) { return r.Helper.NewLoginCode(ctx) })
	code("helper.login_code_answer", func(ctx context.Context, params json.RawMessage) (any, error) {
		var p struct {
			ID   string `json:"id"`
			Code string `json:"code"`
		}
		if err := rpc.Decode(params, &p); err != nil {
			return nil, helper.ErrCodeInvalid
		}
		return r.Helper.AnswerLoginCode(ctx, p.ID, p.Code)
	})
	// Arayüz Luca'nın giriş kodunu kendisi sorabiliyor: Luca gizli çalışabilir.
	// Bunu söylemeyen (eski) arayüzde pencere görünür kalır, yoksa kod yazılamaz.
	s.Handle("helper.code_in_app", func(context.Context, json.RawMessage) (any, error) {
		r.Helper.SetHidden(!r.State.ShowLuca())
		return r.Status(), nil
	})
	// Luca'yı göster / gizle: açık oturum taşınır. remember: tercih saklanır.
	s.Handle("helper.show_luca", func(_ context.Context, params json.RawMessage) (any, error) {
		var p struct {
			On       bool `json:"on"`
			Remember bool `json:"remember"`
		}
		if err := rpc.Decode(params, &p); err != nil {
			return nil, err
		}
		if err := r.ShowLuca(p.On, p.Remember); err != nil {
			return nil, helperErr(err)
		}
		return r.Status(), nil
	})
	s.Handle("helper.logout_luca", func(ctx context.Context, _ json.RawMessage) (any, error) {
		if err := r.Helper.LogoutLuca(ctx); err != nil {
			return nil, helperErr(err)
		}
		return r.Status(), nil
	})
}

// msgDiscoveryFailed tanınmayan tanıtma hatasında gösterilen sade metin;
// teknik ayrıntı yalnızca günlüğe yazılır.
const msgDiscoveryFailed = "Ekran kaydedilemedi. Sayfanın tamamen açılmasını bekleyip yeniden deneyin; sorun sürerse \"Bitir\"e basıp ekranları tanıtmayı yeniden açın."

// discErr ekran tanıtma hatası: teknik ayrıntı günlüğe yazılır; arayüze
// yalnızca kod ve sade Türkçe metin gider.
func discErr(err error) error {
	slog.Warn("ekran tanıtma", "err", helper.ErrorDetail(err))
	if e := knownHelperErr(err); e != nil {
		return e
	}
	return rpc.Errorf("DISCOVERY_FAILED", "%s", msgDiscoveryFailed)
}

// helperErr yardımcı hatasını arayüzün tanıdığı koda çevirir.
func helperErr(err error) error {
	if e := knownHelperErr(err); e != nil {
		return e
	}
	return rpc.Errorf(rpc.CodeUnavailable, "%v", err)
}

// knownHelperErr tanınan yardımcı hatasının kodu (nil: tanınmadı).
func knownHelperErr(err error) error {
	codes := []struct {
		err  error
		code string
	}{
		{helper.ErrNoBrowser, "NO_BROWSER"},
		{helper.ErrNotOpen, "HELPER_CLOSED"},
		{helper.ErrBusy, "HELPER_BUSY"},
		{helper.ErrProfileLocked, "PROFILE_LOCKED"},
		{helper.ErrCompanyMismatch, helper.CodeFirmMismatch},
		{helper.ErrCompanyNotFound, helper.CodeFirmNotFound},
		{helper.ErrCompanyChoice, helper.CodeFirmChoice},
		{helper.ErrFirmNotInLuca, helper.CodeFirmNotInLuca},
		{helper.ErrHeaderUnread, helper.CodeFirmUnverified},
		{helper.ErrPeriodMismatch, helper.CodePeriodMismatch},
		{helper.ErrScreenChanged, helper.CodeScreen},
		{helper.ErrOutsideHost, helper.CodeDomain},
		{helper.ErrNotLuca, "NOT_LUCA"},
		{helper.ErrNotSGK, "NOT_SGK"},
		{helper.ErrUnknownSite, "UNKNOWN_SITE"},
		{helper.ErrNoSGKHelper, "NO_SGK_HELPER"},
		{helper.ErrNotAdmin, "NOT_ADMIN"},
		{helper.ErrNoAgent, "NO_OFFICE"},
		{helper.ErrDiscoveryOff, "DISCOVERY_OFF"},
		{helper.ErrDiscoveryEmpty, "DISCOVERY_EMPTY"},
		{helper.ErrScreenUnreadable, "SCREEN_UNREADABLE"},
		{helper.ErrUnknownStep, "UNKNOWN_STEP"},
		{helper.ErrPreviewStale, "PREVIEW_STALE"},
		{helper.ErrNoTask, "NO_TASK"},
		{helper.ErrNoCode, "NO_LOGIN_CODE"},
		{helper.ErrCodeStale, "LOGIN_CODE_STALE"},
		{helper.ErrCodeInvalid, "LOGIN_CODE_INVALID"},
		{helper.ErrLoginTimeout, "LUCA_LOGIN_TIMEOUT"},
	}
	for _, c := range codes {
		if errors.Is(err, c.err) {
			// Metin sade hatanın kendisi (teknik neden eklenmez).
			return rpc.Errorf(c.code, "%v", c.err)
		}
	}
	return nil
}
