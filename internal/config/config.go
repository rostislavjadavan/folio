package config

import (
	"errors"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Address      string
	DatabasePath string
	CookieSecure bool
	AllowSignup  bool
}

func Load() (Config, error) {
	cookieSecure := false
	if raw := valueOrDefault("COOKIE_SECURE", ""); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			return Config{}, errors.New("COOKIE_SECURE must be a boolean")
		}
		cookieSecure = parsed
	}

	allowSignup := true
	if raw := valueOrDefault("ALLOW_SIGNUP", ""); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			return Config{}, errors.New("ALLOW_SIGNUP must be a boolean")
		}
		allowSignup = parsed
	}

	cfg := Config{
		Address:      valueOrDefault("APP_ADDRESS", ":8080"),
		DatabasePath: valueOrDefault("DATABASE_PATH", "./kibinotes.db"),
		CookieSecure: cookieSecure,
		AllowSignup:  allowSignup,
	}
	if cfg.Address == "" {
		return Config{}, errors.New("APP_ADDRESS cannot be empty")
	}
	if cfg.DatabasePath == "" {
		return Config{}, errors.New("DATABASE_PATH cannot be empty")
	}
	return cfg, nil
}

func valueOrDefault(name, fallback string) string {
	value, ok := os.LookupEnv(name)
	if !ok {
		return fallback
	}
	return strings.TrimSpace(value)
}
