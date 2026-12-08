package config

import (
	"strings"
	"testing"
	"time"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(nil))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := Config{
		Addr:           "127.0.0.1",
		Port:           8080,
		HTTPTimeout:    10 * time.Second,
		StreamInterval: 60 * time.Second,
		Provider:       "yahoo",
	}
	if cfg != want {
		t.Fatalf("got %+v, want %+v", cfg, want)
	}
	if got := cfg.ListenAddr(); got != "127.0.0.1:8080" {
		t.Fatalf("ListenAddr = %q", got)
	}
}

func TestLoadOverrides(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"PORT":              "9000",
		"ADDR":              "0.0.0.0",
		"HTTP_TIMEOUT":      "3s",
		"STREAM_INTERVAL":   "30s",
		"PROVIDER":          "mock",
		"FALLBACK_PROVIDER": "yahoo",
	}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Port != 9000 || cfg.Addr != "0.0.0.0" || cfg.HTTPTimeout != 3*time.Second ||
		cfg.StreamInterval != 30*time.Second || cfg.Provider != "mock" || cfg.FallbackProvider != "yahoo" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestLoadInvalid(t *testing.T) {
	tests := map[string]struct {
		env     map[string]string
		wantErr string
	}{
		"port not a number":     {map[string]string{"PORT": "abc"}, "PORT"},
		"port out of range":     {map[string]string{"PORT": "70000"}, "PORT"},
		"addr not an ip":        {map[string]string{"ADDR": "example.com"}, "ADDR"},
		"bad timeout":           {map[string]string{"HTTP_TIMEOUT": "soon"}, "HTTP_TIMEOUT"},
		"timeout too small":     {map[string]string{"HTTP_TIMEOUT": "100ms"}, "HTTP_TIMEOUT"},
		"interval too small":    {map[string]string{"STREAM_INTERVAL": "1s"}, "STREAM_INTERVAL"},
		"fallback same as main": {map[string]string{"FALLBACK_PROVIDER": "yahoo"}, "FALLBACK_PROVIDER"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := Load(env(tc.env))
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want mention of %s", err, tc.wantErr)
			}
		})
	}
}
