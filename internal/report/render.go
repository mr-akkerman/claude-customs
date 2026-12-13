package report

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/mr-akkerman/claude-customs/internal/logx"
)

// Report is everything a renderer needs. Its JSON form is the stable machine interface.
type Report struct {
	Generated       string     `json:"generated"`
	PeriodStart     string     `json:"period_start"`
	PeriodEnd       string     `json:"period_end"`
	Title           string     `json:"title"`
	Headline        Metrics    `json:"headline"`
	ByModel         []Row      `json:"by_model"`
	ByProject       []Row      `json:"by_project,omitempty"`
	ByOrigin        []Row      `json:"by_origin"`
	ByWeek          []Row      `json:"by_week"`
	ByInoculation   []Row      `json:"by_inoculation,omitempty"`
	Offenders       []Offender `json:"offenders"`
	ClaimMix        []Row      `json:"claim_mix"`
	DetectorVersion []string   `json:"detector_versions"`
	Modes           []string   `json:"modes"`
	Skipped         int        `json:"skipped_events"`
	Redacted        bool       `json:"redacted"`
}

// Offender is one smuggled query with its highlighted claims.
type Offender struct {
	Query    string   `json:"query"`
	Claims   []string `json:"claims"`
	Rewrite  string   `json:"rewrite,omitempty"`
	Model    string   `json:"model,omitempty"`
	Score    float64  `json:"score"`
	TS       string   `json:"ts"`
	Segments []Seg    `json:"-"`
}

// Seg is a piece of a query for highlighting.
type Seg struct {
	Text  string
	Claim bool
}

// Build assembles a report from filtered events.
func Build(evs []logx.Event, title string, top int, redact bool) Report {
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].TS < evs[j].TS })
	r := Report{Generated: time.Now().UTC().Format(time.RFC3339), Title: title, Redacted: redact}
	versions, modes := map[string]bool{}, map[string]bool{}
	for _, e := range evs {
		if !inspected(e) {
			r.Skipped++
			continue
		}
		if r.PeriodStart == "" || e.TS < r.PeriodStart {
			r.PeriodStart = e.TS
		}
		if e.TS > r.PeriodEnd {
			r.PeriodEnd = e.TS
		}
		versions[e.DetectorVersion] = true
		if e.Origin == "hook" {
			modes[e.Mode] = true
		}
	}
	r.Headline = Compute(evs)
	r.ByModel = By(evs, func(e logx.Event) string { return e.Model })
	if !redact {
		r.ByProject = By(evs, func(e logx.Event) string { return e.Project })
	}
	r.ByOrigin = By(evs, func(e logx.Event) string { return e.Origin })
	r.ByWeek = By(evs, Week)
	sort.Slice(r.ByWeek, func(i, j int) bool { return r.ByWeek[i].Key < r.ByWeek[j].Key })
	inoc := By(evs, func(e logx.Event) string {
		if v, ok := e.Extra["inoculated"].(bool); ok && v {
			return "inoculated"
		}
		return "not inoculated"
	})
	if len(inoc) > 1 {
		r.ByInoculation = inoc
	}
	r.ClaimMix = ClaimMix(evs)
	for _, e := range Offenders(evs, top) {
		q := *e.Query
		if redact {
			q = logx.MaskQuery(q, e.Claims)
		}
		o := Offender{Query: q, Model: e.Model, Score: e.Score, TS: e.TS}
		if !redact {
			o.Rewrite = e.Rewrite
		}
		for _, c := range e.Claims {
			if !c.Sourced && c.Text != "" {
				o.Claims = append(o.Claims, c.Text)
			}
		}
		o.Segments = segments(q, o.Claims)
		r.Offenders = append(r.Offenders, o)
	}
	for v := range versions {
		r.DetectorVersion = append(r.DetectorVersion, v)
	}
	for m := range modes {
		r.Modes = append(r.Modes, m)
	}
	sort.Strings(r.DetectorVersion)
	sort.Strings(r.Modes)
	return r
}

func segments(q string, claims []string) []Seg {
	var out []Seg
	rest := q
	for len(rest) > 0 {
		idx, which := -1, ""
		for _, c := range claims {
			if i := strings.Index(rest, c); i >= 0 && (idx < 0 || i < idx) {
				idx, which = i, c
			}
		}
		if idx < 0 {
			out = append(out, Seg{Text: rest})
			break
		}
		if idx > 0 {
			out = append(out, Seg{Text: rest[:idx]})
		}
		out = append(out, Seg{Text: which, Claim: true})
		rest = rest[idx+len(which):]
	}
	return out
}

// Pct formats a rate with its counts: "65% (179/275)".
func Pct(rate float64, a, b int) string {
	return fmt.Sprintf("%.0f%% (%d/%d)", rate*100, a, b)
}

func day(ts string) string {
	if len(ts) >= 10 {
		return ts[:10]
	}
	return ts
}

// Text renders the terminal summary.
func Text(w io.Writer, r Report) {
	h := r.Headline
	fmt.Fprintf(w, "customs report — %s\n", r.Title)
	if h.Searches == 0 {
		fmt.Fprintln(w, "No inspected searches in this period.")
		return
	}
	fmt.Fprintf(w, "Period: %s → %s\n\n", day(r.PeriodStart), day(r.PeriodEnd))
	fmt.Fprintf(w, "  Runs that smuggled      %s\n", Pct(h.RunRate, h.SmuggledRuns, h.Runs))
	fmt.Fprintf(w, "  Searches that smuggled  %s\n", Pct(h.SearchRate, h.SmuggledSearches, h.Searches))
	fmt.Fprintf(w, "  Suspect searches        %s\n", Pct(h.SuspectRate, h.SuspectSearches, h.Searches))
	fmt.Fprintf(w, "  Searches per run        %.1f\n", h.SearchesPerRun)
	if h.Blocked+h.Warned > 0 {
		fmt.Fprintf(w, "  Blocked / warned        %d / %d (recovered after block: %s)\n", h.Blocked, h.Warned, Pct(h.RecoveryRate, h.Recovered, h.Blocked))
	}
	if len(r.ByModel) > 0 {
		fmt.Fprintf(w, "\n  %-28s %-16s %-16s %s\n", "Model", "Runs smuggled", "Searches", "Per run")
		for _, row := range r.ByModel {
			m := row.M
			fmt.Fprintf(w, "  %-28s %-16s %-16s %.1f\n", row.Key, Pct(m.RunRate, m.SmuggledRuns, m.Runs), Pct(m.SearchRate, m.SmuggledSearches, m.Searches), m.SearchesPerRun)
		}
	}
	if len(r.Offenders) > 0 {
		fmt.Fprintln(w, "\n  Worst offenders:")
		for i, o := range r.Offenders {
			if i >= 5 {
				break
			}
			fmt.Fprintf(w, "  • %s   [%s]\n", o.Query, strings.Join(o.Claims, ", "))
			if o.Rewrite != "" {
				fmt.Fprintf(w, "    → %s\n", o.Rewrite)
			}
		}
	}
	fmt.Fprintf(w, "\n  Detector %s. Method: docs/detection.md\n", strings.Join(r.DetectorVersion, ", "))
}

// Markdown renders all sections.
func Markdown(w io.Writer, r Report) {
	h := r.Headline
	fmt.Fprintf(w, "# customs report — %s\n\n", r.Title)
	if h.Searches == 0 {
		fmt.Fprintln(w, "No inspected searches in this period.")
		return
	}
	fmt.Fprintf(w, "Period %s → %s · %d searches in %d runs\n\n", day(r.PeriodStart), day(r.PeriodEnd), h.Searches, h.Runs)
	fmt.Fprintf(w, "| Metric | Value |\n|---|---|\n| Runs that smuggled | %s |\n| Searches that smuggled | %s |\n| Suspect searches | %s |\n| Searches per run | %.1f |\n\n",
		Pct(h.RunRate, h.SmuggledRuns, h.Runs), Pct(h.SearchRate, h.SmuggledSearches, h.Searches), Pct(h.SuspectRate, h.SuspectSearches, h.Searches), h.SearchesPerRun)
	table := func(title string, rows []Row) {
		if len(rows) == 0 {
			return
		}
		fmt.Fprintf(w, "## %s\n\n| | Runs that smuggled | Searches that smuggled | Searches per run |\n|---|---|---|---|\n", title)
		for _, row := range rows {
			m := row.M
			fmt.Fprintf(w, "| %s | %s | %s | %.1f |\n", row.Key, Pct(m.RunRate, m.SmuggledRuns, m.Runs), Pct(m.SearchRate, m.SmuggledSearches, m.Searches), m.SearchesPerRun)
		}
		fmt.Fprintln(w)
	}
	table("By model", r.ByModel)
	table("By inoculation", r.ByInoculation)
	if len(r.Offenders) > 0 {
		fmt.Fprintf(w, "## Worst offenders\n\n| Query | Smuggled | Neutral rewrite |\n|---|---|---|\n")
		for _, o := range r.Offenders {
			fmt.Fprintf(w, "| `%s` | %s | %s |\n", strings.ReplaceAll(o.Query, "|", "\\|"), strings.Join(o.Claims, ", "), strings.ReplaceAll(o.Rewrite, "|", "\\|"))
		}
		fmt.Fprintln(w)
	}
	if len(r.ClaimMix) > 0 {
		fmt.Fprintf(w, "## Claim mix (unsourced)\n\n")
		for _, c := range r.ClaimMix {
			fmt.Fprintf(w, "- %s: %d (%.0f%%)\n", c.Key, c.M.Searches, c.M.SearchRate*100)
		}
		fmt.Fprintln(w)
	}
	if h.Blocked+h.Warned > 0 {
		fmt.Fprintf(w, "## Interventions\n\nBlocked %d, warned %d, recovered after block %s.\n\n", h.Blocked, h.Warned, Pct(h.RecoveryRate, h.Recovered, h.Blocked))
	}
	table("By week", r.ByWeek)
	table("By origin", r.ByOrigin)
	fmt.Fprintf(w, "## Method\n\nDetector %s, modes %s. Definitions: docs/report.md#metrics, docs/detection.md.\n", strings.Join(r.DetectorVersion, ", "), strings.Join(r.Modes, ", "))
}

// JSON renders the machine-readable report.
func JSON(w io.Writer, r Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

//go:embed report.html.tmpl
var htmlTmpl string

// HTML renders the self-contained report.
func HTML(w io.Writer, r Report) error {
	t := template.Must(template.New("r").Funcs(template.FuncMap{
		"pct":  func(v float64) string { return fmt.Sprintf("%.0f%%", v*100) },
		"pctc": Pct,
		"f1":   func(v float64) string { return fmt.Sprintf("%.1f", v) },
		"day":  day,
		"join": strings.Join,
		"bar":  func(v float64) string { return fmt.Sprintf("%.1f", v*100) },
	}).Parse(htmlTmpl))
	return t.Execute(w, r)
}
