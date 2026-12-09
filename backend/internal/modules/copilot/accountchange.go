package copilot

// Cümleden hesap kodu değişiklik önerisi (#1154, yapay zekâ iş parçacıkları
// dilim 2). Kullanıcı Co-pilot komut çubuğuna ya da hesap değişikliği
// paneline "bu mükellefin ekim masraf fişlerinde 770 ile başlayan kırtasiye
// satırlarını 760.01'e al" gibi bir cümle yazar; model süzgeci
// propose_account_change aracıyla doldurur. Araç argümanları sunucuda
// çözer (mükellef, dönem, hedef kod, mevcut kodun öneki) ve yalnız mevcut
// öneri servisini çağırır: öneri kaydedilir, hiçbir satır değişmez. Onay ve
// geri alma bugünkü panelde, kullanıcının düğmesiyle olur. Bir şey belirsizse
// araç tahmin etmez, kullanıcıya soru döner. Luca'ya yazma, mesaj gönderme
// yoktur.

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	aitools "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/tools"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/journals"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
)

// Tool names.
const (
	ToolProposeAccountChange = "propose_account_change"
	ToolLookupAccountPlan    = "lookup_account_plan"
)

// AccountChanger is the part of the journals service the account change
// tools use. ProposeAccountChange only records a proposal.
type AccountChanger interface {
	ProposeAccountChange(ctx context.Context, scope engagementctx.Scope, actorID int64, in journals.AccountChangeInput) (journals.AccountChange, error)
	CheckAccountTarget(ctx context.Context, scope engagementctx.Scope, code string) ([]string, error)
	SearchAccountPlan(ctx context.Context, scope engagementctx.Scope, q string, leafOnly bool, limit int32) ([]journals.PlanAccount, error)
}

// planLookup is what the argument resolution reads from the account plan.
type planLookup interface {
	CheckAccountTarget(ctx context.Context, scope engagementctx.Scope, code string) ([]string, error)
	SearchAccountPlan(ctx context.Context, scope engagementctx.Scope, q string, leafOnly bool, limit int32) ([]journals.PlanAccount, error)
}

// Questions the tool asks back instead of guessing (ACCOUNT_CHANGE_QUESTION
// notes carry one).
const (
	// AskTaxpayer: several taxpayers, none named.
	AskTaxpayer = "TAXPAYER_NEEDED"
	// AskTaxpayerAmbiguous: the name fits several taxpayers (options).
	AskTaxpayerAmbiguous = "TAXPAYER_AMBIGUOUS"
	// AskTaxpayerNotFound: no taxpayer of the user fits the name.
	AskTaxpayerNotFound = "TAXPAYER_NOT_FOUND"
	// AskPrefix: the sentence names no current account code; without it
	// cash, bank and VAT lines would be swept along.
	AskPrefix = "PREFIX_NEEDED"
	// AskPrefixAmbiguous: several current codes fit (options).
	AskPrefixAmbiguous = "PREFIX_AMBIGUOUS"
	// AskTarget: no target code or name.
	AskTarget = "TARGET_NEEDED"
	// AskTargetAmbiguous: the target name fits several accounts (options).
	AskTargetAmbiguous = "TARGET_AMBIGUOUS"
	// AskTargetNotFound: no account of the plan has that name.
	AskTargetNotFound = "TARGET_NOT_FOUND"
	// AskTargetNotInPlan: the code is not in the plan (options: close ones).
	AskTargetNotInPlan = "TARGET_NOT_IN_PLAN"
	// AskTargetParent: the code has sub accounts (options: the sub accounts).
	AskTargetParent = "TARGET_IS_PARENT"
	// AskNoLines: no draft line matches the filter.
	AskNoLines = "NO_LINES"
	// AskTooManyLines: more lines match than one change may hold.
	AskTooManyLines = "TOO_MANY_LINES"
)

// maxOptions bounds the candidates of a question.
const maxOptions = 8

// Question is what the tool asks the user.
type Question struct {
	Reason  string   `json:"question"`
	Options []string `json:"options,omitempty"`
}

// accountChangeArgs is the tool input.
type accountChangeArgs struct {
	Taxpayer           string `json:"taxpayer"`
	Period             string `json:"period"`
	Kind               string `json:"kind"`
	AccountPrefix      string `json:"account_prefix"`
	CurrentAccountName string `json:"current_account_name"`
	Text               string `json:"text"`
	TargetAccount      string `json:"target_account"`
	TargetName         string `json:"target_name"`
}

// changeEnv is what the resolution knows besides the arguments.
type changeEnv struct {
	OrganizationID int64
	Sentence       string
	// Refs are the engagements the user reaches (one when the panel of a
	// taxpayer asked).
	Refs []EngagementRef
	Now  time.Time
	// DefaultPeriod: the period on the user's screen, else the month being
	// closed.
	DefaultPeriod string
}

// resolveTaxpayer finds the engagement the arguments name: by tax id, by
// the words of the title, else by the sentence. Several fits or none are
// asked back.
func resolveTaxpayer(name string, env changeEnv) (EngagementRef, *Question) {
	if len(env.Refs) == 1 {
		return env.Refs[0], nil
	}
	name = strings.TrimSpace(name)
	if name != "" {
		for _, e := range env.Refs {
			if e.TaxpayerTaxID != "" && e.TaxpayerTaxID == name {
				return e, nil
			}
		}
	}
	var found []EngagementRef
	if name != "" {
		found = matchEngagements(name, env.Refs)
		if len(found) == 0 {
			// Every word of the name in the title ("atlas gıda").
			want := words(name)
			for _, e := range env.Refs {
				title := Fold(e.TaxpayerTitle)
				ok := len(want) > 0
				for _, w := range want {
					ok = ok && strings.Contains(title, w)
				}
				if ok {
					found = append(found, e)
				}
			}
		}
	} else {
		found = matchEngagements(env.Sentence, env.Refs)
	}
	switch {
	case len(found) == 1:
		return found[0], nil
	case len(found) > 1:
		q := &Question{Reason: AskTaxpayerAmbiguous}
		for _, e := range found {
			if len(q.Options) == maxOptions {
				break
			}
			q.Options = append(q.Options, e.TaxpayerTitle)
		}
		return EngagementRef{}, q
	case name != "":
		return EngagementRef{}, &Question{Reason: AskTaxpayerNotFound}
	}
	return EngagementRef{}, &Question{Reason: AskTaxpayer}
}

// resolvePeriod reads the period phrase ("2026-10", "ekim", "geçen ay"),
// else the sentence, else the default period.
func resolvePeriod(phrase string, env changeEnv) string {
	if p := strings.TrimSpace(phrase); ValidPeriod(p) {
		return p
	}
	if p := ParsePeriod(phrase, env.Now); p != "" {
		return p
	}
	if p := ParsePeriod(env.Sentence, env.Now); p != "" {
		return p
	}
	if env.DefaultPeriod != "" {
		return env.DefaultPeriod
	}
	return DefaultPeriod(env.Now)
}

var (
	codeTokenRe = regexp.MustCompile(`[0-9]+(?:\.[0-9A-Za-z]+)*`)
	targetRe    = regexp.MustCompile(`^[0-9]{3}(\.[0-9A-Za-z]+)*$`)
	prefixRe    = regexp.MustCompile(`^[0-9]{3}[0-9A-Za-z.]*$`)
	xsRe        = regexp.MustCompile(`^[xX]+$`)
)

// codeTokens are the account codes a sentence names ("770", "760.01"):
// numbers whose first group has three digits; years, dates and tax ids
// are not codes, nor placeholders like "770.xx".
func codeTokens(sentence string) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range codeTokenRe.FindAllString(sentence, -1) {
		parts := strings.Split(t, ".")
		if len(parts[0]) != 3 {
			continue
		}
		ok := true
		for _, p := range parts[1:] {
			ok = ok && !xsRe.MatchString(p)
		}
		if ok && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

func accountOption(a journals.PlanAccount) string {
	if a.Name == "" {
		return a.Code
	}
	return a.Code + " " + a.Name
}

func accountOptions(as []journals.PlanAccount) []string {
	out := []string{}
	for _, a := range as {
		if len(out) == maxOptions {
			break
		}
		out = append(out, accountOption(a))
	}
	return out
}

// resolveTarget checks the target code against the plan. A code counts
// only when the sentence writes it, and is checked as it is; otherwise the
// target is found by name among the plan's leaf accounts. Nothing is picked for the user: a
// name that fits several accounts, a code missing from the plan or a
// group code is asked back with the close accounts as options.
func resolveTarget(ctx context.Context, plan planLookup, scope engagementctx.Scope, a accountChangeArgs, tokens []string) (string, []string, *Question, error) {
	code := strings.TrimSpace(a.TargetAccount)
	name := strings.TrimSpace(a.TargetName)
	inSentence := false
	for _, t := range tokens {
		inSentence = inSentence || t == code
	}
	if code != "" && targetRe.MatchString(code) && inSentence {
		warnings, err := plan.CheckAccountTarget(ctx, scope, code)
		switch {
		case errors.Is(err, journals.ErrAccountNotInPlan):
			q := firstNonEmpty(name, a.Text)
			var close []journals.PlanAccount
			if q != "" {
				if close, err = plan.SearchAccountPlan(ctx, scope, q, true, maxOptions); err != nil {
					return "", nil, nil, err
				}
			}
			if len(close) == 0 {
				if close, err = plan.SearchAccountPlan(ctx, scope, code[:3], true, maxOptions); err != nil {
					return "", nil, nil, err
				}
			}
			return "", nil, &Question{Reason: AskTargetNotInPlan, Options: accountOptions(close)}, nil
		case errors.Is(err, journals.ErrAccountIsParent):
			subs, err := plan.SearchAccountPlan(ctx, scope, code+".", true, maxOptions)
			if err != nil {
				return "", nil, nil, err
			}
			return "", nil, &Question{Reason: AskTargetParent, Options: accountOptions(subs)}, nil
		case err != nil:
			return "", nil, nil, err
		}
		return code, warnings, nil, nil
	}
	if name == "" {
		return "", nil, &Question{Reason: AskTarget}, nil
	}
	found, err := plan.SearchAccountPlan(ctx, scope, name, true, maxOptions+1)
	if err != nil {
		return "", nil, nil, err
	}
	switch len(found) {
	case 0:
		return "", nil, &Question{Reason: AskTargetNotFound}, nil
	case 1:
		return found[0].Code, []string{}, nil, nil
	}
	return "", nil, &Question{Reason: AskTargetAmbiguous, Options: accountOptions(found)}, nil
}

// resolvePrefix finds the start of the current code. It is never made up:
// the model's prefix stands only when the sentence writes that code (or a
// shorter start of it); else the one code the sentence writes besides the
// target; else the account the sentence names, found in the plan. Without
// any of these the user is asked.
func resolvePrefix(ctx context.Context, plan planLookup, scope engagementctx.Scope, a accountChangeArgs, sentence, target string, tokens []string) (string, *Question, error) {
	var named []string
	for _, t := range tokens {
		if t != target && t != strings.TrimSpace(a.TargetAccount) {
			named = append(named, t)
		}
	}
	if p := strings.TrimSpace(a.AccountPrefix); p != "" && prefixRe.MatchString(p) {
		for _, t := range named {
			if p == t || strings.HasPrefix(p, t) {
				return p, nil, nil
			}
		}
	}
	switch {
	case len(named) == 1:
		return named[0], nil, nil
	case len(named) > 1:
		if len(named) > maxOptions {
			named = named[:maxOptions]
		}
		return "", &Question{Reason: AskPrefixAmbiguous, Options: named}, nil
	}
	name := strings.TrimSpace(a.CurrentAccountName)
	if name == "" || !strings.Contains(Fold(sentence), Fold(name)) {
		return "", &Question{Reason: AskPrefix}, nil
	}
	found, err := plan.SearchAccountPlan(ctx, scope, name, false, maxOptions+1)
	if err != nil {
		return "", nil, err
	}
	switch len(found) {
	case 0:
		return "", &Question{Reason: AskPrefix}, nil
	case 1:
		return found[0].Code, nil, nil
	}
	return "", &Question{Reason: AskPrefixAmbiguous, Options: accountOptions(found)}, nil
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return ""
}

func scopeOf(organizationID int64, e EngagementRef) engagementctx.Scope {
	return engagementctx.Scope{ID: e.ID, UUID: e.UUID, OrganizationID: organizationID, TaxpayerID: e.TaxpayerID,
		TaxpayerUUID: e.TaxpayerUUID, Status: engagementctx.StatusActive}
}

// AccountChangeOutcome is what the tool did in one planning run.
type AccountChangeOutcome struct {
	EngagementUUID uuid.UUID
	TaxpayerTitle  string
	Period         string
	// Change is set when a proposal was recorded.
	Change *journals.AccountChange
	// Question is set when the user has to answer first.
	Question *Question
}

// accountChangeState collects the outcome of the run (the tool may be
// called from the loop only; one proposal or one question per run).
type accountChangeState struct {
	mu  sync.Mutex
	out *AccountChangeOutcome
}

func (s *accountChangeState) get() *AccountChangeOutcome {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.out
}

func (s *accountChangeState) set(o AccountChangeOutcome) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.out = &o
}

var kindEnum = func() []any {
	out := []any{""}
	for _, k := range journals.PreviewKinds {
		out = append(out, k)
	}
	return out
}()

// proposeAccountChangeTool records an account change proposal; it never
// applies one. Its kind is read for the loop: like propose_plan it only
// records something for the user's approval (design §7), and it needs the
// journal write permission the apply button needs.
type proposeAccountChangeTool struct {
	ac    AccountChanger
	env   changeEnv
	state *accountChangeState
}

func (t *proposeAccountChangeTool) Spec() aitools.Spec {
	return aitools.Spec{
		Name: ToolProposeAccountChange,
		Description: "Propose moving the account code of the taxpayer's draft journal lines that match a filter to one target account. " +
			"Nothing changes: the server records the proposal and the user sees every line before and after, then approves or drops it. " +
			"The server resolves the taxpayer, the period and the codes; when something is unclear it returns a question for the user instead of guessing.",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{
			"taxpayer":             map[string]any{"type": "string", "maxLength": 120, "description": "Taxpayer name words or tax id as the user wrote it; empty when the user named none."},
			"period":               map[string]any{"type": "string", "maxLength": 40, "description": "YYYY-MM or the user's words (ekim, geçen ay); empty for the period on screen."},
			"kind":                 map[string]any{"type": "string", "enum": kindEnum, "description": "Document kind of the vouchers: expense = masraf fişi, purchase_invoice = alış faturası, sales_invoice = satış faturası, z_report, bank, other; empty = all."},
			"account_prefix":       map[string]any{"type": "string", "maxLength": 64, "description": "Start of the lines' current account code exactly as the user wrote it (e.g. 770). Never invent one."},
			"current_account_name": map[string]any{"type": "string", "maxLength": 100, "description": "Name of the current account when the user named it by name instead of a code."},
			"text":                 map[string]any{"type": "string", "maxLength": 100, "description": "A word the line or voucher description contains (e.g. kırtasiye); empty for none."},
			"target_account":       map[string]any{"type": "string", "maxLength": 64, "description": "Target account code as the user wrote it (e.g. 760.01)."},
			"target_name":          map[string]any{"type": "string", "maxLength": 100, "description": "Words of the target account's name when the user gave no code."},
		}},
		Permissions: []string{rbac.PermTenantJournalsWrite},
		Kind:        aitools.KindRead,
	}
}

func (t *proposeAccountChangeTool) ask(e EngagementRef, period string, q *Question) aitools.Result {
	t.state.set(AccountChangeOutcome{EngagementUUID: e.UUID, TaxpayerTitle: e.TaxpayerTitle, Period: period, Question: q})
	return aitools.JSONResult(map[string]any{
		"status": "needs_user", "question": q.Reason, "options": q.Options,
		"instruction": "Do not guess and do not call propose_account_change again. Call propose_plan with no steps and ask the user this question in message, in Turkish.",
	})
}

func (t *proposeAccountChangeTool) Run(ctx context.Context, env aitools.Env, input json.RawMessage) (aitools.Result, error) {
	if t.state.get() != nil {
		return aitools.ErrorResult("Already handled in this command. Call propose_plan with no steps and stop."), nil
	}
	var a accountChangeArgs
	if err := json.Unmarshal(input, &a); err != nil {
		return aitools.ErrorResult("invalid input"), nil
	}
	e, q := resolveTaxpayer(a.Taxpayer, t.env)
	if q != nil {
		return t.ask(EngagementRef{}, "", q), nil
	}
	period := resolvePeriod(a.Period, t.env)
	scope := scopeOf(t.env.OrganizationID, e)
	tokens := codeTokens(t.env.Sentence)
	target, _, q, err := resolveTarget(ctx, t.ac, scope, a, tokens)
	if err != nil {
		return aitools.Result{}, err
	}
	if q != nil {
		return t.ask(e, period, q), nil
	}
	prefix, q, err := resolvePrefix(ctx, t.ac, scope, a, t.env.Sentence, target, tokens)
	if err != nil {
		return aitools.Result{}, err
	}
	if q != nil {
		return t.ask(e, period, q), nil
	}
	in := journals.AccountChangeInput{
		AccountChangeFilter: journals.AccountChangeFilter{Period: period, Kind: strings.TrimSpace(a.Kind), AccountPrefix: prefix, Text: strings.TrimSpace(a.Text)},
		TargetAccount:       target,
		Request: &journals.AccountChangeRequest{Source: journals.RequestSourceCopilot, Sentence: t.env.Sentence,
			Tool: ToolProposeAccountChange, Args: append(json.RawMessage(nil), input...)},
	}
	ch, err := t.ac.ProposeAccountChange(ctx, scope, env.UserID, in)
	switch {
	case errors.Is(err, journals.ErrNoMatchingLines):
		return t.ask(e, period, &Question{Reason: AskNoLines}), nil
	case errors.Is(err, journals.ErrTooManyLines):
		return t.ask(e, period, &Question{Reason: AskTooManyLines}), nil
	case errors.Is(err, journals.ErrPrefixRequired):
		return t.ask(e, period, &Question{Reason: AskPrefix}), nil
	case errors.Is(err, journals.ErrAccountNotInPlan):
		return t.ask(e, period, &Question{Reason: AskTargetNotInPlan}), nil
	case errors.Is(err, journals.ErrAccountIsParent):
		return t.ask(e, period, &Question{Reason: AskTargetParent}), nil
	case errors.Is(err, journals.ErrInvalid):
		return aitools.ErrorResult(err.Error()), nil
	case err != nil:
		return aitools.Result{}, err
	}
	t.state.set(AccountChangeOutcome{EngagementUUID: e.UUID, TaxpayerTitle: e.TaxpayerTitle, Period: period, Change: &ch})
	return aitools.JSONResult(map[string]any{
		"status": "proposed", "taxpayer": e.TaxpayerTitle, "period": period, "lines": ch.LineCount,
		"skipped_not_draft": ch.SkippedCount, "from_prefix": prefix, "target_account": ch.TargetAccount, "target_name": ch.TargetName,
		"instruction": "The proposal is recorded and shown to the user, who approves it; nothing changed. Call propose_plan with no steps and a one sentence message.",
	}), nil
}

// lookupAccountPlanTool searches the taxpayer's account plan.
type lookupAccountPlanTool struct {
	ac  AccountChanger
	env changeEnv
}

func (t *lookupAccountPlanTool) Spec() aitools.Spec {
	return aitools.Spec{
		Name:        ToolLookupAccountPlan,
		Description: "Search the taxpayer's account plan by the start of a code (770) or a word of the account name (kırtasiye). Returns at most 20 accounts; leaf = a line may use it.",
		InputSchema: map[string]any{"type": "object", "required": []any{"query"}, "properties": map[string]any{
			"taxpayer": map[string]any{"type": "string", "maxLength": 120},
			"query":    map[string]any{"type": "string", "minLength": 1, "maxLength": 100},
		}},
		Permissions: []string{rbac.PermTenantJournalsRead},
		Kind:        aitools.KindRead,
	}
}

func (t *lookupAccountPlanTool) Run(ctx context.Context, _ aitools.Env, input json.RawMessage) (aitools.Result, error) {
	var in struct {
		Taxpayer string `json:"taxpayer"`
		Query    string `json:"query"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return aitools.ErrorResult("invalid input"), nil
	}
	e, q := resolveTaxpayer(in.Taxpayer, t.env)
	if q != nil {
		return aitools.JSONResult(map[string]any{"status": "needs_user", "question": q.Reason, "options": q.Options}), nil
	}
	found, err := t.ac.SearchAccountPlan(ctx, scopeOf(t.env.OrganizationID, e), in.Query, false, 20)
	if err != nil {
		return aitools.Result{}, err
	}
	return aitools.JSONResult(map[string]any{"taxpayer": e.TaxpayerTitle, "accounts": found}), nil
}

// accountChangePrompt is added to the planner's prompt when the account
// change tools are offered.
const accountChangePrompt = `
Account code changes (değişiklik önerisi):
- When the user asks to move journal lines to another account ("770 ile başlayan kırtasiye satırlarını 760.01'e al"),
  call propose_account_change once with the filter as the user wrote it. It only records a proposal that the user
  approves on screen; nothing changes. Do not use plan steps for it.
- Copy codes exactly as written; never invent account_prefix. If the user wrote no current code, leave it empty
  (or give current_account_name when the user named the current account by name): the server asks the user.
- If the user gave a target name instead of a code, put it in target_name; you may check the plan with lookup_account_plan.
- If the tool answers needs_user, do not guess: call propose_plan with no steps and ask the question in message.
`

// accountChangeNotes turns the run's outcome into plan notes.
func accountChangeNotes(o *AccountChangeOutcome) []Note {
	if o == nil {
		return nil
	}
	n := Note{TaxpayerTitle: o.TaxpayerTitle, Period: o.Period}
	if o.EngagementUUID != uuid.Nil {
		id := o.EngagementUUID
		n.EngagementUUID = &id
	}
	if o.Change != nil {
		id := o.Change.UUID
		n.Code, n.ChangeUUID, n.Count, n.Target = NoteAccountChange, &id, o.Change.LineCount, o.Change.TargetAccount
		return []Note{n}
	}
	if o.Question != nil {
		n.Code, n.Question, n.Options = NoteAccountChangeQuestion, o.Question.Reason, o.Question.Options
		return []Note{n}
	}
	return nil
}

// errNoAccountChange: the panel's sentence produced neither a proposal nor
// a question.
var errNoAccountChange = errors.New("copilot: the sentence was not understood as an account change")
