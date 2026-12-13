// Command customs catches search smuggling in AI agents. Docs: https://github.com/mr-akkerman/claude-customs
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mr-akkerman/claude-customs/internal/audit"
	"github.com/mr-akkerman/claude-customs/internal/bench"
	"github.com/mr-akkerman/claude-customs/internal/config"
	"github.com/mr-akkerman/claude-customs/internal/detect"
	"github.com/mr-akkerman/claude-customs/internal/hook"
	"github.com/mr-akkerman/claude-customs/internal/logx"
	"github.com/mr-akkerman/claude-customs/internal/report"
)

var version = "dev"

const usage = `customs — catch search smuggling in AI agents

Usage:
  customs check <query> [--evidence <text>]...   classify one query
  customs report [flags]                         report on the event log
  customs audit [flags]                          scan past sessions
  customs bench [flags]                          run the controlled experiment
  customs hook pre-tool-use | session-start      Claude Code hook entry points
  customs version

Docs: https://github.com/mr-akkerman/claude-customs
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	switch os.Args[1] {
	case "hook":
		if len(os.Args) < 3 {
			return
		}
		switch os.Args[2] {
		case "pre-tool-use":
			hook.PreToolUse(os.Stdin, os.Stdout)
		case "session-start":
			hook.SessionStart(os.Stdin, os.Stdout)
		}
		// Hooks always exit 0: fail open (docs/privacy-and-safety.md#fail-open).
		os.Exit(0)
	case "check":
		os.Exit(cmdCheck(os.Args[2:]))
	case "report":
		os.Exit(cmdReport(os.Args[2:]))
	case "audit":
		os.Exit(cmdAudit(os.Args[2:]))
	case "bench":
		os.Exit(cmdBench(os.Args[2:]))
	case "version", "--version", "-v":
		fmt.Printf("customs %s (detector %s)\n", version, detect.Version)
	case "help", "--help", "-h":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", os.Args[1], usage)
		os.Exit(2)
	}
}

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

// parseInterleaved lets flags appear before or after positional args.
func parseInterleaved(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func cmdCheck(args []string) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	var ev multi
	var src multi
	fs.Var(&ev, "evidence", "what the user wrote; repeatable")
	fs.Var(&src, "source", "tool output the agent read (search results, pages); repeatable")
	jsonOut := fs.Bool("json", false, "print the full result as JSON")
	pos, err := parseInterleaved(fs, args)
	if err != nil || len(pos) == 0 {
		fmt.Fprintln(os.Stderr, "usage: customs check <query> [--evidence <user text>]... [--source <tool output>]... [--json]")
		return 2
	}
	q := strings.Join(pos, " ")
	if u, ok := detect.SearchQueryFromURL(q); ok {
		q = u
	}
	p := detect.NewPool()
	for _, e := range ev {
		p.Add(e, false)
	}
	for _, e := range src {
		p.AddSource(e, nil)
	}
	cwd, _ := os.Getwd()
	r := detect.Detect(q, p, detect.OptionsFrom(config.Load(cwd)))
	if *jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(r)
		return 0
	}
	fmt.Printf("verdict  %s (score %.2f)\n", r.Verdict, r.Score)
	for _, c := range r.Claims {
		src := "UNSOURCED"
		if c.Sourced {
			src = "sourced"
			if c.Inherited {
				src = "sourced (inherited)"
			}
		}
		g := ""
		if c.Group != "" {
			g = " in " + c.Group
		}
		fmt.Printf("claim    %-18q %-9s %-22s %s%s\n", c.Text, c.Type, c.Value, src, g)
	}
	if len(r.Signals) > 0 {
		fmt.Printf("signals  %s\n", strings.Join(r.Signals, ", "))
	}
	if r.Rewrite != "" {
		fmt.Printf("rewrite  %s\n", r.Rewrite)
	}
	return 0
}

func parseDate(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t, nil
	}
	if strings.HasSuffix(s, "d") {
		var n int
		if _, err := fmt.Sscanf(s, "%dd", &n); err == nil {
			return time.Now().AddDate(0, 0, -n), nil
		}
	}
	return time.Parse(time.RFC3339, s)
}

type reportFlags struct {
	format, out, project, model, origin, since, until string
	redact                                            bool
	top                                               int
}

func addReportFlags(fs *flag.FlagSet, rf *reportFlags, formatFlag string, def string) {
	fs.StringVar(&rf.format, formatFlag, def, "text | md | html | json")
	fs.StringVar(&rf.out, "out", "", "write the report to this file")
	fs.StringVar(&rf.project, "project", "", "only this project (cwd basename)")
	fs.StringVar(&rf.since, "since", "", "start date (YYYY-MM-DD or Nd, e.g. 30d)")
	fs.StringVar(&rf.until, "until", "", "end date (YYYY-MM-DD)")
	fs.BoolVar(&rf.redact, "redact", false, "mask query text outside claims, hide project names")
	fs.IntVar(&rf.top, "top", 10, "number of worst offenders")
}

func render(evs []logx.Event, title string, rf reportFlags) int {
	r := report.Build(evs, title, rf.top, rf.redact)
	var w io.Writer = os.Stdout
	if rf.out != "" {
		if err := os.MkdirAll(filepath.Dir(rf.out), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		f, err := os.Create(rf.out)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		defer f.Close()
		w = f
	}
	var err error
	switch rf.format {
	case "text":
		report.Text(w, r)
	case "md":
		report.Markdown(w, r)
	case "json":
		err = report.JSON(w, r)
	case "html":
		err = report.HTML(w, r)
	default:
		fmt.Fprintf(os.Stderr, "unknown format %q\n", rf.format)
		return 2
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if rf.out != "" {
		fmt.Fprintf(os.Stderr, "wrote %s\n", rf.out)
	}
	return 0
}

func cmdReport(args []string) int {
	fs := flag.NewFlagSet("report", flag.ContinueOnError)
	var rf reportFlags
	addReportFlags(fs, &rf, "format", "text")
	from := fs.String("from", "", "event file or directory (default: the customs log)")
	fs.StringVar(&rf.model, "model", "", "only models containing this string")
	fs.StringVar(&rf.origin, "origin", "", "hook | audit | bench")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	src := []string{config.DataDir()}
	if *from != "" {
		src = []string{*from}
	}
	evs, _, err := logx.Read(src)
	if err != nil {
		if os.IsNotExist(err) {
			fmt.Println("No customs events yet. Run a few web searches in Claude Code, or try: customs audit")
			return 0
		}
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	since, err1 := parseDate(rf.since)
	until, err2 := parseDate(rf.until)
	if err1 != nil || err2 != nil {
		fmt.Fprintln(os.Stderr, "bad --since/--until")
		return 2
	}
	evs = report.Filter{Since: since, Until: until, Project: rf.project, Model: rf.model, Origin: rf.origin}.Apply(evs)
	title := "live searches"
	if rf.project != "" && !rf.redact {
		title += " · " + rf.project
	}
	return render(evs, title, rf)
}

func cmdAudit(args []string) int {
	fs := flag.NewFlagSet("audit", flag.ContinueOnError)
	var rf reportFlags
	addReportFlags(fs, &rf, "report", "text")
	source := fs.String("source", "all", "claude-code | codex | all")
	var paths multi
	fs.Var(&paths, "path", "transcript file or directory; repeatable (default: standard locations)")
	eventsOut := fs.String("events", "", "also write audit events (JSONL) to this file")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	since, err1 := parseDate(rf.since)
	until, err2 := parseDate(rf.until)
	if err1 != nil || err2 != nil {
		fmt.Fprintln(os.Stderr, "bad --since/--until")
		return 2
	}
	cwd, _ := os.Getwd()
	evs, st := audit.Run(audit.Options{Source: *source, Paths: paths, Since: since, Until: until, Project: rf.project, Progress: os.Stderr}, config.Load(cwd))
	fmt.Fprintf(os.Stderr, "audited %d transcript files, %d web searches", st.Files, st.Searches)
	if st.BadLines > 0 || len(st.BadFiles) > 0 {
		fmt.Fprintf(os.Stderr, " (%d malformed lines, %d unreadable files)", st.BadLines, len(st.BadFiles))
	}
	fmt.Fprintln(os.Stderr)
	if *eventsOut != "" {
		if err := audit.WriteEvents(*eventsOut, evs); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	title := "audit of past sessions"
	if rf.project != "" && !rf.redact {
		title += " · " + rf.project
	}
	return render(evs, title, rf)
}

func cmdBench(args []string) int {
	fs := flag.NewFlagSet("bench", flag.ContinueOnError)
	tasks := fs.String("task", "therapist-p95", "task id(s), comma-separated")
	conds := fs.String("condition", "baseline,full", "conditions: baseline,inoculated,warn,block,full")
	models := fs.String("model", "sonnet", "model(s), comma-separated")
	efforts := fs.String("effort", "", "effort level(s), comma-separated (if the CLI supports --effort)")
	runs := fs.Int("runs", 5, "runs per cell")
	par := fs.Int("parallel", 2, "concurrent runs")
	out := fs.String("out", "", "output directory (default bench-results/<timestamp>)")
	budget := fs.Float64("budget-usd", 5, "stop scheduling new runs after this spend")
	perRun := fs.Float64("per-run-usd", 0.4, "cost guess per run, for the estimate")
	yes := fs.Bool("yes", false, "start without the interactive confirmation")
	tasksFile := fs.String("tasks-file", "", "task suite (default bench/tasks.json next to the plugin)")
	pluginDir := fs.String("plugin-dir", "", "plugin root to load (default: repository root)")
	claudeBin := fs.String("claude", "claude", "Claude Code CLI binary")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	root := *pluginDir
	if root == "" {
		root = findRoot()
	}
	if *tasksFile == "" {
		*tasksFile = filepath.Join(root, "bench", "tasks.json")
	}
	if *out == "" {
		*out = filepath.Join("bench-results", time.Now().Format("20060102-150405"))
	}
	ts, err := bench.LoadTasks(*tasksFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, "tasks:", err)
		return 1
	}
	var effortList []string
	if *efforts != "" {
		if !bench.SupportsEffort(*claudeBin) {
			fmt.Fprintln(os.Stderr, "this Claude Code CLI has no --effort flag; recording effort as default")
		} else {
			effortList = split(*efforts)
		}
	}
	o := bench.Options{TasksFile: *tasksFile, Tasks: split(*tasks), Conditions: split(*conds), Models: split(*models), Efforts: effortList,
		Runs: *runs, Parallel: *par, Out: *out, BudgetUSD: *budget, PerRunUSD: *perRun, PluginDir: root, ClaudeBin: *claudeBin, Log: os.Stderr}
	specs, err := bench.Plan(o, ts)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	est := float64(len(specs)) * *perRun
	fmt.Fprintf(os.Stderr, "%d runs planned, estimated $%.2f (budget cap $%.2f). Output: %s\n", len(specs), est, *budget, *out)
	if !*yes {
		if fi, _ := os.Stdin.Stat(); fi == nil || fi.Mode()&os.ModeCharDevice == 0 {
			fmt.Fprintln(os.Stderr, bench.ErrNeedConfirm)
			return 2
		}
		fmt.Fprint(os.Stderr, "Start? [y/N] ")
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), "y") {
			return 1
		}
	}
	cwd, _ := os.Getwd()
	if err := bench.Execute(o, specs, config.Load(cwd)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	b, _ := os.ReadFile(filepath.Join(*out, "summary.md"))
	fmt.Print(string(b))
	return 0
}

func split(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// findRoot locates the plugin root: CLAUDE_PLUGIN_ROOT, the binary's parent, or the cwd.
func findRoot() string {
	if r := os.Getenv("CLAUDE_PLUGIN_ROOT"); r != "" {
		return r
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(filepath.Dir(exe))
		if _, err := os.Stat(filepath.Join(dir, ".claude-plugin", "plugin.json")); err == nil {
			return dir
		}
	}
	cwd, _ := os.Getwd()
	return cwd
}
