package payroll

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/secrets"
)

// Sahte TCKN'ler (sağlama basamakları geçerli, gerçek kişi değil).
const (
	fakeTCKN  = "11111111110"
	fakeTCKN2 = "10000000146"
)

func month(t *testing.T, p string) time.Time {
	t.Helper()
	m, err := time.Parse("2006-01", p)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func day(t *testing.T, d string) *time.Time {
	t.Helper()
	v, err := time.Parse(time.DateOnly, d)
	if err != nil {
		t.Fatal(err)
	}
	return &v
}

func codes(l ServiceLine) map[string]string {
	out := map[string]string{}
	for _, is := range l.Issues {
		out[is.Code] = is.Severity
	}
	return out
}

func i32(v int32) *int32 { return &v }

func TestServiceLineDefaults(t *testing.T) {
	id := uuid.New()
	l := BuildServiceLine(month(t, "2026-10"), serviceSource{
		Row: 1, EmployeeUUID: &id, Name: "Ayşe Yılmaz", Masked: MaskNationalID(fakeTCKN), NationalIDStored: true,
		DaysWorked: i32(30), SGKBase: decimal.RequireFromString("30000"),
	})
	if l.DocumentType != "01" || l.IncentiveLaw != "00000" {
		t.Fatalf("defaults: belge %q kanun %q", l.DocumentType, l.IncentiveLaw)
	}
	if l.PremiumDays != 30 || l.ExpectedDays != 30 || l.MissingDays != 0 || l.MissingDayReason != nil {
		t.Fatalf("days %+v", l)
	}
	if !l.PEK.Equal(decimal.RequireFromString("30000")) || !l.Earnings.Equal(l.PEK) || !l.Bonus.IsZero() {
		t.Fatalf("amounts pek %s ücret %s ikramiye %s", l.PEK, l.Earnings, l.Bonus)
	}
	c := codes(l)
	if len(c) != 1 || c[IssueSGKOccupationMissing] != SeverityWarning {
		t.Fatalf("issues %v", l.Issues)
	}
	if *l.NationalIDMasked != "111******10" {
		t.Fatalf("masked %q", *l.NationalIDMasked)
	}
	// Bordroda gün yoksa dönemdeki çalışma günü prim günüdür.
	l = BuildServiceLine(month(t, "2026-10"), serviceSource{Row: 2, NationalIDStored: true, SGKBase: decimal.NewFromInt(1)})
	if l.PremiumDays != 30 || l.MissingDays != 0 {
		t.Fatalf("no days column: %+v", l)
	}
}

func TestServiceLineMissingDayReasonRequired(t *testing.T) {
	src := serviceSource{Row: 1, NationalIDStored: true, DaysWorked: i32(25), SGKBase: decimal.NewFromInt(25000),
		Entry: ServiceEntry{OccupationCode: "2411.01"}}
	l := BuildServiceLine(month(t, "2026-10"), src)
	// Ekim 31 gün: 25 prim günü 6 eksik gündür (31 - 6 = 25).
	if l.MissingDays != 6 || codes(l)[IssueSGKMissingDayReason] != SeverityError {
		t.Fatalf("missing reason not flagged: %+v", l)
	}
	list, err := BuildServiceList("2026-10", true, []serviceSource{src})
	if err != nil || list.Ready || list.Errors != 1 {
		t.Fatalf("list ready=%v errors=%d err=%v", list.Ready, list.Errors, err)
	}
	src.Entry.MissingDayReason = "01"
	l = BuildServiceLine(month(t, "2026-10"), src)
	if len(l.Issues) != 0 || l.MissingDayReason == nil || *l.MissingDayReason != "01" {
		t.Fatalf("with reason: %+v", l)
	}
	list, _ = BuildServiceList("2026-10", true, []serviceSource{src})
	if !list.Ready || list.Totals.PremiumDays != 25 || list.Totals.Employees != 1 {
		t.Fatalf("list %+v", list)
	}
	// Eksik gün yokken seçilen neden yalnızca uyarıdır ve dosyaya gitmez.
	src.DaysWorked = i32(30)
	l = BuildServiceLine(month(t, "2026-10"), src)
	if codes(l)[IssueSGKReasonWithoutMissed] != SeverityWarning || l.MissingDayReason != nil {
		t.Fatalf("reason without missing days: %+v", l)
	}
}

func TestServiceLineEntryExitAndChecks(t *testing.T) {
	// Ekim'in 15'inde giren: 17 gün beklenir, eksik gün yok.
	l := BuildServiceLine(month(t, "2026-10"), serviceSource{NationalIDStored: true, DaysWorked: i32(17),
		SGKBase: decimal.NewFromInt(17000), Hire: day(t, "2026-10-15"), Entry: ServiceEntry{OccupationCode: "2411.01"}})
	if l.ExpectedDays != 17 || l.MissingDays != 0 || l.HireDay == nil || *l.HireDay != 15 || l.ExitDay != nil || len(l.Issues) != 0 {
		t.Fatalf("hire: %+v", l)
	}
	// Şubat'ta 10'unda çıkan: 10 gün, çıkış kodu yoksa uyarı.
	l = BuildServiceLine(month(t, "2026-02"), serviceSource{NationalIDStored: true, DaysWorked: i32(10),
		SGKBase: decimal.NewFromInt(10000), Hire: day(t, "2024-01-01"), Exit: day(t, "2026-02-10"),
		Entry: ServiceEntry{OccupationCode: "2411.01"}})
	if l.ExpectedDays != 10 || l.ExitDay == nil || *l.ExitDay != 10 || l.HireDay != nil || codes(l)[IssueSGKExitCodeMissing] != SeverityWarning {
		t.Fatalf("exit: %+v", l)
	}
	// Tam Şubat 30 gündür.
	if d := expectedDays(month(t, "2026-02"), nil, nil); d != 30 {
		t.Fatalf("february %d", d)
	}
	// TCKN yok, gün 31, ikramiye PEK'ten büyük: üçü de engelleyici.
	l = BuildServiceLine(month(t, "2026-10"), serviceSource{DaysWorked: i32(31), SGKBase: decimal.NewFromInt(100),
		Entry: ServiceEntry{Bonus: decimal.NewFromInt(200), OccupationCode: "2411.01"}})
	c := codes(l)
	for _, code := range []string{IssueSGKNationalIDMissing, IssueSGKPremiumDaysInvalid, IssueSGKBonusOverPEK} {
		if c[code] != SeverityError {
			t.Fatalf("%s not flagged: %v", code, l.Issues)
		}
	}
	// İkramiye PEK'in içinden ayrılır.
	l = BuildServiceLine(month(t, "2026-10"), serviceSource{NationalIDStored: true, DaysWorked: i32(30),
		SGKBase: decimal.NewFromInt(40000), Entry: ServiceEntry{Bonus: decimal.NewFromInt(10000)}})
	if !l.Earnings.Equal(decimal.NewFromInt(30000)) || !l.Bonus.Equal(decimal.NewFromInt(10000)) {
		t.Fatalf("bonus split: %s + %s", l.Earnings, l.Bonus)
	}
}

func TestApplyServiceEntry(t *testing.T) {
	s := func(v string) *string { return &v }
	cur := ServiceEntry{DocumentType: DefaultDocumentType, IncentiveLaw: DefaultIncentiveLaw}
	bonus := decimal.RequireFromString("1500.555")
	e, err := applyServiceEntry(cur, ServiceEntryInput{DocumentType: s("02"), MissingDayReason: s("21"),
		OccupationCode: s("2411.01"), IncentiveLaw: s("05510"), ExitCode: s("03"), Bonus: &bonus})
	if err != nil {
		t.Fatal(err)
	}
	if e.DocumentType != "02" || e.MissingDayReason != "21" || e.IncentiveLaw != "05510" || e.ExitCode != "03" ||
		e.Bonus.String() != "1500.56" {
		t.Fatalf("entry %+v", e)
	}
	// Boş metin belge türünü ve kanunu varsayılana döndürür, nedeni temizler.
	e, err = applyServiceEntry(e, ServiceEntryInput{DocumentType: s(""), IncentiveLaw: s(""), MissingDayReason: s("")})
	if err != nil || e.DocumentType != "01" || e.IncentiveLaw != "00000" || e.MissingDayReason != "" || e.ExitCode != "03" {
		t.Fatalf("clear: %+v %v", e, err)
	}
	neg := decimal.NewFromInt(-1)
	for name, in := range map[string]ServiceEntryInput{
		"unknown document type": {DocumentType: s("99")},
		"unknown reason":        {MissingDayReason: s("02")},
		"bad occupation":        {OccupationCode: s("2411")},
		"bad law":               {IncentiveLaw: s("5510")},
		"bad exit code":         {ExitCode: s("3")},
		"negative bonus":        {Bonus: &neg},
	} {
		if _, err := applyServiceEntry(cur, in); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCatalogs(t *testing.T) {
	c := SGKCatalog()
	if c.DefaultDocumentType != "01" || c.DefaultIncentiveLaw != "00000" || !inCatalog(c.DocumentTypes, "01") {
		t.Fatalf("catalog %+v", c)
	}
	seen := map[string]bool{}
	for _, list := range [][]Code{DocumentTypes, MissingDayReasons} {
		clear(seen)
		for _, x := range list {
			if len(x.Code) != 2 || x.Label == "" || seen[x.Code] {
				t.Fatalf("bad catalog entry %+v", x)
			}
			seen[x.Code] = true
		}
	}
}

func TestSplitName(t *testing.T) {
	for in, want := range map[string][2]string{
		"Ayşe Yılmaz":     {"Ayşe", "Yılmaz"},
		"Ali Rıza  Demir": {"Ali Rıza", "Demir"},
		"Tek":             {"Tek", ""},
		"  ":              {"", ""},
	} {
		if a, b := splitName(in); a != want[0] || b != want[1] {
			t.Errorf("%q: %q %q", in, a, b)
		}
	}
}

func installTestCipher(t *testing.T) {
	t.Helper()
	kr, err := secrets.ParseFieldKeyring("", "", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	secrets.InstallFieldCipher(secrets.NewFieldCipher(kr))
	t.Cleanup(func() { secrets.InstallFieldCipher(nil) })
}

// Şifreleme gidiş-dönüş: mühürlü değer TCKN'yi içermez, açılınca aynı
// TCKN döner; başka personelin özetiyle açılmaz; hata metni TCKN taşımaz.
func TestNationalIDSealRoundTrip(t *testing.T) {
	installTestCipher(t)
	s := &Service{digest: NewDigester("test-secret")}
	sealed, err := sealNationalID(fakeTCKN)
	if err != nil {
		t.Fatal(err)
	}
	if !secrets.IsSealedField(sealed) || bytes.Contains(sealed, []byte(fakeTCKN)) {
		t.Fatalf("not sealed: %s", sealed)
	}
	if !json.Valid(sealed) {
		t.Fatal("sealed value is not JSON (the column is JSONB)")
	}
	got, err := s.openNationalID(42, sealed, s.digest.Digest(42, fakeTCKN))
	if err != nil || got != fakeTCKN {
		t.Fatalf("open: %q %v", got, err)
	}
	_, err = s.openNationalID(42, sealed, s.digest.Digest(42, fakeTCKN2))
	if err == nil || strings.Contains(err.Error(), fakeTCKN) {
		t.Fatalf("digest mismatch: %v", err)
	}
	// Başka mükellefin özetiyle de açılmaz.
	if _, err := s.openNationalID(43, sealed, s.digest.Digest(42, fakeTCKN)); err == nil {
		t.Fatal("opened with another taxpayer's digest")
	}
	// Anahtar yokken mühürlü değer veri gibi dönmez.
	secrets.InstallFieldCipher(nil)
	if _, err := s.openNationalID(42, sealed, s.digest.Digest(42, fakeTCKN)); err == nil || strings.Contains(err.Error(), fakeTCKN) {
		t.Fatalf("opened without a key: %v", err)
	}
}

func TestServiceListJSONIsMasked(t *testing.T) {
	list, err := BuildServiceList("2026-10", true, []serviceSource{{
		Row: 1, Name: "Ayşe Yılmaz", Masked: MaskNationalID(fakeTCKN), NationalIDStored: true,
		DaysWorked: i32(30), SGKBase: decimal.NewFromInt(30000),
	}})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(list)
	if bytes.Contains(raw, []byte(fakeTCKN)) || !bytes.Contains(raw, []byte("111******10")) {
		t.Fatalf("json %s", raw)
	}
	if _, err := BuildServiceList("2026-13", true, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad period: %v", err)
	}
}

func TestServiceCSV(t *testing.T) {
	data, err := serviceCSV([][]string{{"1", fakeTCKN, "Ayşe", "Yılmaz"}})
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if !strings.HasPrefix(s, "\ufeffSıra;TC Kimlik No;") || !strings.Contains(s, "1;"+fakeTCKN+";Ayşe;Yılmaz") {
		t.Fatalf("csv %q", s)
	}
	if trMoney(decimal.RequireFromString("1234.5")) != "1234,50" {
		t.Fatal("money")
	}
}

// Prim günü ve eksik gün, GİB 1003A MUHSGK kılavuzu 4.2.12 örnekleriyle.
func TestServiceDaysOfficialExamples(t *testing.T) {
	cases := []struct {
		name             string
		period           string
		hire, exit       string
		premium          int32
		expected, missed int32
	}{
		// Ayın tamamı: 28, 29 ya da 31 gün çekse de 30.
		{"tam mart", "2020-03", "", "", 30, 30, 0},
		{"tam şubat 29", "2020-02", "", "", 30, 30, 0},
		{"tam şubat 28", "2026-02", "", "", 30, 30, 0},
		// Ay içinde giriş: parmak hesabı (19/03 girişi 13 gün).
		{"mart 19 giriş", "2020-03", "2020-03-19", "", 13, 13, 0},
		// Ay içinde çıkış (19/02 çıkışı 19 gün).
		{"şubat 19 çıkış", "2020-02", "2019-05-01", "2020-02-19", 19, 19, 0},
		// Aynı ay giriş ve çıkış (17-27/03: 11 gün).
		{"mart 17-27", "2020-03", "2020-03-17", "2020-03-27", 11, 11, 0},
		// 31 çeken ayın 2'sinde giriş: 30 gün, tavan 30.
		{"mart 2 giriş", "2020-03", "2020-03-02", "", 30, 30, 0},
		// Giriş/çıkış yok, ücretsiz gün: takvim gününden düşülür.
		{"şubat 10 gün izin", "2020-02", "", "", 19, 30, 10},
		{"mart 9 gün istirahat", "2020-03", "", "", 22, 30, 9},
		// Giriş + istirahat: 31 - 8 - 3 = 20.
		{"mart 9 giriş 3 gün istirahat", "2020-03", "2020-03-09", "", 20, 23, 3},
	}
	for _, c := range cases {
		var hire, exit *time.Time
		if c.hire != "" {
			hire = day(t, c.hire)
		}
		if c.exit != "" {
			exit = day(t, c.exit)
		}
		l := BuildServiceLine(month(t, c.period), serviceSource{NationalIDStored: true, DaysWorked: i32(c.premium),
			SGKBase: decimal.NewFromInt(1000), Hire: hire, Exit: exit,
			Entry: ServiceEntry{OccupationCode: "2411.01", MissingDayReason: "01", ExitCode: "03"}})
		if l.ExpectedDays != c.expected || l.MissingDays != c.missed || codes(l)[IssueSGKPremiumDaysInvalid] != "" {
			t.Errorf("%s: beklenen %d eksik %d, bulunan %d eksik %d %v", c.name, c.expected, c.missed,
				l.ExpectedDays, l.MissingDays, l.Issues)
		}
	}
	// Tam Şubat 28 gün bildirilirse eksik gün çıkmaz ama prim günü 30
	// olmalıdır: engelleyici.
	l := BuildServiceLine(month(t, "2026-02"), serviceSource{NationalIDStored: true, DaysWorked: i32(28),
		SGKBase: decimal.NewFromInt(1000), Entry: ServiceEntry{OccupationCode: "2411.01"}})
	if l.MissingDays != 0 || codes(l)[IssueSGKPremiumDaysInvalid] != SeverityError {
		t.Fatalf("şubat 28: %+v", l)
	}
}
