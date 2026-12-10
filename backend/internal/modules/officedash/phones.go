package officedash

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// Mükellefin telefonları (#1145, 000290): bir mükellefin birden çok numarası
// olur (sahibi, muhasebecisi, çalışanı). Satır ofise ve mükellefe aittir;
// numara E.164 biçiminde saklanır. Liste boş değilse tek bir numara
// birincildir ve taxpayers.contact_phone'a yansıtılır (eski istemciler,
// ileti gönderimi). WhatsApp eşlemesi whatsapp_enabled numaraları kullanır.

// Phone roles (taxpayer_phones.role).
const (
	PhoneRoleOwner      = "sahip"
	PhoneRoleAccounting = "muhasebe"
	PhoneRoleStaff      = "calisan"
	PhoneRoleOther      = "diger"
)

// PhoneLabelMax is the longest phone label (characters).
const PhoneLabelMax = 60

// MaxTaxpayerPhones caps a taxpayer's phone list in one office.
const MaxTaxpayerPhones = 20

// Phone API error codes.
const (
	CodeRoleInvalid  = "rol_gecersiz"
	CodeLabelInvalid = "etiket_gecersiz"
	CodePhoneExists  = "PHONE_EXISTS"
	CodePhoneLimit   = "PHONE_LIMIT"
)

// Audit actions of phone changes.
const (
	ActionPhoneAdded   = "taxpayer.phone_added"
	ActionPhoneUpdated = "taxpayer.phone_updated"
	ActionPhoneRemoved = "taxpayer.phone_removed"
)

// ValidPhoneRole reports whether role is a taxpayer_phones role.
func ValidPhoneRole(role string) bool {
	switch role {
	case PhoneRoleOwner, PhoneRoleAccounting, PhoneRoleStaff, PhoneRoleOther:
		return true
	}
	return false
}

// NormalizePhoneE164 turns a phone number into E.164 ("+905550000001").
// Turkish numbers follow NormalizeContactPhone (+90, 0 or 10 digits; area
// code 2xx-5xx or 850); a foreign number written with "+" keeps its digits.
// "" and anything else are invalid. migration 000290's phone_to_e164 is the
// same rule in SQL (backfill).
func NormalizePhoneE164(raw string) (string, bool) {
	s, ok := NormalizeContactPhone(raw)
	if !ok || s == "" {
		return "", false
	}
	if strings.HasPrefix(s, "+") {
		return s, true
	}
	return "+90" + strings.ReplaceAll(s, " ", "")[1:], true
}

// DisplayPhone formats an E.164 number for screens and contact_phone:
// "+905550000001" → "0555 000 00 01"; a foreign number stays as it is.
func DisplayPhone(e164 string) string {
	if s, ok := NormalizeContactPhone(e164); ok {
		return s
	}
	return e164
}

// NormalizePhoneLabel trims a label and collapses inner whitespace.
func NormalizePhoneLabel(raw string) (string, bool) {
	s := strings.Join(strings.Fields(raw), " ")
	if utf8.RuneCountInString(s) > PhoneLabelMax {
		return "", false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", false
		}
	}
	return s, true
}

// PhoneQueries is what the phone routes need (db.Queries).
type PhoneQueries interface {
	ListTaxpayerPhones(ctx context.Context, arg db.ListTaxpayerPhonesParams) ([]db.ListTaxpayerPhonesRow, error)
	CountTaxpayerPhones(ctx context.Context, arg db.CountTaxpayerPhonesParams) (int64, error)
	GetTaxpayerPhone(ctx context.Context, arg db.GetTaxpayerPhoneParams) (db.GetTaxpayerPhoneRow, error)
	FindTaxpayerPhoneByNumber(ctx context.Context, arg db.FindTaxpayerPhoneByNumberParams) (db.FindTaxpayerPhoneByNumberRow, error)
	GetPrimaryTaxpayerPhone(ctx context.Context, arg db.GetPrimaryTaxpayerPhoneParams) (db.GetPrimaryTaxpayerPhoneRow, error)
	InsertTaxpayerPhone(ctx context.Context, arg db.InsertTaxpayerPhoneParams) (db.InsertTaxpayerPhoneRow, error)
	UpdateTaxpayerPhone(ctx context.Context, arg db.UpdateTaxpayerPhoneParams) (int64, error)
	ClearTaxpayerPrimaryPhone(ctx context.Context, arg db.ClearTaxpayerPrimaryPhoneParams) error
	SetTaxpayerPrimaryPhone(ctx context.Context, arg db.SetTaxpayerPrimaryPhoneParams) (int64, error)
	PromoteFirstTaxpayerPhone(ctx context.Context, arg db.PromoteFirstTaxpayerPhoneParams) error
	DeleteTaxpayerPhone(ctx context.Context, arg db.DeleteTaxpayerPhoneParams) (int64, error)
	SetEngagementTaxpayerContactPhone(ctx context.Context, arg db.SetEngagementTaxpayerContactPhoneParams) error
	ListTaxpayerPhoneOwners(ctx context.Context, arg db.ListTaxpayerPhoneOwnersParams) ([]db.ListTaxpayerPhoneOwnersRow, error)
}

// Phone is one number of a taxpayer.
type Phone struct {
	UUID            uuid.UUID `json:"uuid"`
	Number          string    `json:"number"`
	Display         string    `json:"display"`
	Label           string    `json:"label"`
	Role            string    `json:"role"`
	IsPrimary       bool      `json:"is_primary"`
	WhatsAppEnabled bool      `json:"whatsapp_enabled"`
	// SharedCount: other taxpayers of the office with the same number.
	SharedCount int64     `json:"shared_count"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// PhoneList is the answer of the phone routes.
type PhoneList struct {
	Items []Phone `json:"items"`
}

// PhoneInput is the body of POST .../phones and PATCH .../phones/{uuid}. On
// PATCH a missing field keeps its value; is_primary only takes true (the
// primary changes by choosing another number).
type PhoneInput struct {
	Number          *string `json:"number"`
	Label           *string `json:"label"`
	Role            *string `json:"role"`
	IsPrimary       *bool   `json:"is_primary"`
	WhatsAppEnabled *bool   `json:"whatsapp_enabled"`
}

// phoneValues are the validated fields of a PhoneInput ("" = not sent).
type phoneValues struct {
	Number, Label, Role string
}

func validatePhoneInput(in PhoneInput, create bool) (v phoneValues, details []response.Detail) {
	if in.Number != nil || create {
		raw := ""
		if in.Number != nil {
			raw = *in.Number
		}
		var ok bool
		if v.Number, ok = NormalizePhoneE164(raw); !ok {
			details = append(details, response.Detail{Field: "number", Code: CodePhoneInvalid,
				Message: "Telefon numarası geçersiz. Örnek: +90 555 000 00 01"})
		}
	}
	if in.Label != nil {
		var ok bool
		if v.Label, ok = NormalizePhoneLabel(*in.Label); !ok {
			details = append(details, response.Detail{Field: "label", Code: CodeLabelInvalid,
				Message: "Etiket en fazla 60 karakter olabilir."})
		}
	}
	if in.Role != nil {
		v.Role = strings.TrimSpace(*in.Role)
		if !ValidPhoneRole(v.Role) {
			details = append(details, response.Detail{Field: "role", Code: CodeRoleInvalid,
				Message: "Rol sahip, muhasebe, calisan ya da diger olmalı."})
		}
	}
	return v, details
}

func currentUser(ctx context.Context) int64 {
	if p, ok := authctx.PrincipalFrom(ctx); ok {
		return p.UserInternal
	}
	return 0
}

func (h *ClientsHandler) phonesReady(w http.ResponseWriter, r *http.Request) bool {
	if h.Phones == nil {
		response.Internal(w, r, "Phones are not configured")
		return false
	}
	return true
}

func (h *ClientsHandler) listPhones(ctx context.Context, e engagementctx.Scope) (PhoneList, error) {
	rows, err := h.Phones.ListTaxpayerPhones(ctx, db.ListTaxpayerPhonesParams{OrganizationID: e.OrganizationID, TaxpayerID: e.TaxpayerID})
	if err != nil {
		return PhoneList{}, err
	}
	out := PhoneList{Items: make([]Phone, 0, len(rows))}
	for _, p := range rows {
		out.Items = append(out.Items, Phone{
			UUID: p.Uuid, Number: p.Number, Display: DisplayPhone(p.Number), Label: p.Label, Role: p.Role,
			IsPrimary: p.IsPrimary, WhatsAppEnabled: p.WhatsappEnabled, SharedCount: p.SharedCount,
			CreatedAt: p.CreatedAt.Time, UpdatedAt: p.UpdatedAt.Time,
		})
	}
	return out, nil
}

// settlePrimary keeps exactly one primary number when the list is not
// empty and mirrors it into taxpayers.contact_phone (NULL when empty).
func settlePrimary(ctx context.Context, q PhoneQueries, e engagementctx.Scope) error {
	key := db.PromoteFirstTaxpayerPhoneParams{OrganizationID: e.OrganizationID, TaxpayerID: e.TaxpayerID}
	if err := q.PromoteFirstTaxpayerPhone(ctx, key); err != nil {
		return err
	}
	contact := pgtype.Text{}
	p, err := q.GetPrimaryTaxpayerPhone(ctx, db.GetPrimaryTaxpayerPhoneParams{OrganizationID: e.OrganizationID, TaxpayerID: e.TaxpayerID})
	switch {
	case err == nil:
		contact = pgtype.Text{String: DisplayPhone(p.Number), Valid: true}
	case !errors.Is(err, pgx.ErrNoRows):
		return err
	}
	return q.SetEngagementTaxpayerContactPhone(ctx, db.SetEngagementTaxpayerContactPhoneParams{
		ContactPhone: contact, OrganizationID: e.OrganizationID, EngagementID: e.ID,
	})
}

// makePrimary moves the primary mark to id.
func makePrimary(ctx context.Context, q PhoneQueries, e engagementctx.Scope, id int64) error {
	if err := q.ClearTaxpayerPrimaryPhone(ctx, db.ClearTaxpayerPrimaryPhoneParams{OrganizationID: e.OrganizationID, TaxpayerID: e.TaxpayerID}); err != nil {
		return err
	}
	_, err := q.SetTaxpayerPrimaryPhone(ctx, db.SetTaxpayerPrimaryPhoneParams{OrganizationID: e.OrganizationID, TaxpayerID: e.TaxpayerID, ID: id})
	return err
}

// SyncLegacyContactPhone applies a PUT .../contacts phone change (the old
// single phone field, mobile clients and the WhatsApp extension up to 0.4)
// to the phone list: "" removes the primary number; a number already on the
// list becomes primary; otherwise the primary number is replaced (or added
// when the list is empty). contact_phone is mirrored afterwards.
func SyncLegacyContactPhone(ctx context.Context, q PhoneQueries, e engagementctx.Scope, userID int64, phone string) error {
	org, tp := e.OrganizationID, e.TaxpayerID
	primary, err := q.GetPrimaryTaxpayerPhone(ctx, db.GetPrimaryTaxpayerPhoneParams{OrganizationID: org, TaxpayerID: tp})
	hasPrimary := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if strings.TrimSpace(phone) == "" {
		if hasPrimary {
			if _, err := q.DeleteTaxpayerPhone(ctx, db.DeleteTaxpayerPhoneParams{OrganizationID: org, TaxpayerID: tp, ID: primary.ID}); err != nil {
				return err
			}
		}
		return settlePrimary(ctx, q, e)
	}
	number, ok := NormalizePhoneE164(phone)
	if !ok {
		return settlePrimary(ctx, q, e)
	}
	existing, err := q.FindTaxpayerPhoneByNumber(ctx, db.FindTaxpayerPhoneByNumberParams{OrganizationID: org, TaxpayerID: tp, Number: number})
	switch {
	case err == nil:
		if !hasPrimary || primary.ID != existing.ID {
			if err := makePrimary(ctx, q, e, existing.ID); err != nil {
				return err
			}
		}
	case !errors.Is(err, pgx.ErrNoRows):
		return err
	case hasPrimary:
		cur, err := q.GetTaxpayerPhone(ctx, db.GetTaxpayerPhoneParams{OrganizationID: org, TaxpayerID: tp, Uuid: primary.Uuid})
		if err != nil {
			return err
		}
		if _, err := q.UpdateTaxpayerPhone(ctx, db.UpdateTaxpayerPhoneParams{
			Number: number, Label: cur.Label, Role: cur.Role, WhatsappEnabled: cur.WhatsappEnabled,
			OrganizationID: org, TaxpayerID: tp, ID: cur.ID,
		}); err != nil {
			return err
		}
	default:
		if _, err := q.InsertTaxpayerPhone(ctx, db.InsertTaxpayerPhoneParams{
			OrganizationID: org, TaxpayerID: tp, Number: number, Label: "", Role: PhoneRoleOwner,
			IsPrimary: true, WhatsappEnabled: true, CreatedBy: pgtype.Int8{Int64: userID, Valid: userID > 0},
		}); err != nil {
			return err
		}
	}
	return settlePrimary(ctx, q, e)
}

func (h *ClientsHandler) auditPhone(r *http.Request, e engagementctx.Scope, action string, payload map[string]any) {
	if h.Audit == nil {
		return
	}
	var actor *int64
	if uid := currentUser(r.Context()); uid > 0 {
		actor = &uid
	}
	payload["engagement_uuid"] = e.UUID.String()
	tp := e.TaxpayerUUID
	h.Audit.Record(r.Context(), actor, action, "taxpayer", &tp, payload, r)
}

func (h *ClientsHandler) writePhones(w http.ResponseWriter, r *http.Request, e engagementctx.Scope, status int) {
	out, err := h.listPhones(r.Context(), e)
	if err != nil {
		response.InternalErr(w, r, err, "Could not load phones")
		return
	}
	response.JSON(w, r, status, out)
}

func decodePhoneInput(w http.ResponseWriter, r *http.Request) (PhoneInput, bool) {
	var in PhoneInput
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.BadRequest(w, r, "INVALID_BODY", "Geçersiz istek gövdesi")
		return in, false
	}
	return in, true
}

// ListPhones: GET /v1/tenant/engagements/{engagementUuid}/phones.
func (h *ClientsHandler) ListPhones(w http.ResponseWriter, r *http.Request) {
	if !h.phonesReady(w, r) {
		return
	}
	h.writePhones(w, r, engagementctx.Must(r.Context()), http.StatusOK)
}

// CreatePhone: POST /v1/tenant/engagements/{engagementUuid}/phones.
func (h *ClientsHandler) CreatePhone(w http.ResponseWriter, r *http.Request) {
	if !h.phonesReady(w, r) {
		return
	}
	ctx := r.Context()
	e := engagementctx.Must(ctx)
	in, ok := decodePhoneInput(w, r)
	if !ok {
		return
	}
	v, details := validatePhoneInput(in, true)
	if len(details) > 0 {
		response.ValidationError(w, r, details)
		return
	}
	if v.Role == "" {
		v.Role = PhoneRoleOther
	}
	org, tp := e.OrganizationID, e.TaxpayerID
	if _, err := h.Phones.FindTaxpayerPhoneByNumber(ctx, db.FindTaxpayerPhoneByNumberParams{OrganizationID: org, TaxpayerID: tp, Number: v.Number}); err == nil {
		response.Conflict(w, r, CodePhoneExists, "Bu numara mükellefte zaten kayıtlı.")
		return
	} else if !errors.Is(err, pgx.ErrNoRows) {
		response.InternalErr(w, r, err, "Could not save the phone")
		return
	}
	n, err := h.Phones.CountTaxpayerPhones(ctx, db.CountTaxpayerPhonesParams{OrganizationID: org, TaxpayerID: tp})
	if err != nil {
		response.InternalErr(w, r, err, "Could not save the phone")
		return
	}
	if n >= MaxTaxpayerPhones {
		response.Conflict(w, r, CodePhoneLimit, "Bir mükellefe en çok 20 telefon eklenebilir.")
		return
	}
	wa := true
	if in.WhatsAppEnabled != nil {
		wa = *in.WhatsAppEnabled
	}
	primary := in.IsPrimary != nil && *in.IsPrimary
	if primary {
		if err := h.Phones.ClearTaxpayerPrimaryPhone(ctx, db.ClearTaxpayerPrimaryPhoneParams{OrganizationID: org, TaxpayerID: tp}); err != nil {
			response.InternalErr(w, r, err, "Could not save the phone")
			return
		}
	}
	uid := currentUser(ctx)
	if _, err := h.Phones.InsertTaxpayerPhone(ctx, db.InsertTaxpayerPhoneParams{
		OrganizationID: org, TaxpayerID: tp, Number: v.Number, Label: v.Label, Role: v.Role,
		IsPrimary: primary, WhatsappEnabled: wa, CreatedBy: pgtype.Int8{Int64: uid, Valid: uid > 0},
	}); err != nil {
		response.InternalErr(w, r, err, "Could not save the phone")
		return
	}
	if err := settlePrimary(ctx, h.Phones, e); err != nil {
		response.InternalErr(w, r, err, "Could not save the phone")
		return
	}
	h.auditPhone(r, e, ActionPhoneAdded, map[string]any{"number": v.Number, "role": v.Role, "whatsapp_enabled": wa, "is_primary": primary})
	h.writePhones(w, r, e, http.StatusCreated)
}

func (h *ClientsHandler) phoneFromPath(w http.ResponseWriter, r *http.Request, e engagementctx.Scope) (db.GetTaxpayerPhoneRow, bool) {
	id, err := uuid.Parse(r.PathValue("phoneUuid"))
	if err != nil {
		response.BadRequest(w, r, response.CodeValidationError, "phoneUuid is invalid")
		return db.GetTaxpayerPhoneRow{}, false
	}
	row, err := h.Phones.GetTaxpayerPhone(r.Context(), db.GetTaxpayerPhoneParams{OrganizationID: e.OrganizationID, TaxpayerID: e.TaxpayerID, Uuid: id})
	if errors.Is(err, pgx.ErrNoRows) {
		response.NotFound(w, r, "Phone not found")
		return row, false
	}
	if err != nil {
		response.InternalErr(w, r, err, "Could not load the phone")
		return row, false
	}
	return row, true
}

// UpdatePhone: PATCH /v1/tenant/engagements/{engagementUuid}/phones/{phoneUuid}.
func (h *ClientsHandler) UpdatePhone(w http.ResponseWriter, r *http.Request) {
	if !h.phonesReady(w, r) {
		return
	}
	ctx := r.Context()
	e := engagementctx.Must(ctx)
	cur, ok := h.phoneFromPath(w, r, e)
	if !ok {
		return
	}
	in, ok := decodePhoneInput(w, r)
	if !ok {
		return
	}
	v, details := validatePhoneInput(in, false)
	if len(details) > 0 {
		response.ValidationError(w, r, details)
		return
	}
	org, tp := e.OrganizationID, e.TaxpayerID
	next := db.UpdateTaxpayerPhoneParams{
		Number: cur.Number, Label: cur.Label, Role: cur.Role, WhatsappEnabled: cur.WhatsappEnabled,
		OrganizationID: org, TaxpayerID: tp, ID: cur.ID,
	}
	if in.Number != nil {
		next.Number = v.Number
	}
	if in.Label != nil {
		next.Label = v.Label
	}
	if in.Role != nil {
		next.Role = v.Role
	}
	if in.WhatsAppEnabled != nil {
		next.WhatsappEnabled = *in.WhatsAppEnabled
	}
	if next.Number != cur.Number {
		if _, err := h.Phones.FindTaxpayerPhoneByNumber(ctx, db.FindTaxpayerPhoneByNumberParams{OrganizationID: org, TaxpayerID: tp, Number: next.Number}); err == nil {
			response.Conflict(w, r, CodePhoneExists, "Bu numara mükellefte zaten kayıtlı.")
			return
		} else if !errors.Is(err, pgx.ErrNoRows) {
			response.InternalErr(w, r, err, "Could not save the phone")
			return
		}
	}
	if _, err := h.Phones.UpdateTaxpayerPhone(ctx, next); err != nil {
		response.InternalErr(w, r, err, "Could not save the phone")
		return
	}
	makeIt := in.IsPrimary != nil && *in.IsPrimary && !cur.IsPrimary
	if makeIt {
		if err := makePrimary(ctx, h.Phones, e, cur.ID); err != nil {
			response.InternalErr(w, r, err, "Could not save the phone")
			return
		}
	}
	if err := settlePrimary(ctx, h.Phones, e); err != nil {
		response.InternalErr(w, r, err, "Could not save the phone")
		return
	}
	changes := map[string]any{}
	if next.Number != cur.Number {
		changes["number"] = map[string]string{"from": cur.Number, "to": next.Number}
	}
	if next.Label != cur.Label {
		changes["label"] = map[string]string{"from": cur.Label, "to": next.Label}
	}
	if next.Role != cur.Role {
		changes["role"] = map[string]string{"from": cur.Role, "to": next.Role}
	}
	if next.WhatsappEnabled != cur.WhatsappEnabled {
		changes["whatsapp_enabled"] = map[string]bool{"from": cur.WhatsappEnabled, "to": next.WhatsappEnabled}
	}
	if makeIt {
		changes["is_primary"] = map[string]bool{"from": false, "to": true}
	}
	if len(changes) > 0 {
		h.auditPhone(r, e, ActionPhoneUpdated, map[string]any{"number": next.Number, "changes": changes})
	}
	h.writePhones(w, r, e, http.StatusOK)
}

// DeletePhone: DELETE /v1/tenant/engagements/{engagementUuid}/phones/{phoneUuid}.
// Only the phone row goes; if it was the primary, the oldest remaining number
// becomes primary.
func (h *ClientsHandler) DeletePhone(w http.ResponseWriter, r *http.Request) {
	if !h.phonesReady(w, r) {
		return
	}
	ctx := r.Context()
	e := engagementctx.Must(ctx)
	cur, ok := h.phoneFromPath(w, r, e)
	if !ok {
		return
	}
	if _, err := h.Phones.DeleteTaxpayerPhone(ctx, db.DeleteTaxpayerPhoneParams{OrganizationID: e.OrganizationID, TaxpayerID: e.TaxpayerID, ID: cur.ID}); err != nil {
		response.InternalErr(w, r, err, "Could not remove the phone")
		return
	}
	if err := settlePrimary(ctx, h.Phones, e); err != nil {
		response.InternalErr(w, r, err, "Could not remove the phone")
		return
	}
	h.auditPhone(r, e, ActionPhoneRemoved, map[string]any{"number": cur.Number, "was_primary": cur.IsPrimary})
	h.writePhones(w, r, e, http.StatusOK)
}

// PhoneOwner is a taxpayer of the office that has a number. Title and
// engagement are null when the caller may not see that taxpayer.
type PhoneOwner struct {
	EngagementUUID *uuid.UUID `json:"engagement_uuid"`
	TaxpayerUUID   *uuid.UUID `json:"taxpayer_uuid"`
	Title          *string    `json:"title"`
}

// PhoneOwners is the answer of GET /v1/tenant/taxpayer-phones/owners.
type PhoneOwners struct {
	Number  string       `json:"number"`
	Display string       `json:"display"`
	Owners  []PhoneOwner `json:"owners"`
}

// Owners: GET /v1/tenant/taxpayer-phones/owners?number=&exclude_engagement=.
// The taxpayers of the office that already have number ("bu numara başka
// mükellefte de kayıtlı" uyarısı). Names only within the office and only for
// taxpayers the caller may see; the others are counted without a name.
func (h *ClientsHandler) Owners(w http.ResponseWriter, r *http.Request) {
	if !h.phonesReady(w, r) {
		return
	}
	ctx := r.Context()
	s := orgctx.Must(ctx)
	q := r.URL.Query()
	number, ok := NormalizePhoneE164(q.Get("number"))
	if !ok {
		response.ValidationError(w, r, []response.Detail{{Field: "number", Code: CodePhoneInvalid,
			Message: "Telefon numarası geçersiz. Örnek: +90 555 000 00 01"}})
		return
	}
	p := db.ListTaxpayerPhoneOwnersParams{OrganizationID: s.ID, Number: number}
	if raw := strings.TrimSpace(q.Get("exclude_engagement")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			response.BadRequest(w, r, response.CodeValidationError, "exclude_engagement is invalid")
			return
		}
		p.ExcludeEngagement = pgtype.UUID{Bytes: id, Valid: true}
	}
	rows, err := h.Phones.ListTaxpayerPhoneOwners(ctx, p)
	if err != nil {
		response.InternalErr(w, r, err, "Could not look up the phone")
		return
	}
	out := PhoneOwners{Number: number, Display: DisplayPhone(number), Owners: make([]PhoneOwner, 0, len(rows))}
	for _, row := range rows {
		o := PhoneOwner{}
		if row.TaxpayerTitle.Valid {
			title := row.TaxpayerTitle.String
			o.Title = &title
			if row.TaxpayerUuid.Valid {
				id := uuid.UUID(row.TaxpayerUuid.Bytes)
				o.TaxpayerUUID = &id
			}
			if id, err := uuid.Parse(row.EngagementUuid); err == nil {
				o.EngagementUUID = &id
			}
		}
		out.Owners = append(out.Owners, o)
	}
	response.JSON(w, r, http.StatusOK, out)
}
