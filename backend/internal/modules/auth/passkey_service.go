package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/redis/go-redis/v9"
)

// webAuthnUser adapts our User model to the webauthn.User interface.
type webAuthnUser struct {
	user     *User
	passkeys []Passkey
}

func (w *webAuthnUser) WebAuthnID() []byte          { return []byte(w.user.ID) }
func (w *webAuthnUser) WebAuthnName() string        { return w.user.Username }
func (w *webAuthnUser) WebAuthnDisplayName() string { return w.user.Name }
func (w *webAuthnUser) WebAuthnIcon() string        { return "" }
func (w *webAuthnUser) WebAuthnCredentials() []webauthn.Credential {
	creds := make([]webauthn.Credential, len(w.passkeys))
	for i, pk := range w.passkeys {
		creds[i] = webauthn.Credential{
			ID:              pk.CredentialID,
			PublicKey:       pk.PublicKey,
			AttestationType: "none",
			Authenticator: webauthn.Authenticator{
				AAGUID:    pk.AAGUID,
				SignCount: pk.SignCount,
			},
		}
	}
	return creds
}

type PasskeyService struct {
	wa          *webauthn.WebAuthn
	repo        *PasskeyRepository
	authRepo    *Repository
	redisClient *redis.Client
}

func NewPasskeyService(rpID, rpDisplayName string, rpOrigins []string, repo *PasskeyRepository, authRepo *Repository, rc *redis.Client) (*PasskeyService, error) {
	wa, err := webauthn.New(&webauthn.Config{
		RPDisplayName: rpDisplayName,
		RPID:          rpID,
		RPOrigins:     rpOrigins,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementRequired,
			UserVerification: protocol.VerificationPreferred,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("webauthn init: %w", err)
	}
	return &PasskeyService{wa: wa, repo: repo, authRepo: authRepo, redisClient: rc}, nil
}

func (s *PasskeyService) saveSession(ctx context.Context, key string, sess *webauthn.SessionData) error {
	b, err := json.Marshal(sess)
	if err != nil {
		return err
	}
	return s.redisClient.Set(ctx, key, b, 5*time.Minute).Err()
}

func (s *PasskeyService) loadSession(ctx context.Context, key string) (*webauthn.SessionData, error) {
	b, err := s.redisClient.GetDel(ctx, key).Bytes()
	if err != nil {
		return nil, err
	}
	var sess webauthn.SessionData
	if err := json.Unmarshal(b, &sess); err != nil {
		return nil, err
	}
	return &sess, nil
}

func (s *PasskeyService) BeginRegistration(ctx context.Context, userID string) (*protocol.CredentialCreation, error) {
	user, err := s.authRepo.GetUserByID(ctx, userID)
	if err != nil || user == nil {
		return nil, errors.New("user not found")
	}
	passkeys, err := s.repo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	wu := &webAuthnUser{user: user, passkeys: passkeys}

	// Exclude existing credentials to prevent re-registration of same device.
	exclude := make([]protocol.CredentialDescriptor, len(passkeys))
	for i, pk := range passkeys {
		exclude[i] = protocol.CredentialDescriptor{
			Type:         protocol.PublicKeyCredentialType,
			CredentialID: pk.CredentialID,
		}
	}

	creation, session, err := s.wa.BeginRegistration(wu, webauthn.WithExclusions(exclude))
	if err != nil {
		return nil, fmt.Errorf("begin registration: %w", err)
	}

	key := "passkey:reg:" + userID
	if err := s.saveSession(ctx, key, session); err != nil {
		return nil, err
	}
	return creation, nil
}

func (s *PasskeyService) FinishRegistration(ctx context.Context, userID string, r *http.Request, name string) error {
	user, err := s.authRepo.GetUserByID(ctx, userID)
	if err != nil || user == nil {
		return errors.New("user not found")
	}
	passkeys, err := s.repo.GetByUserID(ctx, userID)
	if err != nil {
		return err
	}
	wu := &webAuthnUser{user: user, passkeys: passkeys}

	key := "passkey:reg:" + userID
	session, err := s.loadSession(ctx, key)
	if err != nil {
		return errors.New("session expired or not found")
	}

	cred, err := s.wa.FinishRegistration(wu, *session, r)
	if err != nil {
		return fmt.Errorf("finish registration: %w", err)
	}

	if name == "" {
		name = "My Passkey"
	}

	return s.repo.Save(ctx, userID, cred.ID, cred.PublicKey, cred.Authenticator.AAGUID, cred.Authenticator.SignCount, name)
}

func (s *PasskeyService) BeginLogin(ctx context.Context) (*protocol.CredentialAssertion, string, error) {
	assertion, session, err := s.wa.BeginDiscoverableLogin()
	if err != nil {
		return nil, "", fmt.Errorf("begin login: %w", err)
	}
	// Key by challenge so each concurrent login attempt gets its own session.
	key := "passkey:login:" + string(session.Challenge)
	if err := s.saveSession(ctx, key, session); err != nil {
		return nil, "", err
	}
	return assertion, string(session.Challenge), nil
}

func (s *PasskeyService) FinishLogin(ctx context.Context, challenge string, r *http.Request) (*User, error) {
	key := "passkey:login:" + challenge
	session, err := s.loadSession(ctx, key)
	if err != nil {
		return nil, errors.New("session expired or not found")
	}

	parsedResponse, err := protocol.ParseCredentialRequestResponseBody(r.Body)
	if err != nil {
		return nil, fmt.Errorf("parse credential: %w", err)
	}

	rawCredID := []byte(parsedResponse.RawID)

	pk, err := s.repo.GetByCredentialID(ctx, rawCredID)
	if err != nil {
		return nil, errors.New("passkey not found")
	}

	user, err := s.authRepo.GetUserByID(ctx, pk.UserID)
	if err != nil || user == nil {
		return nil, errors.New("user not found")
	}

	allowed, err := s.authRepo.AccountMaySignIn(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ErrInvalidToken
	}

	passkeys, err := s.repo.GetByUserID(ctx, pk.UserID)
	if err != nil {
		return nil, err
	}
	wu := &webAuthnUser{user: user, passkeys: passkeys}

	cred, err := s.wa.ValidateDiscoverableLogin(
		func(rawID, userHandle []byte) (webauthn.User, error) { return wu, nil },
		*session,
		parsedResponse,
	)
	if err != nil {
		return nil, fmt.Errorf("validate login: %w", err)
	}

	// Persisting the sign count is required for cloned-authenticator
	// detection; if it can't be saved, refuse the login.
	if err := s.repo.UpdateSignCount(ctx, cred.ID, cred.Authenticator.SignCount); err != nil {
		return nil, fmt.Errorf("update sign count: %w", err)
	}

	roles, err := s.authRepo.GetUserRoles(ctx, user.ID)
	if err == nil {
		user.Roles = roles
	}

	return user, nil
}

// BeginActivation starts registering a Passkey for the owner of an activation link.
// It is BeginRegistration with the account taken from the link instead of a session.
func (s *PasskeyService) BeginActivation(ctx context.Context, userID string) (*protocol.CredentialCreation, error) {
	return s.BeginRegistration(ctx, userID)
}

// FinishActivation completes the registration. It returns the saved credential id's
// owner on success; the caller redeems the link only after this succeeds, so a failed
// attempt (wrong device, user cancelled) leaves the link usable.
func (s *PasskeyService) FinishActivation(ctx context.Context, userID string, r *http.Request, name string) error {
	return s.FinishRegistration(ctx, userID, r, name)
}
