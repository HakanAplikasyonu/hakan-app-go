package parse

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"path"
	"regexp"
	"strings"
)

// Berat parts (ledger_files.berat_of): the berat of the yevmiye or of the
// kebir. Since January 2025 only the kebir's berat is uploaded to GİB, not
// the kebir itself.
const (
	BeratOfYevmiye = "yevmiye"
	BeratOfKebir   = "kebir"
)

// EDefterMeta is what an e-defter file says about itself (#1167): its
// kind, the taxpayer (VKN / TCKN) and the period, and for a berat which
// book it certifies, its id and signing day. Everything is best effort;
// empty fields were not found.
type EDefterMeta struct {
	Kind    string `json:"kind"`
	BeratOf string `json:"berat_of,omitempty"`
	TaxID   string `json:"tax_id,omitempty"`
	// Period: YYYY-MM of the first month covered.
	Period string `json:"period,omitempty"`
	// PeriodEnd: YYYY-MM of the last month covered (a quarter: 3 months).
	PeriodEnd string `json:"period_end,omitempty"`
	BeratID   string `json:"berat_id,omitempty"`
	// BeratDate: YYYY-MM-DD the berat was signed (GİB's signature time).
	BeratDate string `json:"berat_date,omitempty"`
}

// GİB names: [GIB-]VKN-YYYYMM-(Y|K|YB|KB|DR)-NNNNNN.xml. "GIB-" marks the
// berat GİB signed and sent back.
var gibName = regexp.MustCompile(`(?i)(?:^|[^0-9])([0-9]{10,11})-([0-9]{4})(0[1-9]|1[0-2])-(YB|KB|Y|K|DR)-[0-9]+`)

var taxIDRe = regexp.MustCompile(`^[0-9]{10,11}$`)

// metaFromName reads the GİB file name.
func metaFromName(name string) EDefterMeta {
	base := path.Base(strings.ReplaceAll(name, `\`, "/"))
	m := gibName.FindStringSubmatch(base)
	if m == nil {
		return EDefterMeta{}
	}
	out := EDefterMeta{TaxID: m[1], Period: m[2] + "-" + m[3]}
	out.PeriodEnd = out.Period
	switch strings.ToUpper(m[4]) {
	case "Y":
		out.Kind = KindYevmiye
	case "K":
		out.Kind = KindKebir
	case "YB":
		out.Kind, out.BeratOf = KindBerat, BeratOfYevmiye
	case "KB":
		out.Kind, out.BeratOf = KindBerat, BeratOfKebir
	default:
		out.Kind = KindOther // defter raporu
	}
	return out
}

// month: "2026-01-01" / "2026-01-01T00:00:00" → "2026-01".
func month(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 7 && v[4] == '-' && isDigit(v[0]) && isDigit(v[5]) && isDigit(v[6]) {
		return v[:7]
	}
	return ""
}

// ReadEDefterMeta reads the header of an e-defter XML (yevmiye, kebir or
// berat; XBRL-GL), falling back to the GİB file name for what the content
// does not say. The XML is streamed and only the header is read for a
// book (the entries are skipped); a berat (small) is read to its signature.
// Content wins over the name, except the berat part when the content has
// no entriesType.
func ReadEDefterMeta(name string, data []byte) EDefterMeta {
	byName := metaFromName(name)
	out := EDefterMeta{}
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	dec.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	var (
		text        strings.Builder
		berat       bool
		entriesType string
		inEntity    bool
		elements    int
	)
loop:
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) || err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			elements++
			text.Reset()
			local := strings.ToLower(t.Name.Local)
			switch {
			case local == "berat" || strings.Contains(strings.ToLower(t.Name.Space), "berat"):
				berat = true
			case local == "entityinformation":
				inEntity = true
			case local == "entryheader" && !berat:
				// A book's entries start: the header is read.
				break loop
			}
			if elements > 200_000 {
				break loop
			}
		case xml.CharData:
			if text.Len() < 512 {
				text.Write(t)
			}
		case xml.EndElement:
			v := strings.TrimSpace(text.String())
			text.Reset()
			switch strings.ToLower(t.Name.Local) {
			case "periodcoveredstart":
				if out.Period == "" {
					out.Period = month(v)
				}
			case "periodcoveredend":
				if out.PeriodEnd == "" {
					out.PeriodEnd = month(v)
				}
			case "organizationidentifier":
				if inEntity && out.TaxID == "" && taxIDRe.MatchString(v) {
					out.TaxID = v
				}
			case "entityinformation":
				inEntity = false
			case "entriestype":
				if entriesType == "" {
					entriesType = strings.ToLower(v)
				}
			case "uniqueid":
				if out.BeratID == "" && v != "" {
					out.BeratID = clip(v)
				}
			case "signingtime":
				if out.BeratDate == "" && len(v) >= 10 {
					out.BeratDate = v[:10]
				}
			}
		}
	}
	switch {
	case berat || byName.Kind == KindBerat:
		out.Kind = KindBerat
		switch {
		case entriesType == "journal":
			out.BeratOf = BeratOfYevmiye
		case entriesType == "ledger":
			out.BeratOf = BeratOfKebir
		default:
			out.BeratOf = byName.BeratOf
		}
	case entriesType == "journal":
		out.Kind = KindYevmiye
	case entriesType == "ledger":
		out.Kind = KindKebir
	case byName.Kind != "":
		out.Kind = byName.Kind
	default:
		out.Kind = xmlKind(name, data)
	}
	if out.Kind != KindBerat {
		out.BeratID, out.BeratDate = "", ""
	}
	if out.Period == "" {
		out.Period = byName.Period
	}
	if out.PeriodEnd == "" {
		out.PeriodEnd = out.Period
	}
	if out.TaxID == "" {
		out.TaxID = byName.TaxID
	}
	return out
}

// MetaFromName is ReadEDefterMeta for a file that is not XML (a PDF print
// of a berat or a report): only the GİB file name tells.
func MetaFromName(name string) EDefterMeta {
	m := metaFromName(name)
	if m.Kind != "" {
		m.Kind = KindOther
	}
	return m
}
