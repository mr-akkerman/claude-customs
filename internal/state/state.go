// Package state persists per-session hook state: incremental evidence and the retry guard.
// Spec: docs/configuration.md#file-locations, docs/hook.md#retry-guard.
package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/mr-akkerman/claude-customs/internal/detect"
)

// Session is the persisted state for one run (session or subagent).
type Session struct {
	V            int          `json:"v"`
	Transcript   string       `json:"transcript"`
	Offset       int64        `json:"offset"`
	Pool         *detect.Pool `json:"pool"`
	Model        string       `json:"model,omitempty"`
	Inoculated   bool         `json:"inoculated,omitempty"`
	SawFirstUser bool         `json:"saw_first_user,omitempty"`
	Denied       []string     `json:"denied,omitempty"`        // query fingerprints
	DeniedValues []string     `json:"denied_values,omitempty"` // joined unsourced value sets
	Denies       int          `json:"denies"`
	ConfigWarned bool         `json:"config_warned,omitempty"`
	UserText     string       `json:"user_text,omitempty"`   // head of user messages, for the judge
	RecentText   string       `json:"recent_text,omitempty"` // tail of tool output, for the judge
	Updated      time.Time    `json:"updated"`

	// Laundering guards (docs/detection.md#evidence-pool):
	// Taint holds the guesses of flagged searches, keyed by tool_use_id, so their own results
	// cannot source them. TaintURLs carries a taint to pages the agent then fetches from those
	// results. Pending holds the values the agent itself wrote into a tool call, so the call's
	// output cannot echo them back as evidence.
	Taint     map[string]*detect.Exclusion `json:"taint,omitempty"`
	TaintURLs map[string]*detect.Exclusion `json:"taint_urls,omitempty"`
	Pending   map[string]*detect.Exclusion `json:"pending,omitempty"`
}

// Version of the persisted state; a mismatch discards old state (and re-reads the transcript).
const Version = 2

// New returns empty state.
func New() *Session {
	return &Session{V: Version, Pool: detect.NewPool(), Taint: map[string]*detect.Exclusion{},
		TaintURLs: map[string]*detect.Exclusion{}, Pending: map[string]*detect.Exclusion{}}
}

// Init fills nil maps after decoding.
func (s *Session) Init() {
	if s.Pool == nil {
		s.Pool = detect.NewPool()
	}
	if s.Taint == nil {
		s.Taint = map[string]*detect.Exclusion{}
	}
	if s.TaintURLs == nil {
		s.TaintURLs = map[string]*detect.Exclusion{}
	}
	if s.Pending == nil {
		s.Pending = map[string]*detect.Exclusion{}
	}
}

var unsafe = regexp.MustCompile(`[^A-Za-z0-9_.-]`)

// Path returns the state file for a run key.
func Path(dataDir, sessionID, agentID string) string {
	key := unsafe.ReplaceAllString(sessionID, "_")
	if agentID != "" {
		key += "__" + unsafe.ReplaceAllString(agentID, "_")
	}
	return filepath.Join(dataDir, "sessions", key+".json")
}

// Load returns saved state or a fresh one.
func Load(path string) *Session {
	s := &Session{}
	if b, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(b, s) != nil || s.V != Version {
			return New()
		}
	} else {
		return New()
	}
	s.Init()
	return s
}

// Save writes state atomically.
func (s *Session) Save(path string) error {
	s.Updated = time.Now().UTC()
	s.Pool.Compact()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Fingerprint normalizes a query for the retry guard.
func Fingerprint(q string) string {
	return strings.Join(strings.Fields(strings.ToLower(q)), " ")
}

// ValueSet joins unsourced canonical values into a stable key.
func ValueSet(values []string) string {
	cp := append([]string(nil), values...)
	for i := 1; i < len(cp); i++ {
		for j := i; j > 0 && cp[j] < cp[j-1]; j-- {
			cp[j], cp[j-1] = cp[j-1], cp[j]
		}
	}
	return strings.Join(cp, "|")
}

// Prune removes state files older than maxAge.
func Prune(dataDir string, maxAge time.Duration) {
	files, _ := filepath.Glob(filepath.Join(dataDir, "sessions", "*.json"))
	cutoff := time.Now().Add(-maxAge)
	for _, f := range files {
		if fi, err := os.Stat(f); err == nil && fi.ModTime().Before(cutoff) {
			_ = os.Remove(f)
		}
	}
}
