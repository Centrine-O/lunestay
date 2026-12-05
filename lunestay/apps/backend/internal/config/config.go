// Package config reads and validates the service's environment.
package config

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

// SMTPConfig describes the outbound mail server.
type SMTPConfig struct {
	Host     string
	Port     int
	Username string
	Password string
}

// StorageConfig says where uploaded photos live.
//
// Backend is "filesystem" in development and in tests - the alternative,
// MinIO, means Docker - and "s3" against any S3-compatible bucket in
// production. The S3 fields are read only when Backend is "s3".
type StorageConfig struct {
	Backend         string
	Path            string
	Endpoint        string
	Region          string
	Bucket          string
	AccessKeyID     string
	SecretAccessKey string
}

// Config is the validated environment the service runs with.
type Config struct {
	Env                string
	HTTPAddr           string
	DatabaseURL        string
	RedisURL           string
	AppBaseURL         string
	TrustedProxies     []netip.Prefix
	SMTP               SMTPConfig
	MailFrom           string
	GoogleClientID     string
	GoogleClientSecret string
	Storage            StorageConfig
}

// IsProd reports whether the service runs in production, which is what
// decides whether cookies carry the Secure attribute.
func (c Config) IsProd() bool { return c.Env == "production" }

// GoogleEnabled reports whether Google sign-in is configured. Google is
// optional in development; when it is off, the routes 404 and the button hides.
func (c Config) GoogleEnabled() bool {
	return c.GoogleClientID != "" && c.GoogleClientSecret != ""
}

// Load builds a Config from getenv, reporting every problem at once so a
// misconfigured deploy needs one restart to diagnose, not five.
func Load(getenv func(string) string) (Config, error) {
	get := func(key string) string { return strings.TrimSpace(getenv(key)) }

	cfg := Config{
		Env:                get("APP_ENV"),
		HTTPAddr:           get("HTTP_ADDR"),
		DatabaseURL:        get("DATABASE_URL"),
		RedisURL:           get("REDIS_URL"),
		AppBaseURL:         strings.TrimRight(get("APP_BASE_URL"), "/"),
		MailFrom:           get("MAIL_FROM"),
		GoogleClientID:     get("GOOGLE_CLIENT_ID"),
		GoogleClientSecret: get("GOOGLE_CLIENT_SECRET"),
		SMTP: SMTPConfig{
			Host:     get("SMTP_HOST"),
			Username: get("SMTP_USERNAME"),
			Password: get("SMTP_PASSWORD"),
		},
		Storage: StorageConfig{
			Backend:         get("STORAGE_BACKEND"),
			Path:            get("STORAGE_PATH"),
			Endpoint:        get("S3_ENDPOINT"),
			Region:          get("S3_REGION"),
			Bucket:          get("S3_BUCKET"),
			AccessKeyID:     get("S3_ACCESS_KEY_ID"),
			SecretAccessKey: get("S3_SECRET_ACCESS_KEY"),
		},
	}

	if cfg.Env == "" {
		cfg.Env = "development"
	}
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = ":8080"
	}

	var problems []string

	switch cfg.Env {
	case "development", "test", "production":
	default:
		problems = append(problems,
			fmt.Sprintf("APP_ENV must be development, test or production (got %q)", cfg.Env))
	}

	for _, required := range []struct {
		name  string
		value string
	}{
		{"DATABASE_URL", cfg.DatabaseURL},
		{"REDIS_URL", cfg.RedisURL},
		{"APP_BASE_URL", cfg.AppBaseURL},
		{"MAIL_FROM", cfg.MailFrom},
		{"SMTP_HOST", cfg.SMTP.Host},
	} {
		if required.value == "" {
			problems = append(problems, required.name+" is required")
		}
	}

	port := get("SMTP_PORT")
	if port == "" {
		cfg.SMTP.Port = 1025
	} else {
		n, err := strconv.Atoi(port)
		if err != nil || n <= 0 || n > 65535 {
			problems = append(problems, fmt.Sprintf("SMTP_PORT must be a port number (got %q)", port))
		} else {
			cfg.SMTP.Port = n
		}
	}

	prefixes, err := parsePrefixes(get("TRUSTED_PROXIES"))
	if err != nil {
		problems = append(problems, err.Error())
	}
	cfg.TrustedProxies = prefixes

	if cfg.Storage.Backend == "" {
		cfg.Storage.Backend = "filesystem"
	}
	switch cfg.Storage.Backend {
	case "filesystem":
		if cfg.Storage.Path == "" {
			cfg.Storage.Path = "./uploads"
		}
	case "s3":
		// Fail at startup rather than on the first upload, which would be
		// after a host has already chosen a photo.
		for _, required := range []struct {
			name  string
			value string
		}{
			{"S3_REGION", cfg.Storage.Region},
			{"S3_BUCKET", cfg.Storage.Bucket},
			{"S3_ACCESS_KEY_ID", cfg.Storage.AccessKeyID},
			{"S3_SECRET_ACCESS_KEY", cfg.Storage.SecretAccessKey},
		} {
			if required.value == "" {
				problems = append(problems, required.name+" is required when STORAGE_BACKEND=s3")
			}
		}
	default:
		problems = append(problems,
			fmt.Sprintf("STORAGE_BACKEND must be filesystem or s3 (got %q)", cfg.Storage.Backend))
	}

	if cfg.GoogleClientID != "" && cfg.GoogleClientSecret == "" {
		problems = append(problems, "GOOGLE_CLIENT_SECRET is required when GOOGLE_CLIENT_ID is set")
	}

	if len(problems) > 0 {
		return Config{}, fmt.Errorf("invalid configuration:\n  - %s", strings.Join(problems, "\n  - "))
	}
	return cfg, nil
}

// parsePrefixes reads a comma-separated CIDR list.
func parsePrefixes(raw string) ([]netip.Prefix, error) {
	if raw == "" {
		return nil, nil
	}
	var prefixes []netip.Prefix
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(part)
		if err != nil {
			return nil, fmt.Errorf("TRUSTED_PROXIES entry %q is not a CIDR block", part)
		}
		prefixes = append(prefixes, prefix)
	}
	return prefixes, nil
}
