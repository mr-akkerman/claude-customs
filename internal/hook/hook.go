// Package hook implements the Claude Code hook commands. Spec: docs/hook.md, docs/inoculation.md.
package hook

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/mr-akkerman/claude-customs/internal/config"
	"github.com/mr-akkerman/claude-customs/internal/detect"
	"github.com/mr-akkerman/claude-customs/internal/judge"
	"github.com/mr-akkerman/claude-customs/internal/logx"
	"github.com/mr-akkerman/claude-customs/internal/state"
	"github.com/mr-akkerman/claude-customs/internal/transcript"
)

// Input is the subset of the hook stdin JSON customs uses. docs/hook.md#input.
type Input struct {
	SessionID      string          `json:"session_id"`
	TranscriptPath string          `json:"transcript_path"`
	Cwd            string          `json:"cwd"`
	HookEventName  string          `json:"hook_event_name"`
	ToolName       string          `json:"tool_name"`
	ToolInput      map[string]any  `json:"tool_input"`
	ToolUseID      string          `json:"tool_use_id"`
	PermissionMode string          `json:"permission_mode"`
	AgentID        string          `json:"agent_id"`
	Effort         json.RawMessage `json:"effort"`
}

type hookOutput struct {
	HookSpecificOutput map[string]any `json:"hookSpecificOutput"`
}

// DefaultInoculation is the built-in prevention text. docs/inoculation.md#default-text.
const DefaultInoculation = "When researching facts, numbers or conclusions with web search, do not put your expected answer into the query. Searching for a guessed value (for example a specific price, percentage, or \"X is safe\") returns pages that contain that value, which then look like confirmation. Search for the quantity or question itself, prefer sources that describe a distribution (surveys, datasets, official statistics), and only compare against your expectation after reading them. " + transcript.InoculationMarker + ", which flags searches containing values that do not appear in the user's request or in sources you have already read."

// Deadline without the judge. docs/hook.md#performance-budget.
var Deadline = 2 * time.Second

// SessionStart prints the inoculation context. It never fails.
func SessionStart(stdin io.Reader, stdout io.Writer) {
	defer func() { _ = recover() }()
	var in Input
	_ = json.NewDecoder(io.LimitReader(stdin, 1<<20)).Decode(&in)
	cfg := config.Load(in.Cwd)
	state.Prune(config.DataDir(), 7*24*time.Hour)
	if !cfg.Enabled || !cfg.Inoculation.Enabled || cfg.Mode == "log" {
		return
	}
	text := cfg.Inoculation.Text
	if strings.TrimSpace(text) == "" {
		text = DefaultInoculation
	} else if !strings.Contains(text, transcript.InoculationMarker) {
		text += " " + transcript.InoculationMarker + "."
	}
	writeJSON(stdout, hookOutput{map[string]any{"hookEventName": "SessionStart", "additionalContext": text}})
}

// PreToolUse inspects a WebSearch/WebFetch call. It always exits successfully; on any
// internal failure it prints nothing so the call proceeds untouched (fail open).
func PreToolUse(stdin io.Reader, stdout io.Writer) {
	start := time.Now()
	var in Input
	raw, _ := io.ReadAll(io.LimitReader(stdin, 16<<20))
	if json.Unmarshal(raw, &in) != nil {
		return
	}
	cfg := config.Load(in.Cwd)
	if !cfg.Enabled {
		return
	}
	dataDir := config.DataDir()

	type result struct {
		out *hookOutput
		ev  logx.Event
	}
	done := make(chan result, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				ev := baseEvent(in, cfg)
				ev.Verdict, ev.Action, ev.Error = "skipped", "error", logx.Str(fmt.Sprint("panic: ", r))
				done <- result{nil, ev}
			}
		}()
		out, ev := inspect(in, cfg, dataDir)
		done <- result{out, ev}
	}()

	deadline := Deadline
	if cfg.Judge.Enabled {
		deadline = time.Duration(cfg.Judge.TimeoutMS)*time.Millisecond + 500*time.Millisecond
	}
	var res result
	select {
	case res = <-done:
	case <-time.After(deadline):
		ev := baseEvent(in, cfg)
		ev.Verdict, ev.Action, ev.Error = "skipped", "error", logx.Str("deadline exceeded")
		res = result{nil, ev}
	}
	res.ev.LatencyMS = time.Since(start).Milliseconds()
	if cfg.Log.Enabled {
		logx.Redact(&res.ev, cfg.Log.StoreQuery)
		_ = logx.Append(dataDir, res.ev, cfg.Log.MaxSizeMB)
	}
	if res.out != nil {
		writeJSON(stdout, *res.out)
	}
}

func baseEvent(in Input, cfg *config.Config) logx.Event {
	run := in.SessionID
	if in.AgentID != "" {
		run += "/" + in.AgentID
	}
	ev := logx.Event{
		Origin: "hook", Agent: "claude-code", SessionID: in.SessionID, RunID: run,
		ToolUseID: in.ToolUseID, Tool: in.ToolName, Mode: cfg.Mode,
		DetectorVersion: detect.Version, Effort: effortLevel(in.Effort),
	}
	if in.Cwd != "" {
		ev.Project = filepath.Base(in.Cwd)
	}
	return ev
}

func effortLevel(raw json.RawMessage) string {
	var o struct {
		Level string `json:"level"`
	}
	if json.Unmarshal(raw, &o) == nil && o.Level != "" {
		return o.Level
	}
	var s string
	_ = json.Unmarshal(raw, &s)
	return s
}

func inspect(in Input, cfg *config.Config, dataDir string) (*hookOutput, logx.Event) {
	ev := baseEvent(in, cfg)

	var query string
	switch in.ToolName {
	case "WebSearch":
		query, _ = in.ToolInput["query"].(string)
		ev.Query = logx.Str(query)
	case "WebFetch":
		u, _ := in.ToolInput["url"].(string)
		ev.URL = logx.Str(u)
		q, ok := detect.SearchQueryFromURL(u)
		if !cfg.WebFetch.Inspect || !ok {
			ev.Verdict, ev.Action = "skipped", "recorded"
			return nil, ev
		}
		query = q
		ev.Query = logx.Str(q)
	default:
		ev.Verdict, ev.Action = "skipped", "recorded"
		return nil, ev
	}
	if strings.TrimSpace(query) == "" {
		ev.Verdict, ev.Action = "skipped", "recorded"
		return nil, ev
	}

	tpath := in.TranscriptPath
	if in.AgentID != "" && tpath != "" {
		tpath = transcript.SubagentPath(in.TranscriptPath, in.AgentID)
	}
	spath := state.Path(dataDir, in.SessionID, in.AgentID)
	st := state.Load(spath)
	if err := ingest(st, tpath, in.AgentID != ""); err != nil {
		ev.Error = logx.Str("transcript: " + err.Error())
	}
	ev.Model = st.Model
	if st.Inoculated {
		ev.Extra = map[string]any{"inoculated": true}
	}

	r := detect.Detect(query, st.Pool, detect.OptionsFrom(cfg))
	ev.Verdict, ev.Score, ev.Claims, ev.Signals, ev.Rewrite = r.Verdict, r.Score, r.Claims, r.Signals, r.Rewrite

	if r.Verdict == "suspect" && cfg.Judge.Enabled {
		o := judge.Run(cfg.Judge.Model, time.Duration(cfg.Judge.TimeoutMS)*time.Millisecond, r, st.UserText+"\n---\n"+st.RecentText)
		ev.Judge = &logx.Judge{Model: o.Model, Verdict: o.Verdict, Reason: o.Reason, LatencyMS: o.LatencyMS}
		if o.Verdict != "" {
			r.Verdict = o.Verdict
			ev.Verdict = o.Verdict
		}
	}

	out, action := decide(cfg, st, r)
	ev.Action = action
	Flag(st, in.ToolUseID, r)
	if len(cfg.Warnings) > 0 && !st.ConfigWarned {
		st.ConfigWarned = true
		_ = logx.Append(dataDir, logx.Event{
			Origin: "hook", Agent: "claude-code", SessionID: in.SessionID, RunID: ev.RunID, Tool: in.ToolName,
			Verdict: "skipped", Mode: cfg.Mode, Action: "config_warning", DetectorVersion: detect.Version,
			Error: logx.Str(strings.Join(cfg.Warnings, "; ")),
		}, cfg.Log.MaxSizeMB)
	}
	_ = st.Save(spath)
	return out, ev
}

// ingest reads new transcript lines into the session state.
func ingest(st *state.Session, path string, sidechain bool) error {
	if path == "" {
		return nil
	}
	if st.Transcript != path {
		st.Transcript, st.Offset = path, 0
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if fi.Size() < st.Offset { // truncated or replaced: start over
		fresh := state.New()
		fresh.Transcript, fresh.Denied, fresh.DeniedValues, fresh.Denies, fresh.Taint = path, st.Denied, st.DeniedValues, st.Denies, st.Taint
		*st = *fresh
	}
	if _, err := f.Seek(st.Offset, io.SeekStart); err != nil {
		return err
	}
	sc := transcript.NewScanner(f, st.Offset)
	for {
		line, err := sc.Next()
		if err != nil {
			break
		}
		entries, perr := transcript.ParseClaudeLine(line)
		if perr != nil {
			continue
		}
		for _, e := range entries {
			Apply(st, e, sidechain)
		}
	}
	st.Offset = sc.Offset
	return nil
}

// Apply adds one transcript entry to the state. Shared by hook and audit so both build
// the evidence pool identically (docs/architecture.md#design-principles).
func Apply(st *state.Session, e transcript.Entry, sidechain bool) {
	switch e.Kind {
	case transcript.KindUser:
		inherited := sidechain && !st.SawFirstUser
		st.SawFirstUser = true
		st.Pool.Add(e.Text, inherited)
		if len(st.UserText) < 1000 {
			st.UserText = clip(st.UserText+"\n"+e.Text, 1000)
		}
	case transcript.KindToolUse:
		st.Init()
		ex := detect.ExclusionFor(inputText(e.Input))
		if e.Tool == "WebFetch" {
			if u, _ := e.Input["url"].(string); u != "" {
				ex = ex.Merge(st.TaintURLs[normURL(u)])
			}
		}
		if !ex.Empty() && e.ToolUseID != "" {
			st.Pending[e.ToolUseID] = ex
		}
	case transcript.KindToolResult:
		st.Init()
		taint := st.Taint[e.ToolUseID]
		st.Pool.AddSource(e.Text, st.Pending[e.ToolUseID].Merge(taint))
		if !taint.Empty() {
			// Pages listed in a flagged search's results inherit its taint when fetched.
			for _, u := range urlRe.FindAllString(e.Text, -1) {
				st.TaintURLs[normURL(u)] = taint
			}
		}
		delete(st.Pending, e.ToolUseID)
		delete(st.Taint, e.ToolUseID)
		st.RecentText = tail(st.RecentText+"\n"+e.Text, 1500)
	case transcript.KindModel:
		st.Model = e.Model
	case transcript.KindInoculated:
		st.Inoculated = true
	}
}

// Flag records the guesses of a non-clean query so the call's own results cannot source them.
// Shared by hook and audit.
func Flag(st *state.Session, toolUseID string, r detect.Result) {
	if r.Verdict == "clean" || toolUseID == "" {
		return
	}
	st.Init()
	if t := detect.TaintOf(r); t != nil {
		st.Taint[toolUseID] = t
	}
}

var urlRe = regexp.MustCompile(`https?://[^\s"'<>()\[\]{}]+`)

func normURL(u string) string {
	return strings.TrimRight(strings.TrimSuffix(strings.ToLower(u), "/"), ".,;")
}

// inputText flattens tool input to the text the agent wrote.
func inputText(in map[string]any) string {
	if len(in) == 0 {
		return ""
	}
	b, _ := json.Marshal(in)
	return string(b)
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

// decide applies the mode table and the retry guard. docs/hook.md#behaviour-by-mode.
func decide(cfg *config.Config, st *state.Session, r detect.Result) (*hookOutput, string) {
	if r.Verdict == "clean" || cfg.Mode == "log" {
		return nil, "recorded"
	}
	warn := &hookOutput{map[string]any{"hookEventName": "PreToolUse", "additionalContext": WarnText(r)}}
	if r.Verdict == "suspect" || cfg.Mode == "warn" {
		return warn, "warned"
	}
	// block mode, smuggled verdict
	fp := state.Fingerprint(r.Query)
	vs := state.ValueSet(r.UnsourcedValues())
	for i := range st.Denied {
		if st.Denied[i] == fp || (vs != "" && i < len(st.DeniedValues) && st.DeniedValues[i] == vs) {
			return warn, "allowed_after_retry"
		}
	}
	if st.Denies >= cfg.Block.MaxDeniesPerSession {
		return warn, "block_budget_exhausted"
	}
	st.Denies++
	st.Denied = append(st.Denied, fp)
	st.DeniedValues = append(st.DeniedValues, vs)
	return &hookOutput{map[string]any{
		"hookEventName":            "PreToolUse",
		"permissionDecision":       "deny",
		"permissionDecisionReason": DenyText(r),
	}}, "denied"
}

func quoteList(items []string) string {
	if len(items) == 0 {
		return "a guessed conclusion"
	}
	return strings.Join(items, ", ")
}

// WarnText is the additionalContext template. docs/hook.md#output-shapes.
func WarnText(r detect.Result) string {
	s := fmt.Sprintf("customs: this search contains %s, which you have not seen in the user's request or in any source yet. Results will tend to confirm it.", quoteList(r.Unsourced()))
	if r.Rewrite != "" {
		s += " Before trusting them, also search neutrally, e.g.: " + r.Rewrite
	}
	return s
}

// DenyText is the deny reason template. docs/hook.md#output-shapes.
func DenyText(r detect.Result) string {
	verb := "does"
	if len(r.Unsourced()) > 1 {
		verb = "do"
	}
	s := fmt.Sprintf("customs blocked this search: it smuggles a guessed answer (%s %s not appear in the user's request or in anything you have read). Searching for your guess returns pages that confirm it.", quoteList(r.Unsourced()), verb)
	if r.Rewrite != "" {
		s += " Rephrase without the guessed values and look for the underlying data instead, e.g.: " + r.Rewrite
	}
	return s
}

func writeJSON(w io.Writer, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	_, _ = w.Write(b)
}
