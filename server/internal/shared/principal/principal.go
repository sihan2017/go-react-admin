package principal

import (
	"context"
	"net"
	"slices"
	"strings"
	"time"
)

// Kind identifies what type of caller a Principal represents.
// Designed to be generic and extensible across humans, services, AI agents, and tokens.
type Kind string

const (
	KindUser        Kind = "user"
	KindService     Kind = "service"
	KindAgent       Kind = "agent"
	KindAPIKey      Kind = "api_key"
	KindScopedToken Kind = "scoped_token"
)

// Constraints restricts where, when, and on which resources a Principal may operate.
type Constraints struct {
	ExpiresAt        *time.Time        `json:"expires_at,omitempty"`
	AllowedIPs       []string          `json:"allowed_ips,omitempty"`
	AllowedResources []string          `json:"allowed_resources,omitempty"` // e.g. "org.user:123" or "org.user:*"
	MaxUses          int               `json:"max_uses,omitempty"`
	Extra            map[string]string `json:"extra,omitempty"`
}

// Principal is the unified identity & delegation model passed through IAM, Authz, and domain services.
type Principal struct {
	Kind        Kind        `json:"kind"`
	ID          string      `json:"id"`
	TenantID    string      `json:"tenant_id"`
	Username    string      `json:"username,omitempty"`
	DisplayName string      `json:"display_name,omitempty"`
	ClientID    string      `json:"client_id,omitempty"`
	PrimaryOrg  string      `json:"primary_org_id,omitempty"`
	OrgIDs      []string    `json:"org_ids,omitempty"`
	Roles       []string    `json:"roles,omitempty"`
	Scopes      []string    `json:"scopes,omitempty"`
	Actor       *Principal  `json:"actor,omitempty"` // Delegation chain: e.g. AI Agent acting on behalf of User (Actor = delegating user)
	Constraints Constraints `json:"constraints,omitempty"`
	TokenID     string      `json:"token_id,omitempty"`
	SessionID   string      `json:"login_session_id,omitempty"`
	Audience    []string    `json:"audiences,omitempty"`
	SourceIP    string      `json:"source_ip,omitempty"`
}

// EffectiveTenant returns TenantID or "default".
func (p Principal) EffectiveTenant() string {
	if p.TenantID == "" {
		return "default"
	}
	return p.TenantID
}

// AllowsScope checks if Scopes is empty (unrestricted) or contains the action/wildcard.
func (p Principal) AllowsScope(action string) bool {
	if len(p.Scopes) == 0 {
		return true
	}
	for _, s := range p.Scopes {
		if s == "*" || s == action {
			return true
		}
		if strings.HasSuffix(s, ":*") {
			prefix := strings.TrimSuffix(s, "*")
			if strings.HasPrefix(action, prefix) {
				return true
			}
		}
	}
	return false
}

// MatchesIP checks AllowedIPs (CIDR or exact IP) when configured.
func (p Constraints) MatchesIP(ipStr string) bool {
	if len(p.AllowedIPs) == 0 {
		return true
	}
	if ipStr == "" {
		return false
	}
	ip := net.ParseIP(ipStr)
	for _, allowed := range p.AllowedIPs {
		if allowed == ipStr {
			return true
		}
		if _, cidr, err := net.ParseCIDR(allowed); err == nil && ip != nil && cidr.Contains(ip) {
			return true
		}
	}
	return false
}

// MatchesResource checks AllowedResources ("type:id" or "type:*") when configured.
func (p Constraints) MatchesResource(resourceType, resourceID string) bool {
	if len(p.AllowedResources) == 0 {
		return true
	}
	target := resourceType + ":" + resourceID
	wildcard := resourceType + ":*"
	return slices.Contains(p.AllowedResources, target) || slices.Contains(p.AllowedResources, wildcard) || slices.Contains(p.AllowedResources, "*")
}

type ctxKey struct{}

// WithContext stores Principal on ctx.
func WithContext(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

// FromContext retrieves Principal from ctx.
func FromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(ctxKey{}).(Principal)
	return p, ok
}

// MustFromContext returns Principal or a zero-value anonymous Principal.
func MustFromContext(ctx context.Context) Principal {
	p, _ := FromContext(ctx)
	return p
}
