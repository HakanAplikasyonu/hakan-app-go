package helper

// Firma seçimi Luca'nın firma numarasıyla (#1031, 7). Firma kutusundaki
// (SirketCombo) her seçeneğin değeri Luca'nın firma numarasıdır; ad değişse
// de aynı kalır. Numara tahmin edilmez: mükellefin VKN/TCKN'si Luca
// başlığında GÖRÜLDÜĞÜNDE kutuda seçili olan numara öğrenilir ve bu
// bilgisayarda saklanır. Sonraki görevde firma numarayla seçilir, kimlik yine
// başlıktan doğrulanır; tutmazsa numara unutulur ve hiçbir şey yazılmaz.

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/chromedp/chromedp"
)

// FirmNumbers öğrenilen numaraların saklandığı yer (LocalState).
type FirmNumbers interface {
	FirmNumber(taxID string) string
	SetFirmNumber(taxID, number string) error
}

// firmStable firma kutusu ile başlığın değişmeden kalması gereken süre.
const firmStable = 400 * time.Millisecond

func (h *Helper) knownFirm(vkn string) string {
	if h.Firms == nil {
		return ""
	}
	return h.Firms.FirmNumber(vkn)
}

func (h *Helper) forgetFirm(vkn string) { h.saveFirm(vkn, "") }

func (h *Helper) saveFirm(vkn, number string) {
	if h.Firms == nil {
		return
	}
	if err := h.Firms.SetFirmNumber(vkn, number); err != nil {
		slog.Warn("Luca firma numarası saklanamadı", "err", err)
	}
}

// learnFirm kutuda seçili numarayı saklar. Yalnız kimlik başlıktan
// okunduysa çağrılır (cur.VKN = vkn).
func (h *Helper) learnFirm(ctx context.Context, vkn string, cur CompanyInfo) {
	if h.Firms == nil || cur.VKN != vkn {
		return
	}
	if n, err := h.boxValue(ctx); err == nil && n != "" {
		h.saveFirm(vkn, n)
	}
}

// boxValue firma kutusunda seçili seçeneğin değeri; kutu yoksa boş. Yalnız
// rakam olan değer firma numarasıdır.
func (h *Helper) boxValue(ctx context.Context) (string, error) {
	sel := h.CurrentMap().Company.Select
	if sel == "" {
		return "", nil
	}
	v, err := chromedp.Run(ctx, chromedp.Evaluate[string](`(function(){var e=`+jsEl(sel)+
		`;return e&&e.tagName==="SELECT"?String(e.value||""):""})()`))
	if err != nil {
		return "", err
	}
	if _, err := strconv.ParseUint(v, 10, 64); err != nil {
		return "", nil
	}
	return v, nil
}

// boxAgrees kutu, bilinen numarayla çelişmiyor mu. Numara kutuda artık hiç
// yoksa (firma Luca'da yeniden açılmış) çelişki sayılmaz; yenisi öğrenilir.
func (h *Helper) boxAgrees(ctx context.Context, number string) bool {
	if number == "" {
		return true
	}
	v, err := h.boxValue(ctx)
	if err != nil || v == "" || v == number {
		return err == nil
	}
	i, err := optionIndex(ctx, h.CurrentMap().Company.Select, number)
	return err == nil && i < 0
}

// firmSettled kutu ve başlık firmStable süresince aynı firmada kaldı mı.
func (h *Helper) firmSettled(ctx context.Context, vkn string) bool {
	first, err := h.boxValue(ctx)
	if err != nil || sleep(ctx, firmStable) != nil {
		return false
	}
	ok, _, err := h.companyIs(ctx, vkn)
	if err != nil || !ok {
		return false
	}
	last, err := h.boxValue(ctx)
	return err == nil && first == last
}

// optionIndex değeri number olan seçeneğin sırası; yoksa -1.
func optionIndex(ctx context.Context, sel, number string) (int, error) {
	if number == "" {
		return -1, nil
	}
	return chromedp.Run(ctx, chromedp.Evaluate[int](`(function(){var e=`+jsEl(sel)+
		`;if(!e||e.tagName!=="SELECT")return -1;return Array.from(e.options).findIndex(function(o){return o.value===`+js(number)+`})})()`))
}

// coversYear başlıktaki dönem yılla kesişiyor mu.
func (h LucaHeader) coversYear(year string) bool {
	y, err := strconv.Atoi(year)
	return err == nil && h.Start.Year() <= y && y <= h.End.Year()
}
