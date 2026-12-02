package agenttasks

import "fmt"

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
			return DisplayDone, "Aktarılacak belge yoktu."
		}
		if n := entriesSent(t.Files); n > 0 {
			return DisplayDone, fmt.Sprintf("%d fiş aktarıldı.", n)
		}
		return DisplayDone, ""
	case StatusPartial:
		return DisplayNeedsCheck, "Luca bazı dosyaları almadı; Luca'da fişlere bakıp Tekrar dene ya da Elle yap."
	case StatusNeedsCheck:
		return DisplayNeedsCheck, nonEmpty(t.ErrorMessage, "Luca'da fişlere bakıp onaylayın.")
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
