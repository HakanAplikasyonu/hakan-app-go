package repository

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/entegrator"
	invoicerepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/repository"
)

// applyHeldDocument finishes the integrator document whose UBL waited in
// the applied request (#1053, #1130): in the decision's transaction it is
// tied to the invoice, the invoice takes the document's integrator status
// and the warnings the normal path raises (mapping, POSSIBLE_DUPLICATE) are
// written. Requests of other sources have no such document.
func applyHeldDocument(ctx context.Context, tx pgx.Tx, cr db.ChangeRequest, pl Payload, res invoicerepo.SaveResult) error {
	if pl.AttachmentID <= 0 || pl.Invoice.UUID == "" {
		return nil
	}
	return entegrator.ApplyHeld(ctx, tx, cr.TaxpayerID, pl.Invoice, pl.AttachmentID, res)
}
