package protocol

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"
)

const (
	keyPrefix = "ed25519:"
	leeway    = 30 * time.Second

	ProofKind   = "channel-proof"
	TokenKind   = "channel-token"
	ConsentKind = "channel-consent"

	MaxProofLife = 60 * time.Second
	MaxTokenLife = 10 * time.Minute
)

var b64 = base64.RawURLEncoding

// Key is a participant's private key.
type Key struct{ private ed25519.PrivateKey }

func NewKey() Key {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	return Key{private}
}

// Public is the form used on the wire.
func (k Key) Public() string {
	return keyPrefix + b64.EncodeToString(k.private.Public().(ed25519.PublicKey))
}

func (k Key) IsZero() bool { return k.private == nil }

func (k Key) MarshalText() ([]byte, error) { return []byte(b64.EncodeToString(k.private.Seed())), nil }

func (k *Key) UnmarshalText(text []byte) error {
	seed, err := b64.DecodeString(string(text))
	if err != nil || len(seed) != ed25519.SeedSize {
		return Errorf(InvalidRequest, "stored key is damaged")
	}
	k.private = ed25519.NewKeyFromSeed(seed)
	return nil
}

// Claims covers every kind of signed object in the draft.
type Claims struct {
	Key       string `json:"key,omitempty"`
	Issuer    string `json:"iss,omitempty"`
	Subject   string `json:"sub,omitempty"`
	Audience  string `json:"aud,omitempty"`
	Owner     string `json:"owner,omitempty"`
	Act       string `json:"act,omitempty"`
	App       string `json:"app,omitempty"`
	SignIn    string `json:"sign_in,omitempty"` // which sign-in of the app, for the network itself
	IssuedAt  int64  `json:"iat,omitempty"`
	ExpiresAt int64  `json:"exp,omitempty"`
}

type header struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

// Sign makes a JSON Web Token of the given kind.
func (k Key) Sign(kind string, c Claims) string {
	h, _ := json.Marshal(header{"EdDSA", kind})
	body, _ := json.Marshal(c)
	signed := b64.EncodeToString(h) + "." + b64.EncodeToString(body)
	return signed + "." + b64.EncodeToString(ed25519.Sign(k.private, []byte(signed)))
}

// Proof authenticates the key to a network root.
func (k Key) Proof(network string) string {
	now := time.Now()
	return k.Sign(ProofKind, Claims{Key: k.Public(), Audience: network,
		IssuedAt: now.Unix(), ExpiresAt: now.Add(MaxProofLife).Unix()})
}

// Kind reads the declared kind without trusting it.
func Kind(token string) string {
	head, _, _ := strings.Cut(token, ".")
	var h header
	if raw, err := b64.DecodeString(head); err != nil || json.Unmarshal(raw, &h) != nil {
		return ""
	}
	return h.Typ
}

// Verify checks kind, signature and times. With an empty publicKey, the token
// must be signed by the key it names.
func Verify(token, kind, publicKey string) (*Claims, error) {
	refuse := func(why string) (*Claims, error) { return nil, Errorf(Unauthenticated, "%s", why) }
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return refuse("credential is missing or malformed")
	}
	var h header
	raw, err := b64.DecodeString(parts[0])
	if err != nil || json.Unmarshal(raw, &h) != nil || h.Alg != "EdDSA" || h.Typ != kind {
		return refuse("credential is not a " + kind)
	}
	var c Claims
	raw, err = b64.DecodeString(parts[1])
	if err != nil || json.Unmarshal(raw, &c) != nil {
		return refuse("credential is malformed")
	}
	if publicKey == "" {
		publicKey = c.Key
	}
	key, err := b64.DecodeString(strings.TrimPrefix(publicKey, keyPrefix))
	signature, sigErr := b64.DecodeString(parts[2])
	if err != nil || sigErr != nil || !strings.HasPrefix(publicKey, keyPrefix) || len(key) != ed25519.PublicKeySize ||
		!ed25519.Verify(key, []byte(parts[0]+"."+parts[1]), signature) {
		return refuse("credential signature is not valid")
	}
	if kind == ConsentKind {
		return &c, nil
	}
	limit := MaxTokenLife
	if kind == ProofKind {
		limit = MaxProofLife
	}
	now, issued, expires := time.Now(), time.Unix(c.IssuedAt, 0), time.Unix(c.ExpiresAt, 0)
	switch {
	case now.After(expires):
		return refuse("credential has expired")
	case issued.After(now.Add(leeway)):
		return refuse("credential is not valid yet")
	case expires.Sub(issued) > limit:
		return refuse("credential lasts too long")
	}
	return &c, nil
}
