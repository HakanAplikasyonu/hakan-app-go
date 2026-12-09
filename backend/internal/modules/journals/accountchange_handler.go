package journals

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/periodq"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// Audit actions of the account change flow (#1154).
const (
	ActionAccountChangeApplied = "journal_account_change.applied"
	ActionAccountChangeUndone  = "journal_account_change.undone"
)

// listAccountChanges: GET .../journal-account-changes[?period=YYYY-MM].
func (h *Handler) listAccountChanges(w http.ResponseWriter, r *http.Request) {
	period := strings.TrimSpace(r.URL.Query().Get("period"))
	if period != "" && !periodq.Valid(period) {
		response.BadRequest(w, r, "INVALID_PERIOD", "period must be YYYY-MM")
		return
	}
	items, err := h.svc.AccountChanges(r.Context(), engagementctx.Must(r.Context()), period)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, map[string]any{"items": items})
}

// proposeAccountChange: POST .../journal-account-changes {period, kind,
// account_prefix, text, target_account}. Records the proposal; nothing
// changes until it is applied.
func (h *Handler) proposeAccountChange(w http.ResponseWriter, r *http.Request) {
	var in AccountChangeInput
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&in); err != nil {
		response.BadRequest(w, r, "INVALID_BODY", `body must be {"period": "YYYY-MM", "target_account": "770.01", …}`)
		return
	}
	p, _ := authctx.PrincipalFrom(r.Context())
	v, err := h.svc.ProposeAccountChange(r.Context(), engagementctx.Must(r.Context()), p.UserInternal, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusCreated, v)
}

// getAccountChange: GET .../journal-account-changes/{changeUuid}.
func (h *Handler) getAccountChange(w http.ResponseWriter, r *http.Request) {
	id, ok := pathUUID(w, r, "changeUuid")
	if !ok {
		return
	}
	v, err := h.svc.AccountChangeDetail(r.Context(), engagementctx.Must(r.Context()), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	response.JSON(w, r, http.StatusOK, v)
}

// applyAccountChange: POST .../journal-account-changes/{changeUuid}/apply.
func (h *Handler) applyAccountChange(w http.ResponseWriter, r *http.Request) {
	h.runAccountChange(w, r, true)
}

// undoAccountChange: POST .../journal-account-changes/{changeUuid}/undo.
func (h *Handler) undoAccountChange(w http.ResponseWriter, r *http.Request) {
	h.runAccountChange(w, r, false)
}

func (h *Handler) runAccountChange(w http.ResponseWriter, r *http.Request, apply bool) {
	id, ok := pathUUID(w, r, "changeUuid")
	if !ok {
		return
	}
	sc := engagementctx.Must(r.Context())
	p, _ := authctx.PrincipalFrom(r.Context())
	var (
		v   AccountChange
		err error
	)
	action := ActionAccountChangeUndone
	if apply {
		action = ActionAccountChangeApplied
		v, err = h.svc.ApplyAccountChange(r.Context(), sc, p.UserInternal, id)
	} else {
		v, err = h.svc.UndoAccountChange(r.Context(), sc, p.UserInternal, id)
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if h.audit != nil {
		actorID := p.UserInternal
		count := v.AppliedCount
		if !apply {
			count = v.UndoneCount
		}
		h.audit.Record(r.Context(), &actorID, action, "journal_account_change", &id, map[string]any{
			"engagement_uuid": sc.UUID.String(), "period": v.Period, "target_account": v.TargetAccount,
			"filter": v.Filter, "line_count": v.LineCount, "count": count, "request": v.Request,
		}, r)
	}
	response.JSON(w, r, http.StatusOK, v)
}
