package usecase

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/auth/model"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/auth/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/jwt"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/password"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
	"github.com/google/uuid"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrUserDisabled       = errors.New("user is disabled")
	ErrSessionEnded       = errors.New("session has ended")
	ErrForbidden          = errors.New("forbidden")
	ErrNotFound           = errors.New("not found")
	ErrConflict           = errors.New("conflict")
	// ErrLastSignInMethod: unlinking would leave the user without any way to sign in.
	ErrLastSignInMethod     = errors.New("cannot remove the last sign-in method")
	ErrInvalidRequest       = errors.New("invalid request")
	ErrLastSuperAdmin       = errors.New("cannot demote the last super admin")
	ErrSystemRole           = errors.New("system role cannot be modified")
	ErrAlreadyImpersonating = errors.New("already impersonating another user")
	// ErrAccountDeactivated wraps ErrUserDisabled: the user deleted (deactivated)
	// their own account. Handlers report it with a dedicated error code.
	ErrAccountDeactivated = fmt.Errorf("%w: account deactivated", ErrUserDisabled)
)

// Repository is the persistence port for auth use cases.
type Repository interface {
	CreateUser(ctx context.Context, u model.User, emailVerified bool) (model.User, error)
	FindUserByEmail(ctx context.Context, email string) (model.User, error)
	FindUserByUUID(ctx context.Context, id uuid.UUID) (model.User, error)
	FindUserByID(ctx context.Context, id int64) (model.User, error)
	UpdateLastLogin(ctx context.Context, userID int64) error
	UpdatePassword(ctx context.Context, userID int64, hash string) error
	MarkPasswordUnset(ctx context.Context, userID int64) error
	UpdateProfile(ctx context.Context, userUUID uuid.UUID, name, surname, locale *string) (model.User, error)
	SetEmailVerified(ctx context.Context, userID int64) (model.User, error)
	UpdateUserPlatform(ctx context.Context, id uuid.UUID, name, surname, status *string) (model.User, error)
	ListUsersFiltered(ctx context.Context, limit, offset int32, q, status, roleSlug string) ([]model.User, int64, error)
	CountUsersWithRole(ctx context.Context, roleSlug string) (int64, error)
	UpsertSuperAdmin(ctx context.Context, email, name, surname, hash string) (model.User, bool, error)
	GetRoleIDBySlug(ctx context.Context, slug string) (int64, error)
	ListPermissionsByRoleSlug(ctx context.Context, slug string) ([]string, error)
	ListUserRoleSlugs(ctx context.Context, userID int64) ([]string, error)
	UserHasRoleSlug(ctx context.Context, userID int64, slug string) (bool, error)
	ListUserRolesByUserUUID(ctx context.Context, userUUID uuid.UUID) ([]model.RoleSummary, error)
	ListRolesForUserIDs(ctx context.Context, userIDs []int64) (map[int64][]model.RoleSummary, error)
	ListOAuthAccountsForUserIDs(ctx context.Context, userIDs []int64) (map[int64][]model.OAuthAccountRecord, error)
	ListPasskeysForUserIDs(ctx context.Context, userIDs []int64) (map[int64][]model.PasskeyRecord, error)
	ReplaceUserRoles(ctx context.Context, userID int64, roleIDs []int64) error
	ResolveRoleIDsByUUIDs(ctx context.Context, roleUUIDs []uuid.UUID) ([]int64, error)
	SaveRefresh(ctx context.Context, userID int64, hash string, expiresAt time.Time, meta model.SessionMeta) (uuid.UUID, error)
	GetRefreshSession(ctx context.Context, hash string) (model.RefreshSession, error)
	// GetRotatedRefreshSession finds a token rotated less than `within` ago
	// whose session goes on (refresh grace, desktop audit O3).
	GetRotatedRefreshSession(ctx context.Context, hash string, within time.Duration) (model.RefreshSession, error)
	RevokeRefresh(ctx context.Context, hash string) error
	EndRefreshSession(ctx context.Context, hash string) error
	RefreshSessionEnded(ctx context.Context, userID int64, session uuid.UUID) (bool, error)
	RevokeAllRefresh(ctx context.Context, userID int64) error
	ListActiveSessions(ctx context.Context, userID int64) ([]model.DeviceSession, error)
	RevokeSession(ctx context.Context, userID int64, sessionUUID uuid.UUID) error
	RevokeOtherSessions(ctx context.Context, userID int64, keep uuid.UUID) error
	CreateOTP(ctx context.Context, userID *int64, email, codeHash, otpType string, expiresAt time.Time) error
	InvalidateOTPs(ctx context.Context, email, otpType string) error
	GetActiveOTP(ctx context.Context, email, otpType string) (id int64, codeHash string, attempts, maxAttempts int32, err error)
	IncrementOTPAttempts(ctx context.Context, id int64) (attempts, maxAttempts int32, err error)
	ConsumeOTP(ctx context.Context, id int64) error
	GetPasskeyByCredentialID(ctx context.Context, credentialID string) (model.PasskeyRecord, error)
	ListPasskeysByUserID(ctx context.Context, userID int64) ([]model.PasskeyRecord, error)
	CreatePasskey(ctx context.Context, userID int64, in model.CreateAdapterAuthenticatorInput) (model.PasskeyRecord, error)
	UpdatePasskeyCounter(ctx context.Context, credentialID string, counter int64) error
	UpdatePasskeyName(ctx context.Context, userUUID, passkeyUUID uuid.UUID, name *string) (model.PasskeyRecord, error)
	DeletePasskeyByCredentialID(ctx context.Context, credentialID string) error
	DeletePasskeyByUUID(ctx context.Context, userUUID, passkeyUUID uuid.UUID) error
	DeactivateUser(ctx context.Context, userID int64) (model.User, error)
	UpdateOAuthAccountRefreshToken(ctx context.Context, accountID int64, refreshTokenEnc, clientID *string) error
	GetOAuthAccountByProviderAccount(ctx context.Context, provider, providerAccountID string) (model.OAuthAccountRecord, error)
	GetOAuthAccountByUserProvider(ctx context.Context, userID int64, provider string) (model.OAuthAccountRecord, error)
	ListOAuthAccountsByUserID(ctx context.Context, userID int64) ([]model.OAuthAccountRecord, error)
	CreateOAuthAccount(ctx context.Context, in model.CreateOAuthAccountInput) (model.OAuthAccountRecord, error)
	DeleteOAuthAccountByProviderAccount(ctx context.Context, provider, providerAccountID string) error
	DeleteOAuthAccountByUserProvider(ctx context.Context, userID int64, provider string) error
	GetUserTOTP(ctx context.Context, userID int64) (model.UserTOTP, error)
	UpsertUserTOTPSetup(ctx context.Context, userID int64, secretEnc string) (model.UserTOTP, error)
	ConfirmUserTOTP(ctx context.Context, userID int64, recoveryHashes []string) (model.UserTOTP, error)
	UpdateUserTOTPRecoveryHashes(ctx context.Context, userID int64, recoveryHashes []string) error
	DeleteUserTOTP(ctx context.Context, userID int64) error
	ListRolesFiltered(ctx context.Context, limit, offset int32, q string) ([]model.RoleSummary, int64, error)
	GetRoleByUUID(ctx context.Context, id uuid.UUID) (model.RoleSummary, error)
	ListRolePermissionSlugs(ctx context.Context, roleUUID uuid.UUID) ([]string, error)
	CreateRole(ctx context.Context, name, slug string, description *string) (model.RoleSummary, error)
	UpdateRole(ctx context.Context, roleUUID uuid.UUID, name, description *string) (model.RoleSummary, error)
	DeleteRole(ctx context.Context, roleUUID uuid.UUID) error
	SetRolePermissions(ctx context.Context, roleID int64, permissionSlugs []string) error
	ListPermissionsFiltered(ctx context.Context, limit, offset int32, q string) ([]model.PermissionSummary, int64, error)
}

// AuthUseCase coordinates identity and session flows.
type AuthUseCase struct {
	repo          Repository
	tokens        *jwt.Manager
	now           func() time.Time
	notifier      Notifier
	log           *slog.Logger
	realtime      RealtimeHints
	searchIndexer SearchIndexer
	orgs          OrganizationsLister
	agents        AgentDirectory
	taxpayers     TaxpayersLister
	// Optional registration / method policy (nil = allow password login, deny register).
	authSettings AuthSettingsGate
	accessPolicy AccessPolicyGate
	invitations  InvitationGate
	box          SecretBox
	totpIssuer   string
	// reviewAccounts maps email -> fixed sign-in code (app store review).
	reviewAccounts map[string]string
	native         NativeOAuthConfig
}

// SecretBox encrypts at-rest secrets (TOTP).
type SecretBox interface {
	Encrypt(plaintext string) (string, error)
	Decrypt(encoded string) (string, error)
}

// AuthSettingsGate is implemented by authsettings usecase.Service.
type AuthSettingsGate interface {
	CanPasswordRegister(ctx context.Context) (bool, error)
	CanPasswordLogin(ctx context.Context) (bool, error)
	CanPasskeyLogin(ctx context.Context) (bool, error)
	RegistrationEnabled(ctx context.Context) (bool, error)
	DefaultRoleID(ctx context.Context) (*int64, error)
}

// AccessPolicyGate reads admin access / verification policy.
type AccessPolicyGate interface {
	PasswordLoginTOTPRequired(ctx context.Context) (bool, error)
}

// InvitationGate proves that a sign-up is for the address an organization
// invited. Nil (tenancy off) refuses every invitation sign-up.
type InvitationGate interface {
	CheckSignupInvitation(ctx context.Context, token, email string) error
}

// SearchIndexer enqueues search index updates (optional, fail-soft).
type SearchIndexer interface {
	EnqueueUpsert(ctx context.Context, spec, id string)
	EnqueueDelete(ctx context.Context, spec, id string)
}

// OrganizationsLister attaches tenant memberships to /auth/me when tenancy is wired.
type OrganizationsLister interface {
	ListForUser(ctx context.Context, userID int64) ([]model.MeOrganization, error)
}

// TaxpayersLister attaches mükellef memberships to /auth/me (issue #4).
type TaxpayersLister interface {
	ListForUser(ctx context.Context, userID int64) ([]model.MeTaxpayer, error)
}

// SetTaxpayersLister attaches mükellef memberships to /auth/me (optional).
func (u *AuthUseCase) SetTaxpayersLister(lister TaxpayersLister) {
	u.taxpayers = lister
}

// RealtimeHints carries non-secret Centrifugo metadata for /me.
type RealtimeHints struct {
	Enabled bool
	WSURL   string
}

// New creates an AuthUseCase.
func New(repo Repository, tokens *jwt.Manager) *AuthUseCase {
	return &AuthUseCase{repo: repo, tokens: tokens, now: time.Now}
}

// SetAuthSettings attaches registration / login method policy.
func (u *AuthUseCase) SetAuthSettings(gate AuthSettingsGate) {
	u.authSettings = gate
}

// SetInvitationGate enables sign-up by organization invitation.
func (u *AuthUseCase) SetInvitationGate(gate InvitationGate) {
	u.invitations = gate
}

// SetAccessPolicy attaches step-up / login verification policy.
func (u *AuthUseCase) SetAccessPolicy(gate AccessPolicyGate) {
	u.accessPolicy = gate
}

// SetSecretBox attaches encryption used for TOTP secrets.
func (u *AuthUseCase) SetSecretBox(box SecretBox, issuer string) {
	u.box = box
	u.totpIssuer = strings.TrimSpace(issuer)
}

// SetRealtimeHints attaches Centrifugo metadata for session hydration.
func (u *AuthUseCase) SetRealtimeHints(h RealtimeHints) {
	u.realtime = h
}

// Register creates a user-only account (no roles/tokens unless default role configured).
func (u *AuthUseCase) Register(ctx context.Context, in model.RegisterInput) (model.User, error) {
	invited := strings.TrimSpace(in.InvitationToken) != ""
	if invited {
		if err := u.checkInvitation(ctx, in.InvitationToken, in.Email); err != nil {
			return model.User{}, err
		}
		if err := u.checkPasswordLoginForInvitee(ctx); err != nil {
			return model.User{}, err
		}
	} else if u.authSettings != nil {
		ok, err := u.authSettings.CanPasswordRegister(ctx)
		if err != nil {
			return model.User{}, err
		}
		if !ok {
			return model.User{}, fmt.Errorf("%w: registration is disabled", ErrForbidden)
		}
	} else {
		return model.User{}, fmt.Errorf("%w: registration is disabled", ErrForbidden)
	}

	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Name = strings.TrimSpace(in.Name)
	in.Surname = strings.TrimSpace(in.Surname)
	if in.Email == "" || in.Name == "" || in.Surname == "" {
		return model.User{}, fmt.Errorf("%w: email, name, surname are required", ErrInvalidRequest)
	}
	if strings.TrimSpace(in.Password) == "" {
		return model.User{}, fmt.Errorf("%w: password is required", ErrInvalidRequest)
	}
	if _, err := u.repo.FindUserByEmail(ctx, in.Email); err == nil {
		return model.User{}, fmt.Errorf("%w: email already registered", ErrConflict)
	} else if !errors.Is(err, repository.ErrNotFound) {
		return model.User{}, err
	}

	hash, err := password.Hash(in.Password)
	if err != nil {
		return model.User{}, err
	}

	user, err := u.repo.CreateUser(ctx, model.User{
		Email: in.Email, PasswordHash: hash, Name: in.Name, Surname: in.Surname, Status: "active",
	}, invited)
	if err != nil {
		return model.User{}, err
	}
	if !invited {
		if err := u.assignDefaultRole(ctx, user.ID); err != nil {
			return model.User{}, err
		}
	}
	u.notifyWelcome(ctx, user)
	return user, nil
}

// checkInvitation validates an invitation token for email. It runs before any
// account lookup, so the answer never depends on whether the email has one.
func (u *AuthUseCase) checkInvitation(ctx context.Context, token, email string) error {
	if u.invitations == nil {
		return fmt.Errorf("%w: registration is disabled", ErrForbidden)
	}
	return u.invitations.CheckSignupInvitation(ctx, token, normalizeEmail(email))
}

// checkPasswordLoginForInvitee refuses a password the account could not sign
// in with. The invitee can still join by email code.
func (u *AuthUseCase) checkPasswordLoginForInvitee(ctx context.Context) error {
	if u.authSettings == nil {
		return nil
	}
	ok, err := u.authSettings.CanPasswordLogin(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: password sign-in is disabled", ErrForbidden)
	}
	return nil
}

func (u *AuthUseCase) assignDefaultRole(ctx context.Context, userID int64) error {
	if u.authSettings == nil {
		return nil
	}
	roleID, err := u.authSettings.DefaultRoleID(ctx)
	if err != nil {
		return err
	}
	if roleID == nil {
		return nil
	}
	return u.repo.ReplaceUserRoles(ctx, userID, []int64{*roleID})
}

// RegisterOAuthUser creates a user for OAuth self-registration (no password login).
func (u *AuthUseCase) RegisterOAuthUser(ctx context.Context, email, name, surname string, emailVerified bool) (model.AdapterUser, error) {
	if u.authSettings == nil {
		return model.AdapterUser{}, fmt.Errorf("%w: registration is disabled", ErrForbidden)
	}
	enabled, err := u.authSettings.RegistrationEnabled(ctx)
	if err != nil {
		return model.AdapterUser{}, err
	}
	if !enabled {
		return model.AdapterUser{}, fmt.Errorf("%w: registration is disabled", ErrForbidden)
	}

	name = strings.TrimSpace(name)
	surname = strings.TrimSpace(surname)
	if name == "" {
		name = "User"
	}
	if surname == "" {
		surname = "Account"
	}
	user, err := u.createPasswordlessUser(ctx, email, name, surname, emailVerified)
	if err != nil {
		return model.AdapterUser{}, err
	}
	return toAdapterUser(user), nil
}

// createPasswordlessUser is the self-registration path for sign-ups that never
// set a password (OAuth, native OAuth, email code): random unusable hash
// marked unset, default role, welcome notification. The caller has already
// checked that registration is enabled.
func (u *AuthUseCase) createPasswordlessUser(ctx context.Context, email, name, surname string, emailVerified bool) (model.User, error) {
	user, err := u.insertPasswordlessUser(ctx, email, name, surname, emailVerified)
	if err != nil {
		return model.User{}, err
	}
	if err := u.assignDefaultRole(ctx, user.ID); err != nil {
		return model.User{}, err
	}
	u.notifyWelcome(ctx, user)
	return user, nil
}

// insertPasswordlessUser stores the account only: invited sign-ups skip the
// default role, which belongs to public registration.
func (u *AuthUseCase) insertPasswordlessUser(ctx context.Context, email, name, surname string, emailVerified bool) (model.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return model.User{}, fmt.Errorf("%w: email is required", ErrInvalidRequest)
	}
	if _, err := u.repo.FindUserByEmail(ctx, email); err == nil {
		return model.User{}, fmt.Errorf("%w: email already registered", ErrConflict)
	} else if !errors.Is(err, repository.ErrNotFound) {
		return model.User{}, err
	}

	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return model.User{}, err
	}
	// The user never types this password (MarkPasswordUnset below); the
	// "Aa1" suffix keeps it inside the policy, which random base64 alone
	// misses now and then (no digit / upper case: a flaky sign-up).
	hash, err := password.Hash(base64.RawURLEncoding.EncodeToString(random) + "Aa1")
	if err != nil {
		return model.User{}, err
	}

	user, err := u.repo.CreateUser(ctx, model.User{
		Email: email, PasswordHash: hash, Name: name, Surname: surname, Status: "active",
	}, emailVerified)
	if err != nil {
		return model.User{}, err
	}
	if err := u.repo.MarkPasswordUnset(ctx, user.ID); err != nil {
		return model.User{}, err
	}
	user.PasswordSet = false
	return user, nil
}

// Login authenticates and issues tokens for any active user.
// totpCode is required when the user has authenticator 2FA enabled, or when
// admin policy requires 2FA for password login.
func (u *AuthUseCase) Login(ctx context.Context, email, rawPassword, totpCode string, meta model.SessionMeta) (model.Tokens, error) {
	if u.authSettings != nil {
		ok, err := u.authSettings.CanPasswordLogin(ctx)
		if err != nil {
			return model.Tokens{}, err
		}
		if !ok {
			return model.Tokens{}, fmt.Errorf("%w: password login is disabled", ErrForbidden)
		}
	}

	email = strings.ToLower(strings.TrimSpace(email))
	user, err := u.repo.FindUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			// Spend the same Argon2 work as a real check so response timing
			// does not reveal which emails are registered.
			burnPasswordVerify(rawPassword)
			return model.Tokens{}, ErrInvalidCredentials
		}
		return model.Tokens{}, err
	}
	// Verify the password before revealing account status (disabled vs.
	// unknown) so status cannot be probed without the credential.
	ok, err := password.Verify(user.PasswordHash, rawPassword)
	if err != nil || !ok {
		return model.Tokens{}, ErrInvalidCredentials
	}
	if err := userStatusError(user); err != nil {
		return model.Tokens{}, err
	}
	if err := u.checkLoginMFA(ctx, user.ID, totpCode, true); err != nil {
		return model.Tokens{}, err
	}
	return u.completeLogin(ctx, user, meta)
}

// RefreshGrace is how long a just-rotated refresh token is still accepted
// (desktop audit O3): when the rotation succeeded on the server but its
// answer was lost on the network, the client retries with the old token
// and must not be signed out. The session is continued (same sid); a
// session ended by logout or revocation is never continued.
const RefreshGrace = 30 * time.Second

// Refresh rotates an opaque refresh token.
func (u *AuthUseCase) Refresh(ctx context.Context, rawToken string, meta model.SessionMeta) (model.Tokens, error) {
	hash := tokenHash(rawToken)
	session, err := u.repo.GetRefreshSession(ctx, hash)
	if err != nil {
		return u.refreshWithinGrace(ctx, hash, meta)
	}
	// Revoke must win the race: a concurrent refresh with the same token
	// finds no active row and falls back to the short grace window, so a
	// refresh token is single-use outside it.
	if err := u.repo.RevokeRefresh(ctx, hash); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return u.refreshWithinGrace(ctx, hash, meta)
		}
		return model.Tokens{}, err
	}
	return u.continueSession(ctx, session, meta)
}

// refreshWithinGrace accepts a token rotated less than RefreshGrace ago.
func (u *AuthUseCase) refreshWithinGrace(ctx context.Context, hash string, meta model.SessionMeta) (model.Tokens, error) {
	session, err := u.repo.GetRotatedRefreshSession(ctx, hash, RefreshGrace)
	if err != nil {
		return model.Tokens{}, ErrInvalidCredentials
	}
	return u.continueSession(ctx, session, meta)
}

// continueSession issues a new token pair in the refresh token's session.
func (u *AuthUseCase) continueSession(ctx context.Context, session model.RefreshSession, meta model.SessionMeta) (model.Tokens, error) {
	user, err := u.repo.FindUserByID(ctx, session.UserID)
	if err != nil {
		return model.Tokens{}, ErrInvalidCredentials
	}
	if user.Status == "disabled" {
		return model.Tokens{}, userStatusError(user)
	}
	meta.ImpersonatorUserID = session.ImpersonatorUserID
	// The rotated token continues the session: same sid in the new access token.
	meta.SessionUUID = session.SessionUUID
	meta.ParentSession = session.ParentSession
	// A remembered sign-in keeps its longer lifetime on every rotation.
	meta.Remember = session.Remember
	meta.UserAgent = rotatedUserAgent(session.UserAgent, meta.UserAgent)
	return u.issueTokensForUser(ctx, user, meta)
}

// rotatedUserAgent keeps a device label given at sign-in (WhatsApp Web
// extension pairing, #780: "HAKAN WhatsApp Web uzantısı · Ofis") across
// refresh rotations; the refresh request itself carries the browser's
// generic UA, which would otherwise replace the label in the session list.
// Browser UA strings ("Mozilla/…") are refreshed as before.
func rotatedUserAgent(stored, current string) string {
	if stored != "" && !strings.HasPrefix(stored, "Mozilla/") {
		return stored
	}
	return current
}

// Logout revokes a refresh token. An empty token is a no-op so the BFF can
// still clear the browser session when the refresh cookie is already gone.
func (u *AuthUseCase) Logout(ctx context.Context, rawToken string) error {
	if strings.TrimSpace(rawToken) == "" {
		return nil
	}
	if err := u.repo.EndRefreshSession(ctx, tokenHash(rawToken)); err != nil && !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	return nil
}

// Me returns session hydration.
func (u *AuthUseCase) Me(ctx context.Context, userUUID uuid.UUID, impersonatorUUID *uuid.UUID) (model.Me, error) {
	user, err := u.repo.FindUserByUUID(ctx, userUUID)
	if err != nil {
		return model.Me{}, ErrNotFound
	}
	roles, isSuperAdmin, perms, err := u.resolveUserAccess(ctx, user.ID)
	if err != nil {
		return model.Me{}, err
	}
	out := model.Me{
		User:        model.ToPublicUser(user, isSuperAdmin),
		Roles:       roles,
		Permissions: perms,
		Links:       model.DefaultMeLinks(),
		Channels:    model.MeChannels{User: "user:" + user.UUID.String()},
		Realtime:    model.MeRealtime{Enabled: u.realtime.Enabled, WSURL: u.realtime.WSURL, UserChannel: "user:" + user.UUID.String()},
	}
	if u.orgs != nil {
		orgs, err := u.orgs.ListForUser(ctx, user.ID)
		if err != nil {
			return model.Me{}, err
		}
		out.Organizations = orgs
	}
	if u.taxpayers != nil {
		tps, err := u.taxpayers.ListForUser(ctx, user.ID)
		if err != nil {
			return model.Me{}, err
		}
		out.Taxpayers = tps
	}
	if impersonatorUUID != nil {
		impUser, err := u.repo.FindUserByUUID(ctx, *impersonatorUUID)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return model.Me{}, ErrNotFound
			}
			return model.Me{}, err
		}
		isSA, err := u.repo.UserHasRoleSlug(ctx, impUser.ID, rbac.RoleSuperAdmin)
		if err != nil {
			return model.Me{}, err
		}
		out.Impersonation = &model.MeImpersonation{
			User: model.ToPublicUser(impUser, isSA),
		}
	}
	return out, nil
}

// ResolvePermissions returns permission slugs for roles (+ super admin expansion).
func (u *AuthUseCase) ResolvePermissions(ctx context.Context, roles []string, isSuperAdmin bool) ([]string, error) {
	set := map[string]struct{}{}
	if isSuperAdmin {
		all, err := u.repo.ListPermissionsByRoleSlug(ctx, rbac.RoleSuperAdmin)
		if err != nil {
			return nil, err
		}
		for _, p := range all {
			set[p] = struct{}{}
		}
	}
	for _, role := range roles {
		if role == rbac.RoleSuperAdmin {
			continue
		}
		ps, err := u.repo.ListPermissionsByRoleSlug(ctx, role)
		if err != nil {
			return nil, err
		}
		for _, p := range ps {
			set[p] = struct{}{}
		}
	}
	// Taban izin: oturum açmış her kullanıcı auth.session taşır. Tenancy
	// kipindeki ofis ve mükellef rolleri (ve rolü olmayan, yalnızca üyelikle
	// gelen kullanıcılar) bu izni rolden almaz; realtime token, onay, arama ve
	// QR giriş onayı gibi oturum uçları bu yüzden 403 dönüyordu (#141). Diğer
	// izinler rolden gelmeye devam eder. Çağıranlar devre dışı kullanıcıyı
	// buraya gelmeden reddeder (identity loader, giriş akışları).
	set[rbac.PermAuthSession] = struct{}{}
	// Kendi bildirim kutusu da taban izindir (identity.withSessionBaseline ile
	// aynı); /auth/me'de görünmeyince arayüz bildirim zilini hiç çizmiyordu.
	set[rbac.PermNotificationsRead] = struct{}{}
	out := make([]string, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	return out, nil
}

// SessionEnded reports whether an access token's session has ended: signed
// out, revoked from the session list, closed by "sign out other sessions",
// a password change or reset, or account deactivation (#323). Access tokens
// carry the session as sid; one without a sid has no session to check.
func (u *AuthUseCase) SessionEnded(ctx context.Context, userID int64, session uuid.UUID) (bool, error) {
	if session == uuid.Nil {
		return false, nil
	}
	return u.repo.RefreshSessionEnded(ctx, userID, session)
}

// LoadUserByUUID is used by middleware identity hydration.
func (u *AuthUseCase) LoadUserByUUID(ctx context.Context, id uuid.UUID) (model.User, error) {
	user, err := u.repo.FindUserByUUID(ctx, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.User{}, ErrNotFound
		}
		return model.User{}, err
	}
	return user, nil
}

func (u *AuthUseCase) resolveUserAccess(ctx context.Context, userID int64) ([]string, bool, []string, error) {
	roles, err := u.repo.ListUserRoleSlugs(ctx, userID)
	if err != nil {
		return nil, false, nil, err
	}
	isSuperAdmin := false
	for _, role := range roles {
		if role == rbac.RoleSuperAdmin {
			isSuperAdmin = true
			break
		}
	}
	perms, err := u.ResolvePermissions(ctx, roles, isSuperAdmin)
	if err != nil {
		return nil, false, nil, err
	}
	return uniqueStrings(roles), isSuperAdmin, perms, nil
}

func (u *AuthUseCase) issueTokensForUser(ctx context.Context, user model.User, meta model.SessionMeta) (model.Tokens, error) {
	roles, isSuperAdmin, _, err := u.resolveUserAccess(ctx, user.ID)
	if err != nil {
		return model.Tokens{}, err
	}
	var impersonatorUUID *uuid.UUID
	if meta.ImpersonatorUserID != nil {
		impUser, err := u.repo.FindUserByID(ctx, *meta.ImpersonatorUserID)
		if err != nil {
			return model.Tokens{}, err
		}
		impersonatorUUID = &impUser.UUID
	}
	rawRefresh, err := newOpaqueToken()
	if err != nil {
		return model.Tokens{}, err
	}
	refreshExp := u.now().UTC().Add(u.tokens.RefreshTTLFor(meta.Remember))
	sessionID, err := u.repo.SaveRefresh(ctx, user.ID, tokenHash(rawRefresh), refreshExp, meta)
	if err != nil {
		return model.Tokens{}, err
	}
	access, accessExp, err := u.tokens.IssueAccess(jwt.AccessInput{
		UserID: user.UUID, Roles: roles, IsSuperAdmin: isSuperAdmin,
		ImpersonatorID: impersonatorUUID, SessionID: sessionID,
	})
	if err != nil {
		return model.Tokens{}, err
	}
	return model.Tokens{
		AccessToken: access, RefreshToken: rawRefresh,
		TokenType: "Bearer", ExpiresIn: int64(accessExp.Sub(u.now().UTC()).Seconds()),
		RefreshExpiresAt: refreshExp,
	}, nil
}

var (
	dummyHashOnce sync.Once
	dummyHash     string
)

// burnPasswordVerify runs an Argon2 verification against a throwaway hash.
func burnPasswordVerify(raw string) {
	dummyHashOnce.Do(func() {
		dummyHash, _ = password.Hash("Timing-Equalizer-0")
	})
	if dummyHash != "" {
		_, _ = password.Verify(dummyHash, raw)
	}
}

func newOpaqueToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("refresh token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func tokenHash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func uniqueStrings(in []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}
