package handler

import (
	"net/http"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// ActionReceiptRuleDecided is the audit action of a receipt rule candidate
// decision (#780).
const ActionReceiptRuleDecided = "receipt.rule_decided"

// ReceiptRuleCandidates: GET .../receipt-rule-candidates — open candidates
// and the accepted receipt rules.
func (h *Handler) ReceiptRuleCandidates(w http.ResponseWriter, r *http.Request) {
	sc := engagementctx.Must(r.Context())
	cs, err := h.svc.ReceiptRuleCandidates(r.Context(), sc)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	rules, err := h.svc.ReceiptRules(r.Context(), sc)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, map[string]any{"items": cs, "rules": rules})
}

// DecideReceiptRule: POST .../receipt-rule-candidates {vendor_tax_number,
// vendor_name, account_code, decision: accepted|rejected}.
func (h *Handler) DecideReceiptRule(w http.ResponseWriter, r *http.Request) {
	var in usecase.ReceiptRuleDecision
	if !decode(w, r, &in) {
		return
	}
	sc := engagementctx.Must(r.Context())
	v, err := h.svc.DecideReceiptRule(r.Context(), sc, userID(r), in)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	if h.audit != nil {
		actor := userID(r)
		h.audit.Record(r.Context(), &actor, ActionReceiptRuleDecided, "engagement", &sc.UUID, map[string]any{
			"vendor_tax_number": v.VendorTaxNumber, "account_code": v.AccountCode, "decision": in.Decision,
		}, r)
	}
	response.JSON(w, r, http.StatusOK, v)
}
