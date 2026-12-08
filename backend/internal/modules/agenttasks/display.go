package agenttasks

import (
	"fmt"
	"strings"
)

// Gösterilen durumlar (Luca aktarım akışı tasarımı, 3): bir aktarım tek
// satırdır ve durumu sadedir. Sunucunun ayrıntılı durumlarından türetilir;
// eski panel ve yardımcılar `status` alanını okumayı sürdürür.
const (
	DisplayPreparing     = "preparing"
	DisplayWaitingHelper = "waiting_helper"
	DisplayUploading     = "uploading"
	DisplayDone          = "done"
	DisplayNeedsCheck    = "needs_check"
	DisplayFailed        = "failed"
)

// displayOf is the row's plain status and its reason (Turkish, one short
// sentence; empty when the status says it all).
func displayOf(t Task) (string, string) {
	if t.Resolution != nil {
		switch *t.Resolution {
		case "imported":
			return DisplayDone, "Luca'da kontrol edildi ve onaylandı."
		case "manual":
			return DisplayDone, "Elle tamamlandı."
		case "not_imported":
			return DisplayFailed, "Luca'ya aktarılmadı olarak kapatıldı."
		}
	}
	switch t.Status {
	case StatusQueued:
		if !t.Approved {
			return DisplayWaitingHelper, "Onay bekliyor."
		}
		return DisplayWaitingHelper, "Yardımcının görevi alması bekleniyor."
	case StatusClaimed:
		return DisplayPreparing, "Dosyalar hazırlanıyor; yardımcı Luca'yı açıyor."
	case StatusWaitingUser:
		return DisplayWaitingHelper, nonEmpty(progressText(t.Progress), "Luca girişi bekleniyor.")
	case StatusRunning:
		return DisplayUploading, nonEmpty(progressText(t.Progress), "Luca'ya yükleniyor.")
	case StatusDone:
		if t.ErrorCode == "NOTHING_TO_EXPORT" {
			st, why := emptyReason(t.ServerReport)
			return st, why.TR
		}
		if n := entriesSent(t.Files); n > 0 {
			return DisplayDone, fmt.Sprintf("%d fiş aktarıldı.", n)
		}
		return DisplayDone, ""
	case StatusPartial:
		return DisplayNeedsCheck, "Luca bazı dosyaları almadı; Luca'da fişlere bakıp Tekrar dene ya da Elle yap."
	case StatusNeedsCheck:
		return DisplayNeedsCheck, nonEmpty(t.ErrorMessage, strings.TrimSpace(sentText(t.Summary)+" Luca'da fişlere bakıp onaylayın."))
	case StatusCancelled:
		return DisplayFailed, "İptal edildi."
	}
	return DisplayFailed, nonEmpty(t.ErrorMessage, t.ErrorCode)
}

// progressText: "Luca'ya yükleniyor (adım 2/4: Z raporları)".
func progressText(p *Progress) string {
	if p == nil {
		return ""
	}
	switch {
	case p.Steps > 0 && p.Message != "":
		return fmt.Sprintf("Luca'ya yükleniyor (adım %d/%d: %s)", p.Step, p.Steps, p.Message)
	case p.Steps > 0:
		return fmt.Sprintf("Luca'ya yükleniyor (adım %d/%d)", p.Step, p.Steps)
	}
	return p.Message
}

// entriesSent counts the vouchers Luca took: whole files and the taken
// rows of a partly taken one.
func entriesSent(files []FileView) int {
	n := 0
	for _, f := range files {
		switch {
		case f.Status == FileOK || f.Status == FileManual:
			n += int(f.Entries)
		case f.ImportedCount != nil:
			n += int(*f.ImportedCount)
		}
	}
	return n
}

// emptyReason is the status and reason of a transfer that ended without a
// file. The period had no document: done, "Aktarılacak belge yoktu.". Every
// document already went: done, with how many and when. Documents were left
// out for a reason the office can fix (no account code, an account that is
// not a sub-account, …): needs_check with the reasons, so the row does not
// read as finished while documents wait.
func emptyReason(rep *ServerReport) (string, LocalText) {
	none := LocalText{TR: "Aktarılacak belge yoktu.", EN: "There was no document to transfer."}
	if rep == nil || len(rep.Skipped)+len(rep.AlreadyExported) == 0 {
		return DisplayDone, none
	}
	if len(rep.Skipped) == 0 {
		why := summarize(rep.AlreadyExported)
		return DisplayDone, LocalText{
			TR: "Aktarılacak yeni belge yoktu: " + why.TR + ".",
			EN: "There was no new document to transfer: " + why.EN + ".",
		}
	}
	why := summarize(append(append([]ReportRow{}, rep.Skipped...), rep.AlreadyExported...))
	return DisplayNeedsCheck, LocalText{
		TR: "Dosyaya giren belge olmadı: " + why.TR + ". Ayrıntı için satıra tıklayın.",
		EN: "No document went into a file: " + why.EN + ". Open the row for details.",
	}
}

// sentText says in numbers what went to Luca: "Luca'ya 36 fiş gitti: 30
// kesildi, 2 hata verdi, 4 kontrol bekliyor.". Empty when nothing went.
func sentText(sum []KindSummary) string {
	var sent, cut, failed, unknown int
	for _, k := range sum {
		sent, cut, failed, unknown = sent+k.Sent, cut+k.Cut, failed+k.Failed, unknown+k.Unknown
	}
	if sent == 0 {
		return ""
	}
	var parts []string
	if cut > 0 {
		parts = append(parts, fmt.Sprintf("%d kesildi", cut))
	}
	if failed > 0 {
		parts = append(parts, fmt.Sprintf("%d hata verdi", failed))
	}
	if unknown > 0 {
		parts = append(parts, fmt.Sprintf("%d kontrol bekliyor", unknown))
	}
	return fmt.Sprintf("Luca'ya %d fiş gitti: %s.", sent, strings.Join(parts, ", "))
}
