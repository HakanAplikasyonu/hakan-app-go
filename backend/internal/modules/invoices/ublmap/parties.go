package ublmap

import (
	"errors"
	"fmt"

	ubltr "github.com/furkanmeclis/go-ubltr"
	"github.com/furkanmeclis/go-ubltr/schema/ubltr121/invoice"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/model"
)

// ErrNoBuyerTaxID: the buyer has no VKN / TCKN on the invoice (a foreign
// buyer).
var ErrNoBuyerTaxID = errors.New("ublmap: the buyer has no VKN / TCKN")

// ReadDocument maps an invoice as its buyer sees it, for a caller that does
// not know the taxpayer yet: the counterparty is the seller; buyer is the
// other side. It stores nothing and must not be used to store an invoice
// (the taxpayer's own side is not checked).
func ReadDocument(data []byte) (inv model.Invoice, buyer model.Party, err error) {
	var doc invoice.Invoice
	if err := ubltr.Unmarshal(data, &doc); err != nil {
		return model.Invoice{}, model.Party{}, fmt.Errorf("ublmap: unmarshal: %w", err)
	}
	ids := partyTaxIDs(&doc.AccountingCustomerParty.Party)
	if len(ids) == 0 {
		return model.Invoice{}, model.Party{}, ErrNoBuyerTaxID
	}
	res, err := Map(&doc, data, Options{OwnTaxID: ids[0], Direction: model.DirectionIncoming})
	if err != nil {
		return model.Invoice{}, model.Party{}, err
	}
	m := &mapper{inv: &doc, res: &Result{}}
	return res.Invoice, m.party(&doc.AccountingCustomerParty.Party), nil
}
