package helper

// Canlı izlemenin gerçek Luca'ya dokunan iki biçimi (#1036).
//
// Kontrol: CheckTour haritadaki ekranları menüden açar, öğeleri tek tek
// çerçeveler. Yalnız safePress'teki düğmelere basar; Yükle, Fiş Kes, Excel'e
// aktar ve bilinmeyen düğmeler "burada basacağım" denip geçilir.
//
// Gerçek: Review açıkken çalıştırıcı görevi üstlenmeden önce ne yazılacağını
// gösterir ve onay bekler; onaydan sonra aynı görev, aynı kodla, çerçeve ve
// adım listesiyle yürür.

import (
	"context"
	"errors"
	"strings"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/notes"
)

// Kontrol turunda geçilen öğenin nedeni (arayüz çevirir).
const (
	ReasonTodo  = "not_mapped"
	ReasonLater = "appears_later"
)

// msgGuide canlı kılavuz gerçek Luca'da açıkken görev alınmaz.
var msgGuide = notes.Say("guide_paused")

type tourScreen struct {
	name    string
	url     string
	open    []OpenStep
	ready   string
	part    any
	defined bool
}

func (m *Map) tourScreens() []tourScreen {
	out := []tourScreen{
		{"company", "", nil, "", m.Company, true},
		{"accounts", m.Accounts.URL, m.Accounts.Open, nonEmptyStr(m.Accounts.Ready, m.Accounts.Row), m.Accounts, true},
		{"plan_import", m.PlanImport.URL, m.PlanImport.Open, nonEmptyStr(m.PlanImport.Ready, m.PlanImport.FileInput), m.PlanImport, true},
		{"import", m.Import.URL, m.Import.Open, nonEmptyStr(m.Import.Ready, m.Import.FileInput), m.Import, true},
	}
	if l := m.VoucherExport; l != nil {
		out = append(out, tourScreen{"fis_export", l.URL, l.Open, l.Ready, l, true})
	}
	for _, r := range []struct {
		name string
		m    *ReportMap
	}{{"exports.trial_balance", m.Exports.TrialBalance}, {"exports.payroll", m.Exports.Payroll}} {
		if r.m != nil {
			out = append(out, tourScreen{r.name, r.m.URL, r.m.Open, r.m.Ready, r.m, true})
		}
	}
	return out
}

func (s tourScreen) known() bool {
	if s.name == "company" {
		return true
	}
	if !realSel(s.ready) || strings.Contains(s.url, todoMark) || (s.url == "" && len(s.open) == 0) {
		return false
	}
	for _, o := range s.open {
		if strings.Contains(o.URL+o.Frame+strings.Join(o.Menu, ""), todoMark) {
			return false
		}
	}
	return true
}

// actKind alanın türü: düğme mi, alan mı, yazı mı.
func actKind(field string) string {
	last := field[strings.LastIndex(field, ".")+1:]
	switch {
	case strings.Contains(field, ".selects"), last == "select", last == "period_select":
		return ActChoose
	case strings.HasSuffix(last, "button"), last == "row_detail":
		return ActPress
	case last == "file_input":
		return ActFile
	case last == "fields", last == "code_input":
		return ActFill
	}
	return ActSee
}

// CheckTour açık Luca oturumunda haritanın ekranlarını gezer. only doluysa
// yalnız o ekran. Gösteri Kontrol biçiminde açık olmalıdır. Bulunamayan öğe
// turu durdurmaz; listede "bulunamadı" kalır.
func (h *Helper) CheckTour(ctx context.Context, only string) error {
	s := h.showing()
	if s == nil || s.Mode != ShowCheck {
		return errors.New("kontrol turu yalnız kontrol biçiminde çalışır")
	}
	for _, sc := range h.CurrentMap().tourScreens() {
		if only != "" && only != sc.name {
			continue
		}
		if err := h.checkTourScreen(ctx, sc); err != nil {
			return err
		}
	}
	return nil
}

// tourItem ekranda bakılan bir öğe.
type tourItem struct{ short, field, sel string }

// items ekranın sırayla bakılan öğeleri. Önce basılabilenler: açtıkları
// alanlar sonra aranır. Ekranın hazır işareti ekran açılırken görülmüştür.
// Aynı öğeye aynı işle bakan iki alan (başlık ve vergi numarası) tek adımdır.
func (sc tourScreen) items() []tourItem {
	var out []tourItem
	fields := selectorsOf(sc.part)
	shown := map[string]bool{}
	for _, pass := range []bool{true, false} {
		for _, f := range fields {
			field := sc.name + "." + f[0]
			if safePress(field) != pass || f[1] == sc.ready {
				continue
			}
			id := actKind(field) + "|" + f[1]
			if shown[id] {
				continue
			}
			shown[id] = true
			out = append(out, tourItem{f[0], field, f[1]})
		}
	}
	return out
}

func (h *Helper) checkTourScreen(ctx context.Context, sc tourScreen) error {
	skip := func(field, sel, reason string) {
		h.emitShow(actKind(field)+":"+field, StepEvent{State: StepSkipped, Target: sel, Saw: reason})
	}
	fields := selectorsOf(sc.part)
	if !sc.known() {
		for _, f := range fields {
			skip(sc.name+"."+f[0], f[1], ReasonTodo)
		}
		return nil
	}
	return h.withOp(ctx, func(ctx context.Context) error {
		if sc.ready != "" {
			if err := h.openScreen(ctx, sc.url, sc.open, sc.ready); err != nil {
				if ctx.Err() != nil || h.guardErr() != nil {
					return err
				}
				h.emitShow("see:"+sc.name+".ready", StepEvent{State: StepStopped, Target: sc.ready, Saw: mask(err.Error(), 200)})
				return nil
			}
		}
		for _, it := range sc.items() {
			if err := h.checkTourItem(ctx, it.short, it.field, it.sel, skip); err != nil {
				return err
			}
		}
		return nil
	})
}

func (h *Helper) checkTourItem(ctx context.Context, short, field, sel string, skip func(field, sel, reason string)) error {
	it, err := checkItem(ctx, short, sel)
	if err != nil {
		return err
	}
	switch {
	case it.State == ItemTodo:
		skip(field, sel, ReasonTodo)
		return nil
	case it.State != ItemOK && !it.Problem:
		skip(field, sel, ReasonLater)
		return nil
	case it.State != ItemOK:
		h.emitShow(actKind(field)+":"+field, StepEvent{State: StepStopped, Target: sel, Saw: itemSaw(it.State)})
		return nil
	}
	if safePress(field) {
		err = h.click(ctx, sel)
	} else {
		// İzin verilmeyen tür act'te durur: çerçevelenir, dokunulmaz.
		err = h.act(ctx, actKind(field), sel, func() error { return nil })
	}
	if err != nil && ctx.Err() == nil && h.guardErr() == nil {
		return nil
	}
	return err
}

// --- Çalıştırıcı ---------------------------------------------------------------

// ReviewTask onay bekleyen görev: başlamadan önce ne yazılacağı.
type ReviewTask struct {
	TaskUUID  string `json:"task_uuid"`
	Kind      string `json:"kind"`
	Taxpayer  string `json:"taxpayer"`
	Period    string `json:"period,omitempty"`
	Files     int    `json:"files"`
	Entries   int    `json:"entries"`
	Documents int    `json:"documents"`
	Accounts  int    `json:"accounts"`
	// Writes görev Luca'da kayıt oluşturur mu.
	Writes bool `json:"writes"`
}

func reviewOf(t Task) ReviewTask {
	rt := ReviewTask{TaskUUID: t.UUID, Kind: t.Kind, Taxpayer: t.Taxpayer.Title, Writes: writesLuca(t.Kind)}
	if t.Period != nil {
		rt.Period = *t.Period
	}
	for _, f := range t.Files {
		if f.Status == "" || f.Status == "pending" {
			rt.Files++
			rt.Entries += f.Entries
			rt.Documents += len(f.Documents)
		}
	}
	for _, c := range t.Counterparties {
		if c.Status == "" || c.Status == "pending" {
			rt.Accounts++
		}
	}
	return rt
}

// Review gerçek görevin canlı izlenmesi.
type Review struct {
	Show *Show
	// Ask görevi gösterir ve onayı bekler; false: görev bu sefer alınmaz.
	Ask func(ctx context.Context, t ReviewTask) bool
	// Done görev bitti (outcome: done | failed | needs_check | cancelled …).
	// true dönerse sıradaki görev bu turda alınmaz.
	Done func(ev TaskEvent) bool
}

// SetReview sıradaki görevlerin izlenmesini açar (nil: kapatır).
func (r *Runner) SetReview(v *Review) {
	r.mu.Lock()
	r.review = v
	r.mu.Unlock()
	if v != nil {
		r.Kick()
	}
}

func (r *Runner) currentReview() *Review {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.review
}

// decline canlı izlemede onay verilmeyen görevi işaretler: kullanıcı "Şimdi
// değil" dediği iş az sonra sormadan başlamasın.
func (r *Runner) decline(uuid string, on bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !on {
		delete(r.declined, uuid)
		return
	}
	if r.declined == nil {
		r.declined = map[string]bool{}
	}
	r.declined[uuid] = true
}

// approved izleme açık değilken onay verilmemiş görevleri çıkarır.
func (r *Runner) approved(in []Task) (out []Task, declined int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, t := range in {
		if r.review == nil && r.declined[t.UUID] {
			declined++
			continue
		}
		out = append(out, t)
	}
	return out, declined
}

// Polling yoklama açık mı.
func (r *Runner) Polling() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.enabled
}

// StopPolling yoklamayı durdurur, tarayıcıya dokunmaz: yardımcı kapalıyken
// başlatılan canlı izleme bitince sıradaki işler kendiliğinden alınmaz.
func (r *Runner) StopPolling() {
	r.mu.Lock()
	if r.cancel != nil {
		r.cancel()
	}
	r.enabled, r.cancel = false, nil
	r.mu.Unlock()
	r.emit()
}

// HoldForGuide Kontrol turu sürerken görev alınmaz. Görev çalışırken ya da
// ekran tanıtma açıkken ErrBusy.
func (r *Runner) HoldForGuide(on bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if on && (r.current != nil || (r.disc != nil && r.disc.active)) {
		return ErrBusy
	}
	r.guideHold = on
	return nil
}

func (r *Runner) guideHeld() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.guideHold
}

// TourKeys Kontrol turunun gösterebileceği bütün adım anahtarları: metin
// denetimi bu listeyi kullanır.
func TourKeys(m *Map) []string {
	out := []string{"press:luca.open.menu"}
	for _, sc := range m.tourScreens() {
		if len(sc.open) > 0 {
			out = append(out, "press:"+sc.name+".open.menu")
		}
		for _, f := range selectorsOf(sc.part) {
			field := sc.name + "." + f[0]
			out = append(out, actKind(field)+":"+field)
		}
	}
	return out
}

// TourScreen Kontrol turunun bir ekranı.
type TourScreen struct {
	Name string
	// Known açma yolu ve "ekran geldi" işareti gerçek Luca'dan biliniyor.
	Known bool
}

// TourScreens Kontrol turunun ekranları, sırayla.
func TourScreens(m *Map) []TourScreen {
	var out []TourScreen
	for _, sc := range m.tourScreens() {
		out = append(out, TourScreen{sc.name, sc.known()})
	}
	return out
}

// itemSaw denetim durumunun kullanıcıya söylenen hali.
func itemSaw(state string) string {
	switch state {
	case ItemMany:
		return notes.Say("proof_several")
	case ItemHidden:
		return notes.Say("proof_hidden")
	case ItemDisabled:
		return notes.Say("proof_disabled")
	}
	return notes.Say("proof_missing")
}
