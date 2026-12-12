package ledgers

import (
	"archive/zip"
	"bytes"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ledgers/parse"
)

const fixtureVKN = "1288331521"

func zipOf(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, b := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(b); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestYearPeriods(t *testing.T) {
	if got := YearPeriods(PeriodMonthly, 2026); len(got) != 12 || got[0] != "2026-01" || got[11] != "2026-12" {
		t.Fatalf("monthly: %v", got)
	}
	if got := YearPeriods(PeriodQuarterly, 2026); len(got) != 4 || got[0] != "2026-03" || got[3] != "2026-12" {
		t.Fatalf("quarterly: %v", got)
	}
}

// Status per period (#1167): complete needs yevmiye + both berats; the
// kebir itself is not required; the deadline decides between "waiting" and
// "overdue"; an office override wins over the rule.
func TestBuildEDefterPeriods(t *testing.T) {
	files := []EDefterFile{
		// January: complete without the kebir file.
		{Kind: parse.KindYevmiye, Period: "2026-01"},
		{Kind: parse.KindBerat, Period: "2026-01", BeratOf: parse.BeratOfYevmiye},
		{Kind: parse.KindBerat, Period: "2026-01", BeratOf: parse.BeratOfKebir},
		// February: yevmiye and kebir, no berat (deadline 14 June: passed).
		{Kind: parse.KindYevmiye, Period: "2026-02"},
		{Kind: parse.KindKebir, Period: "2026-02"},
		// June: yevmiye and a berat of unknown book (counts as yevmiye's).
		{Kind: parse.KindYevmiye, Period: "2026-06"},
		{Kind: parse.KindBerat, Period: "2026-06"},
	}
	rule := DueRule{Legal: true, Overrides: map[string]time.Time{"2026-03": time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)}}
	today := time.Date(2026, 8, 20, 0, 0, 0, 0, time.UTC)
	got := BuildEDefterPeriods(PeriodMonthly, YearPeriods(PeriodMonthly, 2026), files, rule, "2026-07", "2026-01", today)
	by := map[string]EDefterPeriod{}
	for _, p := range got {
		by[p.Period] = p
	}
	check := func(period, status, due string) {
		t.Helper()
		p := by[period]
		if p.Status != status || (due != "" && p.DueDate != due) {
			t.Errorf("%s: %s due %s, want %s due %s", period, p.Status, p.DueDate, status, due)
		}
	}
	check("2026-01", EDefterComplete, "2026-05-14")
	check("2026-02", EDefterOverdue, "2026-06-15") // 14 Haziran Pazar
	check("2026-03", EDefterMissing, "2026-09-30") // ofisin günü
	check("2026-04", EDefterOverdue, "")
	check("2026-06", EDefterBeratWaiting, "")
	check("2026-07", EDefterMissing, "")
	check("2026-08", EDefterOpen, "")
	if !by["2026-03"].DueOverridden || by["2026-04"].DueOverridden {
		t.Error("override flag")
	}
	if p := by["2026-06"]; !p.YevmiyeBerat || p.KebirBerat {
		t.Errorf("unknown berat: %+v", p)
	}
	if !by["2026-02"].Incomplete() || by["2026-01"].Incomplete() || by["2026-08"].Incomplete() {
		t.Error("Incomplete")
	}
	if m := by["2026-02"].MissingParts(); len(m) != 2 || m[0] != "yevmiye_berat" {
		t.Errorf("missing parts: %v", m)
	}
	// Before the engagement start, without files: not expected.
	got = BuildEDefterPeriods(PeriodMonthly, []string{"2026-01", "2026-05"}, nil, DueRule{}, "2026-07", "2026-05", today)
	if got[0].Status != EDefterNotExpected || got[1].Status != EDefterMissing {
		t.Errorf("start: %+v", got)
	}
	// Quarterly: the files of the months fall in their quarter.
	got = BuildEDefterPeriods(PeriodQuarterly, YearPeriods(PeriodQuarterly, 2026), files, DueRule{}, "2026-06", "", today)
	if !got[0].Yevmiye || !got[0].KebirBerat || got[0].Status != EDefterComplete || got[2].Status != EDefterOpen {
		t.Errorf("quarterly: %+v", got)
	}
}

func TestClassify(t *testing.T) {
	yev := []byte(`<?xml version="1.0"?><edefter:defter xmlns:edefter="http://www.edefter.gov.tr" xmlns:gl-cor="c" xmlns:gl-bus="b"><gl-cor:documentInfo><gl-cor:entriesType>journal</gl-cor:entriesType><gl-cor:periodCoveredStart>2026-02-01</gl-cor:periodCoveredStart></gl-cor:documentInfo><gl-cor:entityInformation><gl-bus:organizationIdentifier>` + fixtureVKN + `</gl-bus:organizationIdentifier></gl-cor:entityInformation></edefter:defter>`)
	m, reason := Classify(NamedFile{Name: "a.xml", Data: yev}, fixtureVKN, "", "2026-11")
	if reason != "" || m.Kind != parse.KindYevmiye || m.Period != "2026-02" {
		t.Fatalf("yevmiye: %+v %s", m, reason)
	}
	if _, reason := Classify(NamedFile{Name: "a.xml", Data: yev}, "1000000001", "", "2026-11"); reason != ReasonVKNMismatch {
		t.Fatalf("other taxpayer: %s", reason)
	}
	if _, reason := Classify(NamedFile{Name: "a.xml", Data: yev}, fixtureVKN, "", "2026-01"); reason != ReasonFuture {
		t.Fatalf("future: %s", reason)
	}
	pdf := []byte("%PDF-1.4\n")
	if _, reason := Classify(NamedFile{Name: "rapor.pdf", Data: pdf}, fixtureVKN, "", "2026-11"); reason != ReasonNoPeriod {
		t.Fatalf("pdf without period: %s", reason)
	}
	if m, reason := Classify(NamedFile{Name: "rapor.pdf", Data: pdf}, fixtureVKN, "2026-03", "2026-11"); reason != "" || m.Period != "2026-03" || m.Kind != parse.KindOther {
		t.Fatalf("pdf with period: %+v %s", m, reason)
	}
	if _, reason := Classify(NamedFile{Name: "x.xml", Data: []byte(`<?xml version="1.0"?><a/>`)}, fixtureVKN, "", "2026-11"); reason != ReasonNotEDefter {
		t.Fatalf("not e-defter: %s", reason)
	}
}

func TestExpand(t *testing.T) {
	inner := zipOf(t, map[string][]byte{"b.xml": []byte(`<?xml version="1.0"?><x/>`)})
	outer := zipOf(t, map[string][]byte{
		"a.xml":          []byte(`<?xml version="1.0"?><x/>`),
		"berat.pdf":      []byte("%PDF-1.4\n"),
		"paket.zip":      inner,
		"notlar.txt":     []byte("not"),
		"__MACOSX/a.xml": []byte("x"),
	})
	files, bad := expand([]NamedFile{{Name: "export.zip", Data: outer}, {Name: "c.xml", Data: []byte(`<?xml version="1.0"?><y/>`)}})
	if len(files) != 4 {
		t.Fatalf("files = %d", len(files))
	}
	if len(bad) != 1 || bad[0].FileName != "notlar.txt" || bad[0].Reason != ReasonUnsupported {
		t.Fatalf("bad = %+v", bad)
	}
	_, bad = expand([]NamedFile{{Name: "x.zip", Data: []byte("PK\x03\x04junk")}})
	if len(bad) != 1 || bad[0].Reason != ReasonBadZip {
		t.Fatalf("bad zip = %+v", bad)
	}
}

func TestArchiveName(t *testing.T) {
	if got := archiveName("2026-01", parse.KindBerat, "b.xml"); got != "2026-01/berat/b.xml" {
		t.Fatal(got)
	}
	if got := archiveName("2026-01", parse.KindOther, "r.pdf"); got != "2026-01/diger/r.pdf" {
		t.Fatal(got)
	}
}
