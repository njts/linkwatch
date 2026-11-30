package main

import (
	"fmt"
	"io/ioutil"
	"os"
	"time"

	"gopkg.in/yaml.v2"
)

// Config is linkwatch's YAML configuration.
type Config struct {
	Listen      string   `yaml:"listen"`
	IntervalRaw string   `yaml:"interval"`
	TimeoutRaw  string   `yaml:"timeout"`
	ExportDir   string   `yaml:"export_dir"`
	Targets     []Target `yaml:"targets"`

	Interval time.Duration `yaml:"-"`
	Timeout  time.Duration `yaml:"-"`
}

// Target is one page to check.
type Target struct {
	Name string `yaml:"name" json:"name" binding:"required"`
	URL  string `yaml:"url" json:"url" binding:"required,url"`
	// ExpectStatus is the status code that counts as up; 0 means any 2xx.
	ExpectStatus int `yaml:"expect_status" json:"expect_status"`
}

func loadConfig(path string) (*Config, error) {
	data, err := ioutil.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cfg, err := parseConfig(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

func parseConfig(data []byte) (*Config, error) {
	cfg := &Config{
		Listen:      ":8090",
		IntervalRaw: "1m",
		TimeoutRaw:  "10s",
		ExportDir:   os.TempDir(),
	}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}

	var err error
	if cfg.Interval, err = time.ParseDuration(cfg.IntervalRaw); err != nil {
		return nil, fmt.Errorf("interval: %w", err)
	}
	if cfg.Timeout, err = time.ParseDuration(cfg.TimeoutRaw); err != nil {
		return nil, fmt.Errorf("timeout: %w", err)
	}
	if cfg.Interval < time.Second {
		return nil, fmt.Errorf("interval must be at least 1s, got %s", cfg.Interval)
	}

	seen := map[string]bool{}
	for i, t := range cfg.Targets {
		if t.Name == "" || t.URL == "" {
			return nil, fmt.Errorf("target %d: name and url are required", i+1)
		}
		if seen[t.Name] {
			return nil, fmt.Errorf("target %q is listed twice", t.Name)
		}
		seen[t.Name] = true
	}
	return cfg, nil
}
