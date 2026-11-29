package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/lucaswilliameufrasio/tailscale-forwarder/pkg/text"

	"github.com/caarlos0/env/v11"
)

type Config struct {
	TSHostname   string `env:"TS_HOSTNAME,required"`
	TSAuthKey    string `env:"TS_AUTHKEY,required"`
	TSControlURL string `env:"TS_CONTROL_URL"`
	TSStateDir   string `env:"TS_STATE_DIR"`
	TSEphemeral  bool   `env:"TS_EPHEMERAL" envDefault:"true"`
	TSDebugMTU   int    `env:"TS_DEBUG_MTU" envDefault:"1230"`

	ControlSource string   `env:"CONTROL_SOURCE" envDefault:"env"`
	DatabaseURL   string   `env:"DATABASE_URL"`
	APIKey        string   `env:"API_KEY"`
	APIKeys       []string `env:"API_KEYS" envSeparator:","`

	HTTPAddr string `env:"HTTP_ADDR" envDefault:":8080"`

	MaxConnsPerListener int           `env:"MAX_CONNS_PER_LISTENER" envDefault:"512"`
	TCPIdleTimeout      time.Duration `env:"TCP_IDLE_TIMEOUT" envDefault:"0s"`
	MetricsToken        string        `env:"METRICS_TOKEN"`
	MappingsFile        string        `env:"MAPPINGS_FILE"`
}

// EffectiveAPIKeys returns the list of accepted API keys: API_KEYS if set,
// otherwise a single-element slice with API_KEY (backwards compatible).
func (c *Config) EffectiveAPIKeys() []string {
	if len(c.APIKeys) > 0 {
		return c.APIKeys
	}
	if c.APIKey != "" {
		return []string{c.APIKey}
	}
	return nil
}

func Load() (*Config, error) {
	var cfg Config
	var errs []error

	if err := env.Parse(&cfg); err != nil {
		if e, ok := err.(env.AggregateError); ok {
			errs = append(errs, e.Errors...)
		} else {
			errs = append(errs, err)
		}
	}

	errs = append(errs, cfg.Validate()...)

	sanitizedHostname := text.SanitizeString(cfg.TSHostname)
	if sanitizedHostname == "" {
		errs = append(errs, fmt.Errorf("TS_HOSTNAME must be a valid hostname, before sanitization: %q, after sanitization: %q", cfg.TSHostname, sanitizedHostname))
	}
	cfg.TSHostname = sanitizedHostname

	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}

	os.Setenv("TS_DEBUG_MTU", strconv.Itoa(cfg.TSDebugMTU))

	return &cfg, nil
}

func (c *Config) Validate() []error {
	var errs []error

	if c.ControlSource != "env" && c.ControlSource != "postgres" {
		errs = append(errs, fmt.Errorf("CONTROL_SOURCE must be \"env\" or \"postgres\", got %q", c.ControlSource))
	}

	if c.ControlSource == "postgres" && c.DatabaseURL == "" {
		errs = append(errs, fmt.Errorf("DATABASE_URL is required when CONTROL_SOURCE=postgres"))
	}

	if c.ControlSource == "postgres" && len(c.EffectiveAPIKeys()) == 0 {
		errs = append(errs, fmt.Errorf("API_KEY or API_KEYS is required when CONTROL_SOURCE=postgres"))
	}

	if c.MaxConnsPerListener <= 0 {
		errs = append(errs, fmt.Errorf("MAX_CONNS_PER_LISTENER must be positive"))
	}

	if c.TCPIdleTimeout < 0 {
		errs = append(errs, fmt.Errorf("TCP_IDLE_TIMEOUT must be zero or positive"))
	}

	return errs
}
