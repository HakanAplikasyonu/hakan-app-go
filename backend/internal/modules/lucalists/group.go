package lucalists

import (
	"crypto/sha1" //nolint:gosec // a stable short id, not a security hash
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/periodq"
)

// Aylık toplu fiş (#1167, luca_invoice_line_mode = monthly): the month's
// invoices of a list go to Luca as one fiş per group instead of one fiş per
// invoice. The group is the invoice's direction + kind (normal, istisna,
// iade, ihracat, tevkifatlı …) + currency (invoiceposting.GroupOf), so
// purchases and sales, TL and EUR, exempt and normal invoices never share a
// fiş. Each grouped fiş:
//
//   - is dated the last day of the month (Fiş Tarihi and Evrak Tarihi);
//   - adds the invoices' lines up per account (and per KDV rate), on each
//     side; the cari lines stay one per counterparty account;
//   - says in its description how many invoices it carries and their number
//     range: "Kasım 2026 Giden istisna e-faturalar (EUR): 12 fatura,
//     ABC2026000000001 – ABC2026000000012";
//   - takes the first invoice number as its Evrak No.
//
// Every invoice is checked on its own first (balance, Luca's chart, the
// plan gate): an invoice with a refused account is left out and reported
// alone, the rest of its group still goes. Every invoice of a group is
// recorded on its own for the double export guard (Doc.Members), so a
// second transfer sends only the invoices that did not go yet, as a new
// grouped fiş.

// groupKeyPrefix marks a grouped fiş's key (the entry ID of the file).
const groupKeyPrefix = "group:"

// groupNamespace makes a grouped fiş's UUID stable for its period and group.
var groupNamespace = uuid.MustParse("5b0f5f3e-7f53-4c55-9a43-2b1d6f4e1167")

// trMonths are the month names of the grouped fiş's description.
var trMonths = [...]string{"Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran", "Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık"}

// MonthEnd is the last day of a YYYY-MM period (zero time when invalid).
func MonthEnd(period string) time.Time {
	if !periodq.Valid(period) {
		return time.Time{}
	}
	t, err := time.Parse("2006-01", period)
	if err != nil {
		return time.Time{}
	}
	return t.AddDate(0, 1, -1)
}

// monthName: "Kasım 2026".
func monthName(t time.Time) string {
	return trMonths[t.Month()-1] + " " + fmt.Sprint(t.Year())
}

// GroupDocs turns the period's invoice documents into one document per
// group (see the package note). A document without a group (not an
// invoice) stays as it is. Groups come in the order of their key, which
// keeps purchases and sales, kinds and currencies apart and the file
// stable.
func GroupDocs(period string, docs []Doc) []Doc {
	end := MonthEnd(period)
	byKey := map[string][]Doc{}
	var keys []string
	var out []Doc
	for _, d := range docs {
		k := d.Group.Key
		if k == "" || end.IsZero() {
			out = append(out, d)
			continue
		}
		if _, ok := byKey[k]; !ok {
			keys = append(keys, k)
		}
		byKey[k] = append(byKey[k], d)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out = append(out, groupDoc(period, end, byKey[k]))
	}
	return out
}

// WithEntryAccounts gives the documents the accounts of their vouchers
// (kept and entries aligned, as Entries returns them): Luca's chart may
// have moved a line to another account (a bare 191 to 191.01). Lines
// Entries dropped (zero) are dropped here too.
func WithEntryAccounts(kept []Doc, entries []ae.Entry) []Doc {
	out := make([]Doc, len(kept))
	for i, d := range kept {
		var lines []Line
		for _, l := range d.Lines {
			l.Debit, l.Credit = l.Debit.Round(2), l.Credit.Round(2)
			if l.Debit.IsZero() && l.Credit.IsZero() {
				continue
			}
			if i < len(entries) && len(lines) < len(entries[i].Lines) {
				l.Account = entries[i].Lines[len(lines)].Account
			}
			lines = append(lines, l)
		}
		d.Lines = lines
		out[i] = d
	}
	return out
}

// GroupKey is a grouped fiş's key (its entry ID in the file):
// "group:<period>:<group key>:<hash>", the hash the first 8 hex digits of
// the SHA-1 of its members' sorted document keys. The same invoices give
// the same key; a later transfer of the same month and group (invoices
// that came after the first one) gets another key, so the two fişler never
// share an entry ID, a file entry or a UUID.
func GroupKey(period, group string, members []Doc) string {
	keys := make([]string, 0, len(members))
	for _, m := range members {
		keys = append(keys, m.Key)
	}
	sort.Strings(keys)
	sum := sha1.Sum([]byte(strings.Join(keys, "\n")))
	return groupKeyPrefix + period + ":" + group + ":" + hex.EncodeToString(sum[:])[:8]
}

// lineKey adds lines up: the same account, side, KDV rate and check.
type lineKey struct {
	account string
	debit   bool
	rate    string
	check   string
}

// groupDoc is the grouped fiş of one group's documents.
func groupDoc(period string, end time.Time, members []Doc) Doc {
	ms := append([]Doc(nil), members...)
	sort.SliceStable(ms, func(i, j int) bool {
		if ms[i].No != ms[j].No {
			return ms[i].No < ms[j].No
		}
		return ms[i].Key < ms[j].Key
	})
	g := ms[0].Group
	key := GroupKey(period, g.Key, ms)
	d := Doc{
		Key: key, UUID: uuid.NewSHA1(groupNamespace, []byte(key)), No: ms[0].No,
		Date: end, DocDate: end, DocumentType: ms[0].DocumentType,
		SourceKind: ms[0].SourceKind, Group: g, Members: ms,
	}
	first, last := ms[0].No, ms[len(ms)-1].No
	d.Description = fmt.Sprintf("%s %s: %d fatura", monthName(end), g.Label, len(ms))
	switch {
	case first == "" && last == "":
	case first == last:
		d.Description += ", " + first
	default:
		d.Description += ", " + first + " – " + last
	}
	d.Lines = groupLines(g.Label, ms)
	return d
}

// groupLines adds the members' lines up per account (and KDV rate) on each
// side: debit lines first, then credit lines, each in the order the
// account first appears. A line keeps its description when every invoice
// wrote the same one (a KDV rate, a counterparty); otherwise it is the
// group's label, with the KDV rate for a base line.
func groupLines(label string, members []Doc) []Line {
	sums := map[lineKey]*Line{}
	descs := map[lineKey]map[string]bool{}
	parties := map[lineKey]map[string]bool{}
	var order []lineKey
	for _, m := range members {
		for _, l := range m.Lines {
			for _, debit := range []bool{true, false} {
				amt := l.Credit
				if debit {
					amt = l.Debit
				}
				if amt.IsZero() {
					continue
				}
				k := lineKey{account: l.Account, debit: debit, rate: l.Rate, check: l.Check}
				s, ok := sums[k]
				if !ok {
					s = &Line{Account: l.Account, Check: l.Check, Rate: l.Rate}
					sums[k], descs[k], parties[k] = s, map[string]bool{}, map[string]bool{}
					order = append(order, k)
				}
				if debit {
					s.Debit = s.Debit.Add(amt)
				} else {
					s.Credit = s.Credit.Add(amt)
				}
				descs[k][l.Description] = true
				parties[k][m.Party] = true
			}
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return order[i].debit && !order[j].debit })
	out := make([]Line, 0, len(order))
	for _, k := range order {
		l := *sums[k]
		switch {
		case len(descs[k]) == 1:
			for desc := range descs[k] {
				l.Description = desc
			}
		case len(parties[k]) == 1 && !partyEmpty(parties[k]):
			// One counterparty's lines (its cari account): its name.
			for p := range parties[k] {
				l.Description = strings.TrimSpace(label + " " + p)
			}
		case k.rate != "":
			l.Description = label + " (" + k.rate + ")"
		default:
			l.Description = label
		}
		l.Debit, l.Credit = l.Debit.Round(2), l.Credit.Round(2)
		out = append(out, l)
	}
	return out
}

func partyEmpty(ps map[string]bool) bool {
	for p := range ps {
		if strings.TrimSpace(p) != "" {
			return false
		}
	}
	return true
}

// GroupLine is one line of a grouped fiş in the preview.
type GroupLine struct {
	Account     string          `json:"account"`
	Description string          `json:"description"`
	Debit       decimal.Decimal `json:"debit"`
	Credit      decimal.Decimal `json:"credit"`
	// Check: the account is a fallback the accountant checks (a Check* code).
	Check string `json:"check,omitempty"`
}

// GroupView is one grouped fiş as the preview shows it (#1167).
type GroupView struct {
	// List: incoming-invoices or outgoing-invoices.
	List  List   `json:"list"`
	Key   string `json:"key"`
	Label string `json:"label"`
	// Date: the fiş date, the month's last day (YYYY-MM-DD).
	Date        string `json:"date"`
	Description string `json:"description"`
	// Invoices: how many invoices the fiş carries; FirstNo / LastNo their
	// number range.
	Invoices int             `json:"invoices"`
	FirstNo  string          `json:"first_no"`
	LastNo   string          `json:"last_no"`
	Debit    decimal.Decimal `json:"debit"`
	Credit   decimal.Decimal `json:"credit"`
	Balanced bool            `json:"balanced"`
	Lines    []GroupLine     `json:"lines"`
}

// viewOf is the preview of a grouped document.
func viewOf(list List, d Doc) GroupView {
	v := GroupView{List: list, Key: d.Group.Key, Label: d.Group.Label, Description: d.Description,
		Invoices: len(d.Members), Lines: []GroupLine{}}
	if !d.Date.IsZero() {
		v.Date = d.Date.Format(time.DateOnly)
	}
	if n := len(d.Members); n > 0 {
		v.FirstNo, v.LastNo = d.Members[0].No, d.Members[n-1].No
	}
	for _, l := range d.Lines {
		v.Debit, v.Credit = v.Debit.Add(l.Debit), v.Credit.Add(l.Credit)
		v.Lines = append(v.Lines, GroupLine{Account: l.Account, Description: l.Description, Debit: l.Debit, Credit: l.Credit, Check: l.Check})
	}
	v.Balanced = v.Debit.Equal(v.Credit) && v.Debit.IsPositive()
	return v
}
