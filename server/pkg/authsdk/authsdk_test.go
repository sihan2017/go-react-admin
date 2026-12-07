package authsdk

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/zhoujian/go-react-admin/server/internal/shared/principal"
)

func TestVerifier_VerifyTokenWithDelegationAndConstraints(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.RS256, Key: priv},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "test-kid"),
	)
	if err != nil {
		t.Fatal(err)
	}

	exp := time.Now().Add(10 * time.Minute)
	claims := Claims{
		Claims: jwt.Claims{
			ID:        "jti-1",
			Issuer:    "http://localhost:8080",
			Subject:   "agent-helper",
			Audience:  jwt.Audience{"admin-web"},
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Expiry:    jwt.NewNumericDate(exp),
		},
		Kind:     principal.KindAgent,
		TenantID: "default",
		Scopes:   []string{"org:user:read"},
		Actor: &ActorClaim{
			Sub:      "user-1",
			Kind:     principal.KindUser,
			Username: "alice",
		},
		Constraints: principal.Constraints{
			AllowedResources: []string{"org.user:42"},
		},
	}
	raw, err := jwt.Signed(signer).Claims(claims).Serialize()
	if err != nil {
		t.Fatal(err)
	}

	v := NewVerifier(VerifierConfig{
		Issuer: "http://localhost:8080",
		LocalKeyFn: func(_ context.Context, _ string) (*rsa.PublicKey, error) {
			return &priv.PublicKey, nil
		},
	})
	p, err := v.VerifyToken(context.Background(), raw)
	if err != nil {
		t.Fatalf("verify failed: %v", err)
	}
	if p.Kind != principal.KindAgent || p.ID != "agent-helper" || p.Actor == nil || p.Actor.ID != "user-1" {
		t.Fatalf("unexpected principal: %+v", p)
	}
	if !p.Constraints.MatchesResource("org.user", "42") || p.Constraints.MatchesResource("org.user", "99") {
		t.Fatalf("unexpected resource constraint matching: %+v", p.Constraints)
	}
}
