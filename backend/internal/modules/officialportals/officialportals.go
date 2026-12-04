// Package officialportals serves the "Resmi portallar" card of the mükellef
// panel (#957): links to the official sites a company uses itself.
//
// portals.json is the only place the addresses live; the web panel and the
// mobile app both read them from here. HAKAN only opens the site: it holds no
// password, fills in nothing and adds nothing to the address. parse refuses a
// list that breaks this.
//
// The office picks the portals it shows with the taxpayer_official_portals
// setting (organizations.settings, saved with PATCH /v1/tenant/settings):
// a list of keys. Missing: the defaults of the list. Empty: no card.
package officialportals

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/taxpayerctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// Setting is the office setting (organizations.settings) with the keys of the
// portals the office shows to its taxpayers.
const Setting = "taxpayer_official_portals"

//go:embed portals.json
var portalsJSON []byte

var catalogue = mustParse(portalsJSON)

// Text is a sentence in the two panel languages.
type Text struct {
	TR string `json:"tr"`
	EN string `json:"en"`
}

// Portal is one official site.
type Portal struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	Description Text   `json:"description"`
}

type entry struct {
	Portal
	Default bool `json:"default"`
}

// parse reads a portal list and checks every address: https, a .gov.tr host,
// and nothing but the host and path (no user, port, query or fragment).
func parse(raw []byte) ([]entry, error) {
	var out []entry
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, e := range out {
		if e.Key == "" || e.Name == "" || e.Description.TR == "" || e.Description.EN == "" {
			return nil, fmt.Errorf("portal %q: key, name and both descriptions are required", e.Key)
		}
		if seen[e.Key] {
			return nil, fmt.Errorf("portal %q is listed twice", e.Key)
		}
		seen[e.Key] = true
		if err := checkURL(e.URL); err != nil {
			return nil, fmt.Errorf("portal %q: %w", e.Key, err)
		}
	}
	return out, nil
}

func checkURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if u.Scheme != "https" || !strings.HasSuffix(u.Hostname(), ".gov.tr") {
		return fmt.Errorf("%q is not an https .gov.tr address", raw)
	}
	if u.User != nil || u.Port() != "" || strings.ContainsAny(raw, "?#") {
		return fmt.Errorf("%q carries more than the address", raw)
	}
	return nil
}

func mustParse(raw []byte) []entry {
	out, err := parse(raw)
	if err != nil {
		panic("officialportals: " + err.Error())
	}
	return out
}

// OfficePortal is one portal with the office's choice.
type OfficePortal struct {
	Portal
	Shown bool `json:"shown"`
}

// ForOffice lists every portal in catalogue order with whether the office
// with these settings shows it. Unknown keys in the setting are ignored.
func ForOffice(settings []byte) []OfficePortal {
	var s map[string]json.RawMessage
	_ = json.Unmarshal(settings, &s)
	var keys []string
	chosen := false
	if raw, ok := s[Setting]; ok && json.Unmarshal(raw, &keys) == nil && keys != nil {
		chosen = true
	}
	picked := make(map[string]bool, len(keys))
	for _, k := range keys {
		picked[k] = true
	}
	out := make([]OfficePortal, 0, len(catalogue))
	for _, e := range catalogue {
		shown := e.Default
		if chosen {
			shown = picked[e.Key]
		}
		out = append(out, OfficePortal{Portal: e.Portal, Shown: shown})
	}
	return out
}

// Queries is the db subset the handler uses. *db.Queries implements it.
type Queries interface {
	GetActiveEngagementForTaxpayer(ctx context.Context, taxpayerID int64) (db.Engagement, error)
	GetOrganizationByID(ctx context.Context, id int64) (db.Organization, error)
}

// Handler serves the routes.
type Handler struct{ q Queries }

// NewHandler builds the handler.
func NewHandler(q Queries) *Handler { return &Handler{q: q} }

// OfficeList is the answer of the office route.
type OfficeList struct {
	Portals []OfficePortal `json:"portals"`
}

// TaxpayerList is the answer of the mükellef route.
type TaxpayerList struct {
	Portals []Portal `json:"portals"`
}

// Office: GET /v1/tenant/official-portals.
func (h *Handler) Office(w http.ResponseWriter, r *http.Request) {
	org, err := h.q.GetOrganizationByID(r.Context(), orgctx.Must(r.Context()).ID)
	if err != nil {
		response.InternalErr(w, r, err, "could not load the office settings")
		return
	}
	response.JSON(w, r, http.StatusOK, OfficeList{Portals: ForOffice(org.Settings)})
}

// Taxpayer: GET /v1/taxpayer/official-portals (behind X-Taxpayer). The
// company's current office decides; without one the defaults are shown.
func (h *Handler) Taxpayer(w http.ResponseWriter, r *http.Request) {
	s := taxpayerctx.Must(r.Context())
	var settings []byte
	eng, err := h.q.GetActiveEngagementForTaxpayer(r.Context(), s.ID)
	if err == nil {
		err = rls.ForOffice(r.Context(), eng.OrganizationID, s.ID, func(ctx context.Context) error {
			org, err := h.q.GetOrganizationByID(ctx, eng.OrganizationID)
			settings = org.Settings
			return err
		})
	} else if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	if err != nil {
		response.InternalErr(w, r, err, "could not load the office settings")
		return
	}
	out := TaxpayerList{Portals: []Portal{}}
	for _, p := range ForOffice(settings) {
		if p.Shown {
			out.Portals = append(out.Portals, p.Portal)
		}
	}
	response.JSON(w, r, http.StatusOK, out)
}
