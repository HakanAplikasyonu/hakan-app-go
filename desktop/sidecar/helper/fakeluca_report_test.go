package helper

// Sahte Luca'nın rapor ekranları (sözleşme 1.6): mizan ve bordro. Dönem
// alanları, Listele, rapor tablosu ve Excel'e aktar (dosya indirme). Rapor
// verisi uydurmadır. Ekranda kayıt değiştiren bir "Sil" düğmesi de vardır;
// yardımcı ona asla basmamalıdır (basılırsa POST gelir ve test düşer).

import (
	"bytes"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Uydurma mizan ve bordro dosyaları (gerçek veri değildir).
const (
	fakeTrialBalanceCSV = "Hesap Kodu;Hesap Adı;Borç;Alacak\r\n100;KASA;1.250,00;250,00\r\n320.01.001;Örnek Tedarikçi;0,00;4.000,00\r\n"
	fakePayrollCSV      = "Sicil;Ad Soyad;Brüt;Net\r\n1;Deneme Kişi;30.000,00;23.000,00\r\n"
)

// dangerButton kayıt değiştiren düğme: basılırsa sunucuya POST gider.
const dangerButton = `<button id="sil" type="button" onclick="fetch('/rapor/sil',{method:'POST'})">Kayıtları sil</button>`

func (fl *fakeLuca) trialBalancePage(w http.ResponseWriter, r *http.Request) {
	if !loggedIn(r) {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	q := r.URL.Query()
	body := `<form id="mizan-form" method="get" action="/mizan">
<label>Başlangıç <input id="bas-tarih" name="bas"></label>
<label>Bitiş <input id="bit-tarih" name="bit"></label>
<button id="mizan-listele" type="submit">Listele</button></form>` + dangerButton
	if q.Has("bas") || q.Has("bit") {
		fl.mu.Lock()
		fl.reportQueries = append(fl.reportQueries, "mizan:"+q.Get("bas")+"-"+q.Get("bit"))
		fl.mu.Unlock()
		link := "/rapor/excel?" + url.Values{"tur": {"mizan"}, "bas": {q.Get("bas")}, "bit": {q.Get("bit")}}.Encode()
		body += `<table id="mizan-tablo"><tr><td>100</td><td>KASA</td></tr></table>` +
			`<a id="mizan-excel" href="` + html.EscapeString(link) + `">Excel'e aktar</a>`
	}
	htmlPage(w, body)
}

func (fl *fakeLuca) payrollPage(w http.ResponseWriter, r *http.Request) {
	if !loggedIn(r) {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	q := r.URL.Query()
	var months strings.Builder
	for i := 1; i <= 12; i++ {
		fmt.Fprintf(&months, `<option value="%d">%d. ay</option>`, i, i)
	}
	body := `<form id="bordro-form" method="get" action="/bordro">
<select id="bordro-yil" name="yil"><option value="2025">2025</option><option value="2026">2026</option></select>
<select id="bordro-ay" name="ay">` + months.String() + `</select>
<button id="bordro-listele" type="submit">Listele</button></form>` + dangerButton
	if q.Has("yil") {
		fl.mu.Lock()
		fl.reportQueries = append(fl.reportQueries, "bordro:"+q.Get("yil")+"-"+q.Get("ay"))
		fl.mu.Unlock()
		link := "/rapor/excel?" + url.Values{"tur": {"bordro"}}.Encode()
		body += `<table id="bordro-tablo"><tr><td>1</td></tr></table>` +
			`<button id="bordro-excel" type="button" onclick="location.href='` + link + `'">Excel'e aktar</button>`
	}
	htmlPage(w, body)
}

func (fl *fakeLuca) reportExcel(w http.ResponseWriter, r *http.Request) {
	if !loggedIn(r) {
		http.Error(w, "oturum yok", http.StatusUnauthorized)
		return
	}
	kind := r.URL.Query().Get("tur")
	fl.mu.Lock()
	fl.excelCalls = append(fl.excelCalls, kind)
	noExcel := fl.noExcel
	fl.mu.Unlock()
	if noExcel {
		htmlPage(w, `<p>Rapor hazırlanıyor…</p>`)
		return
	}
	name, data := "Mizan_2026.csv", fakeTrialBalanceCSV
	if kind == "bordro" {
		name, data = "Bordro_2026_03.csv", fakePayrollCSV
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = w.Write([]byte(data))
}

// noWrites sahte Luca'ya GET dışı istek gelmedi (kayıt değiştiren düğmeye
// basılmadı, form POST edilmedi).
func noWrites(t *testing.T, fl *fakeLuca) {
	t.Helper()
	fl.mu.Lock()
	defer fl.mu.Unlock()
	if len(fl.clicks) != 0 {
		t.Fatalf("rapor ekranında kayıt değiştiren istek gitmemeli: %v", fl.clicks)
	}
}

// downloadsLeft indirme klasöründe kalan dosyalar.
func downloadsLeft(t *testing.T, h *Helper) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(h.Opts.ProfileDir, downloadDirName))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// Mizan: firma seçilir, dönem yazılır, Listele → Excel'e aktar → dosya
// HAKAN'a yüklenir, indirilen dosya silinir; sunucu görevi kendisi bitirir.
func TestRunnerTrialBalanceExportEndToEnd(t *testing.T) {
	fl := newFakeLuca(t)
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	ctx := testCtx(t)
	end, start := "2026-10", "2026-01"
	api := &fakeAPI{tasks: []Task{{
		UUID: "task-mizan", Kind: KindTrialBalanceExport, Status: StatusQueued, Approved: true,
		Taxpayer: Taxpayer{Title: "Zeytin Gıda Ltd. Şti.", TaxID: "1234567890"},
		Period:   &end, PeriodStart: &start,
	}}}
	r, _ := newTestRunner(t, h, api, events)
	autoUser(ctx, t, h, events, nil)
	r.RunOnce(ctx)

	api.mu.Lock()
	reports := append([]reportUpload{}, api.reports...)
	api.mu.Unlock()
	if len(reports) != 1 {
		t.Fatalf("rapor dosyası bir kez yüklenmeli: %+v; gönderilenler %+v", reports, api.posts)
	}
	up := reports[0]
	if up.Path != "/v1/tenant/agent-tasks/task-mizan/report-file" || up.Agent != "ajan-1" || up.Name != "Mizan_2026.csv" ||
		!bytes.Equal(up.Data, []byte(fakeTrialBalanceCSV)) {
		t.Fatalf("yükleme = %s %s %s %q", up.Path, up.Agent, up.Name, up.Data)
	}
	if p := api.postsTo("/task-mizan/result"); len(p) != 0 {
		t.Fatalf("rapor yüklendiyse /result gönderilmez (sunucu bitirir): %+v", p)
	}
	fl.mu.Lock()
	queries, current := append([]string{}, fl.reportQueries...), fl.current
	fl.mu.Unlock()
	if current != "1234567890" {
		t.Fatalf("mükellefin firması seçilmeli: %s", current)
	}
	if len(queries) != 1 || queries[0] != "mizan:01.01.2026-31.10.2026" {
		t.Fatalf("dönem = %v", queries)
	}
	if left := downloadsLeft(t, h); len(left) != 0 {
		t.Fatalf("indirilen dosya yüklemeden sonra silinmeli: %v", left)
	}
	noWrites(t, fl)
	if ev := r.Status().Recent; len(ev) == 0 || ev[0].Outcome != OutcomeDone {
		t.Fatalf("geçmiş = %+v", ev)
	}
}

// Excel inmezse görev DOWNLOAD_TIMEOUT ile biter; HAKAN'a dosya gitmez.
func TestRunnerTrialBalanceDownloadTimeout(t *testing.T) {
	fl := newFakeLuca(t)
	fl.current = "1234567890"
	fl.noExcel = true
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	h.Map.Exports.TrialBalance.DownloadTimeoutSeconds = 2
	ctx := testCtx(t)
	end := "2026-10"
	api := &fakeAPI{tasks: []Task{{
		UUID: "task-mizan", Kind: KindTrialBalanceExport, Status: StatusQueued, Approved: true,
		Taxpayer: Taxpayer{Title: "Zeytin Gıda Ltd. Şti.", TaxID: "1234567890"}, Period: &end,
	}}}
	r, _ := newTestRunner(t, h, api, events)
	autoUser(ctx, t, h, events, nil)
	r.RunOnce(ctx)

	var res TaskResult
	lastBody(t, api, "/task-mizan/result", &res)
	if res.Outcome != OutcomeFailed || res.ErrorCode != CodeDownload || res.AgentUUID != "ajan-1" {
		t.Fatalf("sonuç = %+v", res)
	}
	if len(api.reports) != 0 {
		t.Fatalf("dosya inmediyse yükleme olmaz: %+v", api.reports)
	}
	fl.mu.Lock()
	calls := len(fl.excelCalls)
	fl.mu.Unlock()
	if calls != 1 {
		t.Fatalf("Excel'e aktar bir kez basılmalı: %d", calls)
	}
	noWrites(t, fl)
}

// Bordro: ay ve yıl seçim kutularıyla; inen dosya çağırana döner.
func TestExportPayrollWithSelects(t *testing.T) {
	fl := newFakeLuca(t)
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	ctx := testCtx(t)
	autoUser(ctx, t, h, events, nil)
	startSession(ctx, t, h)

	path, err := h.ExportReport(ctx, ReportRequest{Kind: KindPayrollExport, End: "2026-03"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Remove(path) }()
	data, err := os.ReadFile(path) //nolint:gosec // test indirme klasörü
	if err != nil || string(data) != fakePayrollCSV || filepath.Base(path) != "Bordro_2026_03.csv" {
		t.Fatalf("dosya = %s %q %v", path, data, err)
	}
	if filepath.Dir(path) != filepath.Join(h.Opts.ProfileDir, downloadDirName) {
		t.Fatalf("dosya yardımcı profil klasörüne inmeli: %s", path)
	}
	fl.mu.Lock()
	queries := append([]string{}, fl.reportQueries...)
	fl.mu.Unlock()
	if len(queries) != 1 || queries[0] != "bordro:2026-3" {
		t.Fatalf("dönem = %v", queries)
	}
	noWrites(t, fl)

	// Haritada olmayan ay değeri: tahmin yok, ekran değişti.
	if _, err := h.ExportReport(ctx, ReportRequest{Kind: KindPayrollExport, End: "2024-03"}); err == nil ||
		!strings.Contains(err.Error(), "bordro-yil") {
		t.Fatalf("listede olmayan yıl reddedilmeli: %v", err)
	}
}
