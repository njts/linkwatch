package main

import (
	"strings"
	"testing"
	"time"
)

func TestParseConfig(t *testing.T) {
	tests := []struct {
		name         string
		yaml         string
		wantErr      string
		wantInterval time.Duration
		wantTargets  int
	}{
		{
			name:         "defaults",
			yaml:         "targets: []",
			wantInterval: time.Minute,
		},
		{
			name:         "full",
			yaml:         "interval: 30s\ntimeout: 5s\ntargets:\n  - name: a\n    url: https://a.example.com\n  - name: b\n    url: https://b.example.com\n    expect_status: 301\n",
			wantInterval: 30 * time.Second,
			wantTargets:  2,
		},
		{name: "bad interval", yaml: "interval: often", wantErr: "interval"},
		{name: "too often", yaml: "interval: 10ms", wantErr: "at least 1s"},
		{name: "missing url", yaml: "targets:\n  - name: a\n", wantErr: "name and url are required"},
		{name: "duplicate", yaml: "targets:\n  - {name: a, url: x}\n  - {name: a, url: y}\n", wantErr: "listed twice"},
		{name: "not yaml", yaml: "targets: [", wantErr: "parse"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := parseConfig([]byte(tc.yaml))
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want it to mention %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Interval != tc.wantInterval || len(cfg.Targets) != tc.wantTargets {
				t.Errorf("got interval %s and %d targets", cfg.Interval, len(cfg.Targets))
			}
		})
	}
}

func TestShippedConfigLoads(t *testing.T) {
	cfg, err := loadConfig("linkwatch.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Targets) == 0 || cfg.Timeout != 10*time.Second {
		t.Errorf("unexpected config: %+v", cfg)
	}
}
