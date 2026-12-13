// Package audit replays past sessions through the detector. Spec: docs/audit.md.
package audit

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mr-akkerman/claude-customs/internal/config"
	"github.com/mr-akkerman/claude-customs/internal/detect"
	"github.com/mr-akkerman/claude-customs/internal/hook"
	"github.com/mr-akkerman/claude-customs/internal/logx"
	"github.com/mr-akkerman/claude-customs/internal/state"
	"github.com/mr-akkerman/claude-customs/internal/transcript"
)

// Options control an audit run.
type Options struct {
	Source   string // claude-code | codex | all
	Paths    []string
	Since    time.Time
	Until    time.Time
	Project  string
	Origin   string // event origin label: audit (default) or bench
	Progress io.Writer
}

// Stats describe what was read.
type Stats struct {
	Files    int
	BadFiles []string
	BadLines int
	Searches int
}

// DefaultPaths returns the standard transcript roots per source.
func DefaultPaths(source string) map[string]string {
	home, _ := os.UserHomeDir()
	out := map[string]string{}
	if source == "all" || source == "claude-code" {
		out["claude-code"] = filepath.Join(home, ".claude", "projects")
	}
	if source == "all" || source == "codex" {
		out["codex"] = filepath.Join(home, ".codex", "sessions")
	}
	return out
}

type job struct {
	agent string
	path  string
}

// Run audits transcripts and returns events in chronological order.
func Run(o Options, cfg *config.Config) ([]logx.Event, Stats) {
	if o.Origin == "" {
		o.Origin = "audit"
	}
	var jobs []job
	if len(o.Paths) > 0 {
		for _, p := range o.Paths {
			agent := o.Source
			if agent == "" || agent == "all" {
				agent = "claude-code"
				if strings.Contains(p, ".codex") {
					agent = "codex"
				}
			}
			jobs = append(jobs, discover(agent, p, o.Since)...)
		}
	} else {
		for agent, root := range DefaultPaths(o.Source) {
			jobs = append(jobs, discover(agent, root, o.Since)...)
		}
	}
	sort.Slice(jobs, func(i, j int) bool { return jobs[i].path < jobs[j].path })

	opts := detect.OptionsFrom(cfg)
	var (
		mu     sync.Mutex
		events []logx.Event
		st     Stats
		wg     sync.WaitGroup
		done   int
	)
	ch := make(chan job)
	workers := runtime.NumCPU()
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range ch {
				evs, bad, err := auditFile(j, opts, o)
				mu.Lock()
				st.Files++
				st.BadLines += bad
				if err != nil {
					st.BadFiles = append(st.BadFiles, j.path)
				}
				events = append(events, evs...)
				done++
				if o.Progress != nil && len(jobs) > 1000 && done%500 == 0 {
					fmt.Fprintf(o.Progress, "audited %d/%d files\n", done, len(jobs))
				}
				mu.Unlock()
			}
		}()
	}
	for _, j := range jobs {
		ch <- j
	}
	close(ch)
	wg.Wait()

	var filtered []logx.Event
	for _, e := range events {
		if o.Project != "" && e.Project != o.Project {
			continue
		}
		if ts, err := time.Parse(time.RFC3339, e.TS); err == nil {
			if !o.Since.IsZero() && ts.Before(o.Since) {
				continue
			}
			if !o.Until.IsZero() && !ts.Before(o.Until) {
				continue
			}
		}
		filtered = append(filtered, e)
	}
	sort.SliceStable(filtered, func(i, j int) bool { return filtered[i].TS < filtered[j].TS })
	st.Searches = len(filtered)
	return filtered, st
}

func discover(agent, root string, since time.Time) []job {
	var out []job
	fi, err := os.Stat(root)
	if err != nil {
		return nil
	}
	if !fi.IsDir() {
		return []job{{agent, root}}
	}
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if d.Name() == "memory" || d.Name() == "tool-results" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".jsonl") {
			return nil
		}
		if !since.IsZero() {
			if info, err := d.Info(); err == nil && info.ModTime().Before(since) {
				return nil
			}
		}
		out = append(out, job{agent, p})
		return nil
	})
	return out
}

func auditFile(j job, opts detect.Options, o Options) ([]logx.Event, int, error) {
	f, err := os.Open(j.path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()

	parse := transcript.ParseClaudeLine
	if j.agent == "codex" {
		parse = transcript.ParseCodexLine
	}
	base := strings.TrimSuffix(filepath.Base(j.path), ".jsonl")
	sessionID, runID := base, base
	sidechain := false
	if filepath.Base(filepath.Dir(j.path)) == "subagents" {
		sidechain = true
		parent := filepath.Base(filepath.Dir(filepath.Dir(j.path)))
		agentID := strings.TrimPrefix(base, "agent-")
		sessionID, runID = parent, parent+"/"+agentID
	}

	st := &state.Session{Pool: detect.NewPool()}
	var evs []logx.Event
	bad, lines, parsed := 0, 0, 0
	effort, project := "", ""
	sc := transcript.NewScanner(f, 0)
	for {
		line, err := sc.Next()
		if err != nil {
			break
		}
		if len(line) == 0 {
			continue
		}
		lines++
		entries, perr := parse(line)
		if perr != nil {
			bad++
			continue
		}
		parsed++
		for _, e := range entries {
			if e.Cwd != "" {
				project = filepath.Base(e.Cwd)
			}
			if e.Kind == transcript.KindModel && e.Effort != "" {
				effort = e.Effort
			}
			if e.Kind == transcript.KindToolUse {
				if ev, ok := inspectCall(e, st, opts); ok {
					ev.Origin, ev.Agent, ev.SessionID, ev.RunID = o.Origin, j.agent, sessionID, runID
					ev.Effort, ev.Project = effort, project
					evs = append(evs, ev)
				}
				continue
			}
			hook.Apply(st, e, sidechain)
		}
	}
	if lines > 0 && parsed == 0 {
		return nil, bad, fmt.Errorf("unparseable file")
	}
	return evs, bad, nil
}

func inspectCall(e transcript.Entry, st *state.Session, opts detect.Options) (logx.Event, bool) {
	var query string
	ev := logx.Event{V: logx.SchemaVersion, TS: e.Timestamp, ToolUseID: e.ToolUseID, Tool: e.Tool, Model: st.Model, Mode: "audit", Action: "recorded", DetectorVersion: detect.Version}
	switch e.Tool {
	case "WebSearch":
		query, _ = e.Input["query"].(string)
	case "WebFetch":
		u, _ := e.Input["url"].(string)
		q, ok := detect.SearchQueryFromURL(u)
		if !ok {
			return ev, false
		}
		ev.URL = logx.Str(u)
		query = q
	default:
		return ev, false
	}
	if strings.TrimSpace(query) == "" {
		return ev, false
	}
	if ev.TS == "" {
		ev.TS = time.Now().UTC().Format(time.RFC3339)
	}
	r := detect.Detect(query, st.Pool, opts)
	ev.Query = logx.Str(query)
	ev.Verdict, ev.Score, ev.Claims, ev.Signals, ev.Rewrite = r.Verdict, r.Score, r.Claims, r.Signals, r.Rewrite
	if st.Inoculated {
		ev.Extra = map[string]any{"inoculated": true}
	}
	return ev, true
}

// WriteEvents writes events as JSONL.
func WriteEvents(path string, evs []logx.Event) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	for _, e := range evs {
		if err := writeLine(f, e); err != nil {
			return err
		}
	}
	return nil
}

func writeLine(w io.Writer, e logx.Event) error {
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	_, err = w.Write(append(b, '\n'))
	return err
}
