package posting

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/engine"
)

// ErrNeedsSubAccount: the account is a group (main) account; a journal
// line takes one of its sub accounts (#1167). A bare 120 / 320 names no
// customer or supplier.
var ErrNeedsSubAccount = errors.New("posting: pick a sub account of this main account")

// CodeNeedsSubAccount is the API error code of ErrNeedsSubAccount.
const CodeNeedsSubAccount = "BANK_POSTING_NEEDS_SUB_ACCOUNT"

// mainNames are the Tek Düzen names of the cari main accounts: a bare main
// account is shown with its own name, never with the counterparty's.
var mainNames = map[string]string{
	"120": "Alıcılar", "121": "Alacak senetleri", "126": "Verilen depozito ve teminatlar",
	"131": "Ortaklardan alacaklar", "136": "Diğer çeşitli alacaklar", "159": "Verilen sipariş avansları",
	"320": "Satıcılar", "321": "Borç senetleri", "326": "Alınan depozito ve teminatlar", "329": "Diğer ticari borçlar",
	"331": "Ortaklara borçlar", "335": "Personele borçlar", "336": "Diğer çeşitli borçlar", "340": "Alınan sipariş avansları",
}

// needsSubAccount decides from the engagement's account plan rows of the
// code's main account: a plan row that is not a leaf, or a code with sub
// accounts under it, is a group account. Without a plan (or a code the plan
// does not know) a bare cari main account (120, 320 …) is one, as it holds
// one sub account per counterparty. The second value is the plan's (or the
// Tek Düzen) name of a group account.
func needsSubAccount(code string, plan []engine.PlanAccount) (bool, string) {
	code = strings.TrimSpace(code)
	name := mainNames[code]
	for _, a := range plan {
		if a.Code == code {
			if !a.IsLeaf {
				return true, firstNonEmpty(a.Name, name)
			}
			return false, ""
		}
	}
	for _, a := range plan {
		if strings.HasPrefix(a.Code, code+".") {
			return true, name
		}
	}
	if len(code) == 3 && cariMain[code] {
		return true, name
	}
	return false, ""
}

// NeedsSubAccount reports whether code is a group account of the
// engagement's plan (see needsSubAccount) and its name.
func NeedsSubAccount(ctx context.Context, q *db.Queries, sub Subject, code string) (bool, string, error) {
	code = strings.TrimSpace(code)
	if len(code) < 3 {
		return false, "", nil
	}
	plan, err := cariPlan(ctx, q, sub, code[:3])
	if err != nil {
		return false, "", err
	}
	ok, name := needsSubAccount(code, plan)
	return ok, name, nil
}

// groupCache answers NeedsSubAccount once per code (a list page asks for
// the same few codes many times).
type groupCache map[string]struct {
	group bool
	name  string
}

func (c groupCache) check(ctx context.Context, q *db.Queries, sub Subject, code string) (bool, string, error) {
	if v, ok := c[code]; ok {
		return v.group, v.name, nil
	}
	group, name, err := NeedsSubAccount(ctx, q, sub, code)
	if err != nil {
		return false, "", err
	}
	c[code] = struct {
		group bool
		name  string
	}{group, name}
	return group, name, nil
}

// requireLeaf refuses a group account (ErrNeedsSubAccount).
func requireLeaf(ctx context.Context, q *db.Queries, sub Subject, code string) error {
	group, _, err := NeedsSubAccount(ctx, q, sub, code)
	if err != nil {
		return err
	}
	if group {
		return fmt.Errorf("%w: %s", ErrNeedsSubAccount, code)
	}
	return nil
}
