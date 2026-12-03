// Motorun sınaması: yardımcının bütün işleri örnek Luca'da (ornek paketi)
// uçtan uca çalışır ve çıkan adımlar Plan ile karşılaştırılır. Üründe yoktur.

package tur

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/agent"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/helper"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/ornek"
)

// Senaryo kartlardaki bir iş.
type Senaryo struct {
	Kimlik string
	// Saniye normal hızda yaklaşık süre.
	Saniye int
	// Plan beklenen adımların anahtarları, sırayla.
	Plan []string
	// Dur doğru sonuç durmaktır (yanlış firma).
	Dur bool
	// Ornekten ekranlar örnek Luca'dadır ve gerçek Luca kaydıyla henüz
	// doğrulanmadı.
	Ornekten bool
	ayar     ornek.Ayar
	calis    func(ctx context.Context, o *oyun) error
}

// oyun çalışan bir gösterim.
type oyun struct {
	h    *helper.Helper
	luca *ornek.Luca
	dir  string
}

// Ekranın parçaları: her biri kendi planı ve işi.
type parca struct {
	kimlik string
	plan   []string
	calis  func(ctx context.Context, o *oyun) error
}

func ac(ekran string) []string {
	return []string{"press:luca.open.menu", "press:" + ekran + ".open.menu", "see:" + ekran + ".ready"}
}

func birlestir(ps ...[]string) []string {
	var out []string
	for _, p := range ps {
		out = append(out, p...)
	}
	return out
}

var (
	girisPlan = []string{"fill:session.login.customer_input", "fill:session.login.user_input", "fill:session.login.password_input",
		"press:session.login.submit", "see:session.logged_in"}
	firmaPlan = []string{"choose:company.select", "see:company.header", "choose:company.period_select"}
	fisPlan   = birlestir(ac("fis_export"), ac("import"),
		[]string{"press:import.open_button", "file:import.file_input", "press:import.upload_button", "yukle", "pencere",
			"secim_fis_tipi", "secim_belge_turu", "fis_kes", "dogrula"}, ac("fis_export"))
)

func raporPlan(ekran string, alanlar int) []string {
	p := ac(ekran)
	for range alanlar {
		p = append(p, "fill:"+ekran+".fields")
	}
	return append(p, "press:"+ekran+".list_button", "see:"+ekran+".list_ready", "press:"+ekran+".excel_button")
}

// Parcalar tam turun ekranları, sırayla. Arayüz tek birini de seçebilir.
var Parcalar = []parca{
	{"giris", girisPlan, giris},
	{"firma", firmaPlan, firmaVeDonem},
	{"hesap_plani", ac("accounts"), func(ctx context.Context, o *oyun) error {
		_, err := o.h.ReadAccounts(ctx)
		return err
	}},
	{"plan_aktarim", birlestir(ac("plan_import"), []string{"file:plan_import.file_input", "press:plan_import.upload_button", "see:plan_import.result"}), planAktar},
	{"fis_aktarim", fisPlan, fisAktar},
	{"mizan", raporPlan("exports.trial_balance", 2), rapor(helper.KindTrialBalanceExport)},
	{"bordro", raporPlan("exports.payroll", 2), rapor(helper.KindPayrollExport)},
	{"cikis", []string{"press:logout.button"}, func(ctx context.Context, o *oyun) error { return o.h.LogoutLuca(ctx) }},
}

// TamTur bütün ekranların turu.
const TamTur = "tam"

// Senaryolar kart sırasıyla.
var Senaryolar = []Senaryo{
	{Kimlik: "baglan", Saniye: 15, Plan: girisPlan, Ornekten: true, calis: giris},
	{Kimlik: "firma", Saniye: 10, Plan: firmaPlan, Ornekten: true, ayar: ornek.Ayar{GirisAcik: true}, calis: firmaVeDonem},
	{Kimlik: "fis", Saniye: 45, Plan: fisPlan, Ornekten: true, ayar: ornek.Ayar{GirisAcik: true, FirmaHazir: true}, calis: fisAktar},
	{Kimlik: "yanlis_firma", Saniye: 15, Plan: []string{"choose:company.select", "see:company.header", "tur.yazma_yok"}, Dur: true, Ornekten: true,
		ayar: ornek.Ayar{GirisAcik: true, FirmaYanlis: true}, calis: yanlisFirma},
	{Kimlik: "rapor", Saniye: 25, Plan: append(raporPlan("exports.trial_balance", 2), "tur.dosya"), Ornekten: true,
		ayar: ornek.Ayar{GirisAcik: true, FirmaHazir: true}, calis: mizanIndir},
	{Kimlik: "klasor", Saniye: 15, Plan: []string{"see:hakan.belgeler", "tur.belge_koy", "tur.belge_gonder", "tur.belge_geldi", "tur.belge_tekrar"}, calis: klasor},
	{Kimlik: "web", Saniye: 60, Ornekten: true, ayar: ornek.Ayar{GirisAcik: true},
		Plan: birlestir([]string{"see:hakan.is", "press:hakan.gonder", "tur.is_sirada", "see:session.logged_in"}, firmaPlan, fisPlan,
			[]string{"see:hakan.is", "tur.is_bitti"}), calis: webdenIs},
}

func senaryo(kimlik, ekran string) (Senaryo, bool) {
	if kimlik != TamTur {
		for _, s := range Senaryolar {
			if s.Kimlik == kimlik {
				return s, true
			}
		}
		return Senaryo{}, false
	}
	s := Senaryo{Kimlik: TamTur, Ornekten: true, Saniye: 180}
	var isler []parca
	for _, p := range Parcalar {
		if ekran == "" || ekran == p.kimlik {
			isler = append(isler, p)
			s.Plan = append(s.Plan, p.plan...)
		}
	}
	if len(isler) == 0 {
		return Senaryo{}, false
	}
	if ekran != "" && ekran != "giris" {
		s.ayar.GirisAcik, s.ayar.FirmaHazir = true, ekran != "firma"
		s.Saniye = 30
	}
	s.calis = func(ctx context.Context, o *oyun) error {
		for _, p := range isler {
			if err := p.calis(ctx, o); err != nil {
				return err
			}
		}
		return nil
	}
	return s, true
}

// --- İşler: hepsi günlük görevlerin kullandığı yardımcı işlevleri -------------

func giris(ctx context.Context, o *oyun) error {
	if err := o.h.SetCredentials(helper.Credentials{Customer: ornek.MusteriNo, User: ornek.Kullanici, Password: ornek.Parola}); err != nil {
		return err
	}
	return o.h.EnsureSession(ctx)
}

func firmaVeDonem(ctx context.Context, o *oyun) error {
	if _, err := o.h.VerifyFirm(ctx, helper.FirmTarget{TaxID: ornek.Mukellef.VKN, Label: ornek.Mukellef.Ad}); err != nil {
		return err
	}
	if err := o.h.VerifyPeriod(ctx, ornek.Yil); err != nil {
		return err
	}
	hdr, err := o.h.ReadHeader(ctx, true)
	if err != nil {
		return err
	}
	return helper.CheckHeader(hdr, ornek.Mukellef.VKN, ornek.Yil+"-10", nil)
}

func (o *oyun) dosya(ad string, veri []byte) (string, error) {
	p := filepath.Join(o.dir, ad)
	return p, os.WriteFile(p, veri, 0o600)
}

func fisAktar(ctx context.Context, o *oyun) error {
	ad, veri, n := ornek.FisDosyasi()
	p, err := o.dosya(ad, veri)
	if err != nil {
		return err
	}
	res, err := o.h.Import(ctx, helper.ImportRequest{Screen: helper.ScreenFis, Path: p, AutoClick: true, Entries: n,
		Params: map[string]string{"fis_tipi": "mahsup", "belge_turu": "fatura"}})
	if err != nil {
		return err
	}
	if res.Status != helper.FileOK {
		return errors.New(res.Message)
	}
	return nil
}

func planAktar(ctx context.Context, o *oyun) error {
	p, err := o.dosya("ornek-hesap-plani.csv", []byte("Hesap Kodu;Hesap Adı;Vergi No\r\n320.01.003;Uydurma satıcı üç;6666666666\r\n"))
	if err != nil {
		return err
	}
	res, err := o.h.Import(ctx, helper.ImportRequest{Screen: helper.ScreenPlan, Path: p, AutoClick: true})
	if err != nil {
		return err
	}
	if res.Status != helper.FileOK {
		return errors.New(res.Message)
	}
	return nil
}

func rapor(tur string) func(ctx context.Context, o *oyun) error {
	return func(ctx context.Context, o *oyun) error {
		_, err := indir(ctx, o, tur)
		return err
	}
}

func indir(ctx context.Context, o *oyun, tur string) (int64, error) {
	p, err := o.h.ExportReport(ctx, helper.ReportRequest{Kind: tur, Start: ornek.Yil + "-01", End: ornek.Yil + "-10"})
	if err != nil {
		return 0, err
	}
	defer func() { _ = os.Remove(p) }()
	info, err := os.Stat(p)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

func mizanIndir(ctx context.Context, o *oyun) error {
	n, err := indir(ctx, o, helper.KindTrialBalanceExport)
	if err != nil {
		return err
	}
	return o.h.ShowDo(ctx, "tur.dosya", "", "", func(context.Context) (string, error) {
		if n == 0 {
			return "", errors.New("inen dosya boş")
		}
		return fmt.Sprintf("%d bayt", n), nil
	})
}

// yanlisFirma doğru sonuç durmaktır: firma tutmayınca hiçbir şey yazılmaz.
func yanlisFirma(ctx context.Context, o *oyun) error {
	_, err := o.h.VerifyFirm(ctx, helper.FirmTarget{TaxID: ornek.Mukellef.VKN, Label: ornek.Mukellef.Ad})
	if err == nil {
		return errors.New("yanlış firma fark edilmedi")
	}
	if !errors.Is(err, helper.ErrCompanyMismatch) {
		return err
	}
	return o.h.ShowDo(ctx, "tur.yazma_yok", "", "", func(context.Context) (string, error) {
		if n := o.luca.Olan().Yazma; n != 0 {
			return "", fmt.Errorf("%d kayıt yazıldı", n)
		}
		return "0", nil
	})
}

// gelen örnek HAKAN'a gönderen yükleyici.
type gelen struct{ luca *ornek.Luca }

func (g gelen) ekle(ad string) {
	g.luca.BelgeGeldi(ornek.Belge{Ad: ad, Mukellef: ornek.Mukellef.Ad, Saat: time.Now().Format("15:04")})
}

func (g gelen) UploadUBL(_ context.Context, _, ad string, _ []byte) (agent.UploadJob, error) {
	g.ekle(ad)
	return agent.UploadJob{UUID: "ornek"}, nil
}

func (g gelen) UploadDocument(_ context.Context, _, _, _, ad string, _ []byte) (agent.AgentDocument, error) {
	g.ekle(ad)
	return agent.AgentDocument{UUID: "ornek"}, nil
}

// klasor izlenen klasörün gerçek tarayıcısı (agent.Watcher), örnek HAKAN'a.
func klasor(ctx context.Context, o *oyun) error {
	izlenen := filepath.Join(o.dir, "gelen-faturalar")
	if err := os.MkdirAll(izlenen, 0o700); err != nil {
		return err
	}
	rt, err := agent.NewRuntime(filepath.Join(o.dir, "durum"), "ornek", func(string, any) {})
	if err != nil {
		return err
	}
	if _, err := rt.AddWatch(izlenen, "ornek", "", ornek.Mukellef.Ad); err != nil {
		return err
	}
	w := &agent.Watcher{State: rt.State, Uploader: gelen{o.luca}, Emit: func(agent.UploadEvent) {}}
	// Dosya "indirme sürüyor" sayılmasın diye iki tarama, ikincisi sonraki anda.
	tara := func() {
		w.Scan(ctx, time.Now())
		w.Scan(ctx, time.Now().Add(time.Minute))
	}
	koy := func(ad string) error {
		return os.WriteFile(filepath.Join(izlenen, ad), []byte(`<?xml version="1.0"?><Invoice><ID>ORN2026000000001</ID></Invoice>`), 0o600)
	}
	if err := o.h.ShowVisit(ctx, "/hakan/belgeler", "#belgeler"); err != nil {
		return err
	}
	if err := o.h.ShowDo(ctx, "tur.belge_koy", "#belgeler", "", func(context.Context) (string, error) { return "ornek-fatura.xml", koy("ornek-fatura.xml") }); err != nil {
		return err
	}
	if err := o.h.ShowDo(ctx, "tur.belge_gonder", "#belgeler", "", func(context.Context) (string, error) {
		tara()
		if len(o.luca.Belgeler()) != 1 {
			return "", errors.New("dosya gönderilmedi")
		}
		return "ornek-fatura.xml", nil
	}); err != nil {
		return err
	}
	if err := o.h.ShowDo(ctx, "tur.belge_geldi", "#belgeler tbody tr", "", func(ctx context.Context) (string, error) {
		return o.h.ShowWait(ctx, "#belge-sayi", "1 belge")
	}); err != nil {
		return err
	}
	return o.h.ShowDo(ctx, "tur.belge_tekrar", "#belge-sayi", "", func(ctx context.Context) (string, error) {
		if err := koy("ornek-fatura-kopya.xml"); err != nil {
			return "", err
		}
		tara()
		if len(o.luca.Belgeler()) != 1 {
			return "", errors.New("aynı dosya ikinci kez gönderildi")
		}
		return o.h.ShowWait(ctx, "#belge-sayi", "1 belge")
	})
}

func (z *izle) gosterim(req Istek, m Metin, show *helper.Show, d Durum) error {
	s, ok := senaryo(req.Scenario, req.Screen)
	if !ok {
		return ErrBilinmez
	}
	if z.Opts.ExecPath == "" {
		if _, err := helper.FindBrowser(); err != nil {
			return err
		}
	}
	dir, err := os.MkdirTemp(z.gecici(), "gosteri-")
	if err != nil {
		return err
	}
	if z.boz != nil {
		z.boz(&s.ayar)
	}
	l, err := ornek.Baslat(s.ayar)
	if err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	hm, err := helper.ParseMap(l.Harita())
	if err != nil {
		l.Kapat()
		_ = os.RemoveAll(dir)
		return err
	}
	o := z.Opts
	o.ProfileDir, o.Window = filepath.Join(dir, "profil"), req.Window
	if o.ReadyTimeout == 0 {
		o.ReadyTimeout = 12 * time.Second
	}
	if s.Dur {
		o.ReadyTimeout = min(o.ReadyTimeout, 4*time.Second)
	}
	if o.UserTimeout == 0 {
		o.UserTimeout = 45 * time.Second
	}
	o.LoginTimeout = o.UserTimeout
	o.PollEvery = 200 * time.Millisecond
	h := helper.New(hm, o, nil)
	h.OnStep = z.EmitStep
	show.SetPlan(s.Plan)
	h.SetShow(show)
	d.Plan = planBilgi(m, s.Plan)
	temiz := func() {
		h.Close()
		l.Kapat()
		_ = os.RemoveAll(dir)
	}
	z.luca = l
	ctx, err := z.kur(h, show, d, temiz)
	if err != nil {
		temiz()
		return err
	}
	go func() {
		err := h.Open()
		if err == nil {
			err = s.calis(ctx, &oyun{h: h, luca: l, dir: dir})
		}
		z.bitir(err, m, h)
	}()
	return nil
}

// gecici gösteri klasörlerinin yeri.
func (z *izle) gecici() string {
	p := filepath.Join(z.Dir, "gosteri")
	if os.MkdirAll(p, 0o700) != nil {
		return ""
	}
	return p
}
