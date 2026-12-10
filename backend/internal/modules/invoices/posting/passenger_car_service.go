package posting

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/model"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/journals"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/extract"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// CarView is an invoice's binek otomobil KKEG decision as the screen shows
// it (#1167).
type CarView struct {
	// Status: none | plate | chosen | single_car | choose_plate |
	// not_passenger_car | unregistered | declined.
	Status string `json:"status"`
	// Plate the decision is about; "" when none.
	Plate string `json:"plate"`
	// FoundPlates: the plates read from the invoice.
	FoundPlates []string `json:"found_plates"`
	// Candidates: the taxpayer's passenger cars on the invoice date.
	Candidates []string `json:"candidates"`
	// Chosen: the office's choice: "" none, "-" not a passenger car, or a
	// plate.
	Chosen string `json:"chosen"`
	// Split: the cost is split to KKEG; Warning: split without a plate on
	// the invoice (the only passenger car) or waiting for the plate.
	Split   bool `json:"split"`
	Warning bool `json:"warning"`
	// Rate is the office's KKEG percent ("30"); VAT: the same share of the
	// KDV is KKEG too.
	Rate string `json:"rate"`
	VAT  bool   `json:"vat"`
	// Lines: the item line numbers split (or to be split).
	Lines []int `json:"lines"`
	// KKEGAccounts: the KKEG accounts the split books to.
	KKEGAccounts []string `json:"kkeg_accounts"`
}

// ViewOf turns the decision into its view.
func ViewOf(c Car, chosen string) CarView {
	v := CarView{Status: c.Status, Plate: c.Plate, FoundPlates: nonNil(c.Found), Candidates: nonNil(c.Candidates),
		Chosen: chosen, Split: c.Applies(), Warning: c.Warning(), VAT: c.VAT, Lines: c.Lines, KKEGAccounts: []string{}}
	if v.Lines == nil {
		v.Lines = []int{}
	}
	if c.Share.IsPositive() {
		v.Rate = c.Share.Mul(decimal.NewFromInt(100)).Round(2).String()
	}
	seen := map[string]bool{}
	for _, a := range c.KKEG {
		if a != "" && !seen[a] {
			seen[a] = true
			v.KKEGAccounts = append(v.KKEGAccounts, a)
		}
	}
	sort.Strings(v.KKEGAccounts)
	return v
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// Errors of SetCarPlate.
var (
	// ErrCarNotPurchase: only a purchase (not a return) is split.
	ErrCarNotPurchase = errors.New("posting: the invoice is not a purchase")
	// ErrCarPlate: the plate is not one of the taxpayer's passenger cars.
	ErrCarPlate = errors.New("posting: the plate is not a passenger car of the taxpayer")
)

// CarOf is the invoice's passenger car decision.
func (s *Service) CarOf(ctx context.Context, sc engagementctx.Scope, inv db.Invoice) (CarView, error) {
	in, err := s.input(ctx, sc, inv)
	if err != nil {
		return CarView{}, err
	}
	return ViewOf(in.Car, inv.VehiclePlate.String), nil
}

// SetCarPlate stores the office's plate choice: "" clears it, "-" says
// the invoice is not a passenger car's, else one of the taxpayer's
// passenger cars on the invoice date.
func (s *Service) SetCarPlate(ctx context.Context, sc engagementctx.Scope, actorID int64, inv db.Invoice, plate string) error {
	in, err := s.input(ctx, sc, inv)
	if err != nil {
		return err
	}
	if in.Invoice.Direction != string(model.DirectionIncoming) || in.Invoice.Type == model.TypeIade {
		return ErrCarNotPurchase
	}
	set := db.SetInvoiceVehiclePlateParams{TaxpayerID: sc.TaxpayerID, ID: inv.ID}
	switch plate {
	case "":
	case NotPassengerCar:
		set.VehiclePlate = pgtype.Text{String: plate, Valid: true}
	default:
		ok := false
		for _, c := range in.Car.Candidates {
			ok = ok || c == plate
		}
		if !ok {
			return ErrCarPlate
		}
		set.VehiclePlate = pgtype.Text{String: plate, Valid: true}
	}
	if set.VehiclePlate.Valid && actorID > 0 {
		set.SetBy = pgtype.Int8{Int64: actorID, Valid: true}
	}
	_, err = s.q.SetInvoiceVehiclePlate(ctx, set)
	return err
}

// carResponse is the passenger car route's answer: the decision, the
// invoice's fiş and, after a change, what happened to the fiş.
type carResponse struct {
	PassengerCar CarView      `json:"passenger_car"`
	Draft        *DraftRef    `json:"draft"`
	Rebuild      *RebuildItem `json:"rebuild,omitempty"`
}

// getCar: GET .../invoices/{invoiceUuid}/passenger-car.
func (h *Handler) getCar(w http.ResponseWriter, r *http.Request) {
	s := engagementctx.Must(r.Context())
	inv, ok := h.loadInvoice(w, r)
	if !ok {
		return
	}
	v, err := h.svc.CarOf(r.Context(), s, inv)
	if err != nil {
		response.InternalErr(w, r, err, "could not load the passenger car decision")
		return
	}
	ref, err := h.svc.Link(r.Context(), s, inv.ID)
	if err != nil {
		response.InternalErr(w, r, err, "could not load the invoice's journal draft")
		return
	}
	response.JSON(w, r, http.StatusOK, carResponse{PassengerCar: v, Draft: ref})
}

// putCar: PUT .../invoices/{invoiceUuid}/passenger-car {"plate":
// "34ABC123" | "-" | null}. An untouched fiş of the invoice is rebuilt
// with the new split (an approved, exported or hand-edited one is left
// and the answer says why).
func (h *Handler) putCar(w http.ResponseWriter, r *http.Request) {
	s := engagementctx.Must(r.Context())
	p, _ := authctx.PrincipalFrom(r.Context())
	var body struct {
		Plate *string `json:"plate"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		response.Error(w, r, http.StatusBadRequest, "INVALID_BODY", "body must be {\"plate\": \"34ABC123\" | \"-\" | null}")
		return
	}
	plate := ""
	if body.Plate != nil {
		plate = strings.TrimSpace(*body.Plate)
	}
	if plate != "" && plate != NotPassengerCar {
		n, ok := extract.NormalizePlate(plate)
		if !ok {
			response.Error(w, r, http.StatusBadRequest, "INVALID_PLATE", "plate is not a Turkish plate")
			return
		}
		plate = n
	}
	inv, ok := h.loadInvoice(w, r)
	if !ok {
		return
	}
	err := h.svc.SetCarPlate(r.Context(), s, p.UserInternal, inv, plate)
	switch {
	case errors.Is(err, ErrCarNotPurchase):
		response.Error(w, r, http.StatusUnprocessableEntity, "NOT_PURCHASE", "only a purchase invoice is split for a passenger car")
		return
	case errors.Is(err, ErrCarPlate):
		response.Error(w, r, http.StatusUnprocessableEntity, "NOT_PASSENGER_CAR", "the plate is not one of the taxpayer's passenger cars")
		return
	case err != nil:
		response.InternalErr(w, r, err, "could not save the plate")
		return
	}
	inv.VehiclePlate = pgtype.Text{String: plate, Valid: plate != ""}
	out := carResponse{}
	if out.Draft, err = h.svc.Link(r.Context(), s, inv.ID); err != nil {
		response.InternalErr(w, r, err, "could not load the invoice's journal draft")
		return
	}
	if out.Draft != nil {
		item, found, err := h.svc.RebuildInvoice(r.Context(), s, inv, *out.Draft)
		switch {
		case errors.Is(err, journals.ErrPeriodLocked):
			out.Rebuild = &RebuildItem{DraftUUID: out.Draft.UUID.String(), EntryNo: out.Draft.EntryNo,
				InvoiceUUID: inv.Uuid.String(), InvoiceNumber: inv.InvoiceNumber, Outcome: RebuildSkipped, Reason: SkipPeriodLocked}
		case err != nil:
			response.InternalErr(w, r, err, "could not rebuild the invoice entry")
			return
		case found:
			out.Rebuild = &item
		}
	}
	if out.PassengerCar, err = h.svc.CarOf(r.Context(), s, inv); err != nil {
		response.InternalErr(w, r, err, "could not load the passenger car decision")
		return
	}
	if h.audit != nil && p.UserInternal > 0 {
		actorID, invUUID := p.UserInternal, inv.Uuid
		h.audit.Record(r.Context(), &actorID, "invoice.vehicle_plate.set", "invoice", &invUUID, map[string]any{
			"engagement_uuid": s.UUID.String(), "plate": plate,
		}, r)
	}
	response.JSON(w, r, http.StatusOK, out)
}
