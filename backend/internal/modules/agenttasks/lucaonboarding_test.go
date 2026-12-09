package agenttasks

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
)

// Uydurma veri: VKN'ler yalnız sağlama hanesi tutan örnek sayılar.

// Seçeneğin yazısındaki VKN/TCKN yalnız sağlama hanesi tutarsa ve aynı adda
// iki farklı sayı görünmüyorsa saklanır.
func TestLucaCompanyTaxIDs(t *testing.T) {
	companies := []LucaCompanyEntry{
		{Name: "Örnek Ticaret Ltd. Şti. 9000000017", TaxID: "9000000017"},
		{Name: "Deneme Gıda A.Ş.", TaxID: "9000000041"}, // sağlama tutmuyor
		{Name: "Örnek Danışmanlık", TaxID: "10000000146"},
		{Name: "İkili Firma", TaxID: "9000000025"},
		{Name: "İkili Firma", TaxID: "9000000033"},
		{Name: "Listede Olmayan", TaxID: "9000000058"},
		{Name: "Boş Numara", TaxID: ""},
	}
	names := cleanLucaCompanies([]string{"Örnek Ticaret Ltd. Şti. 9000000017", "Deneme Gıda A.Ş.", "Örnek Danışmanlık", "İkili Firma", "Boş Numara"})
	got := lucaCompanyTaxIDs(companies, names)
	want := map[string]string{"Örnek Ticaret Ltd. Şti.": "9000000017", "Örnek Danışmanlık": "10000000146"}
	if len(got) != len(want) {
		t.Fatalf("tax ids = %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("tax ids = %v, want %v", got, want)
		}
	}
}

func onboardingRow(title, taxID, label, taskStatus string, classes, incomplete int64) db.ListLucaOnboardingEngagementsRow {
	return db.ListLucaOnboardingEngagementsRow{
		EngagementUuid: uuid.New(), TaxpayerTitle: title, TaxpayerTaxID: taxID, LucaCompanyLabel: label,
		TaskStatus: taskStatus, ChartClasses: classes, ChartIncomplete: incomplete,
	}
}

func TestChartState(t *testing.T) {
	cases := []struct {
		row  db.ListLucaOnboardingEngagementsRow
		want string
	}{
		{onboardingRow("A", "", "A", "", 0, 0), ChartNotRead},
		{onboardingRow("A", "", "A", StatusQueued, 9, 0), ChartQueued},
		{onboardingRow("A", "", "A", StatusRunning, 0, 0), ChartRunning},
		{onboardingRow("A", "", "A", StatusClaimed, 0, 0), ChartRunning},
		{onboardingRow("A", "", "A", StatusFailed, 9, 0), ChartFailed},
		{onboardingRow("A", "", "A", StatusDone, 9, 0), ChartDone},
		{onboardingRow("A", "", "A", StatusDone, 9, 2), ChartIncomplete},
		{onboardingRow("A", "", "A", StatusCancelled, 0, 0), ChartNotRead},
	}
	for i, c := range cases {
		if got := chartState(c.row); got != c.want {
			t.Errorf("case %d: state = %s, want %s", i, got, c.want)
		}
	}
}

// Luca'da olup bağlı olmayan firmalar: aynı VKN'li ofis mükellefi varsa
// "bağla", geçerli VKN'li ama ofiste yoksa "ekle", VKN yoksa "elle".
func TestOnboardingFirms(t *testing.T) {
	unlinked := onboardingRow("Örnek Ticaret Ltd. Şti.", "9000000017", "", "", 0, 0)
	names := []string{"Bağlı Firma", "Başka Adla Bağlı", "Elle Girilecek", "Örnek Danışmanlık", "Örnek Ticaret Ltd. Şti."}
	ids := map[string]string{
		"Örnek Ticaret Ltd. Şti.": "9000000017", "Örnek Danışmanlık": "10000000146", "Başka Adla Bağlı": "9000000025",
	}
	linked := map[string]bool{companyKey("BAĞLI FİRMA"): true}
	got := onboardingFirms(names, ids, linked,
		map[string]db.ListLucaOnboardingEngagementsRow{"9000000017": unlinked}, map[string]bool{"9000000025": true})
	if len(got) != 3 {
		t.Fatalf("firms = %+v", got)
	}
	if got[0].Status != FirmLink || got[0].Label != "Örnek Ticaret Ltd. Şti." || got[0].EngagementUUID == nil ||
		*got[0].EngagementUUID != unlinked.EngagementUuid || *got[0].TaxpayerTitle != unlinked.TaxpayerTitle {
		t.Fatalf("link = %+v", got[0])
	}
	if got[1].Status != FirmAdd || got[1].TaxID == nil || *got[1].TaxID != "10000000146" {
		t.Fatalf("add = %+v", got[1])
	}
	if got[2].Status != FirmManual || got[2].TaxID != nil || got[2].Label != "Elle Girilecek" {
		t.Fatalf("manual = %+v", got[2])
	}
}

// Sıraya yalnız Luca firması bağlı, açık okuması olmayan ve (yenile
// denmedikçe) tam okunmamış mükellefler girer.
func TestChartReadTargets(t *testing.T) {
	notLinked := onboardingRow("Bağsız", "9000000009", "", "", 0, 0)
	fresh := onboardingRow("Yeni", "9000000017", "Yeni", "", 0, 0)
	queued := onboardingRow("Sırada", "9000000025", "Sırada", StatusQueued, 0, 0)
	done := onboardingRow("Okundu", "9000000033", "Okundu", StatusDone, 9, 0)
	half := onboardingRow("Yarım", "9000000040", "Yarım", StatusDone, 9, 1)
	failed := onboardingRow("Hatalı", "9000000058", "Hatalı", StatusFailed, 0, 0)
	rows := []db.ListLucaOnboardingEngagementsRow{notLinked, fresh, queued, done, half, failed}

	pick, skipped, err := chartReadTargets(rows, nil, false)
	if err != nil || len(pick) != 3 || skipped != 2 {
		t.Fatalf("pick = %d skipped = %d err = %v", len(pick), skipped, err)
	}
	if pick[0].TaxpayerTitle != "Yeni" || pick[1].TaxpayerTitle != "Yarım" || pick[2].TaxpayerTitle != "Hatalı" {
		t.Fatalf("order = %v %v %v", pick[0].TaxpayerTitle, pick[1].TaxpayerTitle, pick[2].TaxpayerTitle)
	}
	pick, skipped, err = chartReadTargets(rows, nil, true)
	if err != nil || len(pick) != 4 || skipped != 1 {
		t.Fatalf("refresh pick = %d skipped = %d err = %v", len(pick), skipped, err)
	}
	pick, _, err = chartReadTargets(rows, []uuid.UUID{done.EngagementUuid}, true)
	if err != nil || len(pick) != 1 || pick[0].EngagementUuid != done.EngagementUuid {
		t.Fatalf("one = %+v %v", pick, err)
	}
	if _, _, err := chartReadTargets(rows, []uuid.UUID{notLinked.EngagementUuid}, false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("not linked = %v", err)
	}
}

// Okuma ancak bütün sınıflar tam okunduysa plana yazılır.
func TestSeedRows(t *testing.T) {
	p := PlanReport{
		Classes: []PlanClass{{Class: "1", Complete: true}, {Class: "6", Complete: true}},
		Accounts: []ae.ChartAccount{
			{Code: "600.01", Name: "Yurt İçi Satışlar", Leaf: true},
			{Code: "100", Name: "Kasa", Leaf: false},
			{Code: "100.01", Name: "TL Kasa", Leaf: true},
			{Code: "600", Name: "Yurt İçi Satışlar", Leaf: false},
		},
	}
	rows, ok := seedRows(p)
	if !ok || len(rows) != 4 || rows[0].Code != "100" || rows[1].Code != "100.01" || rows[1].Level != 2 ||
		rows[1].MainCode != "100" || !rows[1].IsLeaf || rows[0].Level != 1 || rows[0].IsLeaf {
		t.Fatalf("rows = %+v ok = %v", rows, ok)
	}
	p.Classes[1].Complete = false
	if _, ok := seedRows(p); ok {
		t.Fatal("a half read became the plan")
	}
	// Sınıf tam dense de hiç hesabı yoksa okunmamış sayılır.
	p.Classes = []PlanClass{{Class: "1", Complete: true}, {Class: "2", Complete: true}}
	p.Accounts = p.Accounts[1:3]
	if _, ok := seedRows(p); ok {
		t.Fatal("an empty class counted as read")
	}
}

func TestChartProgress(t *testing.T) {
	p := chartProgress([]LucaOnboardingTaxpayer{
		{State: ChartDone}, {State: ChartDone}, {State: ChartQueued}, {State: ChartRunning},
		{State: ChartFailed}, {State: ChartIncomplete}, {State: ChartNotRead},
	})
	if p.Total != 7 || p.Done != 2 || p.Queued != 1 || p.Running != 1 || p.Failed != 1 || p.Incomplete != 1 || p.NotRead != 1 {
		t.Fatalf("progress = %+v", p)
	}
}
