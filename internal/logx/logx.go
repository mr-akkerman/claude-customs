// Package logx writes and reads customs events. Spec: docs/log-format.md.
package logx

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mr-akkerman/claude-customs/internal/detect"
)

// SchemaVersion of Event.
const SchemaVersion = 1

// Judge outcome recorded on an event.
type Judge struct {
	Model     string `json:"model"`
	Verdict   string `json:"verdict"`
	Reason    string `json:"reason"`
	LatencyMS int64  `json:"latency_ms"`
}

// Event is one inspected tool call.
type Event struct {
	V               int            `json:"v"`
	TS              string         `json:"ts"`
	Origin          string         `json:"origin"`
	Agent           string         `json:"agent"`
	SessionID       string         `json:"session_id"`
	RunID           string         `json:"run_id"`
	ToolUseID       string         `json:"tool_use_id,omitempty"`
	Tool            string         `json:"tool"`
	Model           string         `json:"model,omitempty"`
	Effort          string         `json:"effort,omitempty"`
	Project         string         `json:"project,omitempty"`
	Query           *string        `json:"query"`
	URL             *string        `json:"url"`
	Verdict         string         `json:"verdict"`
	Score           float64        `json:"score"`
	Claims          []detect.Claim `json:"claims"`
	Signals         []string       `json:"signals"`
	Rewrite         string         `json:"rewrite,omitempty"`
	Judge           *Judge         `json:"judge"`
	Mode            string         `json:"mode"`
	Action          string         `json:"action"`
	LatencyMS       int64          `json:"latency_ms"`
	DetectorVersion string         `json:"detector_version"`
	Error           *string        `json:"error"`
	Extra           map[string]any `json:"extra,omitempty"`
}

// Str returns a pointer for optional string fields.
func Str(s string) *string { return &s }

// MaxQueryLen truncates long queries and URLs. docs/log-format.md#concurrency.
const MaxQueryLen = 2000

func truncate(s string) string {
	if len(s) <= MaxQueryLen {
		return s
	}
	cut := MaxQueryLen
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}

var reHost = regexp.MustCompile(`^(https?://[^/?#]+)`)

// Redact applies a store_query policy in place. docs/log-format.md#redaction.
func Redact(e *Event, policy string) {
	switch policy {
	case "redacted":
		if e.Query != nil {
			e.Query = Str(MaskQuery(*e.Query, e.Claims))
		}
		if e.URL != nil {
			e.URL = Str(reHost.FindString(*e.URL))
		}
		e.Rewrite = ""
	case "none":
		e.Query, e.URL, e.Rewrite = nil, nil, ""
		for i := range e.Claims {
			e.Claims[i].Text = ""
		}
	}
}

// MaskQuery keeps claim texts and replaces every other word with a dot.
func MaskQuery(q string, claims []detect.Claim) string {
	keep := make([]string, 0, len(claims))
	for _, c := range claims {
		if c.Text != "" {
			keep = append(keep, c.Text)
		}
	}
	var b strings.Builder
	rest := q
	for len(rest) > 0 {
		idx, which := -1, ""
		for _, k := range keep {
			if i := strings.Index(rest, k); i >= 0 && (idx < 0 || i < idx) {
				idx, which = i, k
			}
		}
		if idx < 0 {
			b.WriteString(maskWords(rest))
			break
		}
		b.WriteString(maskWords(rest[:idx]))
		b.WriteString(which)
		rest = rest[idx+len(which):]
	}
	return b.String()
}

func maskWords(s string) string {
	var b strings.Builder
	inWord := false
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' {
			b.WriteRune(r)
			inWord = false
			continue
		}
		if !inWord {
			b.WriteString("·")
			inWord = true
		}
	}
	return b.String()
}

// Path returns the active log file.
func Path(dataDir string) string { return filepath.Join(dataDir, "events.jsonl") }

// Append writes one event as a single O_APPEND write, rotating when the file is too big.
func Append(dataDir string, e Event, maxSizeMB int) error {
	if e.V == 0 {
		e.V = SchemaVersion
	}
	if e.TS == "" {
		e.TS = time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	}
	if e.Query != nil {
		e.Query = Str(truncate(*e.Query))
	}
	if e.URL != nil {
		e.URL = Str(truncate(*e.URL))
	}
	if e.Claims == nil {
		e.Claims = []detect.Claim{}
	}
	if e.Signals == nil {
		e.Signals = []string{}
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	p := Path(dataDir)
	if fi, err := os.Stat(p); err == nil && maxSizeMB > 0 && fi.Size() > int64(maxSizeMB)<<20 {
		rotated := filepath.Join(dataDir, fmt.Sprintf("events-%s.jsonl", time.Now().UTC().Format("20060102T150405")))
		_ = os.Rename(p, rotated)
	}
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(b)
	return err
}

// Files lists the active and rotated logs in a data dir, oldest first.
func Files(dataDir string) []string {
	rot, _ := filepath.Glob(filepath.Join(dataDir, "events-*.jsonl"))
	sort.Strings(rot)
	if _, err := os.Stat(Path(dataDir)); err == nil {
		rot = append(rot, Path(dataDir))
	}
	return rot
}

// Read loads events from files (or directories containing events*.jsonl).
// Malformed lines are skipped and counted.
func Read(paths []string) ([]Event, int, error) {
	var files []string
	for _, p := range paths {
		fi, err := os.Stat(p)
		if err != nil {
			return nil, 0, err
		}
		if fi.IsDir() {
			found := Files(p)
			if len(found) == 0 {
				more, _ := filepath.Glob(filepath.Join(p, "*.jsonl"))
				sort.Strings(more)
				found = more
			}
			files = append(files, found...)
		} else {
			files = append(files, p)
		}
	}
	var out []Event
	bad := 0
	for _, f := range files {
		fh, err := os.Open(f)
		if err != nil {
			return nil, bad, err
		}
		sc := bufio.NewScanner(fh)
		sc.Buffer(make([]byte, 1<<20), 16<<20)
		for sc.Scan() {
			var e Event
			if json.Unmarshal(sc.Bytes(), &e) != nil || e.V == 0 || e.Verdict == "" {
				bad++
				continue
			}
			out = append(out, e)
		}
		fh.Close()
	}
	return out, bad, nil
}
