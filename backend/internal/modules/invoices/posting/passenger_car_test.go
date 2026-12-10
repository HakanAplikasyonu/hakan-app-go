package posting

import (
	"reflect"
	"strings"
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	receiptposting "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/posting"
)

// fuelInvoice is a purchase of fuel: one 20% line on 770.01.
func fuelInvoice(net, vat string) Input {
	in := purchase()
	in.Invoice.TaxExclusive, in.Invoice.Tax = d(net), d(vat)
	in.Invoice.Payable = d(net).Add(d(vat))
	in.Items = []Item{{LineNo: 1, Name: "Motorin", Net: d(net), VAT: d(vat), Rate: rate("20"), Account: "770.01"}}
	return in
}

func carSplit(status string, vat bool, lines ...int) Car {
	return Car{Status: status, Plate: "06TST01", Lines: lines, Share: d("0.30"), VAT: vat,
		KKEG: map[string]string{"770.01": "689.01", "770.02": "689.01"}}
}

func TestPassengerCarSplit(t *testing.T) {
	cases := []struct {
		name string
		in   func() Input
		want []want
	}{
		{
			name: "plate on the invoice: 30% of the cost to KKEG",
			in: func() Input {
				in := fuelInvoice("1000", "200")
				in.Car = carSplit(CarPlate, false, 1)
				return in
			},
			want: []want{{"770.01", "700", "0"}, {"689.01", "300", "0"}, {"191.01", "200", "0"}, {"320.01.005", "0", "1200"}},
		},
		{
			name: "VAT option: the same share of the KDV moves to KKEG",
			in: func() Input {
				in := fuelInvoice("1000", "200")
				in.Car = carSplit(CarChosen, true, 1)
				return in
			},
			want: []want{{"770.01", "700", "0"}, {"689.01", "360", "0"}, {"191.01", "140", "0"}, {"320.01.005", "0", "1200"}},
		},
		{
			name: "rounding: KKEG rounded to kuruş, the rest stays on the expense line",
			in: func() Input {
				in := fuelInvoice("100.05", "20.01")
				in.Car = carSplit(CarSingle, true, 1)
				return in
			},
			// 100.05 x 0.30 = 30.015 → 30.02, expense 70.03;
			// 20.01 x 0.30 = 6.003 → 6.00, KDV 14.01.
			want: []want{{"770.01", "70.03", "0"}, {"689.01", "36.02", "0"}, {"191.01", "14.01", "0"}, {"320.01.005", "0", "120.06"}},
		},
		{
			name: "several passenger cars, no plate: plaka seçilmeli, not split",
			in: func() Input {
				in := fuelInvoice("1000", "200")
				in.Car = carSplit(CarChoosePlate, true, 1)
				return in
			},
			want: []want{{"770.01", "1000", "0"}, {"191.01", "200", "0"}, {"320.01.005", "0", "1200"}},
		},
		{
			name: "declined: not split",
			in: func() Input {
				in := fuelInvoice("1000", "200")
				in.Car = carSplit(CarDeclined, false, 1)
				return in
			},
			want: []want{{"770.01", "1000", "0"}, {"191.01", "200", "0"}, {"320.01.005", "0", "1200"}},
		},
		{
			name: "only the passenger car's lines are split",
			in: func() Input {
				in := purchase()
				in.Items = []Item{
					{LineNo: 1, Name: "Market", Net: d("1000"), VAT: d("200"), Rate: rate("20"), Account: "153.01"},
					{LineNo: 2, Name: "Motorin", Net: d("500"), VAT: d("50"), Rate: rate("10"), Account: "770.01"},
				}
				in.Car = carSplit(CarPlate, false, 2)
				return in
			},
			want: []want{{"153.01", "1000", "0"}, {"770.01", "350", "0"}, {"689.01", "150", "0"},
				{"191.01", "200", "0"}, {"191.02", "50", "0"}, {"320.01.005", "0", "1750"}},
		},
		{
			name: "a sale is never split",
			in: func() Input {
				in := sales()
				in.Car = carSplit(CarPlate, true, 1, 2)
				in.Car.KKEG = map[string]string{"600.01": "689.01"}
				return in
			},
			want: []want{{"120.01.002", "2400", "0"}, {"600.01", "0", "2000"}, {"391.01", "0", "400"}},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e, err := Build(c.in())
			if err != nil {
				t.Fatal(err)
			}
			check(t, e, c.want)
		})
	}
}

func TestPassengerCarDescriptions(t *testing.T) {
	in := fuelInvoice("1000", "200")
	in.Car = carSplit(CarPlate, false, 1)
	for _, m := range accountingexport.InvoiceLineModes {
		in.Mode = m
		e, err := Build(in)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(e.Lines[1].Description, "(binek oto %30 KKEG)") || e.Lines[1].Rate != nil {
			t.Fatalf("%s: KKEG line = %+v", m, e.Lines[1])
		}
	}
}

func TestDecideCar(t *testing.T) {
	cars := []Vehicle{{Plate: "06TST01", PassengerCar: true}, {Plate: "06TST02", PassengerCar: true}, {Plate: "06TRK03"}}
	one := []Vehicle{{Plate: "06TST01", PassengerCar: true}, {Plate: "06TRK03"}}
	fuel := []Item{{LineNo: 1, Name: "Motorin", Account: "770.01"}, {LineNo: 2, Name: "Su", Account: "770.02"}}
	service := []Item{{LineNo: 1, Name: "İşçilik", Account: "760.01"}, {LineNo: 2, Name: "Ürün", Account: "153.01"}}
	inv := purchase().Invoice
	cases := []struct {
		name     string
		inv      func() Invoice
		items    []Item
		notes    string
		vehicles []Vehicle
		chosen   string
		taxID    string
		settings string
		status   string
		plate    string
		lines    []int
	}{
		{name: "plate in the notes", items: service, notes: "Araç plakası: 06 TST 01", vehicles: cars,
			status: CarPlate, plate: "06TST01", lines: []int{1}},
		{name: "plate in a line description", items: []Item{{LineNo: 1, Name: "Bakım", Description: "06-tst-02 periyodik", Account: "760.01"}},
			vehicles: cars, status: CarPlate, plate: "06TST02", lines: []int{1}},
		{name: "no plate, one passenger car: fuel lines split with a warning", items: fuel, vehicles: one,
			status: CarSingle, plate: "06TST01", lines: []int{1}},
		{name: "no plate, several passenger cars: plaka seçilmeli", items: fuel, vehicles: cars,
			status: CarChoosePlate, lines: []int{1}},
		{name: "no plate, not fuel: none", items: service, vehicles: one, status: CarNone},
		{name: "no plate, fuel station vendor: its expense lines", items: service, vehicles: one,
			inv:    func() Invoice { i := inv; i.Counterpart = "Örnek Petrol Ltd."; return i },
			status: CarSingle, plate: "06TST01", lines: []int{1}},
		{name: "office fuel keyword: its expense lines", items: service, vehicles: one,
			inv:      func() Invoice { i := inv; i.Counterpart = "Kuzey Enerji Dağıtım A.Ş."; return i },
			settings: `{"fuel_vendor_keywords": ["kuzey enerji"]}`, status: CarSingle, plate: "06TST01", lines: []int{1}},
		{name: "office fuel VKN: its expense lines", items: service, vehicles: one, taxID: "1234567890",
			settings: `{"fuel_vendor_tax_ids": ["1234567890"]}`, status: CarSingle, plate: "06TST01", lines: []int{1}},
		{name: "unknown vendor without an office list: none", items: service, vehicles: one, taxID: "1234567890",
			inv: func() Invoice { i := inv; i.Counterpart = "Kuzey Enerji Dağıtım A.Ş."; return i }, status: CarNone},
		{name: "no passenger car: none", items: fuel, vehicles: []Vehicle{{Plate: "06TRK03"}}, status: CarNone},
		{name: "a truck's plate: not split", items: fuel, notes: "PLAKA 06 TRK 03", vehicles: cars,
			status: CarNotPassenger, plate: "06TRK03", lines: []int{1, 2}},
		{name: "an unknown plate after a label: not split", items: fuel, notes: "Plaka No: 07 ZZ 999", vehicles: one,
			status: CarUnregistered, plate: "07ZZ999", lines: []int{1, 2}},
		{name: "two passenger car plates: plaka seçilmeli", items: fuel, notes: "06TST01 / 06TST02", vehicles: cars,
			status: CarChoosePlate, lines: []int{1, 2}},
		{name: "plate chosen by the office", items: fuel, vehicles: cars, chosen: "06TST02",
			status: CarChosen, plate: "06TST02", lines: []int{1, 2}},
		{name: "office said not a passenger car", items: fuel, vehicles: one, chosen: NotPassengerCar,
			status: CarDeclined, lines: []int{1, 2}},
		{name: "a sale: none", items: fuel, vehicles: one, inv: func() Invoice { i := inv; i.Direction = "outgoing"; return i },
			status: CarNone},
		{name: "a return: none", items: fuel, vehicles: one, inv: func() Invoice { i := inv; i.Type = "IADE"; return i },
			status: CarNone},
		{name: "no expense line: none", items: []Item{{LineNo: 1, Name: "Motorin", Account: "153.01"}}, vehicles: one,
			status: CarNone},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			i := inv
			if c.inv != nil {
				i = c.inv()
			}
			in := CarInput{Invoice: i, Items: c.items, Notes: c.notes, Vehicles: c.vehicles, Chosen: c.chosen, CounterpartTaxID: c.taxID}
			if c.settings != "" {
				in.FuelVendors = receiptposting.FuelVendorsFrom([]byte(c.settings))
			}
			got := DecideCar(in)
			if got.Status != c.status || got.Plate != c.plate || !reflect.DeepEqual(got.Lines, c.lines) {
				t.Fatalf("got %s %q %v, want %s %q %v", got.Status, got.Plate, got.Lines, c.status, c.plate, c.lines)
			}
		})
	}
}

func TestPlatesIn(t *testing.T) {
	reg := map[string]bool{"06TST01": true}
	cases := []struct {
		text string
		want []string
	}{
		{"PLAKA: 34 abc 123", []string{"34ABC123"}},
		{"plaka no 35-xy-4567 teslim", []string{"35XY4567"}},
		{"10 KG 500 adet", []string{}},
		{"araç 06 tst 01, tekrar 06TST01", []string{"06TST01"}},
		{"Fatura no 2026ABC123456", []string{}},
	}
	for _, c := range cases {
		if got := PlatesIn(c.text, reg); !reflect.DeepEqual(got, c.want) {
			t.Fatalf("%q: got %v, want %v", c.text, got, c.want)
		}
	}
}

func TestToggledCar(t *testing.T) {
	in := fuelInvoice("1000", "200")
	in.Car = carSplit(CarChoosePlate, false, 1)
	alt, ok := toggledCar(in)
	if !ok || !alt.Car.Applies() {
		t.Fatalf("toggled = %+v", alt.Car)
	}
	back, ok := toggledCar(alt)
	if !ok || back.Car.Applies() {
		t.Fatalf("toggled back = %+v", back.Car)
	}
}

// A draft built before the plate was picked (unsplit) still looks like a
// build of the invoice, so a rebuild may split it; and the other way.
func TestBuiltBeforeCarChange(t *testing.T) {
	unsplit := fuelInvoice("1000", "200")
	unsplit.Car = carSplit(CarChoosePlate, false, 1)
	split := unsplit
	split.Car = carSplit(CarChosen, false, 1)
	old := draftLines(build(t, unsplit, accountingexport.InvoiceLinesByVATRate))
	if builtFromInvoice(old, split) {
		t.Fatal("the unsplit draft matched the split build directly")
	}
	if alt, ok := toggledCar(split); !ok || !builtFromInvoice(old, alt) {
		t.Fatal("the unsplit draft is not recognised with the toggled split")
	}
	if !builtWithOtherAccounts(old, split) {
		t.Fatal("the unsplit draft is not recognised by the invoice rebuild")
	}
	splitDraft := draftLines(build(t, split, accountingexport.InvoiceLinesByVATRate))
	if !builtWithOtherAccounts(splitDraft, unsplit) {
		t.Fatal("the split draft is not recognised once the split is taken back")
	}
}
