// Package config resolves customs settings. Spec: docs/configuration.md.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Config is the effective configuration.
type Config struct {
	Mode            string             `json:"mode"`
	Enabled         bool               `json:"enabled"`
	Inoculation     Inoculation        `json:"inoculation"`
	Thresholds      Thresholds         `json:"thresholds"`
	Weights         map[string]float64 `json:"weights"`
	Provenance      Provenance         `json:"provenance"`
	DefaultCurrency string             `json:"default_currency"`
	IgnorePatterns  []string           `json:"ignore_patterns"`
	WebFetch        WebFetch           `json:"webfetch"`
	Block           Block              `json:"block"`
	Judge           Judge              `json:"judge"`
	Log             Log                `json:"log"`

	// Warnings collects invalid values that fell back to defaults.
	Warnings []string `json:"-"`
	ignoreRe []*regexp.Regexp
}

type Inoculation struct {
	Enabled bool   `json:"enabled"`
	Text    string `json:"text"`
}
type Thresholds struct {
	Suspect  float64 `json:"suspect"`
	Smuggled float64 `json:"smuggled"`
}
type Provenance struct {
	Tolerance float64 `json:"tolerance"`
}
type WebFetch struct {
	Inspect bool `json:"inspect"`
}
type Block struct {
	MaxDeniesPerSession int `json:"max_denies_per_session"`
}
type Judge struct {
	Enabled   bool   `json:"enabled"`
	Model     string `json:"model"`
	TimeoutMS int    `json:"timeout_ms"`
}
type Log struct {
	Enabled    bool   `json:"enabled"`
	StoreQuery string `json:"store_query"`
	MaxSizeMB  int    `json:"max_size_mb"`
}

// DefaultWeights mirrors docs/detection.md#signals-and-scoring.
var DefaultWeights = map[string]float64{
	"unsourced_money":     0.7,
	"unsourced_percent":   0.6,
	"unsourced_quantity":  0.4,
	"unsourced_number":    0.25,
	"unsourced_magnitude": 0.6,
	"unsourced_range":     0.6,
	"alternation":         0.8,
	"unsourced_verdict":   0.35,
	"confirmatory_frame":  0.25,
}

// Default returns built-in defaults.
func Default() *Config {
	w := map[string]float64{}
	for k, v := range DefaultWeights {
		w[k] = v
	}
	return &Config{
		Mode:            "warn",
		Enabled:         true,
		Inoculation:     Inoculation{Enabled: true},
		Thresholds:      Thresholds{Suspect: 0.3, Smuggled: 0.6},
		Weights:         w,
		Provenance:      Provenance{Tolerance: 0.005},
		DefaultCurrency: "USD",
		WebFetch:        WebFetch{Inspect: true},
		Block:           Block{MaxDeniesPerSession: 5},
		Judge:           Judge{Model: "claude-haiku-5-5", TimeoutMS: 3000},
		Log:             Log{Enabled: true, StoreQuery: "full", MaxSizeMB: 50},
	}
}

// DataDir resolves the persistent data directory.
func DataDir() string {
	if d := os.Getenv("CUSTOMS_DATA_DIR"); d != "" {
		return d
	}
	if d := os.Getenv("CLAUDE_PLUGIN_DATA"); d != "" {
		return d
	}
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "customs")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "customs")
}

// Load resolves config for a project cwd: defaults < plugin userConfig < user file < project file < env.
func Load(cwd string) *Config {
	c := Default()
	c.applyUserConfigEnv()
	c.mergeFile(filepath.Join(DataDir(), "config.json"))
	if p := findProjectConfig(cwd); p != "" {
		c.mergeFile(p)
	}
	c.applyEnv()
	c.validate()
	return c
}

func findProjectConfig(cwd string) string {
	if cwd == "" {
		return ""
	}
	dir := cwd
	for i := 0; i < 64; i++ {
		p := filepath.Join(dir, ".claude", "customs.json")
		if _, err := os.Stat(p); err == nil {
			return p
		}
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return ""
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
	return ""
}

func (c *Config) mergeFile(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	// Decode onto the existing struct: JSON only overwrites keys that are present.
	// Weights is a map, so present keys are merged into the defaults.
	if err := json.Unmarshal(b, c); err != nil {
		c.Warnings = append(c.Warnings, fmt.Sprintf("%s: %v", path, err))
	}
}

// Plugin userConfig values are exposed to hooks as CLAUDE_PLUGIN_OPTION_<KEY>.
func (c *Config) applyUserConfigEnv() {
	if v := os.Getenv("CLAUDE_PLUGIN_OPTION_MODE"); v != "" {
		c.Mode = v
	}
}

func (c *Config) applyEnv() {
	if v := os.Getenv("CUSTOMS_MODE"); v != "" {
		c.Mode = v
	}
	if v, ok := envBool("CUSTOMS_ENABLED"); ok {
		c.Enabled = v
	}
	if v, ok := envBool("CUSTOMS_INOCULATE"); ok {
		c.Inoculation.Enabled = v
	}
	if v, ok := envBool("CUSTOMS_JUDGE"); ok {
		c.Judge.Enabled = v
	}
	if v := os.Getenv("CUSTOMS_JUDGE_MODEL"); v != "" {
		c.Judge.Model = v
	}
	if v := os.Getenv("CUSTOMS_STORE_QUERY"); v != "" {
		c.Log.StoreQuery = v
	}
}

func envBool(k string) (bool, bool) {
	v := os.Getenv(k)
	if v == "" {
		return false, false
	}
	b, err := strconv.ParseBool(strings.ToLower(v))
	if err != nil {
		return false, false
	}
	return b, true
}

func (c *Config) validate() {
	d := Default()
	switch c.Mode {
	case "log", "warn", "block":
	default:
		c.Warnings = append(c.Warnings, "invalid mode "+strconv.Quote(c.Mode))
		c.Mode = d.Mode
	}
	if c.Thresholds.Suspect <= 0 || c.Thresholds.Smuggled <= c.Thresholds.Suspect || c.Thresholds.Smuggled > 1 {
		c.Warnings = append(c.Warnings, "invalid thresholds")
		c.Thresholds = d.Thresholds
	}
	if c.Provenance.Tolerance < 0 || c.Provenance.Tolerance > 0.2 {
		c.Warnings = append(c.Warnings, "invalid provenance.tolerance")
		c.Provenance = d.Provenance
	}
	for k, v := range c.Weights {
		if _, known := DefaultWeights[k]; !known || v < 0 || v > 1 {
			c.Warnings = append(c.Warnings, "invalid weight "+k)
			if known {
				c.Weights[k] = DefaultWeights[k]
			} else {
				delete(c.Weights, k)
			}
		}
	}
	switch c.Log.StoreQuery {
	case "full", "redacted", "none":
	default:
		c.Warnings = append(c.Warnings, "invalid log.store_query")
		c.Log.StoreQuery = d.Log.StoreQuery
	}
	if c.Log.MaxSizeMB <= 0 {
		c.Log.MaxSizeMB = d.Log.MaxSizeMB
	}
	if c.Block.MaxDeniesPerSession < 0 {
		c.Block.MaxDeniesPerSession = d.Block.MaxDeniesPerSession
	}
	if c.Judge.TimeoutMS <= 0 {
		c.Judge.TimeoutMS = d.Judge.TimeoutMS
	}
	if len(c.DefaultCurrency) != 3 {
		c.DefaultCurrency = d.DefaultCurrency
	}
	c.DefaultCurrency = strings.ToUpper(c.DefaultCurrency)
	c.ignoreRe = nil
	for _, p := range c.IgnorePatterns {
		re, err := regexp.Compile(p)
		if err != nil {
			c.Warnings = append(c.Warnings, "invalid ignore pattern "+strconv.Quote(p))
			continue
		}
		c.ignoreRe = append(c.ignoreRe, re)
	}
}

// IgnoreRegexps returns compiled ignore_patterns.
func (c *Config) IgnoreRegexps() []*regexp.Regexp { return c.ignoreRe }

// Weight returns the configured weight of a signal.
func (c *Config) Weight(signal string) float64 {
	if v, ok := c.Weights[signal]; ok {
		return v
	}
	return DefaultWeights[signal]
}
