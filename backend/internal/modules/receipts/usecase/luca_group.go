package usecase

import (
	"strconv"
	"time"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
)

// groupLucaEntries puts the expenses' Luca vouchers of the same days into
// one fiş (#1167, the taxpayer's "kaç günlük gruplanacağı" and "fiş başına
// en çok satır"): days splits the month into blocks (1–7, 8–14, ... with 7;
// 31 is the whole month); a fiş takes the next voucher of its block while
// it has the same type and belge türü and stays within maxLines (0: no
// limit). A voucher longer than maxLines stays alone. The fiş keeps the
// first voucher's ID; members maps it to every expense in it (in order),
// for the file trail. days 0: the vouchers as they are.
//
// The lines are unchanged (each keeps its Evrak No, date and VKN), so every
// fiş still balances. The fiş date is the last day in it.
func groupLucaEntries(entries []ae.Entry, days, maxLines int) ([]ae.Entry, map[string][]string) {
	if days <= 0 || len(entries) == 0 {
		return entries, nil
	}
	block := func(t time.Time) string {
		return t.Format("2006-01") + "/" + strconv.Itoa((t.Day()-1)/days)
	}
	out := make([]ae.Entry, 0, len(entries))
	first := make([]time.Time, 0, len(entries))
	members := map[string][]string{}
	for _, e := range entries {
		if n := len(out); n > 0 {
			last := &out[n-1]
			if block(last.Date) == block(e.Date) && last.Type == e.Type && last.DocumentType == e.DocumentType &&
				(maxLines <= 0 || len(last.Lines)+len(e.Lines) <= maxLines) {
				last.Lines = append(last.Lines, e.Lines...)
				if e.Date.After(last.Date) {
					last.Date = e.Date
				}
				members[last.ID] = append(members[last.ID], e.ID)
				continue
			}
		}
		e.Lines = append([]ae.Line(nil), e.Lines...)
		out = append(out, e)
		first = append(first, e.Date)
		members[e.ID] = []string{e.ID}
	}
	for i := range out {
		out[i].No = strconv.Itoa(i + 1)
		if len(members[out[i].ID]) < 2 {
			continue
		}
		d := "Masraf fişleri " + first[i].Format("02.01.2006")
		if !out[i].Date.Equal(first[i]) {
			d += " - " + out[i].Date.Format("02.01.2006")
		}
		out[i].Description = d
	}
	return out, members
}
