package agenttasks

// Office consent and the runner computer (luca-ajan-sozlesme.md 1.3). There is
// no partnership with Luca: the helper signs in to the office's Luca account
// and transfers on its behalf only after someone in the office approves the
// consent screen on a desktop. Who, when, which text version and from which
// computer are stored. The Luca password never reaches the server; it stays
// in that computer's OS credential store. Without consent no agent can claim
// a task (409 CONSENT_REQUIRED).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
)

// RunnerOnlineWindow: the runner counts as online when it polled within this
// window (the helper polls every 10–15 s).
const RunnerOnlineWindow = 2 * time.Minute

var consentVersionRe = regexp.MustCompile(`^[0-9A-Za-z._-]{1,16}$`)

// Consent is the office's Luca helper consent.
type Consent struct {
	GivenAt     time.Time `json:"given_at"`
	GivenByName string    `json:"given_by_name"`
	AgentName   string    `json:"agent_name,omitempty"`
	TextVersion string    `json:"text_version"`
}

// Runner is the computer that polled for helper tasks last.
type Runner struct {
	AgentUUID  uuid.UUID  `json:"agent_uuid"`
	Name       string     `json:"name"`
	LastSeenAt *time.Time `json:"last_seen_at"`
	Online     bool       `json:"online"`
	// Helper is the helper's state from the runner's last heartbeat (null:
	// an older desktop that does not report it).
	Helper *HelperState `json:"helper"`
	// sgkMap is the SGK screen map the runner reported in its last
	// heartbeat (nil: an older desktop that does not report it).
	sgkMap *SGKMap
	// lucaMap is the runner's Luca screen map from its last heartbeat (nil:
	// an older desktop that does not report it).
	lucaMap *SGKMap
}

// SGKMap is the SGK screen map of the runner computer. Placeholder: the SGK
// screens were not introduced yet ("SGK ekranlarını tanıt"); the helper takes
// no SGK task.
type SGKMap struct {
	Version     string `json:"version"`
	Placeholder bool   `json:"placeholder"`
}

// HelperState is the Luca helper's state on the runner computer, from its
// last heartbeat (`stats.helper`). The panel explains a queued task with it.
type HelperState struct {
	// Enabled: "Yardımcıyı aç" is on (the helper polls for tasks).
	Enabled bool `json:"enabled"`
	// DiscoveryActive: "Luca ekranlarını tanıt" is open; transfers wait.
	DiscoveryActive bool `json:"discovery_active"`
	// LoginWait: the helper waits for the Luca sign-in in its window.
	LoginWait bool `json:"login_wait"`
	// MapPlaceholder: the runner's Luca screen map is a placeholder.
	MapPlaceholder bool `json:"map_placeholder"`
	// LoginRequired: the Luca sign-in waits for the accountant (the saved
	// sign-in did not work or a code is asked); the panel shows "Luca
	// girişi gerekiyor".
	LoginRequired bool `json:"login_required,omitempty"`
	// BrowserOpen: the helper's Edge window is open (nil: an older desktop
	// that does not report it).
	BrowserOpen *bool `json:"browser_open,omitempty"`
	// LastError is the last problem the helper showed its user (e.g. "Edge
	// kapandı"); the panel shows it as the reason when the runner drops.
	LastError string `json:"last_error,omitempty"`
}

// helperStateOf reads `stats.helper` of a heartbeat; anything else is nil.
func helperStateOf(heartbeat []byte) *HelperState {
	if len(heartbeat) == 0 {
		return nil
	}
	var hb struct {
		Helper *HelperState `json:"helper"`
	}
	if err := json.Unmarshal(heartbeat, &hb); err != nil {
		return nil
	}
	return hb.Helper
}

// sgkMapOf reads `stats.sgk_map` of a heartbeat; anything else is nil.
func sgkMapOf(heartbeat []byte) *SGKMap { return screenMapOf(heartbeat, "sgk_map") }

// lucaMapOf reads `stats.luca_map` of a heartbeat; anything else is nil.
func lucaMapOf(heartbeat []byte) *SGKMap { return screenMapOf(heartbeat, "luca_map") }

func screenMapOf(heartbeat []byte, key string) *SGKMap {
	if len(heartbeat) == 0 {
		return nil
	}
	var hb map[string]json.RawMessage
	if err := json.Unmarshal(heartbeat, &hb); err != nil {
		return nil
	}
	raw, ok := hb[key]
	if !ok {
		return nil
	}
	var m *SGKMap
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		return nil
	}
	if len(m.Version) > 64 {
		m.Version = m.Version[:64]
	}
	return m
}

// serverLucaMap is the server's own Luca map as a fallback when the runner
// does not report its map (an older desktop, or no runner yet: a helper
// with a placeholder map never polled before desktop beta.13). A
// placeholder there means no helper can take Luca tasks yet: the embedded
// map is a placeholder too. Nil when the server has no Luca map.
func serverLucaMap() *SGKMap {
	m, err := LoadHelperMap(ScreenSiteLuca)
	if err != nil {
		return nil
	}
	return &SGKMap{Version: m.Version, Placeholder: m.Placeholder}
}

// ConsentInput is POST /v1/tenant/desktop-helper-settings/luca-consent.
type ConsentInput struct {
	// AgentUUID is the desktop where the consent screen was approved
	// (optional).
	AgentUUID   uuid.UUID `json:"agent_uuid"`
	TextVersion string    `json:"text_version"`
}

func (s *Service) consentOf(ctx context.Context, sc Scope, r db.DesktopHelperSetting) (*Consent, error) {
	if !r.LucaConsentAt.Valid {
		return nil, nil
	}
	names, err := s.q.GetLucaConsentNames(ctx, sc.OrganizationID)
	if err != nil {
		return nil, err
	}
	return &Consent{
		GivenAt: r.LucaConsentAt.Time, GivenByName: names.GivenByName, AgentName: names.AgentName,
		TextVersion: r.LucaConsentTextVersion.String,
	}, nil
}

func (s *Service) lucaRunner(ctx context.Context, sc Scope) (*Runner, error) {
	r, err := s.q.GetLucaRunner(ctx, sc.OrganizationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := &Runner{AgentUUID: r.Uuid, Name: r.Name, LastSeenAt: tsPtr(r.HelperSeenAt), sgkMap: sgkMapOf(r.LastHeartbeat), lucaMap: lucaMapOf(r.LastHeartbeat), Helper: helperStateOf(r.LastHeartbeat)}
	if out.LastSeenAt != nil {
		out.Online = time.Since(*out.LastSeenAt) < RunnerOnlineWindow
	}
	return out, nil
}

// GiveConsent records the office's consent: the caller, now, the text
// version and the desktop. Giving it again updates who and when.
func (s *Service) GiveConsent(ctx context.Context, sc Scope, in ConsentInput) (Settings, error) {
	if !consentVersionRe.MatchString(in.TextVersion) {
		return Settings{}, fmt.Errorf("%w: text_version is required", ErrInvalid)
	}
	var agentID int64
	if in.AgentUUID != uuid.Nil {
		id, err := s.agentID(ctx, sc, in.AgentUUID)
		if err != nil {
			return Settings{}, err
		}
		agentID = id
	}
	if _, err := s.q.SetLucaConsent(ctx, db.SetLucaConsentParams{
		OrganizationID: sc.OrganizationID, ConsentBy: optInt8(sc.UserID), ConsentAgentID: optInt8(agentID),
		TextVersion: pgtype.Text{String: in.TextVersion, Valid: true},
	}); err != nil {
		return Settings{}, err
	}
	return s.GetSettings(ctx, sc)
}

// WithdrawConsent clears the consent; agents stop claiming tasks.
func (s *Service) WithdrawConsent(ctx context.Context, sc Scope) (Settings, error) {
	if err := s.q.ClearLucaConsent(ctx, sc.OrganizationID); err != nil {
		return Settings{}, err
	}
	return s.GetSettings(ctx, sc)
}

// TouchHelper records that the agent polled for helper tasks (the "runner
// computer: online" indicator). An unknown or revoked agent is ignored.
func (s *Service) TouchHelper(ctx context.Context, sc Scope, agent uuid.UUID) error {
	return s.q.TouchHelperAgent(ctx, db.TouchHelperAgentParams{OrganizationID: sc.OrganizationID, Uuid: agent})
}

func (s *Service) lucaConsented(ctx context.Context, sc Scope) error {
	r, err := s.q.GetDesktopHelperSettings(ctx, sc.OrganizationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrConsentRequired
	}
	if err != nil {
		return err
	}
	if !r.LucaConsentAt.Valid {
		return ErrConsentRequired
	}
	return nil
}
