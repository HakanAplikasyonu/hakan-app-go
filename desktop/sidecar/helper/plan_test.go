package helper

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

// chartList sahte Luca'nın "Hesap Planı Listesi" ekranı: gerçek ekran gibi
// bir seferde tek hesap sınıfını gösterir (hkTekSecili değişince liste
// kendiliğinden yenilenir), her satırda kod, ad ve tür (Ana / Alt) yazar.
func (fl *fakeLuca) chartList(w http.ResponseWriter, r *http.Request) {
	if !loggedIn(r) {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	class := r.URL.Query().Get("hkTekSecili")
	if class == "" {
		class = "1"
	} else {
		time.Sleep(300 * time.Millisecond)
	}
	fl.mu.Lock()
	defer fl.mu.Unlock()
	if fl.chartReads == nil {
		fl.chartReads = map[string]int{}
	}
	fl.chartReads[class]++
	size := fl.chartPage
	if size <= 0 {
		size = 150
	}
	var in []PlanAccount
	for _, a := range fl.chart {
		if strings.HasPrefix(a.Code, class) {
			in = append(in, a)
		}
	}
	// Gerçek ekran gibi: son sayfadan ileri gidilmez, aynı sayfa döner.
	pageNo, _ := strconv.Atoi(r.URL.Query().Get("sayfaNo"))
	if pageNo < 1 {
		pageNo = 1
	}
	if pages := (len(in) + size - 1) / size; pageNo > pages && pages > 0 {
		pageNo = pages
	}
	var b strings.Builder
	b.WriteString(`<script>function sonraki(){var f=document.forms['hesapPlaniSearchForm'];f.sayfaNo.value=Number(f.sayfaNo.value)+1;f.submit()}</script>`)
	fmt.Fprintf(&b, `<form name="hesapPlaniSearchForm" method="get" action="/hesap-plani-listesi"><input type="hidden" id="sayfaNo" name="sayfaNo" value="%d"><select id="hkTekSecili" name="hkTekSecili" onchange="this.form.sayfaNo.value=1;this.form.submit()">`, pageNo)
	for c := 1; c <= 9; c++ {
		sel := ""
		if fmt.Sprint(c) == class {
			sel = " selected"
		}
		fmt.Fprintf(&b, `<option value="%d"%s>%d</option>`, c, sel, c)
	}
	b.WriteString(`</select><input type="hidden" id="sayfaBasinaKayitSayisi" value="150"></form><table id="TBL"><tr><th>Hesap Kodu</th><th>Hesap Adı</th><th>Tür</th><th>Borç</th></tr>`)
	b.WriteString(`<button type="button" onclick="sonraki()">Sonraki Sayfa</button>`)
	n := 0
	for i, a := range in {
		if i < (pageNo-1)*size || i >= pageNo*size {
			continue
		}
		n++
		kind := "Ana"
		if a.Leaf {
			kind = "Alt"
		}
		fmt.Fprintf(&b, `<tr id="tr%d"><td>%s</td><td>%s</td><td>%s</td><td>0,00</td></tr>`, n, a.Code, html.EscapeString(a.Name), kind)
	}
	fmt.Fprintf(&b, `</table><div class="alert alert-info">%d. sayfada %d adet kayıt listeleniyor.</div>`, pageNo, n)
	htmlPage(w, b.String())
}

// openInChart yüklenen hesap planı dosyasındaki hesabı listeye "Alt" olarak
// ekler; üstündeki hesap "Alt" ise artık "Ana" olur.
func (fl *fakeLuca) openInChart(code, name string) {
	for i := range fl.chart {
		if fl.chart[i].Code == code {
			return
		}
		if strings.HasPrefix(code, fl.chart[i].Code+".") {
			fl.chart[i].Leaf = false
		}
	}
	fl.chart = append(fl.chart, PlanAccount{Code: code, Name: name, Leaf: true})
}

// testPlanMap sahte ekranın haritası (canlı haritadaki plan bölümüyle aynı
// alanlar).
func testPlanMap(classes ...string) *PlanMap {
	return &PlanMap{
		URL: "/hesap-plani-listesi", Ready: "#hkTekSecili", Row: "#TBL tr[id^='tr']",
		Code: "td:nth-child(1)", Name: "td:nth-child(2)", Type: "td:nth-child(3)",
		LeafText: "Alt", GroupText: "Ana", ClassSelect: "#hkTekSecili", Classes: classes, PageSize: 150,
	}
}

func sampleChart() []PlanAccount {
	return []PlanAccount{
		{Code: "100", Name: "KASA"}, {Code: "100.01", Name: "ORNEK KASA", Leaf: true},
		{Code: "191", Name: "INDIRILECEK KDV"},
		{Code: "320", Name: "SATICILAR"}, {Code: "320.01", Name: "SATICILAR"}, {Code: "320.01.E10", Name: "Ornek Tedarikci", Leaf: true},
		{Code: "340", Name: "ALINAN SIPARIS AVANSLARI"},
		{Code: "600", Name: "YURT ICI SATISLAR"}, {Code: "600.01", Name: "ORNEK SATIS", Leaf: true},
		{Code: "770", Name: "GENEL YONETIM GIDERLERI"}, {Code: "770.01", Name: "ORNEK GIDER", Leaf: true},
	}
}

func TestPlanClassReadsTypeAndCompleteness(t *testing.T) {
	p := *testPlanMap("1")
	p.PageSize = 3
	accounts, pc := planClass("1", []planRow{{Code: "100", Name: "KASA", Type: "Ana"}, {Code: " 100.01 ", Name: "ORNEK KASA", Type: "alt"}}, p, false)
	if !pc.Complete || pc.Rows != 2 || len(accounts) != 2 || accounts[0].Leaf || !accounts[1].Leaf || accounts[1].Code != "100.01" {
		t.Fatalf("iki satır: %+v %+v", accounts, pc)
	}
	// Sayfa tam doldu: sonraki sayfa bilinmiyor, okuma yarım sayılır.
	_, pc = planClass("1", []planRow{{Code: "100", Type: "Ana"}, {Code: "101", Type: "Ana"}, {Code: "102", Type: "Ana"}}, p, false)
	if pc.Complete || pc.Rows != 3 {
		t.Fatalf("dolu sayfa tam sayılmamalı: %+v", pc)
	}
	// Boş liste, türü okunamayan satır ve başka sınıfın satırı da yarımdır.
	if _, pc = planClass("1", nil, p, false); pc.Complete {
		t.Fatal("boş liste tam sayılmamalı")
	}
	if _, pc = planClass("1", []planRow{{Code: "100", Type: "0,00"}}, p, false); pc.Complete {
		t.Fatal("türü okunamayan satırla sınıf tam sayılmamalı")
	}
	accounts, pc = planClass("1", []planRow{{Code: "100", Type: "Ana"}, {Code: "300", Type: "Ana"}}, p, false)
	if pc.Complete || len(accounts) != 1 {
		t.Fatalf("başka sınıfın satırı: %+v %+v", accounts, pc)
	}
}

func TestPlanRowsPutsGroupsFirstAndSkipsKnown(t *testing.T) {
	plan := PlanRead{Accounts: sampleChart()}
	create := []PlannedParty{{Code: "120.01.001", Item: PartyItem{Name: "Ornek Musteri", VKN: "1111111111", Parent: "120"}}}
	open := []OpenAccount{{Code: "340.01", Name: "ALINAN SIPARIS AVANSLARI"}, {Code: "770.01", Name: "Var"}, {Code: "191.01", Name: "INDIRILECEK KDV"}, {Code: "340.01"}}
	rows := PlanRows(create, nil, open, plan)
	var codes []string
	for _, r := range rows {
		codes = append(codes, r.Code)
	}
	if got := strings.Join(codes, " "); got != "120.01 120.01.001 340.01 191.01" {
		t.Fatalf("dosya satırları = %q", got)
	}
	if rows[2].Item.Name != "ALINAN SIPARIS AVANSLARI" || rows[2].Item.VKN != "" || rows[2].Item.Parent != "340" {
		t.Fatalf("hesap satırı = %+v", rows[2])
	}
}

func TestClaimSaysPlanStepOnlyWhenAsked(t *testing.T) {
	api := &fakeAPI{tasks: []Task{{UUID: "t1", Kind: KindBulkExport, Status: StatusQueued, Approved: true}}}
	c := TaskClient{T: api}
	if _, err := c.Claim(context.Background(), "t1", "ajan-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ClaimWith(context.Background(), "t1", "ajan-1", true); err != nil {
		t.Fatal(err)
	}
	if _, ok := api.claims[0]["plan_step"]; ok || api.claims[0]["cari_step"] != true {
		t.Fatalf("eski istek değişmemeli: %+v", api.claims[0])
	}
	if api.claims[1]["plan_step"] != true {
		t.Fatalf("plan_step bildirilmeli: %+v", api.claims[1])
	}
}

// Hesap Planı Listesi sınıf sınıf okunur; tür "Alt" olan hesap fişe
// yazılabilir. Sayfası dolu gelen sınıf yarım sayılır. Okuma yalnız
// listeler: kayıt değiştiren istek gitmez.
func TestReadPlanReadsEveryClass(t *testing.T) {
	fl := newFakeLuca(t)
	fl.current = "1234567890"
	fl.chart = sampleChart()
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	pm := testPlanMap("1", "3", "6", "7")
	pm.PageSize = 2
	h.CurrentMap().Plan = pm
	ctx := testCtx(t)
	autoUser(ctx, t, h, events, nil)
	startSession(ctx, t, h)
	plan, err := h.ReadPlan(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Classes) != 4 || len(plan.Accounts) != 11 {
		t.Fatalf("okunan = %+v", plan)
	}
	if !plan.leaf("100.01") || plan.leaf("191") || !plan.leaf("320.01.E10") || plan.leaf("320.01") || !plan.has("340") {
		t.Fatalf("türler = %+v", plan.Accounts)
	}
	// 3. sınıfta 4 satır var, sayfa boyu 2: yarım. 1. sınıf 3 satır: yarım.
	// 6 ve 7. sınıflar 2'şer satır (= sayfa boyu): yarım.
	if got := plan.Incomplete(); got != "1, 3, 6, 7" {
		t.Fatalf("yarım sınıflar = %q", got)
	}
	pm.PageSize = 150
	plan, err = h.ReadPlan(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := plan.Incomplete(); got != "" {
		t.Fatalf("150 satırlık sayfada hepsi tam olmalı: %q", got)
	}
	fl.mu.Lock()
	defer fl.mu.Unlock()
	if fl.planCSV != "" || len(fl.uploads) != 0 {
		t.Fatal("okuma Luca'ya bir şey yazmamalı")
	}
}

// Dolu sayfa gelen sınıfta "Sonraki Sayfa" ile hepsi okunur: eksik sayfa
// gelince (3. sınıf) ya da liste artık değişmeyince (6. sınıf, son sayfa
// tam dolu) sınıf tamdır.
func TestReadPlanFollowsPages(t *testing.T) {
	old := planPageWait
	planPageWait = 1500 * time.Millisecond
	t.Cleanup(func() { planPageWait = old })
	fl := newFakeLuca(t)
	fl.current = "1234567890"
	fl.chart = sampleChart()
	fl.chartPage = 2
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	pm := testPlanMap("1", "3", "6")
	pm.PageSize = 2
	pm.Next = "[onclick*='sonraki()']"
	h.CurrentMap().Plan = pm
	ctx := testCtx(t)
	autoUser(ctx, t, h, events, nil)
	startSession(ctx, t, h)
	plan, err := h.ReadPlan(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := plan.Incomplete(); got != "" {
		t.Fatalf("sayfalar gezilince hepsi tam olmalı: %q (%+v)", got, plan.Classes)
	}
	if len(plan.Accounts) != 9 || !plan.leaf("320.01.E10") || !plan.has("340") || !plan.leaf("600.01") {
		t.Fatalf("hesaplar = %+v", plan.Accounts)
	}
	fl.mu.Lock()
	defer fl.mu.Unlock()
	if fl.planCSV != "" || len(fl.uploads) != 0 {
		t.Fatal("okuma Luca'ya bir şey yazmamalı")
	}
}

// Haritada ekran yoksa plan okunmaz (eski harita).
func TestReadPlanWithoutScreen(t *testing.T) {
	m := &Map{}
	h := &Helper{Map: m}
	if _, err := h.ReadPlan(context.Background()); err != ErrNoPlanScreen {
		t.Fatalf("hata = %v", err)
	}
}

// Toplu aktarımın hesap adımı: yardımcı Luca hesap planını okuyup sunucuya
// gönderir, sunucunun istediği hesapları yeni cariyle aynı dosyada açar,
// planı yeniden okuyup sonucu bildirir; dosya ancak ondan sonra yüklenir.
// Luca'nın açmadığı hesap "açılmadı" diye döner.
func TestBulkExportOpensMissingAccounts(t *testing.T) {
	fl := newFakeLuca(t)
	fl.current = "1234567890"
	fl.chart = sampleChart()
	fl.chartRefuse = map[string]bool{"770.02": true}
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	h.CurrentMap().Plan = testPlanMap("1", "3", "6", "7")
	ctx := testCtx(t)
	invoices := []byte("gelen-fatura-dosyasi")
	sum := sha256.Sum256(invoices)
	api := &fakeAPI{
		tasks: []Task{{
			UUID: "task-bulk", Kind: KindBulkExport, Status: StatusQueued, Approved: true, AccountStepPending: true,
			Taxpayer: Taxpayer{Title: "Zeytin Gıda Ltd. Şti.", TaxID: "1234567890"},
			Counterparties: []TaskCounterparty{
				{TaxID: "2222222222", Title: "Ornek Yeni Tedarikci", MainCode: "320", Status: "pending"},
			},
		}},
		askAccounts: []TaskAccount{
			{Code: "191.01", Name: "INDIRILECEK KDV", For: "191", Status: AccountPending},
			{Code: "340.01", Name: "ALINAN SIPARIS AVANSLARI", For: "340.01", Status: AccountPending},
			{Code: "770.02", Name: "ORNEK GIDER IKI", For: "770.02", Status: AccountPending},
		},
		partyFiles: []TaskFile{
			{UUID: "f1", Sequence: 1, Name: "gelen_fatura_2026-10_1.xlsx", SHA256: hex.EncodeToString(sum[:]), Luca: map[string]string{"fis_tipi": "mahsup"}, Status: "pending"},
		},
		files: map[string][]byte{"/v1/tenant/agent-tasks/task-bulk/files/f1/content": invoices},
	}
	r, _ := newTestRunner(t, h, api, events)
	autoUser(ctx, t, h, events, nil)
	r.RunOnce(ctx)

	api.mu.Lock()
	claims, steps := api.claims, api.partySteps
	api.mu.Unlock()
	if len(claims) == 0 || claims[0]["plan_step"] != true || claims[0]["cari_step"] != true {
		t.Fatalf("görev alınırken plan_step bildirilmeli: %+v", claims)
	}
	if len(steps) != 2 {
		t.Fatalf("adım iki kez bildirilmeli (plan, sonuç): %d", len(steps))
	}
	first, last := steps[0], steps[1]
	if !first.PlanOnly || first.Plan == nil || len(first.Plan.Accounts) != 11 || first.Plan.Incomplete() != "" || len(first.Counterparties) != 0 {
		t.Fatalf("ilk bildirim yalnız plan olmalı: %+v", first)
	}
	if last.PlanOnly || last.Plan == nil {
		t.Fatalf("son bildirim yeniden okunan planı taşımalı: %+v", last)
	}
	got := map[string]AccountResult{}
	for _, a := range last.Accounts {
		got[a.Code] = a
	}
	if got["191.01"].Status != AccountOpened || got["340.01"].Status != AccountOpened {
		t.Fatalf("açılan hesaplar = %+v", last.Accounts)
	}
	if a := got["770.02"]; a.Status != AccountFailed || !strings.Contains(a.Message, "770.02") {
		t.Fatalf("açılmayan hesap = %+v", a)
	}
	if !last.Plan.leaf("191.01") || !last.Plan.leaf("340.01") || last.Plan.has("770.02") {
		t.Fatalf("yeniden okunan plan = %+v", last.Plan.Accounts)
	}
	if len(last.Counterparties) != 1 || last.Counterparties[0].Status != PartyCreated || last.Counterparties[0].AccountCode != "320.01.E11" {
		t.Fatalf("cari = %+v", last.Counterparties)
	}
	fl.mu.Lock()
	planCSV, up := fl.planCSV, fl.uploads
	fl.mu.Unlock()
	for _, want := range []string{"320.01.E11;Ornek Yeni Tedarikci;2222222222", "191.01;INDIRILECEK KDV;;", "340.01;ALINAN SIPARIS AVANSLARI;;", "770.02;ORNEK GIDER IKI;;"} {
		if !strings.Contains(planCSV, want) {
			t.Fatalf("hesap planı dosyasında %q yok: %q", want, planCSV)
		}
	}
	if strings.Count(planCSV, "\n") != 5 {
		t.Fatalf("dosyada başlık ve dört satır olmalı: %q", planCSV)
	}
	if len(up) != 1 || up[0].Name != "gelen_fatura_2026-10_1.xlsx" {
		t.Fatalf("yüklenen dosyalar = %+v", up)
	}
	var res TaskResult
	lastBody(t, api, "/task-bulk/result", &res)
	if res.Outcome != OutcomeDone {
		t.Fatalf("görev sonucu = %+v", res)
	}
}

// #1110 görevin kendisinde: cari listesi hesap planından kısa (320.01.E11
// planda var, cari listesinde yok). Yeni cariye E11 verilirse Luca'daki
// hesabın üstüne yazılır; yardımcı planı da okuyup E12'yi seçer.
func TestBulkExportNewPartySkipsChartOnlyCode(t *testing.T) {
	fl := newFakeLuca(t)
	fl.current = "1234567890"
	fl.chart = append(sampleChart(), PlanAccount{Code: "320.01.E11", Name: "Ornek Plandaki Satici", Leaf: true})
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	h.CurrentMap().Plan = testPlanMap("1", "3", "6", "7")
	ctx := testCtx(t)
	invoices := []byte("gelen-fatura-dosyasi")
	sum := sha256.Sum256(invoices)
	api := &fakeAPI{
		tasks: []Task{{
			UUID: "task-bulk", Kind: KindBulkExport, Status: StatusQueued, Approved: true, AccountStepPending: true,
			Taxpayer: Taxpayer{Title: "Zeytin Gıda Ltd. Şti.", TaxID: "1234567890"},
			Counterparties: []TaskCounterparty{
				{TaxID: "2222222222", Title: "Ornek Yeni Tedarikci", MainCode: "320", Status: "pending"},
			},
		}},
		askAccounts: []TaskAccount{{Code: "191.01", Name: "INDIRILECEK KDV", For: "191", Status: AccountPending}},
		partyFiles: []TaskFile{
			{UUID: "f1", Sequence: 1, Name: "gelen_fatura_2026-10_1.xlsx", SHA256: hex.EncodeToString(sum[:]), Luca: map[string]string{"fis_tipi": "mahsup"}, Status: "pending"},
		},
		files: map[string][]byte{"/v1/tenant/agent-tasks/task-bulk/files/f1/content": invoices},
	}
	r, _ := newTestRunner(t, h, api, events)
	autoUser(ctx, t, h, events, nil)
	r.RunOnce(ctx)

	api.mu.Lock()
	steps := api.partySteps
	api.mu.Unlock()
	if len(steps) == 0 {
		t.Fatal("cari adımı bildirilmedi")
	}
	last := steps[len(steps)-1]
	if len(last.Counterparties) != 1 || last.Counterparties[0].AccountCode != "320.01.E12" {
		t.Fatalf("yeni cari planda olan koda verilmemeli (beklenen 320.01.E12): %+v", last.Counterparties)
	}
	fl.mu.Lock()
	planCSV := fl.planCSV
	fl.mu.Unlock()
	if strings.Contains(planCSV, "320.01.E11;") || !strings.Contains(planCSV, "320.01.E12;Ornek Yeni Tedarikci;2222222222") {
		t.Fatalf("hesap planı dosyası: %q", planCSV)
	}
}

// Cari listesinde görünmeyen ama hesap planında olan kod yeni cariye
// verilmez; VKN eşleşmesi yalnız cari listesinden gelir.
func TestWithPlanCodesKeepsNewPartyOffExistingCode(t *testing.T) {
	accounts := []Account{{Code: "120.01.001", Name: "Ornek Alici", VKN: "1111111111"}}
	plan := PlanRead{Accounts: []PlanAccount{{Code: "120"}, {Code: "120.01"}, {Code: "120.01.001", Leaf: true}, {Code: "120.01.002", Leaf: true}}}
	items := []PartyItem{{VKN: "2222222222", Name: "Ornek Yeni", Parent: "120"}, {VKN: "1111111111", Name: "Ornek Alici", Parent: "120"}}
	_, create, _ := PlanParties(items, accounts, nil)
	if len(create) != 1 || create[0].Code != "120.01.002" {
		t.Fatalf("plansız beklenen 120.01.002: %+v", create)
	}
	found, create, failed := PlanParties(items, withPlanCodes(accounts, plan), nil)
	if len(failed) != 0 || len(found) != 1 || found[0].Code != "120.01.001" {
		t.Fatalf("bulunan = %+v, hata = %+v", found, failed)
	}
	if len(create) != 1 || create[0].Code != "120.01.003" {
		t.Fatalf("var olan koda yazılmamalı: %+v", create)
	}
	if got := withPlanCodes(accounts, PlanRead{}); len(got) != 1 {
		t.Fatalf("plan yoksa liste değişmez: %+v", got)
	}
}
