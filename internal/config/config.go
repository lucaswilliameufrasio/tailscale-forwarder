package config

import (
	"fmt"
	"os"
	"strconv"

	"main/pkg/logger"
	"main/pkg/text"

	"github.com/caarlos0/env/v11"
)

var Cfg = config{}

type config struct {
	TSHostname   string `env:"TS_HOSTNAME,required"`
	TSAuthKey    string `env:"TS_AUTHKEY,required"`
	TSControlURL string `env:"TS_CONTROL_URL"`
	TSStateDir   string `env:"TS_STATE_DIR"`
	TSEphemeral  bool   `env:"TS_EPHEMERAL" envDefault:"true"`
	TSDebugMTU   int    `env:"TS_DEBUG_MTU" envDefault:"1230"`

	ControlSource string `env:"CONTROL_SOURCE" envDefault:"env"`
	DatabaseURL   string `env:"DATABASE_URL"`
	APIKey        string `env:"API_KEY"`
}

func Load() {
	var errs []error

	if err := env.Parse(&Cfg); err != nil {
		if e, ok := err.(env.AggregateError); ok {
			errs = append(errs, e.Errors...)
		} else {
			errs = append(errs, err)
		}
	}

	errs = append(errs, Validate()...)

	sanitizedHostname := text.SanitizeString(Cfg.TSHostname)
	if sanitizedHostname == "" {
		errs = append(errs, fmt.Errorf("TS_HOSTNAME must be a valid hostname, before sanitization: %q, after sanitization: %q", Cfg.TSHostname, sanitizedHostname))
	}
	Cfg.TSHostname = sanitizedHostname

	if len(errs) > 0 {
		logger.Stderr.Error().Caller().Errs("errors", errs).Msg("configuration error(s) found")
		os.Exit(1)
	}

	os.Setenv("TS_DEBUG_MTU", strconv.Itoa(Cfg.TSDebugMTU))
}

func Validate() []error {
	var errs []error

	if Cfg.ControlSource != "env" && Cfg.ControlSource != "postgres" {
		errs = append(errs, fmt.Errorf("CONTROL_SOURCE must be \"env\" or \"postgres\", got %q", Cfg.ControlSource))
	}

	if Cfg.ControlSource == "postgres" && Cfg.DatabaseURL == "" {
		errs = append(errs, fmt.Errorf("DATABASE_URL is required when CONTROL_SOURCE=postgres"))
	}

	if Cfg.ControlSource == "postgres" && Cfg.APIKey == "" {
		errs = append(errs, fmt.Errorf("API_KEY is required when CONTROL_SOURCE=postgres"))
	}

	return errs
}
