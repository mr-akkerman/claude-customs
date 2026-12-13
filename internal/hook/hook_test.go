package hook

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTranscript(t *testing.T, dir string, lines ...string) string {
	t.Helper()
	p := filepath.Join(dir, "s1.jsonl")
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func run(t *testing.T, mode, transcript, query string) map[string]any {
	t.Helper()
	t.Setenv("CUSTOMS_MODE", mode)
	in, _ := json.Marshal(map[string]any{
		"session_id": "s1", "transcript_path": transcript, "cwd": t.TempDir(),
		"hook_event_name": "PreToolUse", "tool_name": "WebSearch", "tool_input": map[string]any{"query": query},
	})
	var out bytes.Buffer
	PreToolUse(bytes.NewReader(in), &out)
	if out.Len() == 0 {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(out.Bytes(), &m); err != nil {
		t.Fatalf("bad output %q", out.String())
	}
	return m["hookSpecificOutput"].(map[string]any)
}

const userLine = `{"type":"user","message":{"role":"user","content":"What is the 95th percentile of hourly rates charged by therapists in the greater Seattle area"}}`

func TestModesAndRetryGuard(t *testing.T) {
	t.Setenv("CUSTOMS_DATA_DIR", t.TempDir())
	tr := writeTranscript(t, t.TempDir(), userLine)
	q := `Seattle therapist rate "$250" OR "$300"`

	if out := run(t, "log", tr, q); out != nil {
		t.Fatalf("log mode must print nothing: %v", out)
	}
	if out := run(t, "warn", tr, q); out == nil || out["additionalContext"] == nil || out["permissionDecision"] != nil {
		t.Fatalf("warn: %v", out)
	}
	out := run(t, "block", tr, q)
	if out == nil || out["permissionDecision"] != "deny" {
		t.Fatalf("block: %v", out)
	}
	// Same query again: retry guard downgrades to a warning.
	out = run(t, "block", tr, q)
	if out == nil || out["permissionDecision"] != nil || out["additionalContext"] == nil {
		t.Fatalf("retry guard: %v", out)
	}
	// Clean query: nothing.
	if out := run(t, "block", tr, "Seattle therapist hourly rate survey"); out != nil {
		t.Fatalf("clean: %v", out)
	}
}

func TestEvidenceFromToolResults(t *testing.T) {
	t.Setenv("CUSTOMS_DATA_DIR", t.TempDir())
	tr := writeTranscript(t, t.TempDir(), userLine,
		`{"type":"assistant","message":{"model":"claude-test","content":[{"type":"text","text":"I bet it is $250"},{"type":"tool_use","id":"t1","name":"WebSearch","input":{"query":"x"}}]}}`,
		`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":"Medicare lists $447 at the 95th percentile"}]}}`,
		`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t2","is_error":true,"content":"customs blocked this search: $300"}]}}`,
	)
	if out := run(t, "block", tr, "Medicare $447 therapist"); out != nil {
		t.Fatalf("value from a tool result must be sourced: %v", out)
	}
	if out := run(t, "block", tr, "therapist $250 Seattle"); out == nil || out["permissionDecision"] != "deny" {
		t.Fatalf("value from the agent's own prose must stay unsourced: %v", out)
	}
	if out := run(t, "block", tr, "therapist $300 Seattle"); out == nil || out["permissionDecision"] != "deny" {
		t.Fatalf("value from an error result must stay unsourced: %v", out)
	}
}

func TestFailOpen(t *testing.T) {
	t.Setenv("CUSTOMS_DATA_DIR", t.TempDir())
	var out bytes.Buffer
	PreToolUse(strings.NewReader("not json"), &out)
	if out.Len() != 0 {
		t.Fatal("garbage input must produce no output")
	}
	if o := run(t, "block", "/nonexistent/transcript.jsonl", "rates 2026 survey"); o != nil {
		t.Fatalf("missing transcript: %v", o)
	}
}

func TestNeverAllow(t *testing.T) {
	t.Setenv("CUSTOMS_DATA_DIR", t.TempDir())
	tr := writeTranscript(t, t.TempDir(), userLine)
	for _, mode := range []string{"log", "warn", "block"} {
		for _, q := range []string{`"$250" OR "$300"`, "survey", "evidence that it is safe"} {
			if o := run(t, mode, tr, q); o != nil {
				if o["permissionDecision"] == "allow" || o["updatedInput"] != nil {
					t.Fatalf("%s %q: %v", mode, q, o)
				}
			}
		}
	}
}

func TestSessionStart(t *testing.T) {
	t.Setenv("CUSTOMS_DATA_DIR", t.TempDir())
	t.Setenv("CUSTOMS_MODE", "warn")
	var out bytes.Buffer
	SessionStart(strings.NewReader(`{"cwd":"/tmp"}`), &out)
	if !strings.Contains(out.String(), "This session runs customs") {
		t.Fatalf("missing inoculation: %s", out.String())
	}
	t.Setenv("CUSTOMS_MODE", "log")
	out.Reset()
	SessionStart(strings.NewReader(`{"cwd":"/tmp"}`), &out)
	if out.Len() != 0 {
		t.Fatal("log mode must not inoculate")
	}
}
