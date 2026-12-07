package config

import (
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/env/v2"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

// fallbackOPCryptoSecret is only usable for local development; Load refuses to
// start a release-mode server with it.
const fallbackOPCryptoSecret = "fde-scaffold-32-byte-crypto-key!"

type Mode string

const (
	ModeStandalone  Mode = "standalone"
	ModeDistributed Mode = "distributed"
)

type Config struct {
	Mode      Mode            `koanf:"mode"`
	Server    ServerConfig    `koanf:"server"`
	Database  DatabaseConfig  `koanf:"database"`
	Redis     RedisConfig     `koanf:"redis"`
	Cache     DriverConfig    `koanf:"cache"`
	KV        DriverConfig    `koanf:"kv"`
	RateLimit RateLimitConfig `koanf:"ratelimit"`
	EventBus  DriverConfig    `koanf:"eventbus"`
	Locker    DriverConfig    `koanf:"locker"`
	Web       WebConfig       `koanf:"web"`
	Auth      AuthConfig      `koanf:"auth"`
	Gateway   GatewayConfig   `koanf:"gateway"`
	DSH       DSHConfig       `koanf:"dsh"`
}

type ServerConfig struct {
	Addr        string   `koanf:"addr"`
	Mode        string   `koanf:"mode"` // debug | release
	CORSOrigins []string `koanf:"cors_origins"`
}

type DatabaseConfig struct {
	DSN          string `koanf:"dsn"`
	MaxOpenConns int    `koanf:"max_open_conns"`
	MaxIdleConns int    `koanf:"max_idle_conns"`
}

type RedisConfig struct {
	Addr     string `koanf:"addr"`
	Password string `koanf:"password"`
	DB       int    `koanf:"db"`
}

type DriverConfig struct {
	Driver string `koanf:"driver"`
}

type RateLimitConfig struct {
	Driver         string  `koanf:"driver"`
	RequestsPerSec float64 `koanf:"requests_per_sec"`
	Burst          int     `koanf:"burst"`
}

type WebConfig struct {
	Embed      *bool  `koanf:"embed"`
	Title      string `koanf:"title"`
	APIBaseURL string `koanf:"api_base_url"`
}

type AuthConfig struct {
	Issuer            string        `koanf:"issuer"`
	AccessTokenTTL    time.Duration `koanf:"access_token_ttl"`
	RefreshTokenTTL   time.Duration `koanf:"refresh_token_ttl"`
	OPCryptoSecret    string        `koanf:"op_crypto_secret"`
	DevMockUpstream   bool          `koanf:"dev_mock_upstream"`
	AccessCookieName  string        `koanf:"access_cookie_name"`
	RefreshCookieName string        `koanf:"refresh_cookie_name"`
	CookieSecure      bool          `koanf:"cookie_secure"`
	PublicOrigin      string        `koanf:"public_origin"`
}

type DSHConfig struct {
	RevocationURL     string        `koanf:"revocation_url"`
	ServiceCredential string        `koanf:"service_credential"`
	DeliveryTimeout   time.Duration `koanf:"delivery_timeout"`
}

type GatewayConfig struct {
	Enabled         bool   `koanf:"enabled"`
	VerifyMode      string `koanf:"verify_mode"` // local | gateway | both
	SharedSecret    string `koanf:"shared_secret"`
	PrincipalHeader string `koanf:"principal_header"`
}

func Load(path string) (*Config, error) {
	k := koanf.New(".")

	if path != "" {
		if err := k.Load(file.Provider(path), yaml.Parser()); err != nil {
			return nil, fmt.Errorf("load config file %s: %w", path, err)
		}
	}

	// Environment override: FDE_MODE -> mode, FDE_DATABASE_DSN -> database.dsn, etc.
	if err := k.Load(env.Provider(".", env.Opt{
		Prefix: "FDE_",
		TransformFunc: func(key, val string) (string, any) {
			k := strings.ToLower(strings.TrimPrefix(key, "FDE_"))
			k = strings.ReplaceAll(k, "_", ".")
			// Fix multi-word field names after naive underscore replacement
			replacer := strings.NewReplacer(
				"max.open.conns", "max_open_conns",
				"max.idle.conns", "max_idle_conns",
				"cors.origins", "cors_origins",
				"requests.per.sec", "requests_per_sec",
				"api.base.url", "api_base_url",
				"access.token.ttl", "access_token_ttl",
				"refresh.token.ttl", "refresh_token_ttl",
				"op.crypto.secret", "op_crypto_secret",
				"dev.mock.upstream", "dev_mock_upstream",
				"access.cookie.name", "access_cookie_name",
				"refresh.cookie.name", "refresh_cookie_name",
				"cookie.secure", "cookie_secure",
				"public.origin", "public_origin",
				"verify.mode", "verify_mode",
				"shared.secret", "shared_secret",
				"principal.header", "principal_header",
				"revocation.url", "revocation_url",
				"service.credential", "service_credential",
				"delivery.timeout", "delivery_timeout",
			)
			return replacer.Replace(k), val
		},
	}), nil); err != nil {
		return nil, fmt.Errorf("load env config: %w", err)
	}

	var cfg Config
	if err := k.Unmarshal("", &cfg); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}

	cfg.applyDefaults()
	if cfg.Server.Mode == "release" && cfg.Auth.OPCryptoSecret == fallbackOPCryptoSecret {
		return nil, fmt.Errorf("auth.op_crypto_secret must be set to a unique 32-byte secret in release mode")
	}
	return &cfg, nil
}

func (c *Config) applyDefaults() {
	if c.Mode == "" {
		c.Mode = ModeStandalone
	}
	if c.Server.Addr == "" {
		c.Server.Addr = ":8080"
	}
	if c.Server.Mode == "" {
		c.Server.Mode = "debug"
	}
	if c.Auth.Issuer == "" {
		c.Auth.Issuer = "http://localhost:8080"
	}
	if c.Auth.AccessTokenTTL == 0 {
		c.Auth.AccessTokenTTL = 15 * time.Minute
	}
	if c.Auth.RefreshTokenTTL == 0 {
		c.Auth.RefreshTokenTTL = 7 * 24 * time.Hour
	}
	if c.Auth.AccessCookieName == "" {
		if c.Server.Mode == "release" {
			c.Auth.AccessCookieName = "__Host-gra_admin_access"
		} else {
			c.Auth.AccessCookieName = "gra_admin_access"
		}
	}
	if c.Auth.RefreshCookieName == "" {
		if c.Server.Mode == "release" {
			c.Auth.RefreshCookieName = "__Http-gra_admin_refresh"
		} else {
			c.Auth.RefreshCookieName = "gra_admin_refresh"
		}
	}
	if c.Server.Mode == "release" {
		c.Auth.CookieSecure = true
	}
	if c.Auth.PublicOrigin == "" {
		c.Auth.PublicOrigin = c.Auth.Issuer
	}
	if c.DSH.DeliveryTimeout <= 0 {
		c.DSH.DeliveryTimeout = 3 * time.Second
	}
	if len(c.Auth.OPCryptoSecret) != 32 {
		slog.Warn("auth.op_crypto_secret missing or not 32 bytes; falling back to the built-in development key. Set a unique 32-byte secret in production")
		c.Auth.OPCryptoSecret = fallbackOPCryptoSecret
	}
	if c.RateLimit.RequestsPerSec <= 0 {
		c.RateLimit.RequestsPerSec = 100
	}
	if c.RateLimit.Burst <= 0 {
		c.RateLimit.Burst = 200
	}
	if c.Gateway.VerifyMode == "" {
		c.Gateway.VerifyMode = "both"
	}
	if c.Gateway.PrincipalHeader == "" {
		c.Gateway.PrincipalHeader = "X-Auth-Principal"
	}
	if c.Web.Title == "" {
		c.Web.Title = "FDE Admin Platform"
	}

	isDist := c.Mode == ModeDistributed
	if c.Cache.Driver == "" {
		if isDist {
			c.Cache.Driver = "redis"
		} else {
			c.Cache.Driver = "memory"
		}
	}
	if c.KV.Driver == "" {
		if isDist {
			c.KV.Driver = "redis"
		} else {
			c.KV.Driver = "postgres"
		}
	}
	if c.RateLimit.Driver == "" {
		if isDist {
			c.RateLimit.Driver = "redis"
		} else {
			c.RateLimit.Driver = "memory"
		}
	}
	if c.EventBus.Driver == "" {
		if isDist {
			c.EventBus.Driver = "redis"
		} else {
			c.EventBus.Driver = "memory"
		}
	}
	if c.Locker.Driver == "" {
		if isDist {
			c.Locker.Driver = "redis"
		} else {
			c.Locker.Driver = "postgres"
		}
	}
	if c.Web.Embed == nil {
		embed := !isDist
		c.Web.Embed = &embed
	}
}

func (c *Config) NeedRedis() bool {
	return c.Cache.Driver == "redis" ||
		c.KV.Driver == "redis" ||
		c.RateLimit.Driver == "redis" ||
		c.EventBus.Driver == "redis" ||
		c.Locker.Driver == "redis"
}

func (c *Config) EmbedWeb() bool {
	return c.Web.Embed != nil && *c.Web.Embed
}
