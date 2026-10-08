package testutil

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"testing"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
)

// SoftAuthenticator is a software WebAuthn authenticator for tests: it makes the
// registration and sign-in responses a browser would send, so the real ceremony can be
// checked end to end without a device. It uses the "none" attestation and an ES256 key.
type SoftAuthenticator struct {
	key    *ecdsa.PrivateKey
	credID []byte
	count  uint32
	origin string
	rpID   string
}

// NewSoftAuthenticator creates an authenticator that talks to the given relying party.
func NewSoftAuthenticator(t testing.TB, rpID, origin string) *SoftAuthenticator {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id := make([]byte, 32)
	if _, err := rand.Read(id); err != nil {
		t.Fatal(err)
	}
	return &SoftAuthenticator{key: key, credID: id, origin: origin, rpID: rpID}
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func (a *SoftAuthenticator) clientData(t testing.TB, typ, challenge string) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{"type": typ, "challenge": challenge, "origin": a.origin, "crossOrigin": false})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (a *SoftAuthenticator) rpIDHash() []byte {
	h := sha256.Sum256([]byte(a.rpID))
	return h[:]
}

// Register answers a "create credential" request. options is the data of the begin
// response (the object that holds "publicKey"). It returns the credential JSON the
// browser would post back.
func (a *SoftAuthenticator) Register(t testing.TB, options []byte) json.RawMessage {
	t.Helper()
	var creation struct {
		PublicKey struct {
			Challenge string `json:"challenge"`
		} `json:"publicKey"`
	}
	if err := json.Unmarshal(options, &creation); err != nil {
		t.Fatalf("registration options: %v", err)
	}

	// COSE_Key for an ES256 public key.
	x, y := a.key.PublicKey.X.FillBytes(make([]byte, 32)), a.key.PublicKey.Y.FillBytes(make([]byte, 32))
	cose, err := webauthncbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1, -2: x, -3: y})
	if err != nil {
		t.Fatal(err)
	}

	// authData = rpIdHash | flags(UP|UV|AT) | signCount | AAGUID | credIdLen | credId | cose key
	flags := byte(protocol.FlagUserPresent | protocol.FlagUserVerified | protocol.FlagAttestedCredentialData)
	authData := append([]byte{}, a.rpIDHash()...)
	authData = append(authData, flags, 0, 0, 0, 0)
	authData = append(authData, make([]byte, 16)...)
	authData = binary.BigEndian.AppendUint16(authData, uint16(len(a.credID)))
	authData = append(authData, a.credID...)
	authData = append(authData, cose...)

	att, err := webauthncbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": authData})
	if err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(map[string]any{
		"id": b64(a.credID), "rawId": b64(a.credID), "type": "public-key",
		"response": map[string]any{
			"clientDataJSON":    b64(a.clientData(t, "webauthn.create", creation.PublicKey.Challenge)),
			"attestationObject": b64(att),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Assert answers a "get assertion" request for a discoverable credential owned by
// userHandle (may be nil). options is the data of the login begin response.
func (a *SoftAuthenticator) Assert(t testing.TB, challenge string, userHandle []byte) json.RawMessage {
	t.Helper()
	a.count++
	authData := append([]byte{}, a.rpIDHash()...)
	authData = append(authData, byte(protocol.FlagUserPresent|protocol.FlagUserVerified))
	authData = binary.BigEndian.AppendUint32(authData, a.count)

	cd := a.clientData(t, "webauthn.get", challenge)
	cdHash := sha256.Sum256(cd)
	signed := sha256.Sum256(append(append([]byte{}, authData...), cdHash[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, a.key, signed[:])
	if err != nil {
		t.Fatal(err)
	}
	resp := map[string]any{
		"clientDataJSON": b64(cd), "authenticatorData": b64(authData), "signature": b64(sig),
	}
	if userHandle != nil {
		resp["userHandle"] = b64(userHandle)
	}
	out, err := json.Marshal(map[string]any{
		"id": b64(a.credID), "rawId": b64(a.credID), "type": "public-key", "response": resp,
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
