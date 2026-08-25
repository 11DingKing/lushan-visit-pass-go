package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
	_ "time/tzdata"
)

type Config struct {
	HTTPAddr       string
	DatabasePath   string
	SessionTTL     time.Duration
	WorkerInterval time.Duration
	WorkerLease    time.Duration
	Timezone       *time.Location
	BodyLimit      int64
	ShutdownGrace  time.Duration
}

func Load() (Config, error) {
	locationName := value("LUSHAN_TIMEZONE", "Asia/Shanghai")
	location, err := time.LoadLocation(locationName)
	if err != nil {
		return Config{}, fmt.Errorf("load timezone %q: %w", locationName, err)
	}

	config := Config{
		HTTPAddr:       value("LUSHAN_HTTP_ADDR", ":8080"),
		DatabasePath:   value("LUSHAN_DATABASE_PATH", "./data/lushan.db"),
		SessionTTL:     8 * time.Hour,
		WorkerInterval: 500 * time.Millisecond,
		WorkerLease:    30 * time.Second,
		Timezone:       location,
		BodyLimit:      1 << 20,
		ShutdownGrace:  10 * time.Second,
	}

	if config.SessionTTL, err = duration("LUSHAN_SESSION_TTL", config.SessionTTL); err != nil {
		return Config{}, err
	}
	if config.WorkerInterval, err = duration("LUSHAN_WORKER_INTERVAL", config.WorkerInterval); err != nil {
		return Config{}, err
	}
	if config.WorkerLease, err = duration("LUSHAN_WORKER_LEASE", config.WorkerLease); err != nil {
		return Config{}, err
	}
	if config.BodyLimit, err = integer("LUSHAN_BODY_LIMIT", config.BodyLimit); err != nil {
		return Config{}, err
	}
	if config.ShutdownGrace, err = duration("LUSHAN_SHUTDOWN_GRACE", config.ShutdownGrace); err != nil {
		return Config{}, err
	}
	if err := config.Validate(); err != nil {
		return Config{}, err
	}
	return config, nil
}

func (c Config) Validate() error {
	var problems []error
	if c.HTTPAddr == "" {
		problems = append(problems, errors.New("HTTP address is required"))
	}
	if c.DatabasePath == "" {
		problems = append(problems, errors.New("database path is required"))
	}
	if c.SessionTTL <= 0 {
		problems = append(problems, errors.New("session TTL must be positive"))
	}
	if c.WorkerInterval <= 0 {
		problems = append(problems, errors.New("worker interval must be positive"))
	}
	if c.WorkerLease <= c.WorkerInterval {
		problems = append(problems, errors.New("worker lease must exceed interval"))
	}
	if c.Timezone == nil {
		problems = append(problems, errors.New("timezone is required"))
	}
	if c.BodyLimit < 1024 {
		problems = append(problems, errors.New("body limit is too small"))
	}
	return errors.Join(problems...)
}

func value(name, fallback string) string {
	if current := os.Getenv(name); current != "" {
		return current
	}
	return fallback
}

func duration(name string, fallback time.Duration) (time.Duration, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", name, err)
	}
	return parsed, nil
}

func integer(name string, fallback int64) (int64, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", name, err)
	}
	return parsed, nil
}
