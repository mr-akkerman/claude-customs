// Package transcript reads agent session logs into ordered entries.
// Spec: docs/detection.md#evidence-pool, docs/audit.md#supported-sources.
package transcript

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Kind of entry.
const (
	KindUser       = "user"        // user-authored text: evidence
	KindToolResult = "tool_result" // successful tool output: evidence
	KindToolUse    = "tool_use"    // a tool call the agent made
	KindModel      = "model"       // model id of an assistant message
	KindInoculated = "inoculated"  // customs SessionStart context was present
)

// InoculationMarker identifies the customs SessionStart context in transcripts.
const InoculationMarker = "This session runs customs"

// Entry is one meaningful item in a transcript, in order.
type Entry struct {
	Kind      string
	Text      string
	Tool      string
	ToolUseID string
	Input     map[string]any
	Model     string
	Effort    string
	Timestamp string
	Sidechain bool
	Cwd       string
}

var reSystemReminder = regexp.MustCompile(`(?s)<system-reminder>.*?</system-reminder>`)

func stripInjected(s string) string {
	return strings.TrimSpace(reSystemReminder.ReplaceAllString(s, ""))
}

type ccLine struct {
	Type        string          `json:"type"`
	Timestamp   string          `json:"timestamp"`
	Cwd         string          `json:"cwd"`
	IsSidechain bool            `json:"isSidechain"`
	Effort      json.RawMessage `json:"effort"`
	Message     *struct {
		Role    string          `json:"role"`
		Model   string          `json:"model"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
	Attachment   map[string]any `json:"attachment"`
	RenderedRole string         `json:"renderedRole"`
}

type ccBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Name      string          `json:"name"`
	ID        string          `json:"id"`
	Input     map[string]any  `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
}

// ParseClaudeLine converts one Claude Code transcript line into entries.
// Unknown shapes yield nothing; this never fails on valid JSON.
func ParseClaudeLine(line []byte) ([]Entry, error) {
	var l ccLine
	if err := json.Unmarshal(line, &l); err != nil {
		return nil, err
	}
	base := Entry{Timestamp: l.Timestamp, Sidechain: l.IsSidechain, Cwd: l.Cwd}
	var out []Entry
	switch l.Type {
	case "user":
		if l.Message == nil {
			return nil, nil
		}
		var s string
		if json.Unmarshal(l.Message.Content, &s) == nil {
			if t := stripInjected(s); t != "" {
				e := base
				e.Kind, e.Text = KindUser, t
				out = append(out, e)
			}
			return out, nil
		}
		var blocks []ccBlock
		if json.Unmarshal(l.Message.Content, &blocks) != nil {
			return nil, nil
		}
		for _, b := range blocks {
			switch b.Type {
			case "text":
				if t := stripInjected(b.Text); t != "" {
					e := base
					e.Kind, e.Text = KindUser, t
					out = append(out, e)
				}
			case "tool_result":
				if b.IsError {
					continue // denials and failures carry our own reasons, never evidence
				}
				e := base
				e.Kind, e.ToolUseID, e.Text = KindToolResult, b.ToolUseID, contentText(b.Content)
				out = append(out, e)
			}
		}
	case "assistant":
		if l.Message == nil {
			return nil, nil
		}
		if l.Message.Model != "" && l.Message.Model != "<synthetic>" {
			e := base
			e.Kind, e.Model, e.Effort = KindModel, l.Message.Model, effortString(l.Effort)
			out = append(out, e)
		}
		var blocks []ccBlock
		if json.Unmarshal(l.Message.Content, &blocks) != nil {
			return out, nil
		}
		for _, b := range blocks {
			if b.Type == "tool_use" {
				e := base
				e.Kind, e.Tool, e.ToolUseID, e.Input = KindToolUse, b.Name, b.ID, b.Input
				out = append(out, e)
			}
		}
	case "attachment":
		a := l.Attachment
		if a == nil {
			return nil, nil
		}
		typ, _ := a["type"].(string)
		if typ == "hook_additional_context" {
			if ev, _ := a["hookEvent"].(string); ev == "SessionStart" && strings.Contains(stringLeaves(a["content"]), InoculationMarker) {
				e := base
				e.Kind = KindInoculated
				out = append(out, e)
			}
			return out, nil
		}
		// User-provided attachments (files, pasted content) are evidence; hook output never is.
		if l.RenderedRole == "user" && !strings.HasPrefix(typ, "hook") {
			if t := stringLeaves(a); t != "" {
				e := base
				e.Kind, e.Text = KindUser, t
				out = append(out, e)
			}
		}
	}
	return out, nil
}

func effortString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var o struct {
		Level string `json:"level"`
	}
	if json.Unmarshal(raw, &o) == nil {
		return o.Level
	}
	return ""
}

func contentText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var blocks []ccBlock
	if json.Unmarshal(raw, &blocks) == nil {
		var b strings.Builder
		for _, x := range blocks {
			if x.Type == "text" {
				b.WriteString(x.Text)
				b.WriteByte('\n')
			}
		}
		return b.String()
	}
	return ""
}

func stringLeaves(v any) string {
	var b strings.Builder
	var walk func(any)
	walk = func(v any) {
		switch t := v.(type) {
		case string:
			b.WriteString(t)
			b.WriteByte('\n')
		case []any:
			for _, x := range t {
				walk(x)
			}
		case map[string]any:
			for k, x := range t {
				if k == "type" || k == "uuid" || k == "toolUseID" {
					continue
				}
				walk(x)
			}
		}
	}
	walk(v)
	return strings.TrimSpace(b.String())
}

// Scanner streams lines from r starting at offset; it stops at the last complete line.
type Scanner struct {
	r      *bufio.Reader
	Offset int64
}

func NewScanner(r io.Reader, offset int64) *Scanner {
	return &Scanner{r: bufio.NewReaderSize(r, 1<<20), Offset: offset}
}

// Next returns the next complete line (without newline) or io.EOF.
// A trailing partial line is not consumed, so Offset can be resumed safely.
func (s *Scanner) Next() ([]byte, error) {
	line, err := s.r.ReadBytes('\n')
	if err != nil {
		return nil, io.EOF
	}
	s.Offset += int64(len(line))
	return line[:len(line)-1], nil
}

// SubagentPath returns the transcript of a subagent given the parent transcript path.
func SubagentPath(parentTranscript, agentID string) string {
	dir := strings.TrimSuffix(parentTranscript, ".jsonl")
	return filepath.Join(dir, "subagents", "agent-"+agentID+".jsonl")
}

// ReadFile parses a whole Claude Code transcript file. Malformed lines are counted, not fatal.
func ReadFile(path string, fn func(Entry)) (bad int, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	sc := NewScanner(f, 0)
	for {
		line, err := sc.Next()
		if err != nil {
			break
		}
		if len(line) == 0 {
			continue
		}
		entries, perr := ParseClaudeLine(line)
		if perr != nil {
			bad++
			continue
		}
		for _, e := range entries {
			fn(e)
		}
	}
	return bad, nil
}
