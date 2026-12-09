// Örnek Luca gösterileri (#1036): yardımcının işleri bu bilgisayarda açılan
// örnek Luca'da (sampleluca paketi) uçtan uca çalışır. Arayüz bunları
// "Örnek Luca" kartları olarak sunar; testler aynı listeyi çalıştırıp çıkan
// adımları Plan ile karşılaştırır. Gösteri hiçbir zaman gerçek Luca'ya
// gitmez: kendi tarayıcısını, kendi geçici profilini ve yalnız örnek Luca'yı
// gösteren haritayı kullanır (sampleOnly).

package guide

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/agent"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/helper"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/sampleluca"
)

// Scenario kartlardaki bir iş.
type Scenario struct {
	ID string
	// Seconds normal hızda yaklaşık süre.
	Seconds int
	// Plan beklenen adımların anahtarları, sırayla.
	Plan []string
	// MustStop doğru sonuç durmaktır (yanlış firma).
	MustStop bool
	// FromSample ekranlar örnek Luca'dadır ve gerçek Luca kaydıyla henüz
	// doğrulanmadı.
	FromSample bool
	options    sampleluca.Options
	run        func(ctx context.Context, o *session) error
}

// session çalışan bir gösterim.
type session struct {
	h    *helper.Helper
	luca *sampleluca.Luca
	dir  string
}

// Ekranın parçaları: her biri kendi planı ve işi.
type part struct {
	id   string
	plan []string
	run  func(ctx context.Context, o *session) error
}

func openPlan(screen string) []string {
	return []string{"press:luca.open.menu", "press:" + screen + ".open.menu", "see:" + screen + ".ready"}
}

func concat(ps ...[]string) []string {
	var out []string
	for _, p := range ps {
		out = append(out, p...)
	}
	return out
}

var (
	signInPlan = []string{"fill:session.login.customer_input", "fill:session.login.user_input", "fill:session.login.password_input",
		"press:session.login.submit", "see:session.logged_in"}
	companyPlan = []string{"choose:company.select", "see:company.header", "choose:company.period_select"}
	voucherPlan = concat(openPlan("import"),
		[]string{"press:import.open_button", "file:import.file_input", "press:import.upload_button", "upload", "select_all", "post"})
)

func reportPlan(screen string, fields int) []string {
	p := openPlan(screen)
	for range fields {
		p = append(p, "fill:"+screen+".fields")
	}
	return append(p, "press:"+screen+".list_button", "see:"+screen+".list_ready", "press:"+screen+".excel_button")
}

// Parts tam turun ekranları, sırayla. Arayüz tek birini de seçebilir.
var Parts = []part{
	{"giris", signInPlan, signIn},
	{"firma", companyPlan, companyAndPeriod},
	{"hesap_plani", openPlan("accounts"), func(ctx context.Context, o *session) error {
		_, err := o.h.ReadAccounts(ctx)
		return err
	}},
	{"plan_aktarim", concat(openPlan("plan_import"), []string{"file:plan_import.file_input", "press:plan_import.upload_button", "see:plan_import.result"}), importPlan},
	{"fis_aktarim", voucherPlan, importVouchers},
	{"mizan", reportPlan("exports.trial_balance", 2), report(helper.KindTrialBalanceExport)},
	{"bordro", reportPlan("exports.payroll", 2), report(helper.KindPayrollExport)},
	{"cikis", []string{"press:logout.button"}, func(ctx context.Context, o *session) error { return o.h.LogoutLuca(ctx) }},
}

// FullTour bütün ekranların turu.
const FullTour = "tam"

// Scenarios kart sırasıyla.
var Scenarios = []Scenario{
	{ID: "baglan", Seconds: 15, Plan: signInPlan, FromSample: true, run: signIn},
	{ID: "firma", Seconds: 10, Plan: companyPlan, FromSample: true, options: sampleluca.Options{SignedIn: true}, run: companyAndPeriod},
	{ID: "fis", Seconds: 45, Plan: voucherPlan, FromSample: true, options: sampleluca.Options{SignedIn: true, CompanyReady: true}, run: importVouchers},
	{ID: "yanlis_firma", Seconds: 15, Plan: []string{"choose:company.select", "see:company.header", "guide.nothing_written"}, MustStop: true, FromSample: true,
		options: sampleluca.Options{SignedIn: true, WrongCompany: true}, run: wrongCompany},
	{ID: "rapor", Seconds: 25, Plan: append(reportPlan("exports.trial_balance", 2), "guide.file"), FromSample: true,
		options: sampleluca.Options{SignedIn: true, CompanyReady: true}, run: downloadTrialBalance},
	{ID: "klasor", Seconds: 15, Plan: []string{"see:office.documents", "guide.document_put", "guide.document_send", "guide.document_arrived", "guide.document_again"}, run: folder},
	{ID: "web", Seconds: 60, FromSample: true, options: sampleluca.Options{SignedIn: true},
		Plan: concat([]string{"see:office.job", "press:office.send", "guide.job_queued", "see:session.logged_in"}, companyPlan, voucherPlan,
			[]string{"see:office.job", "guide.job_done"}), run: jobFromWeb},
}

func scenario(id, screen string) (Scenario, bool) {
	if id != FullTour {
		for _, s := range Scenarios {
			if s.ID == id {
				return s, true
			}
		}
		return Scenario{}, false
	}
	s := Scenario{ID: FullTour, FromSample: true, Seconds: 180}
	var parts []part
	for _, p := range Parts {
		if screen == "" || screen == p.id {
			parts = append(parts, p)
			s.Plan = append(s.Plan, p.plan...)
		}
	}
	if len(parts) == 0 {
		return Scenario{}, false
	}
	if screen != "" && screen != "giris" {
		s.options.SignedIn, s.options.CompanyReady = true, screen != "firma"
		s.Seconds = 30
	}
	s.run = func(ctx context.Context, o *session) error {
		for _, p := range parts {
			if err := p.run(ctx, o); err != nil {
				return err
			}
		}
		return nil
	}
	return s, true
}

// --- İşler: hepsi günlük görevlerin kullandığı yardımcı işlevleri -------------

func signIn(ctx context.Context, o *session) error {
	if err := o.h.SetCredentials(helper.Credentials{Customer: sampleluca.CustomerNo, User: sampleluca.User, Password: sampleluca.Password}); err != nil {
		return err
	}
	return o.h.EnsureSession(ctx)
}

func companyAndPeriod(ctx context.Context, o *session) error {
	if _, err := o.h.VerifyFirm(ctx, helper.FirmTarget{TaxID: sampleluca.Taxpayer.VKN, Label: sampleluca.Taxpayer.Name}); err != nil {
		return err
	}
	if err := o.h.VerifyPeriod(ctx, sampleluca.Year); err != nil {
		return err
	}
	hdr, err := o.h.ReadHeader(ctx, true)
	if err != nil {
		return err
	}
	return helper.CheckHeader(hdr, sampleluca.Taxpayer.VKN, sampleluca.Year+"-10", nil)
}

func (o *session) writeFile(name string, data []byte) (string, error) {
	p := filepath.Join(o.dir, name)
	return p, os.WriteFile(p, data, 0o600)
}

func importVouchers(ctx context.Context, o *session) error {
	name, data, n := sampleluca.VoucherFile()
	p, err := o.writeFile(name, data)
	if err != nil {
		return err
	}
	res, err := o.h.Import(ctx, helper.ImportRequest{Screen: helper.ScreenVoucher, Path: p, AutoClick: true, Entries: n})
	if err != nil {
		return err
	}
	if res.Status != helper.FileOK {
		return errors.New(res.Message)
	}
	return nil
}

func importPlan(ctx context.Context, o *session) error {
	p, err := o.writeFile("ornek-hesap-plani.csv", []byte("Hesap Kodu;Hesap Adı;Vergi No\r\n320.01.003;Uydurma satıcı üç;6666666666\r\n"))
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

func report(kind string) func(ctx context.Context, o *session) error {
	return func(ctx context.Context, o *session) error {
		_, err := download(ctx, o, kind)
		return err
	}
}

func download(ctx context.Context, o *session, kind string) (int64, error) {
	p, err := o.h.ExportReport(ctx, helper.ReportRequest{Kind: kind, Start: sampleluca.Year + "-01", End: sampleluca.Year + "-10"})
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

func downloadTrialBalance(ctx context.Context, o *session) error {
	n, err := download(ctx, o, helper.KindTrialBalanceExport)
	if err != nil {
		return err
	}
	return o.h.ShowDo(ctx, "guide.file", "", "", func(context.Context) (string, error) {
		if n == 0 {
			return "", errors.New("inen dosya boş")
		}
		return fmt.Sprintf("%d bayt", n), nil
	})
}

// wrongCompany doğru sonuç durmaktır: firma tutmayınca hiçbir şey yazılmaz.
func wrongCompany(ctx context.Context, o *session) error {
	_, err := o.h.VerifyFirm(ctx, helper.FirmTarget{TaxID: sampleluca.Taxpayer.VKN, Label: sampleluca.Taxpayer.Name})
	if err == nil {
		return errors.New("yanlış firma fark edilmedi")
	}
	if !errors.Is(err, helper.ErrCompanyMismatch) {
		return err
	}
	return o.h.ShowDo(ctx, "guide.nothing_written", "", "", func(context.Context) (string, error) {
		if n := o.luca.Seen().Writes; n != 0 {
			return "", fmt.Errorf("%d kayıt yazıldı", n)
		}
		return "0", nil
	})
}

// inbox örnek HAKAN'a gönderen yükleyici.
type inbox struct{ luca *sampleluca.Luca }

func (g inbox) add(name string) {
	g.luca.AddDocument(sampleluca.Document{Name: name, Taxpayer: sampleluca.Taxpayer.Name, Time: time.Now().Format("15:04")})
}

func (g inbox) UploadUBL(_ context.Context, _, name string, _ []byte) (agent.UploadJob, error) {
	g.add(name)
	return agent.UploadJob{UUID: "ornek"}, nil
}

func (g inbox) UploadDocument(_ context.Context, _, _, _, name string, _ []byte) (agent.AgentDocument, error) {
	g.add(name)
	return agent.AgentDocument{UUID: "ornek"}, nil
}

// folder izlenen klasörün gerçek tarayıcısı (agent.Watcher), örnek HAKAN'a.
func folder(ctx context.Context, o *session) error {
	watched := filepath.Join(o.dir, "gelen-faturalar")
	if err := os.MkdirAll(watched, 0o700); err != nil {
		return err
	}
	rt, err := agent.NewRuntime(filepath.Join(o.dir, "durum"), "ornek", func(string, any) {})
	if err != nil {
		return err
	}
	if _, err := rt.AddWatch(watched, "ornek", "", sampleluca.Taxpayer.Name); err != nil {
		return err
	}
	w := &agent.Watcher{State: rt.State, Uploader: inbox{o.luca}, Emit: func(agent.UploadEvent) {}}
	// Dosya "indirme sürüyor" sayılmasın diye iki tarama, ikincisi sonraki anda.
	scan := func() {
		w.Scan(ctx, time.Now())
		w.Scan(ctx, time.Now().Add(time.Minute))
	}
	put := func(name string) error {
		return os.WriteFile(filepath.Join(watched, name), []byte(`<?xml version="1.0"?><Invoice><ID>ORN2026000000001</ID></Invoice>`), 0o600)
	}
	if err := o.h.ShowVisit(ctx, "/office/documents", "#belgeler"); err != nil {
		return err
	}
	if err := o.h.ShowDo(ctx, "guide.document_put", "#belgeler", "", func(context.Context) (string, error) { return "ornek-fatura.xml", put("ornek-fatura.xml") }); err != nil {
		return err
	}
	if err := o.h.ShowDo(ctx, "guide.document_send", "#belgeler", "", func(context.Context) (string, error) {
		scan()
		if len(o.luca.Documents()) != 1 {
			return "", errors.New("dosya gönderilmedi")
		}
		return "ornek-fatura.xml", nil
	}); err != nil {
		return err
	}
	if err := o.h.ShowDo(ctx, "guide.document_arrived", "#belgeler tbody tr", "", func(ctx context.Context) (string, error) {
		return o.h.ShowWait(ctx, "#belge-sayi", "1 belge")
	}); err != nil {
		return err
	}
	return o.h.ShowDo(ctx, "guide.document_again", "#belge-sayi", "", func(ctx context.Context) (string, error) {
		if err := put("ornek-fatura-kopya.xml"); err != nil {
			return "", err
		}
		scan()
		if len(o.luca.Documents()) != 1 {
			return "", errors.New("aynı dosya ikinci kez gönderildi")
		}
		return o.h.ShowWait(ctx, "#belge-sayi", "1 belge")
	})
}

// Demo arayüzdeki örnek Luca kartı.
type Demo struct {
	ID string `json:"id"`
	helper.ShowText
	Seconds int `json:"seconds"`
	// MustStop doğru sonuç durmaktır: hiçbir şey yazılmaz.
	MustStop bool `json:"must_stop"`
}

// Demos örnek Luca kartları: senaryolar ve sonda bütün ekranların turu.
func Demos(lang string) []Demo {
	m := LoadTexts(lang)
	out := make([]Demo, 0, len(Scenarios)+1)
	for _, s := range Scenarios {
		out = append(out, Demo{s.ID, m["scenario."+s.ID], s.Seconds, s.MustStop})
	}
	full, _ := scenario(FullTour, "")
	return append(out, Demo{FullTour, m["scenario."+FullTour], full.Seconds, false})
}

// sampleOnly gösterinin haritası yalnız bu bilgisayarda açılan örnek Luca'yı
// gösterir. Başka bir adres (gerçek Luca) görülürse gösteri başlamaz.
func sampleOnly(m *helper.Map, base string) error {
	u, err := url.Parse(base)
	if err != nil || u.Hostname() != "127.0.0.1" || !strings.HasPrefix(m.StartURL, base+"/") {
		return ErrNotSample
	}
	for _, h := range m.AllowedHosts {
		if h != "127.0.0.1" {
			return ErrNotSample
		}
	}
	return nil
}

// demo senaryoyu örnek Luca'da, kendi tarayıcısı ve ayrı geçici profiliyle
// çalıştırır. Günlük yardımcıya (t.Luca) ve onun Luca oturumuna dokunmaz.
func (t *Guide) demo(req Request, m Texts, show *helper.Show, d Status) error {
	s, ok := scenario(req.Scenario, req.Screen)
	if !ok {
		return ErrUnknown
	}
	if t.Browser.ExecPath == "" {
		if _, err := helper.FindBrowser(); err != nil {
			return err
		}
	}
	dir, err := os.MkdirTemp(t.tempRoot(), "gosteri-")
	if err != nil {
		return err
	}
	if t.adjust != nil {
		t.adjust(&s.options)
	}
	l, err := sampleluca.Start(s.options)
	if err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	hm, err := helper.ParseMap(l.Map())
	if err == nil {
		err = sampleOnly(hm, l.URL())
	}
	if err != nil {
		l.Close()
		_ = os.RemoveAll(dir)
		return err
	}
	o := t.Browser
	o.ProfileDir, o.Window = filepath.Join(dir, "profil"), req.Window
	if o.ReadyTimeout == 0 {
		o.ReadyTimeout = 12 * time.Second
	}
	if s.MustStop {
		o.ReadyTimeout = min(o.ReadyTimeout, 4*time.Second)
	}
	if o.UserTimeout == 0 {
		o.UserTimeout = 45 * time.Second
	}
	o.LoginTimeout = o.UserTimeout
	o.PollEvery = 200 * time.Millisecond
	h := helper.New(hm, o, nil)
	h.OnStep = t.EmitStep
	show.SetPlan(s.Plan)
	h.SetShow(show)
	d.Plan = planInfo(m, s.Plan)
	d.Title, d.MustStop = m["scenario."+s.ID].Title, s.MustStop
	cleanup := func() {
		h.Close()
		l.Close()
		_ = os.RemoveAll(dir)
	}
	if t.onSample != nil {
		t.onSample(l)
	}
	ctx, err := t.begin(h, show, d, cleanup)
	if err != nil {
		cleanup()
		return err
	}
	go func() {
		err := h.Open()
		if err == nil {
			err = s.run(ctx, &session{h: h, luca: l, dir: dir})
		}
		t.finish(err, m, h)
	}()
	return nil
}

// tempRoot gösteri klasörlerinin yeri (boşsa sistemin geçici klasörü).
func (t *Guide) tempRoot() string {
	if t.Dir == "" {
		return ""
	}
	p := filepath.Join(t.Dir, "gosteri")
	if os.MkdirAll(p, 0o700) != nil {
		return ""
	}
	return p
}
