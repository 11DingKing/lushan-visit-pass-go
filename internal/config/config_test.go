package config

import (
	"errors"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	for _, name := range []string{"LUSHAN_HTTP_ADDR", "LUSHAN_DATABASE_PATH", "LUSHAN_SESSION_TTL", "LUSHAN_WORKER_INTERVAL", "LUSHAN_WORKER_LEASE", "LUSHAN_TIMEZONE", "LUSHAN_BODY_LIMIT", "LUSHAN_SHUTDOWN_GRACE"} {
		t.Setenv(name, "")
	}
	config, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if config.HTTPAddr != ":8080" {
		t.Fatalf("HTTPAddr = %q", config.HTTPAddr)
	}
	if config.DatabasePath != "./data/lushan.db" {
		t.Fatalf("DatabasePath = %q", config.DatabasePath)
	}
	if config.SessionTTL != 8*time.Hour {
		t.Fatalf("SessionTTL = %v", config.SessionTTL)
	}
	if config.WorkerInterval != 500*time.Millisecond {
		t.Fatalf("WorkerInterval = %v", config.WorkerInterval)
	}
	if config.WorkerLease != 30*time.Second {
		t.Fatalf("WorkerLease = %v", config.WorkerLease)
	}
	if config.Timezone.String() != "Asia/Shanghai" {
		t.Fatalf("Timezone = %v", config.Timezone)
	}
}

func TestLoadOverrides(t *testing.T) {
	t.Setenv("LUSHAN_HTTP_ADDR", "127.0.0.1:9090")
	t.Setenv("LUSHAN_DATABASE_PATH", "/tmp/custom.db")
	t.Setenv("LUSHAN_SESSION_TTL", "2h")
	t.Setenv("LUSHAN_WORKER_INTERVAL", "2s")
	t.Setenv("LUSHAN_WORKER_LEASE", "12s")
	t.Setenv("LUSHAN_TIMEZONE", "UTC")
	t.Setenv("LUSHAN_BODY_LIMIT", "4096")
	t.Setenv("LUSHAN_SHUTDOWN_GRACE", "3s")
	config, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if config.HTTPAddr != "127.0.0.1:9090" || config.DatabasePath != "/tmp/custom.db" {
		t.Fatalf("string overrides missing: %+v", config)
	}
	if config.SessionTTL != 2*time.Hour || config.WorkerInterval != 2*time.Second || config.WorkerLease != 12*time.Second {
		t.Fatalf("duration overrides missing: %+v", config)
	}
	if config.BodyLimit != 4096 || config.ShutdownGrace != 3*time.Second || config.Timezone.String() != "UTC" {
		t.Fatalf("remaining overrides missing: %+v", config)
	}
}

func TestLoadRejectsMalformedEnvironment(t *testing.T) {
	tests := []struct{ name, variable, value string }{
		{"session duration", "LUSHAN_SESSION_TTL", "tomorrow"},
		{"worker interval", "LUSHAN_WORKER_INTERVAL", "fast"},
		{"worker lease", "LUSHAN_WORKER_LEASE", "soon"},
		{"body limit", "LUSHAN_BODY_LIMIT", "large"},
		{"shutdown grace", "LUSHAN_SHUTDOWN_GRACE", "later"},
		{"timezone", "LUSHAN_TIMEZONE", "Mars/Olympus"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv(test.variable, test.value)
			if _, err := Load(); err == nil {
				t.Fatal("malformed value accepted")
			}
		})
	}
}

func TestValidateCollectsConfigurationProblems(t *testing.T) {
	config := Config{HTTPAddr: "", DatabasePath: "", SessionTTL: 0, WorkerInterval: 0, WorkerLease: 0, Timezone: nil, BodyLimit: 10}
	err := config.Validate()
	if err == nil {
		t.Fatal("invalid config accepted")
	}
	for _, target := range []string{"HTTP address", "database path", "session TTL", "worker interval", "worker lease", "timezone", "body limit"} {
		if !contains(err.Error(), target) {
			t.Fatalf("error %q missing %q", err, target)
		}
	}
	if errors.Is(err, contextCanceled()) {
		t.Fatal("validation error has unrelated cause")
	}
}

func contains(value, part string) bool {
	for index := 0; index+len(part) <= len(value); index++ {
		if value[index:index+len(part)] == part {
			return true
		}
	}
	return false
}

func contextCanceled() error { return errors.New("context canceled") }
