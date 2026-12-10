package posting

import (
	"regexp"
	"sort"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/engine"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/model"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/extract"
	receiptposting "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/posting"
)

// Binek otomobil KKEG on purchase invoices (#1167), the same rule as the
// expense receipts (#780): the cost of a passenger car (taxpayer vehicle
// marked "binek otomobil") is split, (100 − oran)% to the expense account
// and oran% to the KKEG account; with the office's VAT option the same
// share of the KDV moves to the KKEG line too.
//
// The plate is read from the invoice (notes, line names and descriptions);
// the office may pick it on the invoice instead (invoices.vehicle_plate).
// Without a plate a fuel invoice is split when the taxpayer has exactly
// one passenger car (with a warning) and is left unsplit with "plaka
// seçilmeli" when it has several.

// Passenger car statuses of an invoice (Car.Status).
const (
	// CarNone: not a vehicle cost of a passenger car (no expense line, not
	// a purchase, no fuel line, or the taxpayer has no passenger car).
	CarNone = "none"
	// CarPlate: the invoice names a passenger car's plate; split.
	CarPlate = "plate"
	// CarChosen: the office picked a passenger car's plate; split.
	CarChosen = "chosen"
	// CarSingle: a fuel invoice without a plate and the taxpayer has
	// exactly one passenger car: split with a warning.
	CarSingle = "single_car"
	// CarChoosePlate: "plaka seçilmeli": a fuel invoice without a plate
	// (or with several passenger car plates); not split until the office
	// picks the plate.
	CarChoosePlate = "choose_plate"
	// CarNotPassenger: the plate is a registered vehicle that is not a
	// passenger car; not split.
	CarNotPassenger = "not_passenger_car"
	// CarUnregistered: the invoice names a plate that is not on the
	// taxpayer's vehicle list; not split.
	CarUnregistered = "unregistered"
	// CarDeclined: the office said the invoice is not a passenger car's;
	// not split.
	CarDeclined = "declined"
)

// NotPassengerCar is the stored plate choice "binek otomobil değil".
const NotPassengerCar = "-"

// Vehicle is one of the taxpayer's vehicles valid on the invoice date.
type Vehicle struct {
	Plate        string
	PassengerCar bool
}

// CarInput is what DecideCar reads.
type CarInput struct {
	Invoice Invoice
	Items   []Item
	// Notes are the invoice's UBL notes.
	Notes    string
	Vehicles []Vehicle
	// Chosen is the office's plate choice: "" none, NotPassengerCar, or a
	// normalized plate.
	Chosen string
}

// Car is the passenger car decision of an invoice and, once the loader
// fills them, the office's rule and the KKEG accounts.
type Car struct {
	Status string
	// Plate: the plate the decision is about ("" when none).
	Plate string
	// Found: the plates read from the invoice.
	Found []string
	// Candidates: the taxpayer's passenger car plates (the selector).
	Candidates []string
	// Lines: the item line numbers whose cost is split (filled even when
	// the invoice is not split, so a rebuild can compare both builds).
	Lines []int
	// Share is the KKEG share (0.30); VAT moves the same share of the KDV.
	Share decimal.Decimal
	VAT   bool
	// KKEG is the KKEG account of each expense account of Lines.
	KKEG map[string]string
}

// Applies reports whether the invoice's cost is split.
func (c Car) Applies() bool {
	switch c.Status {
	case CarPlate, CarChosen, CarSingle:
		return len(c.Lines) > 0 && c.Share.IsPositive()
	}
	return false
}

// Warning: the split was made without a plate on the invoice (the only
// passenger car was assumed) or it waits for the plate.
func (c Car) Warning() bool { return c.Status == CarSingle || c.Status == CarChoosePlate }

// fuelWords mark a fuel line (folded, matched inside the text).
var fuelWords = []string{"motorin", "benzin", "dizel", "diesel", "kurşunsuz", "akaryakıt", "yakıt", "otogaz", "lpg", "adblue"}

// fuelVendorWords mark a fuel station by its name (folded whole words),
// the receipts' akaryakıt keywords.
var fuelVendorWords = map[string]bool{"petrol": true, "petrolleri": true, "opet": true, "shell": true, "aytemiz": true,
	"akaryakıt": true, "otogaz": true, "total": true, "bp": true, "po": true}

// DecideCar decides whether an invoice is a passenger car's cost and
// which lines are split. Only a purchase (not a return) with expense lines
// (7xx, or 630–632 in the 7/B option) is ever split.
func DecideCar(in CarInput) Car {
	c := Car{Status: CarNone, Found: []string{}, Candidates: []string{}}
	inv := in.Invoice
	if inv.Direction != string(model.DirectionIncoming) || inv.Type == model.TypeIade {
		return c
	}
	var expense []int
	for _, it := range in.Items {
		if ExpenseAccount(it.Account) {
			expense = append(expense, it.LineNo)
		}
	}
	if len(expense) == 0 {
		return c
	}
	passenger := map[string]bool{}
	registered := map[string]bool{}
	for _, v := range in.Vehicles {
		registered[v.Plate] = true
		if v.PassengerCar && !passenger[v.Plate] {
			passenger[v.Plate] = true
			c.Candidates = append(c.Candidates, v.Plate)
		}
	}
	sort.Strings(c.Candidates)
	texts := []string{in.Notes}
	for _, it := range in.Items {
		texts = append(texts, it.Name, it.Description)
	}
	c.Found = PlatesIn(strings.Join(texts, "\n"), registered)

	switch {
	case in.Chosen == NotPassengerCar:
		c.Status = CarDeclined
		c.Lines = expense
		return c
	case in.Chosen != "":
		c.Plate, c.Lines = in.Chosen, expense
		c.Status = CarNotPassenger
		if passenger[in.Chosen] {
			c.Status = CarChosen
		}
		return c
	}
	if len(c.Found) > 0 {
		var cars []string
		for _, p := range c.Found {
			if passenger[p] {
				cars = append(cars, p)
			}
		}
		c.Lines = expense
		switch {
		case len(cars) == 1:
			c.Status, c.Plate = CarPlate, cars[0]
		case len(cars) > 1:
			c.Status = CarChoosePlate
		default:
			c.Plate, c.Status = c.Found[0], CarUnregistered
			for _, p := range c.Found {
				if registered[p] {
					c.Plate, c.Status = p, CarNotPassenger
					break
				}
			}
		}
		return c
	}
	// No plate: only a clearly fuel invoice, and only with a passenger car.
	if len(c.Candidates) == 0 {
		return c
	}
	var fuel []int
	for _, it := range in.Items {
		if ExpenseAccount(it.Account) && fuelText(it.Name+" "+it.Description) {
			fuel = append(fuel, it.LineNo)
		}
	}
	if len(fuel) == 0 {
		if !fuelVendor(inv.Counterpart) {
			return c
		}
		fuel = expense
	}
	c.Lines = fuel
	if len(c.Candidates) == 1 {
		c.Status, c.Plate = CarSingle, c.Candidates[0]
	} else {
		c.Status = CarChoosePlate
	}
	return c
}

// ExpenseAccount: a cost / expense account a passenger car's cost is
// booked to: 7xx, or 630–632 (7/B).
func ExpenseAccount(code string) bool {
	main := strings.TrimSpace(code)
	if i := strings.IndexByte(main, '.'); i > 0 {
		main = main[:i]
	}
	if len(main) != 3 {
		return false
	}
	return main[0] == '7' || main == "630" || main == "631" || main == "632"
}

func fuelText(s string) bool {
	f := engine.Fold(s)
	for _, w := range fuelWords {
		if strings.Contains(f, w) {
			return true
		}
	}
	return false
}

func fuelVendor(name string) bool {
	for _, w := range strings.FieldsFunc(engine.Fold(name), func(r rune) bool {
		return r < 128 && (r < 'a' || r > 'z') && (r < '0' || r > '9')
	}) {
		if fuelVendorWords[w] {
			return true
		}
	}
	return false
}

// plateRe finds a plate in upper-cased ASCII text: "34 ABC 123",
// "34-AB-1234", "34ABC123"; group 1 is a "PLAKA:" label before it.
var plateRe = regexp.MustCompile(`(PLAKA[A-Z]*\s*(?:NO|NUMARASI)?\s*[:.\-]?\s*)?\b((?:0[1-9]|[1-7][0-9]|8[01])[ \-]?[A-Z]{1,3}[ \-]?[0-9]{2,5})\b`)

var asciiPlate = strings.NewReplacer("İ", "I", "Ş", "S", "Ç", "C", "Ğ", "G", "Ö", "O", "Ü", "U")

// PlatesIn are the plates text names, normalized (extract.NormalizePlate),
// in order and without repeats: one after a "PLAKA" label, or one that is
// on the taxpayer's vehicle list (registered); any other plate-like number
// ("10 KG 500") is ignored.
func PlatesIn(text string, registered map[string]bool) []string {
	up := asciiPlate.Replace(strings.ToUpper(strings.NewReplacer("i", "İ", "ı", "I").Replace(text)))
	out := []string{}
	seen := map[string]bool{}
	for _, m := range plateRe.FindAllStringSubmatch(up, -1) {
		p, ok := extract.NormalizePlate(m[2])
		if !ok || seen[p] || (m[1] == "" && !registered[p]) {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// KKEGNote is the note of a KKEG line: "binek oto %30 KKEG" (the receipts'
// wording).
func KKEGNote(share decimal.Decimal) string {
	return receiptposting.KKEGNote + " %" + share.Mul(decimal.NewFromInt(100)).Round(2).String() + " KKEG"
}

// splitCar splits the cost of the passenger car's lines (#1167): the KKEG
// share of the line's amount, rounded to kuruş, moves to a KKEG item right
// after it; the expense keeps the rest (the kuruş of rounding stays on the
// expense line). With the VAT option the same share of the line's KDV
// moves to the KKEG item as cost. The total is unchanged, so the entry
// still balances.
func splitCar(items []Item, c Car) []Item {
	if !c.Applies() {
		return items
	}
	on := map[int]bool{}
	for _, n := range c.Lines {
		on[n] = true
	}
	note := KKEGNote(c.Share)
	out := make([]Item, 0, len(items)+len(c.Lines))
	for _, it := range items {
		acc := c.KKEG[it.Account]
		if !on[it.LineNo] || acc == "" || it.kkeg != "" {
			out = append(out, it)
			continue
		}
		net := it.Net.Round(2)
		k := net.Mul(c.Share).Round(2)
		if !k.IsPositive() || !k.LessThan(net) {
			out = append(out, it)
			continue
		}
		it.Net = it.Net.Sub(k)
		if c.VAT {
			v := it.VAT.Round(2).Mul(c.Share).Round(2)
			it.VAT = it.VAT.Sub(v)
			k = k.Add(v)
		}
		out = append(out, it, Item{LineNo: it.LineNo, Name: it.Name, Net: k, Account: acc, kkeg: note})
	}
	return out
}
