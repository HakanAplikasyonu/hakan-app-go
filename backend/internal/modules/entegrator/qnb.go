package entegrator

import (
	"math"

	"github.com/furkanmeclis/go-ubltr/provider"

	// QNB eFinans connectorService / EarsivWebService SOAP client (in-house,
	// ./qnb); registers "qnb". DOĞRULANMADI: operation names and bodies are
	// partly guesses until QNB eFinans provides a test user, the WSDL and
	// the user guide. An answer the client cannot read is an error
	// (qnb.CodeUnexpectedResponse), never an empty listing. The web-service
	// user and password come from the vault; the VKN is the taxpayer's own.
	// Not on the schedule (ScheduledIntegrators) until verified.
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/entegrator/qnb"
)

func init() {
	// The listing goes one day per call (Page.Next is the next day) and has
	// no known page size: the limit is left open, like Sovos.
	RegisterListProfile(qnb.Name, ListProfile{PageSize: math.MaxInt32})
	// The status vocabulary (durum) is unknown: keep the document active and
	// mark the status unverified.
	RegisterStatusTable(qnb.Name, func(d provider.DocumentInfo) (Normalized, bool) {
		if d.Status == provider.StatusUnknown || d.Status == "" {
			return Normalized{Status: StatusActive, Warnings: []string{WarnStatusUnverified}}, true
		}
		return Normalized{}, false
	})
}
